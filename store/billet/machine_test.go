package billet

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// fakeAgent stands in for billet-agent's state socket: it records each
// request's path and headers and sends it on, unsigned, to the test server.
type fakeAgent struct {
	mu   sync.Mutex
	seen []*http.Request
}

func (a *fakeAgent) paths() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]string, len(a.seen))
	for i, r := range a.seen {
		out[i] = r.URL.Path
	}
	return out
}

// agentSocket serves a fakeAgent forwarding to origin on a unix socket.
func agentSocket(t *testing.T, origin string) (string, *fakeAgent) {
	t.Helper()
	dir, err := os.MkdirTemp("", "sa") // short: a socket path is at most 108 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "state.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(origin)
	if err != nil {
		t.Fatal(err)
	}
	a := &fakeAgent{}
	proxy := httputil.NewSingleHostReverseProxy(u)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { //nolint:gosec // G112: a test server
		a.mu.Lock()
		a.seen = append(a.seen, r.Clone(context.Background()))
		a.mu.Unlock()
		proxy.ServeHTTP(w, r)
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return path, a
}

// On a workspace machine the store's calls go over billet-agent's socket,
// which signs them: the backend reads and writes through it unchanged, and
// its feed's websocket opens at the ticket's address directly.
func TestTheBackendRunsThroughTheAgentsSocket(t *testing.T) {
	srv := storetest.NewServer(t)
	sock, agent := agentSocket(t, srv.URL)
	st, err := Open(ViaAgent(sock), "ws", wire.Diazo, fast)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	k := wire.Key{PK: "plan", SK: "p1"}
	if _, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: k, Data: json.RawMessage(`1`)}}}}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if it, err := st.Get(ctx, k); err != nil || string(it.Data) != "1" {
		t.Fatalf("Get = %+v, %v", it, err)
	}
	// From cursor 0 the feed opens with a snapshot holding the first write.
	snap, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatalf("Changes(0): %v", err)
	}
	if b := next(t, snap); !b.Snapshot || len(b.Changes) != 1 || b.Changes[0].Item.Key != k {
		t.Fatalf("the snapshot is %+v, want one batch marked Snapshot holding %v", b, k)
	}
	_ = snap.Close()
	// From cursor 1 a later write arrives live, over the websocket.
	f, err := st.Changes(ctx, 1)
	if err != nil {
		t.Fatalf("Changes(1): %v", err)
	}
	defer func() { _ = f.Close() }()
	k2 := wire.Key{PK: "plan", SK: "p2"}
	if _, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: k2, Data: json.RawMessage(`2`)}}}}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if b := next(t, f); b.Seq != 2 || b.Snapshot {
		t.Fatalf("the feed's first live batch is %+v, want seq 2", b)
	}
	for _, p := range agent.paths() {
		if p == "/socket" {
			t.Errorf("the websocket went through the agent's socket")
		}
	}
	agent.mu.Lock()
	defer agent.mu.Unlock()
	if len(agent.seen) == 0 || agent.seen[0].Header.Get("X-Billet") != "1" {
		t.Fatalf("the agent saw %d requests, the first without X-Billet", len(agent.seen))
	}
}
