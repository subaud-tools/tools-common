package billet

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

// seen is one request a test server got.
type seen struct {
	method, path, body                         string
	cookie, xBillet, sha, contentType, authHdr string
}

func recordingServer(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *[]seen) {
	t.Helper()
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, seen{r.Method, r.URL.Path, string(b), r.Header.Get("Cookie"), r.Header.Get("X-Billet"),
			r.Header.Get("x-amz-content-sha256"), r.Header.Get("Content-Type"), r.Header.Get("Authorization")})
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func signedInTo(t *testing.T, a *Auth, address string, expires time.Time) {
	t.Helper()
	if err := saveSessions(sessionFile{Default: address, Sessions: map[string]Session{address: {
		Email: "court@subaud.io", Region: "us-east-1", ClientID: "c", Access: "token-1", Refresh: "r",
		Expires: expires, Ends: time.Now().Add(24 * time.Hour),
	}}}); err != nil {
		t.Fatal(err)
	}
}

func hexSHA(b string) string {
	s := sha256.Sum256([]byte(b))
	return hex.EncodeToString(s[:])
}

// A person's call carries the access token as the billet_at cookie and
// X-Billet; a write adds its body's SHA-256 and a JSON content type.
func TestAPersonsCallIsSignedAsTheStartPageSignsIt(t *testing.T) {
	a, _ := withFake(t)
	srv, got := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"ok":true}`)) })
	signedInTo(t, a, srv.URL, time.Now().Add(time.Hour))
	c, err := a.Person(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Address() != srv.URL {
		t.Fatalf("address %q", c.Address())
	}
	ctx := context.Background()
	if answer, err := c.Call(ctx, http.MethodGet, "/api/workspaces", nil); err != nil || string(answer) != `{"ok":true}` {
		t.Fatalf("get: %q %v", answer, err)
	}
	if _, err := c.Call(ctx, http.MethodPost, "/api/workspaces", map[string]string{"name": "tw"}); err != nil {
		t.Fatal(err)
	}
	want := []seen{
		{method: "GET", path: "/api/workspaces", cookie: "billet_at=token-1", xBillet: "1"},
		{method: "POST", path: "/api/workspaces", body: `{"name":"tw"}`, cookie: "billet_at=token-1", xBillet: "1",
			sha: hexSHA(`{"name":"tw"}`), contentType: "application/json"},
	}
	if len(*got) != 2 || (*got)[0] != want[0] || (*got)[1] != want[1] {
		t.Fatalf("requests\n%+v\nwant\n%+v", *got, want)
	}
}

func TestRefusalsKeepTheirMeaning(t *testing.T) {
	a, _ := withFake(t)
	srv, _ := recordingServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/unauthorized":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"your sign-in has ended"}`))
		case "/busy":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"its agents are working","busy":true,"reasons":["diazo: building PLAN1"]}`))
		case "/conflict":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"the workspace can't start right now"}`))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	})
	signedInTo(t, a, srv.URL, time.Now().Add(time.Hour))
	c, err := a.Person(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	_, err = c.Call(ctx, http.MethodGet, "/unauthorized", nil)
	var exit *tools.ExitError
	if !errors.As(err, &exit) || exit.Msg != "your sign-in has ended: run billet signin "+srv.URL+" court@subaud.io and type the code it emails" {
		t.Fatalf("401: %v", err)
	}

	_, err = c.Call(ctx, http.MethodPost, "/busy", nil)
	var busy *BusyRefusal
	if !errors.As(err, &busy) || busy.Msg != "its agents are working" || len(busy.Reasons) != 1 || busy.Reasons[0] != "diazo: building PLAN1" {
		t.Fatalf("busy: %v", err)
	}

	_, err = c.Call(ctx, http.MethodPost, "/conflict", nil)
	var refused *Refusal
	if !errors.As(err, &refused) || refused.Status != http.StatusConflict || err.Error() != "the workspace can't start right now" ||
		!errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("409: %v", err)
	}

	_, err = c.Call(ctx, http.MethodGet, "/other", nil)
	if !errors.As(err, &refused) || refused.Status != http.StatusBadGateway || err.Error() != "GET /other: HTTP 502" {
		t.Fatalf("502: %v", err)
	}
}

// A client whose token runs low between calls refreshes it first.
func TestALongLivedPersonClientRefreshesBetweenCalls(t *testing.T) {
	a, f := withFake(t)
	a.RefreshBefore = 50 * time.Millisecond
	f.refreshOut = Tokens{Access: "token-2", ExpiresIn: 3600}
	srv, got := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	signedInTo(t, a, srv.URL, time.Now().Add(150*time.Millisecond))
	c, err := a.Person(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	if _, err := c.Call(context.Background(), http.MethodGet, "/api/workspaces", nil); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || (*got)[0].cookie != "billet_at=token-2" {
		t.Fatalf("cognito calls %q, request %+v", f.calls, (*got)[0])
	}
}

// One client shared between goroutines refreshes once when its token runs
// low, and every call after carries the new token.
func TestAPersonClientIsSafeToShareAcrossARefresh(t *testing.T) {
	a, f := withFake(t)
	a.RefreshBefore = 50 * time.Millisecond
	f.refreshOut = Tokens{Access: "token-2", ExpiresIn: 3600}
	f.slow = 20 * time.Millisecond
	var mu sync.Mutex
	cookies := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		cookies[r.Header.Get("Cookie")]++
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	signedInTo(t, a, srv.URL, time.Now().Add(150*time.Millisecond))
	c, err := a.Person(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)

	const n = 16
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Go(func() {
			if _, err := c.Call(context.Background(), http.MethodGet, "/api/workspaces", nil); err != nil {
				errs <- err
			}
			_ = c.Address()
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 1 || cookies["billet_at=token-2"] != n {
		t.Fatalf("cognito calls %q, cookies %v", f.calls, cookies)
	}
}

// An answer over the 8 MiB read limit is an error, not a cut-off success;
// one of exactly 8 MiB is read whole.
func TestAnAnswerOverTheReadLimitIsAnError(t *testing.T) {
	srv, _ := recordingServer(t, func(w http.ResponseWriter, r *http.Request) {
		n := 8 << 20
		if r.URL.Path == "/big" {
			n++
		}
		_, _ = w.Write([]byte(strings.Repeat("x", n)))
	})
	c := Machine(srv.URL, func(context.Context, *http.Request, string) error { return nil }, nil)
	ctx := context.Background()
	if answer, err := c.Call(ctx, http.MethodGet, "/limit", nil); err != nil || len(answer) != 8<<20 {
		t.Fatalf("at the limit: %d bytes, %v", len(answer), err)
	}
	answer, err := c.Call(ctx, http.MethodGet, "/big", nil)
	if err == nil || answer != nil || err.Error() != "GET /big: the answer is over 8 MiB" {
		t.Fatalf("over the limit: %d bytes, %v", len(answer), err)
	}
}

// A machine client made with no signer refuses to call rather than panic.
func TestAMachineWithNoSignerIsAnError(t *testing.T) {
	srv, got := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	_, err := Machine(srv.URL, nil, nil).Call(context.Background(), http.MethodGet, "/state/get", nil)
	if err == nil || err.Error() != "sign the request to "+srv.URL+": no signer" || len(*got) != 0 {
		t.Fatalf("err %v, requests %d", err, len(*got))
	}
}

// A machine's call goes through its signer with the body's SHA-256 and
// carries no person's cookie.
func TestAMachinesCallGoesThroughItsSigner(t *testing.T) {
	srv, got := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	var hashes []string
	sign := func(_ context.Context, req *http.Request, payloadHash string) error {
		hashes = append(hashes, payloadHash)
		req.Header.Set("Authorization", "signed "+req.Method)
		return nil
	}
	c := Machine(srv.URL+"/", sign, nil)
	ctx := context.Background()
	if _, err := c.Call(ctx, http.MethodGet, "/state/get", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(ctx, http.MethodPost, "/state/write", map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	if len(hashes) != 2 || hashes[0] != hexSHA("") || hashes[1] != hexSHA(`{"n":1}`) {
		t.Fatalf("hashes %q", hashes)
	}
	g := *got
	if g[0].path != "/state/get" || g[0].authHdr != "signed GET" || g[0].cookie != "" || g[0].xBillet != "1" ||
		g[1].authHdr != "signed POST" || g[1].sha != hexSHA(`{"n":1}`) || g[1].body != `{"n":1}` {
		t.Fatalf("requests %+v", g)
	}

	failing := Machine(srv.URL, func(context.Context, *http.Request, string) error { return errors.New("no role") }, nil)
	if _, err := failing.Call(ctx, http.MethodGet, "/state/get", nil); err == nil || !strings.Contains(err.Error(), "no role") || len(*got) != 2 {
		t.Fatalf("err %v, requests %d", err, len(*got))
	}
}
