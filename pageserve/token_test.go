package pageserve

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tools "github.com/subaud-tools/tools-common"
)

// A page opened before a restart keeps working after it: the tool is at the same
// address and takes the page's cookie, a page that kept its place in the events
// is told to read everything again, and a newer build says it is another one.
func TestATokenSurvivesARestart(t *testing.T) {
	t.Setenv("CULL_HOME", t.TempDir())
	live := LiveFor("cull")
	r := runHere(t, Options{Version: "1.0.0"})
	first, err := live.Running()
	if err != nil {
		t.Fatal(err)
	}
	page := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	opened, err := page.Get(first.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = opened.Body.Close()
	poll := func(since string) (status int, build string, got struct {
		Cursor string
		Reset  bool
	}) {
		t.Helper()
		req, _ := http.NewRequest("GET", first.Base+"/api/poll?since="+since, nil)
		for _, c := range opened.Cookies() {
			req.AddCookie(c)
		}
		resp, err := page.Do(req)
		if err != nil {
			t.Fatalf("the page's own address: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		_ = json.NewDecoder(resp.Body).Decode(&got)
		return resp.StatusCode, resp.Header.Get(BuildHeader), got
	}
	status, build, before := poll("")
	if status != http.StatusOK || before.Cursor == "" {
		t.Fatalf("before the restart: %d, cursor %q", status, before.Cursor)
	}
	if err := Stop(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	wait(t, r)

	r = runHere(t, Options{Version: "1.1.0"})
	second, err := live.Running()
	if err != nil {
		t.Fatal(err)
	}
	if second.Base != first.Base {
		t.Fatalf("the address changed across a restart: %s, then %s", first.Base, second.Base)
	}
	status, newer, after := poll(before.Cursor)
	if status != http.StatusOK {
		t.Fatalf("the page's sign-in from before the restart got %d", status)
	}
	if !after.Reset {
		t.Fatal("a page that kept its place isn't told to read everything again")
	}
	if newer == build {
		t.Fatalf("the newer version says it is the same build, %q", build)
	}
	if err := Stop(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	wait(t, r)
}

// Of serves started at once in an empty state directory, one serves, the rest
// refuse, and the file holds the token the winner advertises.
func TestServesStartedAtOnceUseOneToken(t *testing.T) {
	t.Setenv("CULL_HOME", t.TempDir())
	live := LiveFor("cull")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan struct{})
	var once sync.Once
	done := make(chan error, 2)
	for range 2 {
		go func() {
			done <- Run(ctx, Options{Live: live, Assets: testPage, API: testAPI(), Ready: func(string) { once.Do(func() { close(ready) }) }})
		}()
	}
	<-ready
	e, err := live.Running()
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("the second serve: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(tools.StateDir("cull"), "token"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(b)); got != e.Token {
		t.Fatalf("the file holds %q, the entry %q", got, e.Token)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// The first writer sets the token for every taker, however many race it.
func TestKeptTokenIsFirstWriterWins(t *testing.T) {
	dir := t.TempDir()
	got := make([]string, 16)
	errs := make([]error, 16)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i], errs[i] = keptToken(dir) })
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if got[i] != got[0] {
			t.Fatalf("taker %d got %q, taker 0 %q", i, got[i], got[0])
		}
	}
	st, err := os.Stat(filepath.Join(dir, "token"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("token file %v", st.Mode().Perm())
	}
	es, _ := os.ReadDir(dir)
	if len(es) != 1 {
		t.Fatalf("left behind: %v", es)
	}
}

// A file that holds anything but a token is replaced, and the new one kept.
func TestKeptTokenReplacesAFileThatIsNotAToken(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "token"), []byte("not a token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := keptToken(dir)
	if err != nil || len(a) != 64 {
		t.Fatalf("%q %v", a, err)
	}
	b, err := keptToken(dir)
	if err != nil || b != a {
		t.Fatalf("%q, then %q: %v", a, b, err)
	}
}

// A token another account could read is no secret: it is replaced, and the new
// file is private.
func TestKeptTokenReplacesAFileOthersCanRead(t *testing.T) {
	state := t.TempDir()
	path := filepath.Join(state, "token")
	loose := strings.Repeat("ab", 32)
	if err := os.WriteFile(path, []byte(loose+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := keptToken(state)
	if err != nil {
		t.Fatal(err)
	}
	if got == loose {
		t.Fatal("kept a token others could read")
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o, want 600", st.Mode().Perm())
	}
}
