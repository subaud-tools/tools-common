package billet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

// fakeCognito stands in for the user pool's sign-in calls.
type fakeCognito struct {
	mu         sync.Mutex
	calls      []string
	refreshOut Tokens
	refuse     bool
	fail       error         // a refresh's error, when not refuse
	slow       time.Duration // how long a refresh takes
	during     func()        // runs inside a refresh, while it waits on Cognito
}

func (f *fakeCognito) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeCognito) StartEmailOTP(_ context.Context, region, clientID, email string) (string, string, error) {
	f.record("start " + region + " " + clientID + " " + email)
	return "session-1", "user-1", nil
}

func (f *fakeCognito) AnswerEmailOTP(_ context.Context, region, clientID, username, session, code string) (Tokens, error) {
	f.record("answer " + region + " " + clientID + " " + username + " " + session + " " + code)
	return Tokens{Access: "access-1", Refresh: "refresh-1", ExpiresIn: 3600}, nil
}

func (f *fakeCognito) Refresh(_ context.Context, region, clientID, refresh string) (Tokens, error) {
	f.record("refresh " + region + " " + clientID + " " + refresh)
	time.Sleep(f.slow)
	if f.during != nil {
		f.during()
	}
	if f.refuse {
		return Tokens{}, &CognitoError{Type: "NotAuthorizedException", Message: "Refresh Token has expired", Status: 400}
	}
	if f.fail != nil {
		return Tokens{}, f.fail
	}
	return f.refreshOut, nil
}

func (f *fakeCognito) Revoke(_ context.Context, region, clientID, refresh string) error {
	f.record("revoke " + region + " " + clientID + " " + refresh)
	return nil
}

// withFake points billet's config dir at a temp dir and Cognito at a fake,
// for one test.
func withFake(t *testing.T) (*Auth, *fakeCognito) {
	t.Helper()
	t.Setenv("BILLET_HOME", t.TempDir())
	f := &fakeCognito{}
	return &Auth{Cognito: f}, f
}

func readSessions(t *testing.T) sessionFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tools.ConfigDir("billet"), "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s sessionFile
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// A sign-in is kept for this user alone, beside those to other deployments,
// and goes only over https. Where the kept ones can't be read, nothing is
// written over them.
func TestSigninStoresTheTokensPrivately(t *testing.T) {
	a, f := withFake(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/config" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"region":"eu-west-1","clientId":"client-9"}`))
	}))
	defer srv.Close()
	// The sign-in to another deployment, from before, stays.
	if err := saveSessions(sessionFile{Sessions: map[string]Session{"b.example": {Email: "b@subaud.io", Refresh: "refresh-b"}}}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	p, err := a.StartSignIn(ctx, srv.URL, " court@subaud.io ")
	if err != nil {
		t.Fatal(err)
	}
	if p.Address != srv.URL || p.Email != "court@subaud.io" {
		t.Fatalf("pending %+v", p)
	}
	if _, err := p.Finish(ctx, "123456"); err != nil {
		t.Fatal(err)
	}
	want := []string{"start eu-west-1 client-9 court@subaud.io", "answer eu-west-1 client-9 user-1 session-1 123456"}
	if strings.Join(f.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %q, want %q", f.calls, want)
	}
	info, err := os.Stat(sessionsPath())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("session.json mode %v, err %v; want 0600", info.Mode().Perm(), err)
	}
	s := readSessions(t)
	got := s.Sessions[srv.URL]
	if s.Default != srv.URL || got.Access != "access-1" || got.Refresh != "refresh-1" || got.Email != "court@subaud.io" ||
		got.Region != "eu-west-1" || got.ClientID != "client-9" || time.Until(got.Ends) < 29*24*time.Hour {
		t.Fatalf("stored %+v", s)
	}
	if s.Sessions["b.example"].Refresh != "refresh-b" {
		t.Fatalf("the sign-in to b.example is lost: %+v", s)
	}
	if _, err := a.StartSignIn(ctx, "http://127.0.0.2:1", "ann@example.com"); err == nil || !strings.Contains(err.Error(), "only over https") {
		t.Fatalf("a sign-in over plain http to another address: %v, want a refusal", err)
	}

	whole, err := os.ReadFile(sessionsPath())
	if err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct {
		body string
		mode os.FileMode
	}{
		"damaged":    {strings.Replace(string(whole), `"expires": "`, `"expires": "soon, `, 1), 0o600},
		"unreadable": {string(whole), 0},
	} {
		if err := errors.Join(os.WriteFile(sessionsPath(), []byte(c.body), 0o600), os.Chmod(sessionsPath(), c.mode)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadFile(sessionsPath()); err == nil && c.mode == 0 {
			t.Log("skipped: this user reads a file whatever its permissions (root)")
			continue
		}
		p, err := a.StartSignIn(ctx, srv.URL, "ann@example.com")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Finish(ctx, "123456"); err == nil {
			t.Errorf("signed in over a %s file", what)
		}
		_ = os.Chmod(sessionsPath(), 0o600)
		if b, err := os.ReadFile(sessionsPath()); err != nil || string(b) != c.body {
			t.Errorf("the %s file with the other sign-ins was written over (%v)", what, err)
		}
	}
}

// session.json keeps the shape billet wrote before the move, so a machine
// signed in then stays signed in.
func TestAnExistingSessionFileStillReads(t *testing.T) {
	withFake(t)
	old := `{
  "default": "billet.subaud.io",
  "sessions": {
    "billet.subaud.io": {
      "email": "court@subaud.io",
      "region": "us-east-1",
      "clientId": "c",
      "accessToken": "a",
      "refreshToken": "r",
      "expires": "2026-12-01T10:00:00Z",
      "ends": "2026-12-31T10:00:00Z"
    }
  }
}
`
	if err := tools.EnsureDir(tools.ConfigDir("billet")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionsPath(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := loadSessions()
	if err != nil {
		t.Fatal(err)
	}
	s := all.Sessions["billet.subaud.io"]
	if all.Default != "billet.subaud.io" || s.Email != "court@subaud.io" || s.Access != "a" || s.Refresh != "r" ||
		s.ClientID != "c" || s.Region != "us-east-1" || s.Ends.Format(time.RFC3339) != "2026-12-31T10:00:00Z" {
		t.Fatalf("read %+v", all)
	}
	if err := saveSessions(all); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(sessionsPath()); string(b) != old {
		t.Fatalf("rewritten as\n%s\nwant\n%s", b, old)
	}
}

// rotatingCognito refreshes as billet's app client does: each refresh
// issues a new refresh token, only the newest is good, and a spent one
// revokes the sign-in.
type rotatingCognito struct {
	fakeCognito
	current string
	issued  int
	revoked bool
}

func (r *rotatingCognito) Refresh(_ context.Context, region, clientID, refresh string) (Tokens, error) {
	r.record("refresh " + region + " " + clientID + " " + refresh)
	if r.during != nil {
		r.during()
	}
	time.Sleep(r.slow)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.revoked || refresh != r.current {
		r.revoked = true
		return Tokens{}, &CognitoError{Type: "RefreshTokenReuseException", Message: "Refresh token reuse detected", Status: 400}
	}
	r.issued++
	r.current = fmt.Sprintf("refresh-%d", r.issued+1)
	return Tokens{Access: fmt.Sprintf("access-%d", r.issued+1), Refresh: r.current, ExpiresIn: 3600}, nil
}

// Several processes whose token runs low at once refresh it once: the rest
// wait on session.json's lock and use the tokens the first stored, so no
// rotated refresh token is lost and none is spent twice. The lock is the file's,
// so it holds for another program too.
func TestRefreshesAtOnceSpendTheRefreshTokenOnce(t *testing.T) {
	t.Setenv("BILLET_HOME", t.TempDir())
	r := &rotatingCognito{current: "refresh-1"}
	r.slow = 50 * time.Millisecond
	r.during = func() {
		f, err := os.OpenFile(sessionsPath()+".lock", os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = f.Close() }()
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			t.Error("another program could refresh at the same time")
		}
	}
	if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": {
		Email: "court@subaud.io", Region: "eu-west-1", ClientID: "client-9",
		Access: "access-1", Refresh: "refresh-1", Expires: time.Now().Add(2 * time.Minute), Ends: time.Now().Add(24 * time.Hour),
	}}}); err != nil {
		t.Fatal(err)
	}
	const n = 3
	var wg sync.WaitGroup
	got := make([]string, n)
	errs := make([]error, n)
	for i := range n {
		a := &Auth{Cognito: r} // one per process
		wg.Go(func() {
			_, s, err := a.fresh(context.Background(), "")
			got[i], errs[i] = s.Access, err
		})
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil || got[i] != "access-2" {
			t.Fatalf("process %d: access %q, err %v", i, got[i], errs[i])
		}
	}
	if len(r.calls) != 1 {
		t.Fatalf("cognito calls %q, want one", r.calls)
	}
	// The stored refresh token is the newest: the next refresh works.
	r.slow = 0
	stored := readSessions(t).Sessions["b.example"]
	stored.Expires = time.Now()
	if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": stored}}); err != nil {
		t.Fatal(err)
	}
	if _, s, err := (&Auth{Cognito: r}).fresh(context.Background(), ""); err != nil || s.Access != "access-3" {
		t.Fatalf("next refresh: access %q, err %v", s.Access, err)
	}
}

// A caller that gives up during a refresh (a closed page, a deadline) doesn't
// lose the new refresh token: Cognito has already spent the old one, so the
// refresh is finished and stored, and the next one isn't refused as a reuse.
func TestARefreshItsCallerGaveUpOnIsStillStored(t *testing.T) {
	t.Setenv("BILLET_HOME", t.TempDir())
	ctx, giveUp := context.WithCancel(context.Background())
	defer giveUp()
	r := &rotatingCognito{current: "refresh-1"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var in struct{ ClientId, RefreshToken string }
		_ = json.NewDecoder(req.Body).Decode(&in)
		tok, err := r.Refresh(req.Context(), "", in.ClientId, in.RefreshToken)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"__type":"RefreshTokenReuseException","message":"Refresh token reuse detected"}`)
			return
		}
		giveUp()
		time.Sleep(50 * time.Millisecond) // the answer is on its way when the caller goes
		_ = json.NewEncoder(w).Encode(map[string]any{"AuthenticationResult": map[string]any{
			"AccessToken": tok.Access, "RefreshToken": tok.Refresh, "ExpiresIn": tok.ExpiresIn}})
	}))
	defer srv.Close()
	a := &Auth{Cognito: cognitoHTTP{Endpoint: func(string) string { return srv.URL }}}
	if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": {
		Email: "court@subaud.io", Region: "eu-west-1", ClientID: "client-9",
		Access: "access-1", Refresh: "refresh-1", Expires: time.Now(), Ends: time.Now().Add(24 * time.Hour),
	}}}); err != nil {
		t.Fatal(err)
	}
	_, _, _ = a.fresh(ctx, "")
	if _, s, err := a.fresh(context.Background(), ""); err != nil || s.Refresh != "refresh-2" {
		t.Fatalf("the next call: refresh token %q, err %v", s.Refresh, err)
	}
}
