package localweb

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func start(t *testing.T, port int) (*Server, context.CancelFunc) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LWTEST_HOME", "")
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = fmt.Fprint(w, "api:"+r.Method) })
	ctx, cancel := context.WithCancel(context.Background())
	s, err := Start(ctx, Config{Tool: "lwtest", Assets: fstest.MapFS{"index.html": {Data: []byte("page")}}, API: api, Port: port})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = s.Wait() })
	return s, cancel
}

var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// result is do's view of a response: it reads and closes the body, so callers
// (and bodyclose) never leak a connection.
type result struct {
	Status  int
	Header  http.Header
	Cookies []*http.Cookie
	Body    string
}

func do(t *testing.T, s *Server, method, path string, mut func(*http.Request)) result {
	t.Helper()
	req, _ := http.NewRequest(method, "http://"+s.Addr()+path, nil)
	if mut != nil {
		mut(req)
	}
	resp, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return result{Status: resp.StatusCode, Header: resp.Header, Cookies: resp.Cookies(), Body: string(b)}
}

// Whichever way the port is chosen (free, the one remembered, one asked for),
// only this computer can reach the page.
func TestBindsLoopbackOnly(t *testing.T) {
	free, err := FreePort()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, c := range []struct {
		what string
		port int
	}{{"a free port", 0}, {"the remembered port", 0}, {"a port asked for", free}} {
		ctx, cancel := context.WithCancel(context.Background())
		s, err := Start(ctx, Config{Tool: "lwtest", Port: c.port})
		if err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		host, _, _ := net.SplitHostPort(s.Addr())
		if host != "127.0.0.1" || !strings.HasPrefix(s.URL, "http://127.0.0.1:") || !strings.Contains(s.URL, "?t="+s.Token) {
			t.Errorf("%s: addr %s url %s", c.what, s.Addr(), s.URL)
		}
		cancel()
		_ = s.Wait()
	}
}

// Reading and writing both need the token, this server's own, and the page's
// own address: a site that points its name at this computer gets nothing even
// with the token.
func TestAPIRequiresToken(t *testing.T) {
	s, _ := start(t, 0)
	wrong := strings.Repeat("0", len(s.Token))
	for _, method := range []string{"GET", "POST", "DELETE"} {
		for what, mut := range map[string]func(*http.Request){
			"no token":       nil,
			"a wrong token":  func(q *http.Request) { q.Header.Set(TokenHeader, wrong) },
			"a wrong cookie": func(q *http.Request) { q.AddCookie(&http.Cookie{Name: s.cookieName(), Value: wrong}) },
			"the token in the address": func(q *http.Request) {
				if method != "GET" { // a GET with it is the page's first load
					q.URL.RawQuery = "t=" + s.Token
				}
			},
		} {
			if r := do(t, s, method, "/api/x", mut); r.Status != 401 || strings.Contains(r.Body, "api:") {
				t.Errorf("%s with %s: %d %q, want 401", method, what, r.Status, r.Body)
			}
		}
		r := do(t, s, method, "/api/x", func(q *http.Request) {
			q.Host = "evil.example:" + port(t, s)
			q.Header.Set(TokenHeader, s.Token)
			q.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.Token})
		})
		if r.Status != 403 || strings.Contains(r.Body, "api:") {
			t.Errorf("%s under another site's name: %d %q, want 403", method, r.Status, r.Body)
		}
	}
	r := do(t, s, "POST", "/api/x", func(q *http.Request) { q.Header.Set(TokenHeader, s.Token) })
	if r.Status != 200 || r.Body != "api:POST" {
		t.Fatalf("header token: %d %q", r.Status, r.Body)
	}
}

func TestTokenQueryRedirectsAndSetsCookie(t *testing.T) {
	s, _ := start(t, 0)
	r := do(t, s, "GET", "/board?t="+s.Token, nil)
	if r.Status != http.StatusSeeOther || r.Header.Get("Location") != "/board" {
		t.Fatalf("status %d location %q", r.Status, r.Header.Get("Location"))
	}
	var ck *http.Cookie
	for _, c := range r.Cookies {
		if c.Name == "lwtest_token_"+port(t, s) {
			ck = c
		}
	}
	if ck == nil || ck.Value != s.Token || !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie %+v", ck)
	}
	// The sign-in outlives the browser: a cookie with no expiry is gone when
	// Chrome quits, and a bookmarked page then loads with every call refused.
	if ck.MaxAge != 365*24*60*60 {
		t.Fatalf("cookie Max-Age = %d, want one year", ck.MaxAge)
	}
	if r := do(t, s, "GET", "/board?t=wrong", nil); r.Status == http.StatusSeeOther {
		t.Fatal("wrong token must not set a cookie")
	}
}

func port(t *testing.T, s *Server) string {
	t.Helper()
	_, p, err := net.SplitHostPort(s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCookieAuthNeedsSameOriginForWrites(t *testing.T) {
	s, _ := start(t, 0)
	withCookie := func(q *http.Request) { q.AddCookie(&http.Cookie{Name: "lwtest_token_" + port(t, s), Value: s.Token}) }
	bad := func(q *http.Request) { withCookie(q); q.Header.Set("Origin", "http://evil.example") }
	// A browser hands another site no answer that doesn't name it.
	if r := do(t, s, "GET", "/api/x", bad); r.Status != 200 || r.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("cookie GET: %d, open to %q", r.Status, r.Header.Get("Access-Control-Allow-Origin"))
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if r := do(t, s, method, "/api/x", withCookie); r.Status != 403 {
			t.Errorf("cookie %s without Origin: %d", method, r.Status)
		}
		if r := do(t, s, method, "/api/x", bad); r.Status != 403 {
			t.Errorf("cross-origin %s: %d", method, r.Status)
		}
	}
	good := func(q *http.Request) { withCookie(q); q.Header.Set("Origin", "http://"+s.Addr()) }
	if r := do(t, s, "POST", "/api/x", good); r.Status != 200 {
		t.Fatalf("same-origin POST: %d", r.Status)
	}
}

// opener records the URLs /signin asked it to open.
type opener struct {
	mu   sync.Mutex
	urls []string
}

func (o *opener) open(u string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.urls = append(o.urls, u)
	return nil
}

func (o *opener) opened() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.urls...)
}

func startWithOpener(t *testing.T, open func(string) error) *Server {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	s, err := Start(ctx, Config{Tool: "lwtest", Assets: fstest.MapFS{"index.html": {Data: []byte("page")}}, Open: open})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = s.Wait() })
	return s
}

func signin(t *testing.T, s *Server, method, origin, body string) result {
	t.Helper()
	return do(t, s, method, "/signin", func(q *http.Request) {
		if origin != "" {
			q.Header.Set("Origin", origin)
		}
		if body != "" {
			q.Body = io.NopCloser(strings.NewReader(body))
			q.ContentLength = int64(len(body))
			q.Header.Set("Content-Type", "application/json")
		}
	})
}

// A signed-out page asks for a signed-in tab of itself: the server opens the
// page with t= in the browser, and the token never goes back to the caller.
func TestSignInOpensThePageWithTheToken(t *testing.T) {
	var o opener
	s := startWithOpener(t, o.open)
	r := signin(t, s, "POST", "http://"+s.Addr(), `{"page":"/p/3?x=1#/a"}`)
	if r.Status != http.StatusNoContent {
		t.Fatalf("status %d %q", r.Status, r.Body)
	}
	if strings.Contains(r.Body, s.Token) {
		t.Fatal("the token is in the response body")
	}
	if r.Header.Get("Set-Cookie") != "" || len(r.Cookies) != 0 {
		t.Fatalf("a cookie was set: %v", r.Header["Set-Cookie"])
	}
	want := "http://" + s.Addr() + "/p/3?x=1&t=" + s.Token + "#/a"
	if got := o.opened(); len(got) != 1 || got[0] != want {
		t.Fatalf("opened %q, want [%q]", got, want)
	}
}

// The page it opens carries the token: another site can't ask for one, and
// none is opened anywhere but on this server.
func TestSignInRefusesAPageOffThisServer(t *testing.T) {
	var o opener
	s := startWithOpener(t, o.open)
	for _, origin := range []string{"", "http://evil.example", "http://localhost:" + port(t, s), "https://" + s.Addr(), "null"} {
		if r := signin(t, s, "POST", origin, `{"page":"/"}`); r.Status != http.StatusForbidden {
			t.Errorf("origin %q: status %d", origin, r.Status)
		}
	}
	for _, body := range []string{`{"page":"p/3"}`, `{"page":"//evil.example/"}`, `{"page":"/\\evil.example"}`, `{"page":""}`, `{"page":"http://evil.example/"}`, `{"page":"/%2Fevil.example/"}`, `{"page":"/%5Cevil.example"}`, `{"page":"/a/%5Cb"}`, `{"page":"/api/x"}`, `{"page":"/a/../API/x"}`, `{"page":"/signin"}`, `not json`, ``} {
		if r := signin(t, s, "POST", "http://"+s.Addr(), body); r.Status != http.StatusBadRequest {
			t.Errorf("body %q: status %d", body, r.Status)
		}
	}
	if got := o.opened(); len(got) != 0 {
		t.Fatalf("opened %q", got)
	}
}
