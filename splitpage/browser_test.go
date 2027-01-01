package splitpage

import (
	"bufio"
	"context"
	"crypto/sha1" //nolint:gosec // G505: the websocket handshake is defined with SHA-1
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/localweb"
	"github.com/subaud-tools/tools-common/localweb/page"
)

// The page is tested in the system's headless Chrome, as localweb/page's
// suites are: a localweb server serves Page with the kit's assets at /_kit/
// (as cast does), Tabs with a place (the switch's diazo up, galley down and
// started on a press, cast down and failing to start), a stand-in terminal,
// testdata/run.html frames the page and runs testdata/suite.js against it,
// and the suite posts its result back. They run only when KIT_BROWSER is set
// (just verify-slow, and CI's browser job, set KIT_BROWSER=required, where a
// missing browser is a failure); the gate's go test leaves it unset, so they
// skip there and a slow or racing browser never fails the gate.

func chromePath() string {
	if p := os.Getenv("KIT_CHROME"); p != "" {
		return p
	}
	for _, name := range []string{"chrome-headless-shell", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	mac := "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	if _, err := os.Stat(mac); err == nil {
		return mac
	}
	return ""
}

func needChrome(t *testing.T) string {
	t.Helper()
	if os.Getenv("KIT_BROWSER") == "" {
		t.Skip("KIT_BROWSER unset; just verify-slow runs the split page's browser tests")
	}
	p := chromePath()
	if p == "" {
		if os.Getenv("KIT_BROWSER") == "required" {
			t.Fatal("KIT_BROWSER=required but no Chrome found (set KIT_CHROME)")
		}
		t.Skip("no Chrome; set KIT_CHROME to run the split page's browser tests")
	}
	return p
}

// profileDir is Chrome's throwaway profile. Not t.TempDir: Chrome's child
// processes outlive the killed browser for a moment and keep writing here.
func profileDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "splitpage-chrome-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 20 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	return dir
}

func TestBrowserPage(t *testing.T)      { runSuite(t, true) }
func TestBrowserNoRestart(t *testing.T) { runSuite(t, false) }

// TestBrowserPhone runs the suite's phone tests: the page framed at 390 x 844,
// a phone's width, and widened again to 1280.
func TestBrowserPhone(t *testing.T) { runSuiteAt(t, false, true) }

// runSuite serves the page, offering a restart and a take or neither, and runs
// the suite.
func runSuite(t *testing.T, restart bool) { runSuiteAt(t, restart, false) }

// runSuiteAt runs the suite, its phone tests if phone.
func runSuiteAt(t *testing.T, restart, phone bool) {
	chrome := needChrome(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir()) // localweb remembers its port there
	t.Setenv("TMPDIR", t.TempDir())         // where a pasted image is saved

	term := &stubTerminal{held: make(chan struct{})}
	t.Cleanup(term.closeAll)
	result := make(chan string, 1)
	api := http.NewServeMux()
	tabs := NewTabs()
	// The switch's tools, each a server of its own: a tab on one's host is
	// that tool's.
	tool := func() string {
		s := httptest.NewServer(http.FileServerFS(os.DirFS("testdata")))
		t.Cleanup(s.Close)
		return s.URL + "/tool.html"
	}
	diazo, cast, galley := tool(), tool(), tool()
	// Session x's place names the workspace's launcher; s1's names none.
	// diazo is up until the suite says it went down (/api/test/diazo-down).
	var diazoDown atomic.Bool
	tabs.Place(func(session string) (Place, bool) {
		p := Place{Workspace: "tools-workspace", Home: "/", Tools: []PlaceTool{
			{Name: "diazo", Href: diazo, Up: !diazoDown.Load()},
			{Name: "cast", Href: cast},
			{Name: "galley", Href: galley},
		}}
		if session == "x" {
			p.Launcher = &PlaceLauncher{Href: "https://ws.example.test/"}
		}
		// Session asks is on a hosted workspace: its home is billet's start
		// page, so the page listens for asks (testdata/billet-asks.json).
		// Session signin is too: a frame's kit.signin counts only there.
		if session == "asks" || session == "signin" {
			p.Home = "https://billet.example.test/?w=tools-workspace"
		}
		// Session machine is on a person's own machine.
		if session == "machine" {
			p.Workspace, p.Home, p.Machine = "Court Mini", "", true
			p.Launcher = &PlaceLauncher{Href: "https://mini.example.test/"}
		}
		return p, true
	})
	tabs.Start(func(_ context.Context, name string) (string, error) {
		if name == "diazo" {
			time.Sleep(400 * time.Millisecond)
			diazoDown.Store(false)
			return diazo, nil
		}
		if name != "galley" {
			return "", errors.New(name + ": the serve's log says it could not bind")
		}
		time.Sleep(400 * time.Millisecond) // long enough to see it start
		return galley, nil
	})
	api.Handle("/api/split/", tabs.Handler())
	// The tool route, counted, and answered once with a set status when the
	// suite asks (a refusal other than a failed start).
	var toolMu sync.Mutex
	toolCalls := 0
	var toolAnswer *struct {
		Status int
		Text   string
	}
	api.HandleFunc("POST /api/split/tool", func(w http.ResponseWriter, r *http.Request) {
		toolMu.Lock()
		toolCalls++
		a := toolAnswer
		toolAnswer = nil
		toolMu.Unlock()
		if a != nil {
			http.Error(w, a.Text, a.Status)
			return
		}
		tabs.Handler().ServeHTTP(w, r)
	})
	api.HandleFunc("POST /api/test/diazo-down", func(http.ResponseWriter, *http.Request) { diazoDown.Store(true) })
	// Once the suite says so, session signin's tabs answer as CloudFront does
	// for a workspace address whose cookie ran out: 403, billet's sign-in page
	// and X-Billet-Signin, the reconnect's check included.
	var signInEnded atomic.Bool
	api.HandleFunc("POST /api/test/signin-ended", func(http.ResponseWriter, *http.Request) { signInEnded.Store(true) })
	api.HandleFunc("GET /api/split/tabs", func(w http.ResponseWriter, r *http.Request) {
		if signInEnded.Load() && r.URL.Query().Get("session") == "signin" {
			w.Header().Set("X-Billet-Signin", "https://billet.example.test/?w=tools-workspace")
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "<!doctype html><title>Sign in</title><p>billet sign-in page</p>")
			return
		}
		tabs.Handler().ServeHTTP(w, r)
	})
	api.HandleFunc("GET /api/test/tool-calls", func(w http.ResponseWriter, _ *http.Request) {
		toolMu.Lock()
		defer toolMu.Unlock()
		_ = json.NewEncoder(w).Encode(toolCalls)
	})
	api.HandleFunc("POST /api/test/tool-answer", func(w http.ResponseWriter, r *http.Request) {
		a := &struct {
			Status int
			Text   string
		}{}
		if json.NewDecoder(r.Body).Decode(a) != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		toolMu.Lock()
		toolAnswer = a
		toolMu.Unlock()
	})
	// What a tool does when its own page moves: Replace, which Handler doesn't serve.
	api.HandleFunc("POST /api/test/replace-tab", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Session, ID, Address string }
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		if _, err := tabs.Replace(req.Session, req.ID, req.Address); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	})
	api.HandleFunc("GET /api/term", term.serve)
	api.HandleFunc("GET /api/list", listSocket(tabs))
	// How many streams of a session's list are open.
	api.HandleFunc("GET /api/test/watchers", func(w http.ResponseWriter, r *http.Request) {
		tabs.mu.Lock()
		n := len(tabs.get(r.URL.Query().Get("session")).watchers)
		tabs.mu.Unlock()
		_ = json.NewEncoder(w).Encode(n)
	})
	if restart {
		api.HandleFunc("POST /api/split/restart", func(http.ResponseWriter, *http.Request) {})
	}
	api.HandleFunc("GET /api/test/input", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, term.received())
	})
	api.HandleFunc("POST /api/test/release", func(http.ResponseWriter, *http.Request) { term.release() })
	api.HandleFunc("POST /api/test/stop", func(http.ResponseWriter, *http.Request) { term.closeNewest(CloseStopped) })
	api.HandleFunc("POST /api/test/end", func(http.ResponseWriter, *http.Request) { term.closeNewest(CloseNoSession) })
	api.HandleFunc("POST /api/test/replace", func(http.ResponseWriter, *http.Request) { term.closeNewest(CloseReplaced) })
	// A connection lost: a close code the page has no notice for.
	api.HandleFunc("POST /api/test/drop", func(http.ResponseWriter, *http.Request) { term.closeNewest(4000) })
	api.HandleFunc("GET /api/test/resizes", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(term.sizes())
	})
	api.HandleFunc("GET /api/test/queries", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(term.queries())
	})
	api.HandleFunc("POST /api/test/result", func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		select {
		case result <- string(b):
		default:
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c := Config{Title: "splitpage test", Socket: "/api/term", Session: "s1", Restart: restart, Take: restart}
	if restart {
		c.Script = "test/script.js"
		c.Stream = "/api/list" // the other suites read the list as an event stream
	}
	split := Page(c)
	srv, err := localweb.Start(ctx, localweb.Config{Tool: "splitpage-test", Assets: page.With(withTestdata{split}), API: api})
	if err != nil {
		t.Fatal(err)
	}

	// Each framed page on an origin of its own.
	framed := func(name string) string {
		s := httptest.NewServer(http.FileServerFS(os.DirFS("testdata")))
		t.Cleanup(s.Close)
		return s.URL + "/" + name
	}
	q := url.Values{"t": {srv.Token}, "one": {framed("one.html")}, "two": {framed("two.html")}, "clip": {framed("clip.html")},
		"send": {framed("send.html")}, "elsewhere": {framed("send.html")},
		"diazo": {diazo}, "cast": {cast}, "galley": {galley}}
	if restart {
		q.Set("restart", "1")
	}
	if phone {
		q.Set("phone", "1")
	}
	run := "http://" + srv.Addr() + "/test/run.html?" + q.Encode()

	// --use-mock-keychain and --password-store=basic: Chrome with a fresh
	// profile asks the macOS keychain for its "Chrome Safe Storage" key at
	// start, and on a developer's Mac each launch raised a "Keychain Not
	// Found" dialog on their screen (13 at once, 11 December 2026).
	args := []string{"--disable-gpu", "--no-first-run", "--no-default-browser-check", "--use-mock-keychain", "--password-store=basic",
		"--user-data-dir=" + profileDir(t), run}
	if !strings.Contains(filepath.Base(chrome), "headless-shell") {
		args = append([]string{"--headless=new"}, args...)
	}
	cmd := exec.Command(chrome, args...)
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	select {
	case res := <-result:
		if !strings.HasPrefix(res, "PASS ") {
			t.Fatalf("suite:\n%s", res)
		}
		t.Log(strings.SplitN(res, "\n", 2)[0])
	case <-time.After(90 * time.Second):
		t.Fatal("the suite posted no result in 90s")
	}
}

// listSocket is a tool's Config.Stream: the list's event stream over a
// websocket, a text frame per event.
func listSocket(tabs *Tabs) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := accept(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer func() { _ = c.conn.Close() }()
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go func() {
			defer cancel()
			for {
				if op, data, err := c.read(); err != nil || op == opClose {
					c.answerClose(data)
					return
				}
			}
		}()
		tabs.stream(frames{httptest.NewRecorder(), c}, r.WithContext(ctx))
	}
}

// frames sends each write as a text frame.
type frames struct {
	http.ResponseWriter
	c *wsConn
}

func (f frames) Write(b []byte) (int, error) { return len(b), f.c.write(opText, b) }
func (f frames) FlushError() error           { return nil }

// withTestdata serves the page, testdata under /test/, and billet-agent's
// feed of open asks (GET /_billet/asks) as testdata/billet-asks.json.
type withTestdata struct{ page fs.FS }

func (w withTestdata) Open(name string) (fs.File, error) {
	if name == "_billet/asks" {
		return os.DirFS("testdata").Open("billet-asks.json")
	}
	if rest, ok := strings.CutPrefix(name, "test/"); ok {
		return os.DirFS("testdata").Open(rest)
	}
	return w.page.Open(name)
}

// stubTerminal is a terminal websocket that keeps the wire's contract: its
// first frame is TerminalReset, which the first connection holds until the
// suite releases it, then it echoes what the page sends. Standard library
// only, as the root module must be.
type stubTerminal struct {
	mu       sync.Mutex
	input    strings.Builder
	conns    []*wsConn
	query    []string // each connection's raw query, in order
	resizes  []json.RawMessage
	held     chan struct{}
	released bool
}

func (s *stubTerminal) received() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.input.String()
}

func (s *stubTerminal) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.released {
		s.released = true
		close(s.held)
	}
}

// sizes is every resize frame the page sent, on any connection, in order.
func (s *stubTerminal) sizes() []json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]json.RawMessage{}, s.resizes...)
}

func (s *stubTerminal) queries() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.query...)
}

// closeNewest closes the newest connection with code.
func (s *stubTerminal) closeNewest(code uint16) {
	s.mu.Lock()
	var c *wsConn
	if n := len(s.conns); n > 0 {
		c = s.conns[n-1]
	}
	s.mu.Unlock()
	if c != nil {
		_ = c.close(code, "closed by the test")
	}
}

func (s *stubTerminal) closeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		_ = c.conn.Close()
	}
}

func (s *stubTerminal) serve(w http.ResponseWriter, r *http.Request) {
	c, err := accept(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer func() { _ = c.conn.Close() }()
	s.mu.Lock()
	s.conns = append(s.conns, c)
	s.query = append(s.query, r.URL.RawQuery)
	s.mu.Unlock()
	<-s.held
	if c.write(opBinary, []byte(TerminalReset)) != nil {
		return
	}
	for {
		op, data, err := c.read()
		if err != nil {
			return
		}
		switch op {
		case opText: // a resize: kept for the suite to read
			s.mu.Lock()
			s.resizes = append(s.resizes, json.RawMessage(data))
			s.mu.Unlock()
		case opBinary:
			s.mu.Lock()
			s.input.Write(data)
			s.mu.Unlock()
			if c.write(opBinary, data) != nil {
				return
			}
		case opClose:
			c.answerClose(data)
			return
		case opPing:
			_ = c.write(opPong, data)
		}
	}
}

const (
	opText   = 0x1
	opBinary = 0x2
	opClose  = 0x8
	opPing   = 0x9
	opPong   = 0xA
)

// wsConn is the server end of one websocket: unfragmented frames, which is
// all a page's small messages are.
type wsConn struct {
	conn   net.Conn
	rw     *bufio.ReadWriter
	wmu    sync.Mutex
	closed bool // a close frame was sent
}

func accept(w http.ResponseWriter, r *http.Request) (*wsConn, error) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || key == "" {
		return nil, errors.New("not a websocket request")
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) //nolint:gosec // G401: the handshake's hash
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return nil, err
	}
	_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
	if err := rw.Flush(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &wsConn{conn: conn, rw: rw}, nil
}

func (c *wsConn) read() (byte, []byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(c.rw, head[:]); err != nil {
		return 0, nil, err
	}
	n := uint64(head[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(c.rw, b[:]); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(c.rw, b[:]); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	if n > 1<<20 {
		return 0, nil, errors.New("frame too large")
	}
	var mask [4]byte
	if head[1]&0x80 != 0 {
		if _, err := io.ReadFull(c.rw, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(c.rw, data); err != nil {
		return 0, nil, err
	}
	for i := range data {
		data[i] ^= mask[i%4]
	}
	return head[0] & 0x0f, data, nil
}

func (c *wsConn) write(op byte, data []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	c.closed = op == opClose
	head := []byte{0x80 | op}
	switch n := len(data); {
	case n < 126:
		head = append(head, byte(n))
	case n < 1<<16:
		head = append(head, 126)
		head = binary.BigEndian.AppendUint16(head, uint16(n))
	default:
		head = append(head, 127)
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	if _, err := c.rw.Write(append(head, data...)); err != nil {
		return err
	}
	return c.rw.Flush()
}

// answerClose echoes the page's close frame, unless this end closed first.
func (c *wsConn) answerClose(data []byte) { _ = c.write(opClose, data) }

func (c *wsConn) close(code uint16, reason string) error {
	return c.write(opClose, append(binary.BigEndian.AppendUint16(nil, code), reason...))
}
