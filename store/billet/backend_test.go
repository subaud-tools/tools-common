package billet

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// unsigned is a machine's signer that adds nothing: the test server checks
// no signature.
func unsigned(context.Context, *http.Request, string) error { return nil }

func openOn(t *testing.T, origin, workspace string, opts StoreOptions) *Store {
	t.Helper()
	st, err := Open(Machine(origin, unsigned, nil), workspace, wire.Diazo, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestTheBackendReadsAndWritesThroughTheStateAPI(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws-1", StoreOptions{})
	ctx := context.Background()
	k := wire.Key{PK: "plan", SK: "p1"}
	seq, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: k, Data: json.RawMessage(`{"v":1}`)}}}})
	if err != nil || seq != 1 {
		t.Fatalf("Write = %d, %v; want 1", seq, err)
	}
	it, err := st.Get(ctx, k)
	if err != nil || it.Seq != 1 || string(it.Data) != `{"v":1}` {
		t.Fatalf("Get = %+v, %v", it, err)
	}
	if _, err := st.Get(ctx, wire.Key{PK: "plan", SK: "none"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get of a missing item: %v, want ErrNotFound", err)
	}
	r, err := st.Query(ctx, wire.QueryRequest{PK: "plan"})
	if err != nil || len(r.Items) != 1 || r.Items[0].Key != k {
		t.Fatalf("Query = %+v, %v", r, err)
	}
	_, err = st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: k}, If: &wire.Condition{Absent: true}}}})
	var we *wire.Error
	if !errors.Is(err, store.ErrConditionFailed) || !errors.As(err, &we) || we.Op == nil || *we.Op != 0 {
		t.Fatalf("a failed condition: %v, want condition_failed naming op 0", err)
	}
	// Another workspace is another store.
	other := openOn(t, srv.URL, "ws-2", StoreOptions{})
	if _, err := other.Get(ctx, k); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("ws-2 sees ws-1's item: %v", err)
	}
}

// A refusal's wire.Error body keeps its code; a 503 or 504 with none is
// unavailable, only the busy code is busy; and
// billet's guard's {"error": ...} answers stay the Client's refusals, never
// read as a wire.Error.
func TestRefusalsMapOntoStoresErrors(t *testing.T) {
	answers := map[string]struct {
		status int
		body   string
	}{
		"/api/state/ws/diazo/write":  {409, `{"code":"condition_failed","message":"changed","op":2}`},
		"/api/state/ws/diazo/get":    {503, ``},
		"/api/state/busy/diazo/get":  {503, `{"code":"busy","message":"lost the counter race"}`},
		"/api/state/gw/diazo/get":    {504, `{"message":"Endpoint request timed out"}`},
		"/api/state/ws/diazo/query":  {404, `{"code":"not_found","message":"no grant to ws"}`},
		"/api/state/guard/diazo/get": {403, `{"error":"missing X-Billet header"}`},
	}
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path+" "+r.Header.Get("X-Billet"))
		a, ok := answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(a.status)
		_, _ = w.Write([]byte(a.body))
	}))
	defer srv.Close()
	st := openOn(t, srv.URL, "ws", StoreOptions{})
	ctx := context.Background()

	_, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "p", SK: "a"}}}})
	var we *wire.Error
	if !errors.Is(err, store.ErrConditionFailed) || !errors.As(err, &we) || we.Op == nil || *we.Op != 2 || we.Message != "changed" {
		t.Errorf("409 with a wire.Error: %v", err)
	}
	if _, err := st.Get(ctx, wire.Key{PK: "p", SK: "a"}); !errors.Is(err, store.ErrUnavailable) || errors.Is(err, store.ErrBusy) {
		t.Errorf("503 with no body: %v, want ErrUnavailable (it may have been written)", err)
	}
	if _, err := openOn(t, srv.URL, "gw", StoreOptions{}).Get(ctx, wire.Key{PK: "p", SK: "a"}); !errors.Is(err, store.ErrUnavailable) {
		t.Errorf("504 from the front: %v, want ErrUnavailable", err)
	}
	if _, err := openOn(t, srv.URL, "busy", StoreOptions{}).Get(ctx, wire.Key{PK: "p", SK: "a"}); !errors.Is(err, store.ErrBusy) {
		t.Errorf("503 with the busy code: %v, want ErrBusy", err)
	}
	_, err = st.Query(ctx, wire.QueryRequest{PK: "p"})
	if !errors.Is(err, store.ErrNotFound) || !strings.Contains(err.Error(), "no grant to ws") {
		t.Errorf("404: %v, want not_found with the server's text", err)
	}
	var refused *Refusal
	_, err = openOn(t, srv.URL, "guard", StoreOptions{}).Get(ctx, wire.Key{PK: "p", SK: "a"})
	if errors.As(err, &we) || !errors.As(err, &refused) || refused.Status != http.StatusForbidden || err.Error() != "missing X-Billet header" {
		t.Errorf("the guard's 403: %v, want its *Refusal and no wire.Error", err)
	}
	_, err = openOn(t, srv.URL, "elsewhere", StoreOptions{}).Get(ctx, wire.Key{PK: "p", SK: "a"})
	if errors.As(err, &we) || !errors.As(err, &refused) || refused.Status != http.StatusBadGateway {
		t.Errorf("502: %v, want a *Refusal and no store code", err)
	}
	for _, p := range paths[:3] {
		if !strings.HasPrefix(p, "POST ") || !strings.HasSuffix(p, " 1") {
			t.Errorf("call %q: want a POST with X-Billet: 1", p)
		}
	}
}

// A write over wire's limits is refused before anything is sent.
func TestAWriteOverTheLimitsIsRefusedBeforeItIsSent(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer srv.Close()
	st := openOn(t, srv.URL, "ws", StoreOptions{})
	big := json.RawMessage(`"` + strings.Repeat("x", wire.MaxItemData) + `"`)
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "a"}, Data: big}}}})
	if !errors.Is(err, store.ErrTooLarge) || calls.Load() != 0 {
		t.Fatalf("err = %v after %d calls, want too_large and none", err, calls.Load())
	}
}

func TestOpenRefusesAToolNotOnTheList(t *testing.T) {
	if _, err := Open(Machine("https://x", unsigned, nil), "ws", wire.Tool("nope"), StoreOptions{}); !errors.Is(err, store.ErrBadRequest) {
		t.Fatalf("unknown tool: %v", err)
	}
	if _, err := Open(Machine("https://x", unsigned, nil), "", wire.Diazo, StoreOptions{}); !errors.Is(err, store.ErrBadRequest) {
		t.Fatalf("no workspace: %v", err)
	}
}
