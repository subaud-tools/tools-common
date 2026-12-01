package storetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Server is an in-process state API, served the way wire.StateOp says over
// a local backend per workspace and tool (in t's temporary folder, on
// Clock(t)), so a billet backend can run the conformance suite with no
// billet. It grants every workspace, and its websocket pushes each write
// as it commits (an item over wire.PushInlineMax key-only). A test can drop
// the sockets, push a frame, fail a changes page or a ticket, and count
// tickets and pings.
type Server struct {
	// URL is the server's origin, for billet.Machine.
	URL string

	t      *testing.T
	srv    *httptest.Server
	ctx    context.Context
	cancel context.CancelFunc

	mu          sync.Mutex
	stores      map[scope]*local.Store
	heads       map[scope]int64
	tickets     map[string]ticket
	sockets     map[*socket]struct{}
	pageBatches int
	onChanges   func(after int64) error
	onTicket    func() error
	onGet       func(*wire.GetResponse)
	held        []held // pushes held by HoldPushes
	holding     bool
	silent      bool // pings go unanswered
	issued      int
	pings       int
	keyOnly     int
}

type held struct {
	scope scope
	push  wire.Push
}

type ticket struct {
	scope   scope
	expires time.Time
}

// socket is one open websocket: the fan-out queues its frames in out, and
// its writer sends them in order.
type socket struct {
	scope scope
	out   chan wire.Push
	conn  *websocket.Conn
	done  chan struct{}
}

type scope struct {
	workspace string
	tool      wire.Tool
}

// NewServer starts a state API server for t, closed when t ends.
func NewServer(t *testing.T) *Server {
	s := &Server{t: t, stores: map[scope]*local.Store{}, heads: map[scope]int64{},
		tickets: map[string]ticket{}, sockets: map[*socket]struct{}{}, pageBatches: 100}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	mux := http.NewServeMux()
	mux.HandleFunc("/socket", s.serveSocket)
	mux.HandleFunc("/", s.serve)
	s.srv = httptest.NewServer(mux)
	s.URL = s.srv.URL
	t.Cleanup(s.close)
	return s
}

func (s *Server) close() {
	s.cancel()
	s.DropSockets()
	s.srv.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.stores {
		_ = st.Close()
	}
}

// PageBatches sets the most batches one changes page holds (100 at first).
func (s *Server) PageBatches(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pageBatches = n
}

// OnChanges calls fn with the cursor of each changes call before it is
// answered; an error from fn is the answer (a *wire.Error as itself, any
// other as a 500). nil removes it.
func (s *Server) OnChanges(fn func(after int64) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onChanges = fn
}

// OnTicket calls fn before each ticket is issued; an error from fn is the
// answer, as OnChanges's.
func (s *Server) OnTicket(fn func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onTicket = fn
}

// OnGet lets fn change each get's answer before it is sent (an item gone,
// or an older version), as an eventually consistent read might. nil
// removes it.
func (s *Server) OnGet(fn func(*wire.GetResponse)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onGet = fn
}

// HoldPushes keeps every write's push back until ReleasePushes.
func (s *Server) HoldPushes() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holding = true
}

// ReleasePushes sends the held pushes, in reverse order when reversed, and
// stops holding.
func (s *Server) ReleasePushes(reversed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holding = false
	if reversed {
		slices.Reverse(s.held)
	}
	for _, h := range s.held {
		s.send(h.scope, h.push)
	}
	s.held = nil
}

// AnswerPings sets whether pings are answered (at first they are): a
// socket that answers none is a half-open one.
func (s *Server) AnswerPings(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.silent = !on
}

// send queues p to the scope's open sockets. The caller holds s.mu.
func (s *Server) send(sc scope, p wire.Push) {
	for so := range s.sockets {
		if so.scope == sc {
			s.queue(so, p)
		}
	}
}

// DropSockets closes every open websocket at once, as a network change
// would, and says how many it closed.
func (s *Server) DropSockets() int {
	s.mu.Lock()
	n := len(s.sockets)
	var conns []*websocket.Conn
	for so := range s.sockets {
		delete(s.sockets, so)
		close(so.done)
		if so.conn != nil {
			conns = append(conns, so.conn)
		}
	}
	s.mu.Unlock()
	for _, c := range conns {
		_ = c.CloseNow()
	}
	return n
}

// Push sends p to every open websocket.
func (s *Server) Push(p wire.Push) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for so := range s.sockets {
		s.queue(so, p)
	}
}

// Tickets is how many tickets the server has issued.
func (s *Server) Tickets() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.issued
}

// Pings is how many ping frames the server has answered.
func (s *Server) Pings() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pings
}

// KeyOnlyPushed is how many changes the server has pushed key-only.
func (s *Server) KeyOnlyPushed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keyOnly
}

// queue hands p to so's writer; a socket too far behind is dropped. The
// caller holds s.mu.
func (s *Server) queue(so *socket, p wire.Push) {
	select {
	case so.out <- p:
	default:
		delete(s.sockets, so)
		close(so.done)
	}
}

// fanOut follows the scope's store from its start and pushes each write, as
// it commits, to the scope's open sockets.
func (s *Server) fanOut(sc scope, f store.Feed) {
	for b := range f.C() {
		pushed := wire.Batch{Seq: b.Seq, Changes: make([]wire.Change, len(b.Changes))}
		s.mu.Lock()
		for i, c := range b.Changes {
			if len(c.Item.Data) > wire.PushInlineMax {
				c = wire.Change{Item: wire.Item{Key: c.Item.Key, Seq: c.Item.Seq}, KeyOnly: true}
				s.keyOnly++
			}
			pushed.Changes[i] = c
		}
		p := wire.Push{Type: wire.PushChanges, Batches: []wire.Batch{pushed}}
		if s.holding {
			s.held = append(s.held, held{scope: sc, push: p})
		} else {
			s.send(sc, p)
		}
		s.mu.Unlock()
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
	f, err := st.Changes(s.ctx, 0)
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	go s.fanOut(sc, f)
	s.stores[sc] = st
	return st, nil
}

// answerError answers err as a state refusal: a *wire.Error with the status
// wire.StatusOf gives its code, any other as a 500 with code internal.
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
	if r.Header.Get("X-Billet") != "1" {
		// billet's guard, in front of the state API, answers in its own shape.
		answer(w, http.StatusForbidden, map[string]string{"error": "missing X-Billet header"})
		return
	}
	if !ok || !sc.tool.Known() {
		answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "no such workspace or tool"})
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
		var resp wire.GetResponse
		switch {
		case errors.Is(err, &wire.Error{Code: wire.CodeNotFound}):
		case err != nil:
			answerError(w, err)
			return
		default:
			resp.Item = &it
		}
		s.mu.Lock()
		fn := s.onGet
		s.mu.Unlock()
		if fn != nil {
			fn(&resp)
		}
		answer(w, http.StatusOK, resp)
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
		s.mu.Lock()
		s.heads[sc] = max(s.heads[sc], seq)
		s.mu.Unlock()
		answer(w, http.StatusOK, wire.WriteResponse{Seq: seq})
	case wire.OpFilePut:
		var req wire.FilePutRequest
		if !decode(&req) {
			return
		}
		// The local store checks the path and the size before it writes.
		it, err := st.PutFile(ctx, req.Path, req.Data)
		if err != nil {
			answerError(w, err)
			return
		}
		s.mu.Lock()
		s.heads[sc] = max(s.heads[sc], it.Seq)
		s.mu.Unlock()
		answer(w, http.StatusOK, wire.FilePutResponse{Item: it})
	case wire.OpFileGet:
		var req wire.FileGetRequest
		if !decode(&req) {
			return
		}
		data, it, err := st.GetFile(ctx, req.Path)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, wire.FileGetResponse{Data: data, Item: it})
	case wire.OpChanges:
		var req wire.ChangesRequest
		if !decode(&req) {
			return
		}
		s.mu.Lock()
		fn := s.onChanges
		s.mu.Unlock()
		if fn != nil {
			if err := fn(req.After); err != nil {
				answerError(w, err)
				return
			}
		}
		s.mu.Lock()
		head, limit := s.heads[sc], s.pageBatches
		s.mu.Unlock()
		resp, err := changesPage(ctx, st, req.After, head, limit)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, resp)
	case wire.OpTicket:
		s.mu.Lock()
		fn := s.onTicket
		s.mu.Unlock()
		if fn != nil {
			if err := fn(); err != nil {
				answerError(w, err)
				return
			}
		}
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		tk := hex.EncodeToString(b)
		expires := time.Now().Add(wire.TicketTTL)
		s.mu.Lock()
		s.tickets[tk] = ticket{scope: sc, expires: expires}
		s.issued++
		s.mu.Unlock()
		answer(w, http.StatusOK, wire.TicketResponse{Ticket: tk, URL: "ws" + strings.TrimPrefix(s.URL, "http") + "/socket", Expires: expires})
	default:
		answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "no such op " + string(op)})
	}
}

// changesPage reads the batches after the cursor, at most limit of them and
// up to head (the newest sequence a write answered with when the call came),
// each whole, from the local store's feed.
func changesPage(ctx context.Context, st *local.Store, after, head int64, limit int) (wire.ChangesResponse, error) {
	resp := wire.ChangesResponse{Batches: []wire.Batch{}}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, after)
	if err != nil {
		return resp, err
	}
	defer func() { _ = f.Close() }()
	last := after
	for last < head && len(resp.Batches) < limit {
		b, ok := <-f.C()
		if !ok {
			return resp, fmt.Errorf("the backlog ended at %d before the head %d: %v", last, head, f.Err())
		}
		resp.Batches = append(resp.Batches, b)
		last = b.Seq
	}
	resp.More = last < head
	return resp, nil
}

// serveSocket opens a websocket with a ticket, once. The socket joins the
// fan-out before the handshake answers, so a write the client's catch-up
// read can't see is pushed to it.
func (s *Server) serveSocket(w http.ResponseWriter, r *http.Request) {
	tk := r.URL.Query().Get(wire.TicketParam)
	s.mu.Lock()
	t, ok := s.tickets[tk]
	delete(s.tickets, tk)
	s.mu.Unlock()
	if !ok || time.Now().After(t.expires) {
		answerError(w, &wire.Error{Code: wire.CodeForbidden, Message: "no such ticket, or it was used or expired"})
		return
	}
	so := &socket{scope: t.scope, out: make(chan wire.Push, 1024), done: make(chan struct{})}
	s.mu.Lock()
	s.sockets[so] = struct{}{}
	s.mu.Unlock()
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.mu.Lock()
		if _, open := s.sockets[so]; open {
			delete(s.sockets, so)
			close(so.done)
		}
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	so.conn = conn
	_, open := s.sockets[so]
	s.mu.Unlock()
	if !open {
		_ = conn.CloseNow()
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	// However the socket ends (a failed write, a failed read, a drop), it
	// leaves the list, so DropSockets never counts a dead one.
	defer func() {
		s.mu.Lock()
		if _, open := s.sockets[so]; open {
			delete(s.sockets, so)
			close(so.done)
		}
		s.mu.Unlock()
		_ = conn.CloseNow()
	}()
	go func() {
		defer cancel()
		for {
			_, msg, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var frame struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(msg, &frame) == nil && frame.Type == "ping" {
				s.mu.Lock()
				s.pings++
				if _, open := s.sockets[so]; open && !s.silent {
					s.queue(so, wire.Push{Type: wire.PushPong})
				}
				s.mu.Unlock()
			}
		}
	}()
	for {
		select {
		case p := <-so.out:
			b, _ := json.Marshal(p)
			if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
				return
			}
		case <-so.done:
			return
		case <-ctx.Done():
			return
		}
	}
}
