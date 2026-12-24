package tools

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Asking for update's help prints it, and never updates.
func TestUpdateHelpDoesNotUpdate(t *testing.T) {
	for _, arg := range []string{"-h", "--help"} {
		asked := false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			asked = true
			w.WriteHeader(http.StatusNotFound)
		}))
		a := New(Config{Name: "demo", Domain: "demo.example"})
		a.setDLHost(srv.URL)
		var out, errw bytes.Buffer
		code := a.Dispatch([]string{"update", arg}, &out, &errw)
		srv.Close()
		if code != 0 || asked || !strings.Contains(out.String(), "latest release") {
			t.Errorf("update %s: exit %d, asked the download site %v, printed %q %q", arg, code, asked, out.String(), errw.String())
		}
	}
}
