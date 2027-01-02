package pageserve

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"testing"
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
