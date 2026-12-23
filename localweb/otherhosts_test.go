package localweb

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"testing/fstest"
)

// Another Host reaches Config.OtherHosts only with the token header, before
// every route of the server's own, and with the token taken out. Its own Hosts
// never do.
func TestOtherHostsTakesTheTokenAndNothingOfTheServers(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	s, err := Start(ctx, Config{
		Tool: "lwtest", Assets: fstest.MapFS{"index.html": {Data: []byte("page")}},
		API: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "api") }),
		OtherHosts: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprintf(w, "other %s %s %s %d", r.Host, r.Method, r.URL.RequestURI(), len(r.Header.Values(TokenHeader)))
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = s.Wait() })
	at := func(host string, tokens ...string) func(*http.Request) {
		return func(q *http.Request) {
			q.Host = host
			for _, tok := range tokens {
				q.Header.Add(TokenHeader, tok)
			}
		}
	}
	for _, c := range [][2]string{
		{"GET", "/"}, {"GET", "/?t=" + s.Token}, {"POST", "/signin"}, {"PUT", "/api/x"}, {"OPTIONS", "/api/stop"},
	} {
		want := "other x.example " + c[0] + " " + c[1] + " 0"
		if r := do(t, s, c[0], c[1], at("x.example", s.Token, "forged")); r.Status != 200 || r.Body != want || len(r.Cookies) != 0 {
			t.Errorf("%s %s: %d %q, want %q", c[0], c[1], r.Status, r.Body, want)
		}
		for _, tokens := range [][]string{nil, {"wrong"}} {
			if r := do(t, s, c[0], c[1], at("x.example", tokens...)); r.Status != 403 || len(r.Cookies) != 0 {
				t.Errorf("%s %s with token %q: %d, want 403", c[0], c[1], tokens, r.Status)
			}
		}
	}
	byCookie := func(q *http.Request) {
		q.Host = "x.example"
		q.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.Token})
	}
	if r := do(t, s, "GET", "/", byCookie); r.Status != 403 {
		t.Errorf("another host with the cookie alone: %d, want 403", r.Status)
	}
	if r := do(t, s, "GET", "/api/x", at(s.Addr(), s.Token)); r.Body != "api" {
		t.Errorf("its own host: %q, want the API", r.Body)
	}
}
