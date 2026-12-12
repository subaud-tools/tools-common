package page

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBootServesTheLook: /_kit/boot.js, as every page server serves it
// through With, carries the look in ~/.config/subaud/pages.json at each
// request: light or dark as written, ” (follow the system) with no file or
// "system".
func TestBootServesTheLook(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SUBAUD_HOME", "")
	srv := httptest.NewServer(http.FileServerFS(With(nil)))
	t.Cleanup(srv.Close)
	boot := func() (string, http.Header) {
		t.Helper()
		res, err := http.Get(srv.URL + "/_kit/boot.js")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("boot.js: %d %v", res.StatusCode, err)
		}
		return string(b), res.Header
	}
	if err := os.MkdirAll(filepath.Dir(LookPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ file, want string }{
		{`{"look":"dark"}`, "var look = 'dark';"},
		{`{"look":"light"}`, "var look = 'light';"},
		{`{"look":"system"}`, "var look = '';"},
		{`{"look":"x'; alert(1); '"}`, "var look = '';"},
		{"", "var look = '';"},
	} {
		if c.file == "" {
			_ = os.Remove(LookPath())
		} else if err := os.WriteFile(LookPath(), []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		body, h := boot()
		if !strings.Contains(body, c.want) {
			t.Errorf("pages.json %q: boot.js lacks %q:\n%s", c.file, c.want, body)
		}
		if lm := h.Get("Last-Modified"); lm != "" {
			t.Errorf("boot.js sent Last-Modified %q; the browser must ask again on each load", lm)
		}
	}
	// FS() keeps the static file: a record page saved to disk follows the system.
	b, err := FS().Open("boot.js")
	if err != nil {
		t.Fatal(err)
	}
	static, _ := io.ReadAll(b)
	if !strings.Contains(string(static), "var look = '';") {
		t.Error("FS()'s boot.js is not the static file")
	}
}
