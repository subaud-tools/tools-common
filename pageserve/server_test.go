package pageserve

// Moved from cull's internal/cull/serve/serve_test.go: Run with a stand-in
// page and API where cull served its review over its store.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

type running struct {
	done    chan error
	url     chan string
	log     *strings.Builder
	started chan string // OnStart's url
}

var testPage = fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>t</title>")}}

// testAPI is the tool's own route: GET /api/ping.
func testAPI() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pong") })
	return mux
}

func startRun(t *testing.T, o Options) *running {
	t.Helper()
	t.Setenv("CULL_HOME", t.TempDir())
	return runHere(t, o)
}

// runHere is startRun in the state directory already set, so a test can
// restart a serve over the same state.
func runHere(t *testing.T, o Options) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	// Serve writes its state as it stops, so the test's folder outlives it.
	t.Cleanup(func() { cancel(); <-stopped })
	r := &running{done: make(chan error, 1), url: make(chan string, 1), log: &strings.Builder{}, started: make(chan string, 1)}
	o.Live, o.Assets = LiveFor("cull"), testPage
	if o.API == nil {
		o.API = testAPI()
	}
	o.Log = &lockedWriter{w: r.log}
	o.OnStart = func(_ context.Context, u string) { r.started <- u }
	o.Ready = func(u string) { r.url <- u }
	go func() { r.done <- Run(ctx, o); close(stopped) }()
	select {
	case <-r.url:
	case err := <-r.done:
		t.Fatalf("run exited: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("not ready")
	}
	return r
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func wait(t *testing.T, r *running) {
	t.Helper()
	select {
	case err := <-r.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("did not exit")
	}
}

// A serve's entry is private, and gone once it stops. One left behind is no
// serve's, though another program has its process number by now.
func TestAdvertPrivateAndRemovedOnExit(t *testing.T) {
	r := startRun(t, Options{Version: "v"})
	live := LiveFor("cull")
	st, err := os.Stat(live.ServePath())
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("advert %v", st.Mode().Perm())
	}
	if d, _ := os.Stat(live.Dir); d.Mode().Perm() != 0o700 {
		t.Fatalf("dir %v", d.Mode().Perm())
	}
	e, err := live.Running()
	if err != nil || e.PID != os.Getpid() || e.Version != "v" || e.Token == "" {
		t.Fatalf("%+v %v", e, err)
	}
	if u := <-r.started; u != e.URL {
		t.Fatalf("OnStart got %q, want %q", u, e.URL)
	}
	// a second serve is refused while this one lives
	if err := Run(context.Background(), Options{Live: live}); err == nil || err.Error() != "cull serve is already running (pid "+strconv.Itoa(e.PID)+", "+e.Base+")" {
		t.Fatalf("second run: %v", err)
	}
	left, err := os.ReadFile(live.ServePath())
	if err != nil {
		t.Fatal(err)
	}
	if err := Stop(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	wait(t, r)
	if _, err := os.Stat(live.ServePath()); !os.IsNotExist(err) {
		t.Fatalf("advert remains: %v", err)
	}
	if _, err := live.Running(); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("running: %v", err)
	}
	left = []byte(strings.Replace(string(left), `"pid_start": "`, `"pid_start": "earlier than `, 1))
	if err := os.WriteFile(live.ServePath(), left, 0o600); err != nil {
		t.Fatal(err)
	}
	if e, err := live.Running(); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("a serve that is gone counts as running: pid %d, %v", e.PID, err)
	}
	if l := r.log.String(); !strings.Contains(l, "cull serve: started") || !strings.Contains(l, "cull serve: stopped") {
		t.Fatalf("log %q", l)
	}
}

// waitFor polls cond every 10ms for up to d.
func waitFor(d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cond()
}
