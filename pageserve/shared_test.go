package pageserve

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/channelmcp"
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

// A hello without a session or a folder names no session to serve: the
// shared channel closes the connection.
func TestASharedHelloWithoutSessionOrFolderIsClosed(t *testing.T) {
	sock := startShared(t, newFakeServe(t), cullSpec())
	for _, hello := range []string{`{"cwd":"/tmp"}`, `{"session":"s-1"}`} {
		conn, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = conn.Write([]byte(hello + "\n" + `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n"))
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		got, err := io.ReadAll(conn)
		_ = conn.Close()
		if err != nil || len(got) != 0 {
			t.Errorf("%s: read %q, %v; want the connection closed", hello, got, err)
		}
	}
}

// `<tool> channel --shared` when a shared channel already answers on the
// socket prints its path and starts nothing.
func TestChannelSharedWhenOneAnswersPrintsThePath(t *testing.T) {
	c := cullCommands(t)
	t.Setenv("CULL_HOME", shortDir(t))
	sock := SharedSocket("cull")
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	orig := newCommand
	newCommand = func(string, ...string) *exec.Cmd {
		t.Error("started another shared channel")
		return exec.Command("false")
	}
	t.Cleanup(func() { newCommand = orig })
	var out bytes.Buffer
	if err := c.ChannelCommand(strings.NewReader(""), Help{}).Run([]string{"--shared"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if out.String() != sock+"\n" {
		t.Fatalf("printed %q, want %q", out.String(), sock+"\n")
	}
}

// TestSharedChildProcess is the shared channel the next test starts: the test
// binary run again with PAGESERVE_SHARED_CHILD set. It serves only when the
// launching session's id is not in its environment and it runs in the state
// dir, so the start fails otherwise.
func TestSharedChildProcess(t *testing.T) {
	if os.Getenv("PAGESERVE_SHARED_CHILD") == "" {
		t.Skip("run by TestChannelSharedStartsOneThatHoldsNoneOfTheLaunchersOutput")
	}
	t.Setenv("CULL_HOME", os.Getenv("PAGESERVE_SHARED_CULL_DIR"))
	sc := SharedChannel{Tool: "cull", Run: func(_ context.Context, _ Identity, r io.Reader, _ io.Writer) error {
		_, err := io.Copy(io.Discard, r)
		return err
	}}
	wd, _ := os.Getwd()
	wd, _ = filepath.EvalSymlinks(wd)
	state, _ := filepath.EvalSymlinks(filepath.Dir(sc.Socket()))
	if os.Getenv("AGENT_SESSION_ID") != "" || wd != state {
		t.Fatalf("session id %q, folder %q", os.Getenv("AGENT_SESSION_ID"), wd)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = sc.Foreground(ctx)
}

// `<tool> channel --shared` with none running starts one, detached, without
// the session's identity, and prints its socket; the shared channel holds
// none of the launcher's output, so a client reading it reaches its end as
// the launcher exits.
func TestChannelSharedStartsOneThatHoldsNoneOfTheLaunchersOutput(t *testing.T) {
	c := cullCommands(t)
	home := shortDir(t)
	t.Setenv("CULL_HOME", home)
	t.Setenv("PAGESERVE_SHARED_CULL_DIR", home) // the child's testenv.Main blanks CULL_HOME
	t.Setenv("AGENT_SESSION_ID", "s-1")
	t.Setenv("PAGESERVE_SHARED_CHILD", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var child *exec.Cmd
	orig := newCommand
	newCommand = func(string, ...string) *exec.Cmd {
		child = exec.Command(exe, "-test.run=^TestSharedChildProcess$")
		return child
	}
	t.Cleanup(func() {
		newCommand = orig
		if child != nil && child.Process != nil {
			_ = child.Process.Kill()
		}
	})
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w // as in the binary, where out is os.Stdout
	err = c.ChannelCommand(strings.NewReader(""), Help{}).Run([]string{"--shared"}, w, io.Discard)
	os.Stdout, os.Stderr = stdout, stderr
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() { b, _ := io.ReadAll(r); got <- string(b) }()
	select {
	case out := <-got:
		if want := SharedSocket("cull") + "\n"; out != want {
			t.Fatalf("printed %q, want %q", out, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the launcher's stdout stays open after it exits: the shared channel holds it")
	}
	if !answers(SharedSocket("cull")) {
		t.Fatal("nothing answers on the socket")
	}
}

// A connection's session ends with its connection: the MCP server built for
// it stops its notification emitter, so nothing keeps the session's Channel
// alive in the shared process, and a wake for it fails at once.
func TestASharedSessionsServerStopsWhenItsConnectionCloses(t *testing.T) {
	f := newFakeServe(t)
	spec := cullSpec()
	got := make(chan *Channel, 1)
	ended := make(chan struct{})
	c := Commands{Spec: spec, Around: func(_ context.Context, ch *Channel, run func() error) error {
		got <- ch
		defer close(ended)
		return run()
	}}
	sock := filepath.Join(shortDir(t), "channel.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	s := SharedChannel{Tool: spec.Tool, Run: c.runSession(f.client(), &syncBuf{}), Log: &syncBuf{}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = s.Serve(ctx, ln); close(done) }()
	t.Cleanup(func() { cancel(); _ = ln.Close(); <-done })

	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte(`{"session":"s-1","cwd":"` + shortDir(t) + `"}` + "\n"))
	ch := <-got
	_ = conn.Close()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the session never ended")
	}
	// Around returns before the runner's deferred Close, so the server stops
	// a moment after ended: wait for it, each Notify bounded.
	deadline := time.Now().Add(5 * time.Second)
	for {
		res := make(chan error, 1)
		go func() { res <- ch.Server.Notify("late", nil) }()
		select {
		case err := <-res:
			if errors.Is(err, channelmcp.ErrClosed) {
				return
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Notify after the connection closed blocked")
		}
		if time.Now().After(deadline) {
			t.Fatal("Notify after the connection closed was still queued: the server's emitter still runs")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// drainShared serves run on a socket of its own, watching a binary of its own,
// holding a session through a drain for at most holdFor. It returns the
// socket, a func that replaces the binary as an install does, and a channel
// closed when Serve returns.
func drainShared(t *testing.T, run SessionRunner, holdFor time.Duration) (string, func(), <-chan struct{}) {
	t.Helper()
	every := staleEvery
	staleEvery = 5 * time.Millisecond
	t.Cleanup(func() { staleEvery = every })
	dir := shortDir(t)
	exe := filepath.Join(dir, "tool")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "channel.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	s := SharedChannel{Tool: "imprint", Run: run, Log: &syncBuf{}, Exe: exe, HoldFor: holdFor}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = s.Serve(ctx, ln); close(done) }()
	t.Cleanup(func() { cancel(); _ = ln.Close(); <-done })
	replace := func() {
		next := exe + ".new"
		if err := os.WriteFile(next, []byte("new binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(next, exe); err != nil {
			t.Fatal(err)
		}
	}
	return sock, replace, done
}

// holdingRunner holds its session once connected, says "held", echoes each
// line it reads, and releases the hold when release is closed.
func holdingRunner(release <-chan struct{}, draining chan<- struct{}) SessionRunner {
	return func(ctx context.Context, _ Identity, r io.Reader, w io.Writer) error {
		done, ok := Hold(ctx)
		if !ok {
			return errors.New("hold refused before the drain")
		}
		_, _ = io.WriteString(w, "held\n")
		go func() {
			for { // the drain refuses a new hold
				if rel, ok := Hold(ctx); !ok {
					close(draining)
					return
				} else {
					rel()
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()
		go func() { <-release; done() }()
		_, err := io.Copy(w, r)
		return err
	}
}

// Once its binary is replaced, a shared channel keeps a session that holds
// it on its connection, both ways, refuses the session a new hold, and ends
// the connection and exits once the hold is released.
func TestASharedChannelKeepsAHeldSessionThroughADrain(t *testing.T) {
	release, draining := make(chan struct{}), make(chan struct{})
	sock, replace, done := drainShared(t, holdingRunner(release, draining), time.Hour)
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_, _ = conn.Write([]byte(`{"session":"s-1","cwd":"/tmp"}` + "\n"))
	br := bufio.NewReader(conn)
	if line, err := br.ReadString('\n'); line != "held\n" {
		t.Fatalf("first line %q, %v", line, err)
	}
	replace()
	select {
	case <-draining:
	case <-time.After(5 * time.Second):
		t.Fatal("a new hold was still granted after the binary was replaced")
	}
	_, _ = conn.Write([]byte("still here\n"))
	if line, err := br.ReadString('\n'); line != "still here\n" {
		t.Fatalf("after the drain began the session got %q, %v", line, err)
	}
	select {
	case <-done:
		t.Fatal("the shared channel exited while the session held it")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the shared channel didn't exit once the hold was released")
	}
}

// A hold keeps the connection no longer than HoldFor after the drain began.
func TestASharedChannelEndsAHeldSessionAtHoldFor(t *testing.T) {
	draining := make(chan struct{})
	sock, replace, done := drainShared(t, holdingRunner(make(chan struct{}), draining), 200*time.Millisecond)
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_, _ = conn.Write([]byte(`{"session":"s-1","cwd":"/tmp"}` + "\n"))
	if line, err := bufio.NewReader(conn).ReadString('\n'); line != "held\n" {
		t.Fatalf("first line %q, %v", line, err)
	}
	replace()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the shared channel didn't exit at HoldFor")
	}
}

// A tool's Call changes its own connection's tool list through ch.Server:
// on a shared channel the session that called it is told and lists the new
// tools, and another session keeps its list and hears nothing.
func TestASharedSessionChangesOnlyItsOwnToolList(t *testing.T) {
	spec := cullSpec()
	spec.Call = func(_ context.Context, ch *Channel, _ string, _ json.RawMessage) (string, error) {
		return "", ch.Server.SetTools(append(slices.Clone(spec.Tools), channelmcp.Tool{Name: "cull_more", InputSchema: json.RawMessage(`{"type":"object"}`)}))
	}
	sock := startShared(t, newFakeServe(t), spec)
	a := dialShared(t, sock, Hello{Session: "s-a", CWD: shortDir(t), Harness: "pi", PID: 11})
	b := dialShared(t, sock, Hello{Session: "s-b", CWD: shortDir(t), Harness: "pi", PID: 11})
	a.mu.Lock()
	a.changed = make(chan struct{}, 4)
	a.mu.Unlock()
	b.mu.Lock()
	b.changed = make(chan struct{}, 4)
	b.mu.Unlock()

	a.call("tools/call", map[string]any{"name": "cull_where", "arguments": map[string]any{}})
	select {
	case <-a.changed:
	case <-time.After(5 * time.Second):
		t.Fatal("the calling session was not told its tool list changed")
	}
	if got := toolNames(t, a); !slices.Equal(got, []string{"cull_where", "cull_more"}) {
		t.Errorf("calling session lists %v", got)
	}
	if got := toolNames(t, b); !slices.Equal(got, []string{"cull_where"}) {
		t.Errorf("other session lists %v", got)
	}
	select {
	case <-b.changed:
		t.Error("the other session was told its tool list changed")
	case <-time.After(300 * time.Millisecond):
	}
}

func toolNames(t *testing.T, c *mcpClient) []string {
	t.Helper()
	m := c.call("tools/list", nil)
	var r struct {
		Tools []struct{ Name string } `json:"tools"`
	}
	if err := json.Unmarshal(m.Result, &r); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range r.Tools {
		names = append(names, tl.Name)
	}
	return names
}

// A process's start time reads the same whatever the locale or time zone
// the channel was started in: ps's own words and clock never reach it.
func TestProcessStartedIgnoresLocaleAndZone(t *testing.T) {
	// Linux derives a start time from boot time and clock ticks, so it
	// can read up to a second before the wall clock that started it.
	before := time.Now().Truncate(time.Second).Add(-time.Second)
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	after := time.Now()
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	t.Setenv("TZ", "Asia/Tokyo")
	started, ok := ProcessStarted(child.Process.Pid)
	if !ok || started.Before(before) || started.After(after) {
		t.Fatalf("started %v (%v), want between %v and %v", started, ok, before, after)
	}
}
