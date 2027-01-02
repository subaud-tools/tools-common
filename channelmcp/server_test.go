package channelmcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// drive starts a Server over in-memory pipes and returns a writer for client
// messages and a scanner over the server's replies.
func drive(t *testing.T, h Handler) (io.WriteCloser, *bufio.Scanner) {
	t.Helper()
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe()
	s := New(h)
	go func() { _ = s.Run(clientOut, clientIn) }()
	t.Cleanup(func() { _ = serverIn.Close() })
	sc := bufio.NewScanner(serverOut)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	return serverIn, sc
}

func send(t *testing.T, w io.Writer, line string) {
	t.Helper()
	if _, err := io.WriteString(w, line+"\n"); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, sc *bufio.Scanner) map[string]any {
	t.Helper()
	done := make(chan bool, 1)
	go func() { done <- sc.Scan() }()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("server closed its output")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no reply within 2s")
	}
	var m map[string]any
	if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
		t.Fatalf("unparseable reply %q: %v", sc.Text(), err)
	}
	return m
}

// The handshake is the whole point: the experimental channel capability, the
// echoed protocol version, and the instructions string are what make the
// binary a channel at all.
func TestInitializeDeclaresTheChannelCapability(t *testing.T) {
	w, sc := drive(t, Handler{Name: "muster-channel", Version: "0.0.1", Instructions: "hello"})
	send(t, w, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
	m := read(t, sc)
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("no result in %v", m)
	}
	if res["protocolVersion"] != "2025-06-18" {
		t.Errorf("protocolVersion not echoed: %v", res["protocolVersion"])
	}
	caps, _ := res["capabilities"].(map[string]any)
	exp, _ := caps["experimental"].(map[string]any)
	if _, ok := exp["claude/channel"]; !ok {
		t.Errorf("claude/channel capability missing: %v", caps)
	}
	if res["instructions"] != "hello" {
		t.Errorf("instructions not carried: %v", res["instructions"])
	}
}

func TestToolsListAndCall(t *testing.T) {
	called := ""
	h := Handler{
		Name: "muster-channel", Version: "0.0.1",
		Tools: []Tool{{Name: "muster_channel_status", Description: "d", InputSchema: json.RawMessage(`{"type":"object"}`)}},
		Call: func(name string, _ json.RawMessage) (string, error) {
			called = name
			return "attached", nil
		},
	}
	w, sc := drive(t, h)
	send(t, w, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	m := read(t, sc)
	if !strings.Contains(sc.Text(), "muster_channel_status") {
		t.Errorf("tools/list did not name the tool: %v", m)
	}
	send(t, w, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"muster_channel_status","arguments":{}}}`)
	m = read(t, sc)
	if called != "muster_channel_status" {
		t.Error("Call was not dispatched")
	}
	if !strings.Contains(sc.Text(), "attached") {
		t.Errorf("tool result not returned: %v", m)
	}
}

func TestToolErrorBecomesIsErrorResult(t *testing.T) {
	h := Handler{Name: "m", Version: "1", Call: func(string, json.RawMessage) (string, error) {
		return "", io.ErrUnexpectedEOF
	}}
	w, sc := drive(t, h)
	send(t, w, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"x","arguments":{}}}`)
	m := read(t, sc)
	res, _ := m["result"].(map[string]any)
	if res == nil || res["isError"] != true {
		t.Fatalf("tool error must be an isError result, not a protocol error: %v", m)
	}
}

// A notification carries no id and must never be answered; an unknown request
// with an id must be answered with -32601 rather than silence.
func TestNotificationsIgnoredUnknownMethodsRefused(t *testing.T) {
	w, sc := drive(t, Handler{Name: "m", Version: "1"})
	send(t, w, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(t, w, `{"jsonrpc":"2.0","id":7,"method":"resources/read"}`)
	m := read(t, sc)
	if id, _ := m["id"].(float64); id != 7 {
		t.Fatalf("first reply answers the notification, not the request: %v", m)
	}
	if m["error"] == nil {
		t.Errorf("unknown method got a result: %v", m)
	}
}

func TestNotifyEmitsChannelNotificationAndValidatesMetaKeys(t *testing.T) {
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe()
	s := New(Handler{Name: "m", Version: "1"})
	go func() { _ = s.Run(clientOut, clientIn) }()
	defer func() { _ = serverIn.Close() }()
	sc := bufio.NewScanner(serverOut)

	if err := s.Notify("hello", map[string]string{"bad-key": "x"}); err == nil {
		t.Fatal("a hyphenated meta key must be rejected — the client drops it silently")
	}
	if err := s.Notify("hello", map[string]string{"thread_id": "42", "intent": "fyi"}); err != nil {
		t.Fatal(err)
	}
	if !sc.Scan() {
		t.Fatal("nothing emitted")
	}
	var m map[string]any
	if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["method"] != "notifications/claude/channel" {
		t.Errorf("wrong method: %v", m["method"])
	}
	params, _ := m["params"].(map[string]any)
	if params["content"] != "hello" {
		t.Errorf("content lost: %v", params)
	}
}

// oneAtATime is a client's input that breaks off when two writes meet in it.
type oneAtATime struct {
	*io.PipeWriter
	in atomic.Int32
}

func (w *oneAtATime) Write(p []byte) (int, error) {
	defer w.in.Add(-1)
	if w.in.Add(1) > 1 {
		err := errors.New("two writes at once")
		_ = w.CloseWithError(err)
		return 0, err
	}
	time.Sleep(100 * time.Microsecond) // long enough for another to come in
	return w.PipeWriter.Write(p)
}

// Notifications from goroutines must never interleave bytes with request
// answers: every line the client reads must parse on its own.
func TestConcurrentNotifyNeverInterleaves(t *testing.T) {
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe()
	s := New(Handler{Name: "m", Version: "1"})
	go func() { _ = s.Run(clientOut, &oneAtATime{PipeWriter: clientIn}) }()
	defer func() { _ = serverIn.Close() }()
	sc := bufio.NewScanner(serverOut)
	sc.Buffer(make([]byte, 1<<20), 1<<24)

	const n = 50
	go func() {
		for i := 0; i < n; i++ {
			_ = s.Notify(strings.Repeat("x", 4000), map[string]string{"i": "1"})
		}
	}()
	go func() {
		for i := 0; i < n; i++ {
			_, _ = io.WriteString(serverIn, `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n")
		}
	}()
	for i := 0; i < 2*n; i++ {
		if !sc.Scan() {
			t.Fatalf("output closed after %d lines: %v", i, sc.Err())
		}
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("line %d not standalone JSON: %v", i, err)
		}
	}
}

// TestNotifyBeforeRunDeliversAfterRunAttaches pins the ready latch: a caller
// may Notify before Run has a writer; the event is delivered once Run starts.
func TestNotifyBeforeRunDeliversAfterRunAttaches(t *testing.T) {
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe()
	t.Cleanup(func() { _ = serverIn.Close() })
	s := New(Handler{Name: "t", Version: "0"})

	notified := make(chan error, 1)
	go func() { notified <- s.Notify("early event", map[string]string{"from": "test"}) }()

	time.Sleep(50 * time.Millisecond) // Notify is now waiting on the latch
	go func() { _ = s.Run(clientOut, clientIn) }()

	sc := bufio.NewScanner(serverOut)
	deadline := time.After(2 * time.Second)
	lines := make(chan string, 1)
	go func() {
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	select {
	case line := <-lines:
		if !strings.Contains(line, `"notifications/claude/channel"`) || !strings.Contains(line, "early event") {
			t.Fatalf("unexpected first line: %s", line)
		}
	case <-deadline:
		t.Fatal("notification sent before Run was never delivered")
	}
	if err := <-notified; err != nil {
		t.Fatalf("Notify returned %v", err)
	}
}

// Flush returns only once every notification queued before it has reached
// the writer, and after Close it returns at once.
func TestFlushWaitsForQueuedNotificationsToBeWritten(t *testing.T) {
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe() // unbuffered: a write waits for our read
	t.Cleanup(func() { _ = serverIn.Close() })
	s := New(Handler{Name: "t", Version: "0"})
	go func() { _ = s.Run(clientOut, clientIn) }()
	if err := s.Notify("last report", nil); err != nil {
		t.Fatal(err)
	}
	flushed := make(chan error, 1)
	go func() { flushed <- s.Flush(context.Background()) }()
	select {
	case err := <-flushed:
		t.Fatalf("Flush returned %v before the notification was written", err)
	case <-time.After(100 * time.Millisecond):
	}
	sc := bufio.NewScanner(serverOut)
	if !sc.Scan() || !strings.Contains(sc.Text(), "last report") {
		t.Fatalf("first line %q", sc.Text())
	}
	select {
	case err := <-flushed:
		if err != nil {
			t.Fatalf("Flush: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Flush didn't return once the notification was written")
	}
	s.Close()
	if err := s.Flush(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Flush after Close: %v", err)
	}
}

// A client re-lists only when the server says its list can change, so
// initialize declares tools.listChanged.
func TestInitializeDeclaresTheToolListCanChange(t *testing.T) {
	w, sc := drive(t, Handler{Name: "m", Version: "1"})
	send(t, w, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	m := read(t, sc)
	res, _ := m["result"].(map[string]any)
	caps, _ := res["capabilities"].(map[string]any)
	tools, _ := caps["tools"].(map[string]any)
	if tools["listChanged"] != true {
		t.Errorf("tools.listChanged not declared: %v", caps)
	}
}

// SetTools replaces the list tools/list answers and tells the client with
// notifications/tools/list_changed, after the notifications queued before it.
func TestSetToolsReplacesTheListAndSaysSoInOrder(t *testing.T) {
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe()
	s := New(Handler{Name: "m", Version: "1", Tools: []Tool{{Name: "first", InputSchema: json.RawMessage(`{"type":"object"}`)}}})
	go func() { _ = s.Run(clientOut, clientIn) }()
	t.Cleanup(func() { _ = serverIn.Close() })
	sc := bufio.NewScanner(serverOut)
	sc.Buffer(make([]byte, 1<<20), 1<<24)

	if err := s.Notify("before", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTools([]Tool{{Name: "second", InputSchema: json.RawMessage(`{"type":"object"}`)}}); err != nil {
		t.Fatal(err)
	}
	if m := read(t, sc); m["method"] != "notifications/claude/channel" {
		t.Fatalf("first frame is not the earlier notification: %v", m)
	}
	if m := read(t, sc); m["method"] != "notifications/tools/list_changed" || m["id"] != nil {
		t.Fatalf("second frame is not list_changed: %v", m)
	}
	send(t, serverIn, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	read(t, sc)
	if !strings.Contains(sc.Text(), `"second"`) || strings.Contains(sc.Text(), `"first"`) {
		t.Errorf("tools/list after SetTools: %s", sc.Text())
	}
}

// Before Run attaches the writer there is no client to tell: SetTools only
// replaces the list, and the first tools/list answers it.
func TestSetToolsBeforeRunOnlyReplacesTheList(t *testing.T) {
	s := New(Handler{Name: "m", Version: "1", Tools: []Tool{{Name: "first"}}})
	if err := s.SetTools([]Tool{{Name: "second"}}); err != nil {
		t.Fatal(err)
	}
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe()
	go func() { _ = s.Run(clientOut, clientIn) }()
	t.Cleanup(func() { _ = serverIn.Close() })
	sc := bufio.NewScanner(serverOut)
	send(t, serverIn, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	m := read(t, sc)
	if m["id"] != float64(1) || !strings.Contains(sc.Text(), `"second"`) {
		t.Errorf("first frame after SetTools before Run: %s", sc.Text())
	}
}

// After Close, SetTools refuses at once, as Notify does.
func TestSetToolsAfterCloseIsErrClosed(t *testing.T) {
	s := New(Handler{Name: "m", Version: "1"})
	s.Close()
	if err := s.SetTools(nil); !errors.Is(err, ErrClosed) {
		t.Errorf("SetTools after Close: %v", err)
	}
}
