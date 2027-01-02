package pageserve

import (
	"context"
	"encoding/json"

	"net"
	"os"

	"testing"
	"time"
)

// shortDir is a temporary directory whose path leaves room for a socket
// (sun_path is about 104 bytes on macOS, where t.TempDir's is long).
func shortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "ps")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	return d
}

// startShared runs a shared channel for spec against f on a socket of its
// own and returns the socket's path.
func startShared(t *testing.T, f *fakeServe, spec Spec) string {
	t.Helper()
	t.Setenv("CULL_HOME", shortDir(t))
	log := &syncBuf{}
	s := SharedChannel{Tool: spec.Tool, Run: Commands{Spec: spec}.runSession(f.client(), log), Log: log}
	ln, err := s.Listen()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = s.Serve(ctx, ln); close(done) }()
	t.Cleanup(func() { cancel(); _ = ln.Close(); <-done })
	return s.Socket()
}

// dialShared connects to the shared channel at sock as the session hello
// names, and initializes MCP on the connection.
func dialShared(t *testing.T, sock string, hello Hello) *mcpClient {
	t.Helper()
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	b, _ := json.Marshal(hello)
	if _, err := conn.Write(append(b, '\n')); err != nil {
		t.Fatal(err)
	}
	c := &mcpClient{t: t, w: conn, wait: map[int]chan rpc{}, events: make(chan pushed, 16), logs: &syncBuf{}}
	go c.read(conn)
	c.call("initialize", map[string]any{"protocolVersion": "2025-06-18"})
	return c
}

// The shared channel runs one Channel per connection, each with the identity
// its hello names: two sessions on one shared channel each get only the Sends
// claimed for their own session, and a tool call on each sees its own folder
// and session. Nobody else on the computer can connect to it.
func TestTwoSessionsOnOneSharedChannelEachGetTheirOwn(t *testing.T) {
	f := newFakeServe(t)
	bySession := map[string][]map[string]any{}
	f.d.Claim = func(_ context.Context, session string, _, _ []string) (any, bool, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if q := bySession[session]; len(q) > 0 {
			bySession[session] = q[1:]
			return q[0], true, nil
		}
		return nil, false, nil
	}
	sendTo := func(session string, id int, root, text string) {
		f.mu.Lock()
		bySession[session] = append(bySession[session], map[string]any{"id": id, "root": root, "text": text})
		f.mu.Unlock()
		f.d.Deliver()
	}
	spec := cullSpec()
	spec.Call = func(_ context.Context, ch *Channel, _ string, _ json.RawMessage) (string, error) {
		root, err := ch.Root()
		return ch.ID.Session + " " + root, err
	}
	sock := startShared(t, f, spec)
	if st, err := os.Stat(sock); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("the sessions' socket: %v %v, want 0600", st.Mode().Perm(), err)
	}
	rootA, rootB := shortDir(t), shortDir(t)
	a := dialShared(t, sock, Hello{Session: "s-a", CWD: rootA, Harness: "pi", PID: 11})
	b := dialShared(t, sock, Hello{Session: "s-b", CWD: rootB, Harness: "pi", PID: 11})

	for _, tc := range []struct {
		c    *mcpClient
		want string
	}{{a, "s-a " + rootA}, {b, "s-b " + rootB}} {
		m := tc.c.call("tools/call", map[string]any{"name": "cull_where", "arguments": map[string]any{}})
		var r struct {
			Content []struct{ Text string } `json:"content"`
		}
		if err := json.Unmarshal(m.Result, &r); err != nil || len(r.Content) != 1 || r.Content[0].Text != tc.want {
			t.Errorf("tool call: %s %v, want %q", m.Result, err, tc.want)
		}
	}

	sendTo("s-a", 1, rootA, "for a")
	sendTo("s-b", 2, rootB, "for b")
	for _, tc := range []struct {
		name string
		c    *mcpClient
		want string
	}{{"a", a, "for a"}, {"b", b, "for b"}} {
		ev, ok := tc.c.expectEvent(5 * time.Second)
		if !ok || ev.Content != tc.want {
			t.Fatalf("session %s got %q (%v), want %q", tc.name, ev.Content, ok, tc.want)
		}
		if ev, again := tc.c.expectEvent(300 * time.Millisecond); again {
			t.Errorf("session %s also got %q", tc.name, ev.Content)
		}
	}
}
