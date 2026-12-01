package storetest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Server is an in-process state API, served the way wire.StateOp says over
// a local backend per workspace and tool (in t's temporary folder, on
// Clock(t)), so a billet backend can run the conformance suite with no
// billet. It grants every workspace.
type Server struct {
	// URL is the server's origin, for billet.Machine.
	URL string

	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	stores map[scope]*local.Store
}

type scope struct {
	workspace string
	tool      wire.Tool
}

// NewServer starts a state API server for t, closed when t ends.
func NewServer(t *testing.T) *Server {
	s := &Server{t: t, stores: map[scope]*local.Store{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	s.URL = s.srv.URL
	t.Cleanup(s.close)
	return s
}

func (s *Server) close() {
	s.srv.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.stores {
		_ = st.Close()
	}
}

// store is the scope's local store, opened on first use.
func (s *Server) store(ctx context.Context, sc scope) (*local.Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.stores[sc]; ok {
		return st, nil
	}
	path := filepath.Join(s.t.TempDir(), string(sc.tool)+".db")
	st, err := local.Open(ctx, path, sc.tool, local.Options{Now: Clock(s.t).Now})
	if err != nil {
		return nil, err
	}
	s.stores[sc] = st
	return st, nil
}

// answerError answers err: a *wire.Error with its status, any other as 500.
func answerError(w http.ResponseWriter, err error) {
	var we *wire.Error
	if !errors.As(err, &we) {
		we = &wire.Error{Code: "internal", Message: err.Error()}
	}
	answer(w, wire.StatusOf(we.Code), we)
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// route splits a state API path into its scope and op.
func route(r *http.Request) (scope, wire.StateOp, bool) {
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), wire.StatePrefix)
	if !ok {
		return scope{}, "", false
	}
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) != 3 {
		return scope{}, "", false
	}
	ws, err1 := url.PathUnescape(parts[0])
	tool, err2 := url.PathUnescape(parts[1])
	if err1 != nil || err2 != nil || ws == "" {
		return scope{}, "", false
	}
	return scope{workspace: ws, tool: wire.Tool(tool)}, wire.StateOp(parts[2]), true
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	sc, op, ok := route(r)
	if !ok || !sc.tool.Known() {
		answerError(w, &wire.Error{Code: wire.CodeNoGrant, Message: "no such workspace or tool"})
		return
	}
	if r.Header.Get("X-Billet") != "1" {
		answerError(w, &wire.Error{Code: wire.CodeForbidden, Message: "no X-Billet header"})
		return
	}
	if r.Method != http.MethodPost {
		answer(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		answerError(w, err)
		return
	}
	st, err := s.store(r.Context(), sc)
	if err != nil {
		answerError(w, err)
		return
	}
	decode := func(v any) bool {
		if err := json.Unmarshal(body, v); err != nil {
			answerError(w, &wire.Error{Code: wire.CodeBadRequest, Message: err.Error()})
			return false
		}
		return true
	}
	ctx := r.Context()
	switch op {
	case wire.OpGet:
		var req wire.GetRequest
		if !decode(&req) {
			return
		}
		it, err := st.Get(ctx, req.Key)
		switch {
		case errors.Is(err, &wire.Error{Code: wire.CodeNotFound}):
			answer(w, http.StatusOK, wire.GetResponse{})
		case err != nil:
			answerError(w, err)
		default:
			answer(w, http.StatusOK, wire.GetResponse{Item: &it})
		}
	case wire.OpQuery:
		var req wire.QueryRequest
		if !decode(&req) {
			return
		}
		resp, err := st.Query(ctx, req)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, resp)
	case wire.OpWrite:
		var req wire.WriteRequest
		if !decode(&req) {
			return
		}
		seq, err := st.Write(ctx, req)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, wire.WriteResponse{Seq: seq})
	default:
		answerError(w, &wire.Error{Code: wire.CodeNoGrant, Message: "no such op " + string(op)})
	}
}
