package pageserve

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// noRedirect is a client that hands back the 303 instead of following it.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// askSettings is GET SettingsPath?of=<of>: its status, Location and body.
func askSettings(t *testing.T, e Entry, of string, token bool) (int, string, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.Base+SettingsPath+"?of="+of, nil)
	if token {
		req.Header.Set("X-Local-Token", e.Token)
	}
	resp, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), string(body)
}

// The ⚙ address starts kempt's serve when it isn't running (the stand-in
// kempt on PATH, as StartTool's own test uses) and sends the browser to its
// entry URL, token and all, at Layers with Settings and the section picked.
func TestSettingsRedirectsToKempt(t *testing.T) {
	root := stateRoot(t)
	bin := t.TempDir()
	script := `#!/bin/sh
[ "$*" = "serve --foreground --no-open" ] || exit 2
mkdir -p "$XDG_STATE_HOME/kempt/live"
printf '{"url":"http://127.0.0.1:9/?t=kt","base":"b","pid":%d}' $$ > "$XDG_STATE_HOME/kempt/live/serve.json"
exec sleep 5
`
	if err := os.WriteFile(filepath.Join(bin, "kempt"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	r := startRun(t, Options{})
	e, _ := LiveFor("cull").Running()
	status, loc, _ := askSettings(t, e, "cast", true)
	if k, err := LiveFor("kempt").Running(); err == nil {
		defer func() {
			if p, _ := os.FindProcess(k.PID); p != nil {
				_ = p.Kill()
			}
		}()
	}
	if status != http.StatusSeeOther {
		t.Fatalf("status %d", status)
	}
	if loc != "http://127.0.0.1:9/?t=kt#layers?filter=settings&of=cast" {
		t.Fatalf("Location %q", loc)
	}
	if _, err := os.Stat(filepath.Join(root, "kempt", "live", "serve.json")); err != nil {
		t.Fatalf("kempt not started: %v", err)
	}
	_ = Stop(context.Background(), LiveFor("cull"))
	wait(t, r)
}

// Only a plain name is a section, and the address is the page's own: it
// takes the token like the rest of the page's API.
func TestSettingsRefusesAnOddSectionOrNoToken(t *testing.T) {
	was := startKempt
	started := 0
	startKempt = func() (Entry, error) { started++; return Entry{URL: "http://127.0.0.1:9/?t=kt"}, nil }
	t.Cleanup(func() { startKempt = was })
	r := startRun(t, Options{})
	e, _ := LiveFor("cull").Running()
	for _, of := range []string{"", "Cast", "cast/x", "a%26b", "..", "cast%23x"} {
		if status, _, _ := askSettings(t, e, of, true); status != http.StatusBadRequest {
			t.Errorf("of=%q: status %d", of, status)
		}
	}
	if status, _, _ := askSettings(t, e, "cast", false); status != http.StatusUnauthorized {
		t.Errorf("no token: status %d", status)
	}
	if started != 0 {
		t.Errorf("kempt started %d times", started)
	}
	_ = Stop(context.Background(), LiveFor("cull"))
	wait(t, r)
}

// When kempt can't start, the answer is 502 with why.
func TestSettingsSaysWhyKemptDidNotStart(t *testing.T) {
	was := startKempt
	startKempt = func() (Entry, error) { return Entry{}, errors.New("kempt is not installed") }
	t.Cleanup(func() { startKempt = was })
	r := startRun(t, Options{})
	e, _ := LiveFor("cull").Running()
	status, _, body := askSettings(t, e, "cast", true)
	if status != http.StatusBadGateway || !strings.Contains(body, "kempt is not installed") {
		t.Fatalf("%d %q", status, body)
	}
	_ = Stop(context.Background(), LiveFor("cull"))
	wait(t, r)
}
