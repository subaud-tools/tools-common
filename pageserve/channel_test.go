package pageserve

// Moved from cull's internal/cull/channel tests (channel_test.go, report_test.go,
// watch_test.go) and diazo's fresh_test.go. cull's ran its channel against
// its real serve; the agent routes stay each tool's, so these run against
// fakeServe, which answers presence, wait and report the way cull's serve does.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/channelmcp"
	"github.com/subaud-tools/tools-common/localweb"
)

// ---- a fake serve -----------------------------------------------------------

// fakeServe is a serve's agent routes: presence, the event stream, a claim
// route from a Delivery that hands each Send queued for a root to exactly one
// claim from that root, and report. It counts every request by route.
type fakeServe struct {
	d        *Delivery
	end      context.CancelFunc // ends every open stream
	srv      *httptest.Server
	reports  chan map[string]string
	mu       sync.Mutex
	queued   map[string][]map[string]any // root -> the Sends waiting there
	sent     int
	presence []map[string]any
	requests map[string]int // "METHOD path" -> count
	tokens   []string       // the token header of each stream
}

func newFakeServe(t *testing.T) *fakeServe {
	t.Helper()
	f := &fakeServe{reports: make(chan map[string]string, 8), queued: map[string][]map[string]any{}, requests: map[string]int{}}
	ev := NewEvents()
	ctx, cancel := context.WithCancel(context.Background())
	ev.bind(ctx)
	f.end = cancel
	f.d = &Delivery{Events: ev, Claim: func(_ context.Context, _ string, covered, _ []string) (any, bool, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, root := range covered {
			if q := f.queued[root]; len(q) > 0 {
				f.queued[root] = q[1:]
				return q[0], true, nil
			}
		}
		return nil, false, nil
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/agent/presence", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.presence = append(f.presence, b)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/agent/claim", f.d.ServeClaim)
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.tokens = append(f.tokens, r.Header.Get(localweb.TokenHeader))
		f.mu.Unlock()
		ev.Stream(w, r)
	})
	mux.HandleFunc("POST /api/agent/report", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.reports <- b
		w.WriteHeader(http.StatusNoContent)
	})
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests[r.Method+" "+r.URL.Path]++
		f.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.stop)
	return f
}

// stop ends the serve as a restart does: its streams end and it stops answering.
func (f *fakeServe) stop() {
	f.end()
	f.srv.CloseClientConnections()
	f.srv.Close()
}

// queue records Sends for root without telling anyone, as one recorded while
// no stream is open is.
func (f *fakeServe) queue(root string, texts ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, text := range texts {
		f.sent++
		f.queued[root] = append(f.queued[root], map[string]any{"id": f.sent, "root": root, "text": text, "report": "0123456789abcdef"})
	}
}

// send records a Send for root and emits deliver, as a tool's serve does.
func (f *fakeServe) send(root, text string) {
	f.queue(root, text)
	f.d.Deliver()
}

func (f *fakeServe) count(route string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[route]
}

func (f *fakeServe) presences() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.presence...)
}

func (f *fakeServe) entry(pid int) Entry { return Entry{Base: f.srv.URL, Token: "tok", PID: pid} }

func (f *fakeServe) client() *Client {
	cl := NewClient(Live{Tool: "cull"}, nil)
	cl.Find = func() (Entry, error) { return f.entry(os.Getpid()), nil }
	return cl
}

// awaitCount waits until f has answered route n times.
func awaitCount(t *testing.T, f *fakeServe, route string, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for f.count(route) < n {
		if time.Now().After(deadline) {
			t.Fatalf("%s answered %d times, want %d", route, f.count(route), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// ---- cull's channel, as a Spec ----------------------------------------------

var errNoProject = errors.New("not in a project")

// cullSpec is cull's channel: one tool that answers with the session's root,
// a project root (any folder but "/nowhere"), and cull's wake.
func cullSpec() Spec {
	return Spec{
		Tool: "cull", Version: "test", Instructions: "cull's rules", Answers: "Court's answers",
		Tools: []channelmcp.Tool{{Name: "cull_where", Description: "the project root", InputSchema: json.RawMessage(`{"type":"object"}`)}},
		Call: func(_ context.Context, ch *Channel, name string, _ json.RawMessage) (string, error) {
			if name != "cull_where" {
				return "", errors.New("unknown tool")
			}
			return ch.Root()
		},
		Root: func(cwd string) (string, error) {
			if cwd == "/nowhere" {
				return "", errNoProject
			}
			return cwd, nil
		},
		Wake: func(body json.RawMessage) (string, map[string]string, bool) {
			var got struct {
				ID     int64  `json:"id"`
				Root   string `json:"root"`
				Text   string `json:"text"`
				Report string `json:"report"`
			}
			if json.Unmarshal(body, &got) != nil || got.ID == 0 {
				return "", nil, false
			}
			return got.Text, map[string]string{"source": "cull", "project": got.Root, "send_id": strconv.FormatInt(got.ID, 10),
				channelmcp.MetaReport: got.Report}, true
		},
	}
}

// ---- an in-memory MCP client ----------------------------------------------

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

type rpc struct {
	ID     *int            `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

type pushed struct {
	Content string            `json:"content"`
	Meta    map[string]string `json:"meta"`
}

type mcpClient struct {
	t      *testing.T
	w      io.Writer
	mu     sync.Mutex
	next   int
	wait   map[int]chan rpc
	events chan pushed
	logs   *syncBuf
	// changed gets each notifications/tools/list_changed, when set (under mu).
	changed chan struct{}
}

func connect(t *testing.T, ch *Channel) *mcpClient {
	t.Helper()
	return connectRetrying(t, ch, 50*time.Millisecond)
}

func connectRetrying(t *testing.T, ch *Channel, retry time.Duration) *mcpClient {
	t.Helper()
	logs := &syncBuf{}
	ch.Log = logs
	ch.Retry, ch.Presence, ch.Poll = retry, 200*time.Millisecond, time.Second
	c := &mcpClient{t: t, wait: map[int]chan rpc{}, events: make(chan pushed, 16), logs: logs}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	c.w = inW
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = ch.Run(ctx, inR, outW); close(done) }()
	go c.read(outR)
	t.Cleanup(func() {
		cancel()
		_ = inW.Close()
		<-done
		_ = outW.Close()
	})
	c.call("initialize", map[string]any{"protocolVersion": "2025-06-18"})
	return c
}

// read hands each frame on r to the call waiting for it, and each channel
// event to events, until r ends.
func (c *mcpClient) read(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var m rpc
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			c.t.Errorf("not an MCP frame on stdout: %q", sc.Text())
			continue
		}
		if m.ID == nil {
			if m.Method == "notifications/claude/channel" {
				var ev pushed
				_ = json.Unmarshal(m.Params, &ev)
				c.events <- ev
			}
			if m.Method == "notifications/tools/list_changed" {
				c.mu.Lock()
				changed := c.changed
				c.mu.Unlock()
				if changed != nil {
					changed <- struct{}{}
				}
			}
			continue
		}
		c.mu.Lock()
		w := c.wait[*m.ID]
		c.mu.Unlock()
		if w != nil {
			w <- m
		}
	}
}

func (c *mcpClient) call(method string, params any) rpc {
	c.t.Helper()
	c.mu.Lock()
	c.next++
	id := c.next
	ch := make(chan rpc, 1)
	c.wait[id] = ch
	c.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if _, err := c.w.Write(append(b, '\n')); err != nil {
		c.t.Fatal(err)
	}
	select {
	case m := <-ch:
		return m
	case <-time.After(10 * time.Second):
		c.t.Fatalf("no answer to %s", method)
	}
	return rpc{}
}

// notify sends the channel a notification, as channels.tools does.
func (c *mcpClient) notify(method string, params any) {
	c.t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	if _, err := c.w.Write(append(b, '\n')); err != nil {
		c.t.Fatal(err)
	}
}

func (c *mcpClient) expectEvent(d time.Duration) (pushed, bool) {
	select {
	case ev := <-c.events:
		return ev, true
	case <-time.After(d):
		return pushed{}, false
	}
}

// ---- tests -----------------------------------------------------------------

func TestInitializeToolsAndCall(t *testing.T) {
	f := newFakeServe(t)
	root := t.TempDir()
	c := connect(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: root}, f.client()))
	init := c.call("initialize", map[string]any{"protocolVersion": "2025-06-18"})
	var ir struct {
		ServerInfo   struct{ Name, Version string } `json:"serverInfo"`
		Instructions string                         `json:"instructions"`
	}
	if err := json.Unmarshal(init.Result, &ir); err != nil || ir.ServerInfo.Name != "cull" || ir.ServerInfo.Version != "test" || ir.Instructions != "cull's rules" {
		t.Fatalf("initialize: %s %v", init.Result, err)
	}
	m := c.call("tools/call", map[string]any{"name": "cull_where", "arguments": map[string]any{}})
	var r struct {
		Content []struct{ Text string } `json:"content"`
		IsError bool                    `json:"isError"`
	}
	if err := json.Unmarshal(m.Result, &r); err != nil || r.IsError || len(r.Content) != 1 || r.Content[0].Text != root {
		t.Fatalf("cull_where: %s %v", m.Result, err)
	}
}

func TestSendReachesThisChannelOnceAndNoOtherProject(t *testing.T) {
	f := newFakeServe(t)
	rootA, rootB := t.TempDir(), t.TempDir()
	a := connect(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: rootA}, f.client()))
	b := connect(t, New(cullSpec(), Identity{Session: "s-2", Harness: "pi", Label: "pi · b", CWD: rootB}, f.client()))
	f.send(rootA, "Court sent his answers for "+filepath.Base(rootA))
	ev, ok := a.expectEvent(5 * time.Second)
	if !ok {
		t.Fatal("channel A never got the send")
	}
	if !strings.Contains(ev.Content, "Court sent his answers for "+filepath.Base(rootA)) {
		t.Errorf("content %q", ev.Content)
	}
	if ev.Meta["source"] != "cull" || ev.Meta["project"] != rootA || ev.Meta["send_id"] != "1" || ev.Meta[channelmcp.MetaReport] != "0123456789abcdef" {
		t.Errorf("meta = %v", ev.Meta)
	}
	if _, again := a.expectEvent(500 * time.Millisecond); again {
		t.Error("the send was delivered twice")
	}
	if ev, got := b.expectEvent(300 * time.Millisecond); got {
		t.Errorf("a channel in another project got the send: %s", ev.Content)
	}
}

// A delivery the tool's Wake refuses is logged by its size and field names,
// never its text, so a lost delivery leaves a trace (diazo's overdue wake
// vanished silently) and Court's words stay out of the log.
func TestARefusedDeliveryIsLoggedWithoutItsText(t *testing.T) {
	f := newFakeServe(t)
	root := t.TempDir()
	spec := cullSpec()
	spec.Wake = func(json.RawMessage) (string, map[string]string, bool) { return "", nil, false }
	c := connect(t, New(spec, Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: root}, f.client()))
	f.send(root, "private words of Court's")
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(c.logs.String(), "refused delivery:") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	logs := c.logs.String()
	i := strings.Index(logs, "cull channel: refused delivery: ")
	if i < 0 {
		t.Fatalf("logs = %q", logs)
	}
	line, _, _ := strings.Cut(logs[i:], "\n")
	if !strings.Contains(line, " bytes") || !strings.Contains(line, "id") {
		t.Errorf("line = %q, want its size and field names", line)
	}
	if strings.Contains(line, "private words") {
		t.Errorf("the delivery's text was logged: %q", line)
	}
	if ev, got := c.expectEvent(300 * time.Millisecond); got {
		t.Errorf("a refused delivery was pushed: %s", ev.Content)
	}
}

// Presence names the session and the folder its Sends come from; a tool
// without a project names no root, and one whose serve has no presence
// route only listens and claims.
func TestPresence(t *testing.T) {
	root := t.TempDir()
	id := Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: root}
	for _, tc := range []struct {
		name string
		spec func(Spec) Spec
		want []map[string]any
	}{
		{"project", func(s Spec) Spec { return s }, []map[string]any{{"session": "s-1", "harness": "pi", "label": "pi · a", "root": root}}},
		{"no project", func(s Spec) Spec { s.Root = nil; return s }, []map[string]any{{"session": "s-1", "harness": "pi", "label": "pi · a"}}},
		{"no presence", func(s Spec) Spec { s.NoPresence = true; return s }, nil},
		{"in tmux", func(s Spec) Spec { return s }, []map[string]any{{"session": "s-1", "harness": "pi", "label": "pi · a", "root": root,
			"tmux_socket": inTmux.Socket, "tmux_pane": inTmux.Pane}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeServe(t)
			id := id
			if tc.name == "in tmux" {
				id.Where = inTmux
			}
			connect(t, New(tc.spec(cullSpec()), id, f.client()))
			deadline := time.Now().Add(5 * time.Second)
			for f.count("POST /api/agent/claim") == 0 && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if f.count("POST /api/agent/claim") == 0 {
				t.Fatal("the channel never claimed")
			}
			got := f.presences()
			if tc.want == nil && len(got) != 0 || tc.want != nil && (len(got) == 0 || !reflect.DeepEqual(got[0], tc.want[0])) {
				t.Fatalf("presence %v, want %v", got, tc.want)
			}
		})
	}
}

// A shared channel's hello reads its process's start time once, for a
// tool's own presence body to send; the default presence body sends neither
// pid nor started, since every family serve decodes it strictly.
func TestHelloReadsItsProcessStart(t *testing.T) {
	// Linux derives a start time from boot time and clock ticks, so it
	// can read up to a second before the wall clock that started it.
	before := time.Now().Truncate(time.Second).Add(-time.Second)
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	after := time.Now()
	id, err := Hello{Session: "s-1", CWD: t.TempDir(), Harness: "pi", PID: child.Process.Pid}.Identity()
	if err != nil {
		t.Fatal(err)
	}
	if id.Started.Before(before) || id.Started.After(after) {
		t.Fatalf("started %v, want between %v and %v", id.Started, before, after)
	}
	if none, err := (Hello{Session: "s-1", CWD: t.TempDir(), Harness: "pi"}).Identity(); err != nil || !none.Started.IsZero() {
		t.Fatalf("a hello with no pid: started %v (%v)", none.Started, err)
	}
	f := newFakeServe(t)
	connect(t, New(cullSpec(), id, f.client()))
	deadline := time.Now().Add(5 * time.Second)
	for len(f.presences()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	p := f.presences()
	if len(p) == 0 {
		t.Fatal("no presence")
	}
	for _, k := range []string{"pid", "started"} {
		if _, ok := p[0][k]; ok {
			t.Fatalf("the default presence %v sends %s", p[0], k)
		}
	}
}

// The loop runs only with a session and, for a tool with projects, a project.
func TestWatchSaysWhyItCannotRun(t *testing.T) {
	f := newFakeServe(t)
	for _, tc := range []struct {
		id   Identity
		want string
	}{
		{Identity{CWD: t.TempDir()}, "no session id (not under Claude Code or pi); Court's answers will not reach this session"},
		{Identity{Session: "s-1", CWD: "/nowhere"}, errNoProject.Error()},
	} {
		err := New(cullSpec(), tc.id, f.client()).Watch(context.Background())
		if err == nil || err.Error() != tc.want {
			t.Errorf("%+v: %v, want %q", tc.id, err, tc.want)
		}
	}
}

// pi's reports reach serve in the order sent, and a slow serve never holds
// up the channel's answers to the agent's tool calls.
func TestReportsReachServeInOrderWithoutBlockingToolCalls(t *testing.T) {
	release := make(chan struct{})
	posted := make(chan map[string]string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/agent/report":
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			<-release
			posted <- b
		case "/api/events":
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	cl := NewClient(Live{Tool: "cull"}, nil)
	cl.Find = func() (Entry, error) { return Entry{Base: srv.URL, Token: "tok", PID: os.Getpid()}, nil }
	c := connect(t, New(cullSpec(), Identity{Session: "s1", Harness: "pi", Label: "pi · s1", CWD: t.TempDir()}, cl))
	c.notify("notifications/channels/report", map[string]string{"event": "landed", "report": "0123456789abcdef"})
	c.notify("notifications/channels/report", map[string]string{"event": "turn_ended"})
	done := make(chan struct{})
	go func() {
		c.call("tools/list", map[string]any{})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a tools call waited on serve's report answer")
	}
	close(release)
	want := []map[string]string{
		{"session": "s1", "event": "landed", "token": "0123456789abcdef"},
		{"session": "s1", "event": "turn_ended", "token": ""},
	}
	for i, w := range want {
		select {
		case got := <-posted:
			if !reflect.DeepEqual(got, w) {
				t.Fatalf("report %d posted %v, want %v", i+1, got, w)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("report %d never reached serve", i+1)
		}
	}
}

// `<tool> watch` is the channel's presence and wait loop with a JSON line on
// stdout for each Send, which is what the Claude Code plugin's mod reads.
func TestWatchPrintsASendAsOneLine(t *testing.T) {
	f := newFakeServe(t)
	root := t.TempDir()
	id := Identity{Session: "s-1", Harness: "claude", Label: "claude · one", CWD: root}
	r, w := io.Pipe()
	watch := New(cullSpec(), id, f.client())
	watch.Retry, watch.Presence, watch.Poll = 50*time.Millisecond, 200*time.Millisecond, time.Second
	watch.Push = channelmcp.NewLinesFor(w, "cull")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = watch.Watch(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	words := strings.Repeat("a line, \"quoted\" <b>\n", 8000) + "the last line"
	f.send(root, words)
	lines := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(r)
		sc.Buffer(nil, 1<<20)
		if sc.Scan() {
			lines <- sc.Text()
		}
	}()
	var line string
	select {
	case line = <-lines:
	case <-time.After(5 * time.Second):
		t.Fatal("no line printed for the Send")
	}
	var ev struct {
		pushed
		Text string `json:"text"` // what the mod submits
	}
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		t.Fatalf("not one JSON line: %.200q (%v)", line, err)
	}
	if ev.Meta["source"] != "cull" || ev.Meta["project"] != root || ev.Meta["send_id"] == "" {
		t.Fatalf("meta = %v", ev.Meta)
	}
	if ev.Content != words || !strings.HasSuffix(ev.Text, "\n"+words) {
		t.Fatalf("the line holds %d and %d characters of the Send's %d", len(ev.Content), len(ev.Text), len(words))
	}
}

// Under Claude Code the plugin's mod runs `<tool> watch`, so `<tool> channel`
// must not take the Sends too: it serves the tools and never waits. Under pi
// it waits and pushes.
func TestChannelWaitsOnlyOutsideClaudeCode(t *testing.T) {
	for _, tc := range []struct {
		name       string
		claude, pi string
		waits      bool
	}{
		{"pi", "", "s-1", true},
		{"claude code", "s-1", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeServe(t)
			root, _ := filepath.EvalSymlinks(t.TempDir())
			t.Setenv("CLAUDE_CODE_SESSION_ID", tc.claude)
			t.Setenv("AGENT_SESSION_ID", tc.pi)
			t.Setenv("AGENT_SESSION_CHILD", "")
			t.Chdir(root)
			ch := ForSession(cullSpec(), f.client())
			c := connect(t, ch)
			f.send(ch.scope(), "Court sent his answers")
			if tc.waits {
				if _, ok := c.expectEvent(5 * time.Second); !ok {
					t.Fatal("the channel under pi never got the send")
				}
				return
			}
			if ev, ok := c.expectEvent(700 * time.Millisecond); ok {
				t.Fatalf("the channel took a send under Claude Code; only watch may: %s", ev.Content)
			}
			if !strings.Contains(c.logs.String(), "the cull plugin's `cull watch` delivers Court's answers") {
				t.Fatalf("log %q", c.logs.String())
			}
		})
	}
}

func TestClientStartsServeWhenNotRunning(t *testing.T) {
	l := Live{Tool: "cull", Dir: t.TempDir()}
	started := 0
	cl := NewClient(l, func() (Entry, error) { started++; return Entry{}, errors.New("cannot start in a test") })
	_, err := cl.Do(context.Background(), "GET", "/api/agent/status", nil, nil)
	if started != 1 || err == nil || !strings.Contains(err.Error(), "starting cull serve: cannot start") {
		t.Errorf("started %d, err %v", started, err)
	}
	// A client that doesn't start serve says it isn't running.
	_, err = NewClient(l, nil).Do(context.Background(), "GET", "/x", nil, nil)
	if !errors.Is(err, ErrNoServe) || err.Error() != "cull serve isn't running" {
		t.Errorf("err = %v", err)
	}
}

func TestClientSerializesServeStarts(t *testing.T) {
	var mu sync.Mutex
	var live *Entry
	var starts, active, maxActive int32
	cl := NewClient(Live{Tool: "cull"}, func() (Entry, error) {
		n := atomic.AddInt32(&active, 1)
		if n > atomic.LoadInt32(&maxActive) {
			atomic.StoreInt32(&maxActive, n)
		}
		atomic.AddInt32(&starts, 1)
		time.Sleep(100 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		a := Entry{Base: "http://127.0.0.1:1", Token: "t", PID: 1}
		mu.Lock()
		live = &a
		mu.Unlock()
		return a, nil
	})
	cl.Find = func() (Entry, error) {
		mu.Lock()
		defer mu.Unlock()
		if live == nil {
			return Entry{}, ErrNotRunning
		}
		return *live, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = cl.Do(context.Background(), "GET", "/x", nil, nil) }()
	}
	wg.Wait()
	if starts != 1 || maxActive != 1 {
		t.Errorf("starts %d, max concurrent %d; want 1, 1", starts, maxActive)
	}
}

// A non-2xx answer names the tool's serve.
func TestStatusErrorNamesTheTool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "not yours"})
	}))
	t.Cleanup(srv.Close)
	cl := NewClient(Live{Tool: "cull"}, nil)
	cl.Find = func() (Entry, error) { return Entry{Base: srv.URL, Token: "t", PID: 1}, nil }
	code, err := cl.Do(context.Background(), "POST", "/api/agent/reply", map[string]int{"id": 1}, nil)
	var se *StatusError
	if code != http.StatusConflict || !errors.As(err, &se) || err.Error() != "cull serve: 409 not yours" {
		t.Fatalf("%d %v", code, err)
	}
}

// bigServe answers every call with one JSON string of n bytes' worth.
func bigServe(t *testing.T, n int) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`"` + strings.Repeat("a", n-2) + `"`))
	}))
	t.Cleanup(srv.Close)
	cl := NewClient(Live{Tool: "diazo"}, nil)
	cl.Find = func() (Entry, error) { return Entry{Base: srv.URL, Token: "t", PID: 1}, nil }
	return cl
}

// An answer over Do's 8 MB is read whole through DoLimit with a higher limit.
func TestDoLimitReadsAnAnswerOverEightMB(t *testing.T) {
	n := 9<<20 + 7
	var out string
	code, err := bigServe(t, n).DoLimit(context.Background(), "GET", "/api/x", nil, &out, 256<<20)
	if err != nil || code != http.StatusOK || len(out) != n-2 {
		t.Fatalf("%d %v, read %d of %d", code, err, len(out), n-2)
	}
}

// An answer over the limit fails, naming the limit, and is never decoded.
func TestAnAnswerOverTheLimitFailsNamingIt(t *testing.T) {
	out := "untouched"
	_, err := bigServe(t, 3<<20+1).DoLimit(context.Background(), "GET", "/api/x", nil, &out, 3<<20)
	if err == nil || err.Error() != "diazo serve: answer over 3 MB" || out != "untouched" {
		t.Fatalf("err %v, out %.20q", err, out)
	}
	if _, err := bigServe(t, 8<<20+1).Do(context.Background(), "GET", "/api/x", nil, nil); err == nil || err.Error() != "diazo serve: answer over 8 MB" {
		t.Fatalf("Do: %v", err)
	}
}

func TestFreshRestartsOnlyAStaleServe(t *testing.T) {
	running := Entry{PID: 1, Stale: true}
	var stopped, started int
	c := NewClient(Live{Tool: "diazo"}, func() (Entry, error) {
		started++
		running = Entry{PID: 2}
		return running, nil
	})
	c.Find = func() (Entry, error) {
		if stopped > started {
			return Entry{}, ErrNotRunning
		}
		return running, nil
	}
	c.Stop = func(context.Context) error { stopped++; return nil }

	if err := c.Fresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if stopped != 1 || started != 1 || running.PID != 2 {
		t.Fatalf("stale serve: stopped %d, started %d, running pid %d", stopped, started, running.PID)
	}
	if err := c.Fresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if stopped != 1 || started != 1 {
		t.Fatalf("fresh serve was restarted: stopped %d, started %d", stopped, started)
	}
}

func TestQueryLeavesOutEmptyValues(t *testing.T) {
	if got := Query("session", "s 1", "root", "", "timeout", "55"); got != "session=s+1&timeout=55" {
		t.Fatalf("%q", got)
	}
}

// tornServe takes presence and tears every stream, as a serve going down does.
func tornServe(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var waits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/agent/presence", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, _ *http.Request) {
		waits.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &waits
}

// After a torn stream the loop goes straight to a serve Find returns that it
// hasn't reached yet, and registers there: a restart must not leave a Send
// unheard for Retry (galley refused a Revise for up to 5s). The gap while no
// serve runs is the restart galley saw.
func TestALoopGoesStraightToANewServe(t *testing.T) {
	for _, gap := range []bool{false, true} {
		torn, waits := tornServe(t)
		next := newFakeServe(t)
		root := t.TempDir()
		cl := next.client()
		var moved atomic.Bool
		var seen atomic.Int32
		cl.Find = func() (Entry, error) {
			if waits.Load() == 0 {
				return Entry{Base: torn.URL, Token: "tok", PID: 1}, nil
			}
			if gap && seen.Add(1) < 3 {
				return Entry{}, ErrNotRunning
			}
			moved.Store(true)
			return Entry{Base: next.srv.URL, Token: "tok", PID: 2}, nil
		}
		ch := New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: root}, cl)
		c := connectRetrying(t, ch, time.Minute)
		next.send(root, "Court sent his answers")
		if _, ok := c.expectEvent(3 * time.Second); !ok {
			t.Fatalf("gap %v: the send never arrived (moved %v)", gap, moved.Load())
		}
		if len(next.presences()) == 0 {
			t.Errorf("gap %v: no presence with the new serve", gap)
		}
	}
}

// While no serve runs the loop looks fast only just after the tear, then once
// per Retry: every session's channel does this whenever a tool's serve is down.
func TestALoopLooksFastOnlyJustAfterATear(t *testing.T) {
	torn, waits := tornServe(t)
	cl := NewClient(Live{Tool: "cull"}, nil)
	var looks atomic.Int32
	cl.Find = func() (Entry, error) {
		if waits.Load() == 0 {
			return Entry{Base: torn.URL, Token: "tok", PID: 1}, nil
		}
		looks.Add(1)
		return Entry{}, ErrNotRunning
	}
	ch := New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: t.TempDir()}, cl)
	ch.findFor = 200 * time.Millisecond
	connectRetrying(t, ch, time.Minute)
	time.Sleep(1500 * time.Millisecond)
	if waits.Load() == 0 {
		t.Fatal("the loop never reached the serve")
	}
	if n := looks.Load(); n > 5 {
		t.Fatalf("%d looks in 1.5s with no serve", n)
	}
}

// A serve that goes on refusing is still tried once per Retry.
func TestALoopRestsOnTheSameServe(t *testing.T) {
	torn, waits := tornServe(t)
	cl := NewClient(Live{Tool: "cull"}, nil)
	cl.Find = func() (Entry, error) { return Entry{Base: torn.URL, Token: "tok", PID: 1}, nil }
	ch := New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: t.TempDir()}, cl)
	connectRetrying(t, ch, time.Minute)
	time.Sleep(300 * time.Millisecond)
	// Two: net/http itself retries a GET torn on a reused connection, once.
	if n := waits.Load(); n > 2 {
		t.Fatalf("%d streams in 300ms", n)
	}
}

// Spec.Scope sends the root on presence and the claim; unlike Spec.Root it
// never stops the loop.
func TestScopeSendsTheRootWithoutGatingTheLoop(t *testing.T) {
	f := newFakeServe(t)
	root := t.TempDir()
	spec := cullSpec()
	spec.Root = func(string) (string, error) { return "", errNoProject }
	spec.Scope = func(cwd string) string { return cwd }
	c := connect(t, New(spec, Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: root}, f.client()))
	f.send(root, "Court sent his answers")
	if _, ok := c.expectEvent(5 * time.Second); !ok {
		t.Fatalf("the send never arrived: %s", c.logs.String())
	}
	if p := f.presences(); len(p) == 0 || p[0]["root"] != root {
		t.Fatalf("presence %v", p)
	}
}

// expectActivity waits for f to receive the session's activity report.
func expectActivity(t *testing.T, f *fakeServe, token string) {
	t.Helper()
	want := map[string]string{"session": "s-1", "event": "activity", "token": token}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case got := <-f.reports:
			if reflect.DeepEqual(got, want) {
				return
			}
		case <-deadline:
			t.Fatalf("serve never received %v", want)
		}
	}
}

// A restarted serve gets the session's last activity again: the harness only
// re-sends it when it reconnects to the channel, which a restart doesn't
// cause, so the session would show idle while it works.
func TestANewServeGetsTheLastActivity(t *testing.T) {
	first, next := newFakeServe(t), newFakeServe(t)
	cl := first.client()
	var moved atomic.Bool
	cl.Find = func() (Entry, error) {
		if moved.Load() {
			return Entry{Base: next.srv.URL, Token: "tok", PID: 2}, nil
		}
		return Entry{Base: first.srv.URL, Token: "tok", PID: 1}, nil
	}
	c := connect(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: t.TempDir()}, cl))
	c.notify("notifications/channels/report", map[string]any{"event": "activity", "working": true})
	expectActivity(t, first, channelmcp.ActivityWorking)
	moved.Store(true)
	first.stop() // ends its stream first: Close alone waits on the open stream
	expectActivity(t, next, channelmcp.ActivityWorking)
}

// expectReports waits for f to receive each of the session's reports
// (event, token pairs), in any order.
func expectReports(t *testing.T, f *fakeServe, pairs ...string) {
	t.Helper()
	want := map[string]bool{}
	for i := 0; i < len(pairs); i += 2 {
		want[pairs[i]+" "+pairs[i+1]] = true
	}
	deadline := time.After(5 * time.Second)
	for len(want) > 0 {
		select {
		case got := <-f.reports:
			if got["session"] == "s-1" {
				delete(want, got["event"]+" "+got["token"])
			}
		case <-deadline:
			t.Fatalf("serve never received %v", want)
		}
	}
}

// A restarted serve gets the session's last wakeups again, as it does its
// activity, even when the last said none is pending (the token ""): the
// harness re-sends them only when it reconnects to the channel.
func TestANewServeGetsTheLastWakeups(t *testing.T) {
	first, next := newFakeServe(t), newFakeServe(t)
	cl := first.client()
	var moved atomic.Bool
	cl.Find = func() (Entry, error) {
		if moved.Load() {
			return Entry{Base: next.srv.URL, Token: "tok", PID: 2}, nil
		}
		return Entry{Base: first.srv.URL, Token: "tok", PID: 1}, nil
	}
	c := connect(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: t.TempDir()}, cl))
	c.notify("notifications/channels/report", map[string]any{"event": "activity", "working": false})
	c.notify("notifications/channels/report", map[string]any{"event": "wakeups", "wakeups": []map[string]string{{"fire_at": "2026-12-06T10:00:00Z"}}})
	c.notify("notifications/channels/report", map[string]any{"event": "wakeups", "wakeups": []map[string]string{}})
	expectReports(t, first, "activity", channelmcp.ActivityIdle, "wakeups", "2026-12-06T10:00:00Z", "wakeups", "")
	moved.Store(true)
	first.stop()
	expectReports(t, next, "activity", channelmcp.ActivityIdle, "wakeups", "")
}

// A restarted serve gets the session's last waiting again, a clear (the
// token "") included, as it does activity and wakeups.
func TestANewServeGetsTheLastWaiting(t *testing.T) {
	first, next, third := newFakeServe(t), newFakeServe(t), newFakeServe(t)
	cl := first.client()
	var at atomic.Int32
	cl.Find = func() (Entry, error) {
		f := []*fakeServe{first, next, third}[at.Load()]
		return Entry{Base: f.srv.URL, Token: "tok", PID: int(at.Load()) + 1}, nil
	}
	c := connect(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: t.TempDir()}, cl))
	tool := `{"kind":"tool","name":"request_secret","since":"2026-12-13T21:36:00Z"}`
	c.notify("notifications/channels/report", map[string]any{"event": "activity", "working": true})
	c.notify("notifications/channels/report", map[string]any{"event": "waiting", "waiting": map[string]string{"kind": "tool", "name": "request_secret", "since": "2026-12-13T21:36:00Z"}})
	expectReports(t, first, "activity", channelmcp.ActivityWorking, "waiting", tool)
	at.Store(1)
	first.stop()
	expectReports(t, next, "activity", channelmcp.ActivityWorking, "waiting", tool)
	c.notify("notifications/channels/report", map[string]any{"event": "waiting", "waiting": map[string]string{}})
	expectReports(t, next, "waiting", "")
	at.Store(2)
	next.stop()
	expectReports(t, third, "activity", channelmcp.ActivityWorking, "waiting", "")
}

// A wakeups report that fails while no serve runs reaches serve once it is
// back, instead of being dropped.
func TestAFailedWakeupsReachesServeWhenItIsBack(t *testing.T) {
	f := newFakeServe(t)
	cl := f.client()
	var up atomic.Bool
	var downFinds atomic.Int32
	cl.Find = func() (Entry, error) {
		if !up.Load() {
			downFinds.Add(1)
			return Entry{}, ErrNotRunning
		}
		return Entry{Base: f.srv.URL, Token: "tok", PID: 1}, nil
	}
	ch := New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: t.TempDir()}, cl)
	c := connect(t, ch)
	c.notify("notifications/channels/report", map[string]any{"event": "wakeups", "wakeups": []map[string]string{{"fire_at": "2026-12-06T10:00:00Z"}}})
	awaitFailedPost(t, ch, &downFinds)
	up.Store(true)
	expectReports(t, f, "wakeups", "2026-12-06T10:00:00Z")
}

// An activity report that fails while no serve runs reaches serve once it
// is back, instead of being dropped.
func TestAFailedActivityReachesServeWhenItIsBack(t *testing.T) {
	f := newFakeServe(t)
	cl := f.client()
	var up atomic.Bool
	var downFinds atomic.Int32
	cl.Find = func() (Entry, error) {
		if !up.Load() {
			downFinds.Add(1)
			return Entry{}, ErrNotRunning
		}
		return Entry{Base: f.srv.URL, Token: "tok", PID: 1}, nil
	}
	ch := New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: t.TempDir()}, cl)
	c := connect(t, ch)
	c.notify("notifications/channels/report", map[string]any{"event": "activity", "working": true})
	awaitFailedPost(t, ch, &downFinds)
	if logs := c.logs.String(); strings.Contains(logs, "isn't running") {
		t.Errorf("a report with no serve was logged: %s", logs)
	}
	up.Store(true)
	expectActivity(t, f, channelmcp.ActivityWorking)
}

// awaitFailedPost waits until postReports has taken every queued report and
// tried serve: a post looks for serve twice (its key, then its call), so two
// more looks after the queue empties mean the post has failed.
func awaitFailedPost(t *testing.T, ch *Channel, finds *atomic.Int32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(ch.reports) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("the report was never taken")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for from := finds.Load(); finds.Load() < from+2; {
		if time.Now().After(deadline) {
			t.Fatal("the report was never posted")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// ---- the stream and the claim ----------------------------------------------

// A channel's spec names no delivery path: a Send recorded before it connected
// arrives once it does, and one recorded after it is listening arrives too:
// each once, whole, and every one of several that wait. serve hears that it
// arrived, or it would send it again when the session goes.
func TestAChannelGetsASendRecordedBeforeAndAfterItConnected(t *testing.T) {
	f := newFakeServe(t)
	root := t.TempDir()
	long := strings.Repeat("first line, \"quoted\" <b>\n", 8000) + "the last line"
	f.queue(root, long, "before, too")
	c := connect(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: root}, f.client()))
	arrive := func(when string, want ...string) {
		t.Helper()
		for _, text := range want {
			if ev, ok := c.expectEvent(5 * time.Second); !ok || ev.Content != text {
				t.Fatalf("got %d characters (%v), want the %d of a Send recorded %s (logs %s)", len(ev.Content), ok, len(text), when, c.logs.String())
			}
		}
		if ev, again := c.expectEvent(300 * time.Millisecond); again {
			t.Fatalf("a Send recorded %s came again: %.40q", when, ev.Content)
		}
	}
	arrive("before", long, "before, too")
	f.queue(root, "after", "after, too")
	f.d.Deliver()
	arrive("after", "after", "after, too")
	if _, err := io.WriteString(c.w, `{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"landed","report":"0123456789abcdef"}}`+"\n"); err != nil {
		t.Fatal(err)
	}
	for landed := false; !landed; {
		select {
		case r := <-f.reports:
			landed = r["session"] == "s-1" && r["event"] == "landed" && r["token"] == "0123456789abcdef"
		case <-time.After(5 * time.Second):
			t.Fatalf("serve never heard that the Send arrived (logs %s)", c.logs.String())
		}
	}
}

// One deliver event with two Sends queued pushes both: the channel claims
// until there is nothing left.
func TestOneDeliverPushesEveryQueuedSend(t *testing.T) {
	f := newFakeServe(t)
	root := t.TempDir()
	cl := f.client()
	c := connect(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: root}, cl))
	awaitCount(t, f, "POST /api/agent/claim", 1)
	f.queue(root, "first", "second")
	f.d.Deliver()
	for _, want := range []string{"first", "second"} {
		ev, ok := c.expectEvent(3 * time.Second)
		if !ok || ev.Content != want {
			t.Fatalf("got %q %v, want %q (logs %s)", ev.Content, ok, want, c.logs.String())
		}
	}
	if ev, again := c.expectEvent(300 * time.Millisecond); again {
		t.Fatalf("a third push: %q", ev.Content)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.tokens) == 0 || f.tokens[0] != "tok" {
		t.Fatalf("stream token headers %v", f.tokens)
	}
}

// An idle channel claims once, on connect, and then asks serve nothing but
// presence: no deliver event, no claim, and no polling.
func TestAnIdleLoopMakesOnlyPresenceRequests(t *testing.T) {
	f := newFakeServe(t)
	connect(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: t.TempDir()}, f.client()))
	awaitCount(t, f, "POST /api/agent/claim", 1)
	f.mu.Lock()
	before := maps.Clone(f.requests)
	f.mu.Unlock()
	time.Sleep(5 * time.Second)
	f.mu.Lock()
	after := maps.Clone(f.requests)
	f.mu.Unlock()
	for route, n := range after {
		if route != "POST /api/agent/presence" && n != before[route] {
			t.Errorf("%s: %d requests in 5s idle", route, n-before[route])
		}
	}
	// connect posts presence every 200ms.
	if p := after["POST /api/agent/presence"] - before["POST /api/agent/presence"]; p < 10 || p > 30 {
		t.Errorf("%d presence posts in 5s, want about 25", p)
	}
	if after["GET /api/events"] != 1 || after["POST /api/agent/claim"] != 1 {
		t.Errorf("requests %v, want one stream and one claim", after)
	}
}

// A serve restart mid-stream: the channel goes straight to the new serve,
// opens its stream and claims once there, which brings what was sent while
// no stream was open.
func TestALoopReconnectsToARestartedServeAndClaimsOnce(t *testing.T) {
	first, next := newFakeServe(t), newFakeServe(t)
	root := t.TempDir()
	cl := first.client()
	var moved atomic.Bool
	cl.Find = func() (Entry, error) {
		if moved.Load() {
			return next.entry(2), nil
		}
		return first.entry(1), nil
	}
	c := connectRetrying(t, New(cullSpec(), Identity{Session: "s-1", Harness: "pi", Label: "pi · a", CWD: root}, cl), time.Minute)
	awaitCount(t, first, "POST /api/agent/claim", 1)
	next.queue(root, "sent while restarting")
	moved.Store(true)
	first.stop()
	ev, ok := c.expectEvent(3 * time.Second)
	if !ok || ev.Content != "sent while restarting" {
		t.Fatalf("got %q %v (logs %s)", ev.Content, ok, c.logs.String())
	}
	awaitCount(t, next, "GET /api/events", 1)
	time.Sleep(300 * time.Millisecond)
	// The Send, then the 204 that says nothing is left.
	if n := next.count("POST /api/agent/claim"); n != 2 {
		t.Fatalf("%d claims on the new serve, want the claim on connect and its 204", n)
	}
}
