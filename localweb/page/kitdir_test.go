package page

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Unset, the kit is the embedded one, exactly as before.
func TestKitDirUnsetServesEmbedded(t *testing.T) {
	t.Setenv(KitDirEnv, "")
	want, err := assets.ReadFile("assets/kit.css")
	if err != nil {
		t.Fatal(err)
	}
	got, err := fs.ReadFile(With(nil), "_kit/kit.css")
	if err != nil || string(got) != string(want) {
		t.Fatalf("kit.css = %d bytes, %v; want the embedded %d", len(got), err, len(want))
	}
}

// Set, the kit is read from that folder at every request: an edit shows on
// the next reload, and the file carries no Last-Modified to cache it by.
func TestKitDirServesFromDiskEveryRequest(t *testing.T) {
	dir := t.TempDir()
	css := filepath.Join(dir, "kit.css")
	if err := os.WriteFile(css, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(KitDirEnv, dir)
	srv := httptest.NewServer(http.FileServerFS(With(nil)))
	defer srv.Close()
	get := func() (body, lastModified string) {
		res, err := http.Get(srv.URL + "/_kit/kit.css")
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(res.Body)
		if cerr := res.Body.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
		return string(b), res.Header.Get("Last-Modified")
	}
	if body, lm := get(); body != "one" || lm != "" {
		t.Fatalf("first = %q, Last-Modified %q; want one and none", body, lm)
	}
	if err := os.WriteFile(css, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if body, _ := get(); body != "two" {
		t.Fatalf("after the edit = %q; want two", body)
	}
	if _, err := fs.ReadDir(With(nil), "_kit"); err != nil {
		t.Fatalf("ReadDir _kit: %v", err)
	}
}
