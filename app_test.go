package tools

import (
	"bytes"

	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"

	"testing"

	"github.com/subaud-tools/tools-common/auth"
)

func newTestApp() *App {
	return New(Config{Name: "kempt", Domain: "kempt.subaud.tools", Version: Version{Number: "0.1.0", Commit: "abc"}})
}

// Every tool inherits login and logout, one sign-in for the machine. login
// signs nothing in: it points to the setup line on the account page. logout takes
// the machine off the account before it forgets the token, so one that couldn't
// says so and can be tried again.
func TestLoginAndLogoutAreBuiltIn(t *testing.T) {
	removed, answer := 0, http.StatusOK
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /machine/self", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sbt_T" {
			t.Error("logout doesn't say which machine to remove")
		}
		removed++
		w.WriteHeader(answer)
		_, _ = io.WriteString(w, `{"removed":"m1"}`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("asked %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	a := newTestApp()
	path := filepath.Join(t.TempDir(), "token")
	a.auth = &auth.Client{API: srv.URL, Path: path}
	var out, errw bytes.Buffer
	if code := a.Dispatch([]string{"login"}, &out, &errw); code != 1 {
		t.Fatalf("login: exit %d: %s", code, errw.String())
	}
	want := "kempt login: This machine isn't signed in to subaud.tools. Get your setup line at https://subaud.tools/account/ (Connect and set up) and paste it in a terminal on this machine.\n"
	if out.String() != "" || errw.String() != want {
		t.Fatalf("out %q, errw %q, want %q", out.String(), errw.String(), want)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("token file after login: %v", err)
	}
	if code := a.Dispatch([]string{"login", "--wait"}, &out, &errw); code != 2 {
		t.Fatalf("login --wait: exit %d, want 2 (no such flag)", code)
	}
	if err := os.WriteFile(path, []byte("sbt_T\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errw.Reset()
	if code := a.Dispatch([]string{"login"}, &out, &errw); code != 0 {
		t.Fatalf("login when signed in: exit %d: %s", code, errw.String())
	}
	wantIn := "This machine is signed in to subaud.tools. To sign it in again, get your setup line at https://subaud.tools/account/ (Connect and set up) and paste it in a terminal on this machine.\n"
	if out.String() != wantIn || errw.String() != "" {
		t.Fatalf("login when signed in: out %q, errw %q, want %q", out.String(), errw.String(), wantIn)
	}
	for i, c := range []struct {
		what         string
		answer, code int
		kept         bool
	}{
		{"with the account out of reach", http.StatusBadGateway, 1, true},
		{"again", http.StatusOK, 0, false},
		{"of a machine removed on the account page", http.StatusUnauthorized, 0, false},
	} {
		if err := os.WriteFile(path, []byte("sbt_T\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		answer = c.answer
		if code := a.Dispatch([]string{"logout"}, &out, &errw); code != c.code || removed != i+1 {
			t.Fatalf("logout %s: exit %d, want %d; asked the account %d times, want %d: %s", c.what, code, c.code, removed, i+1, errw.String())
		}
		if _, err := os.Stat(path); os.IsNotExist(err) == c.kept {
			t.Fatalf("logout %s: token kept %v, want %v", c.what, !os.IsNotExist(err), c.kept)
		}
	}
}
