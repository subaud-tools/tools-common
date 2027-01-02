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

	"net/http"
	"net/http/httptest"
	"os"

	"path/filepath"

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

func (c *mcpClient) expectEvent(d time.Duration) (pushed, bool) {
	select {
	case ev := <-c.events:
		return ev, true
	case <-time.After(d):
		return pushed{}, false
	}
}

// ---- tests -----------------------------------------------------------------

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
