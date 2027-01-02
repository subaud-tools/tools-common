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
	if _, err := a.StartSignIn(ctx, "http://127.0.0.2:1", "court@subaud.io"); err == nil || !strings.Contains(err.Error(), "only over https") {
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
		p, err := a.StartSignIn(ctx, srv.URL, "court@subaud.io")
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

func TestATokenNearExpiryRefreshesAndKeepsTheNewRefreshToken(t *testing.T) {
	a, f := withFake(t)
	f.refreshOut = Tokens{Access: "access-2", Refresh: "refresh-2", ExpiresIn: 3600}
	if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": {
		Email: "court@subaud.io", Region: "eu-west-1", ClientID: "client-9",
		Access: "access-1", Refresh: "refresh-1", Expires: time.Now().Add(2 * time.Minute), Ends: time.Now().Add(24 * time.Hour),
	}}}); err != nil {
		t.Fatal(err)
	}
	_, s, err := a.fresh(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Access != "access-2" || len(f.calls) != 1 || f.calls[0] != "refresh eu-west-1 client-9 refresh-1" {
		t.Fatalf("access %q, calls %q", s.Access, f.calls)
	}
	if stored := readSessions(t).Sessions["b.example"]; stored.Refresh != "refresh-2" || stored.Access != "access-2" {
		t.Fatalf("stored %+v", stored)
	}
}

func TestARefusedRefreshSaysToSignInAgain(t *testing.T) {
	a, f := withFake(t)
	f.refuse = true
	if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": {
		Email: "court@subaud.io", Region: "eu-west-1", ClientID: "client-9",
		Access: "access-1", Refresh: "refresh-1", Expires: time.Now().Add(-time.Minute), Ends: time.Now().Add(24 * time.Hour),
	}}}); err != nil {
		t.Fatal(err)
	}
	_, _, err := a.fresh(context.Background(), "b.example")
	if err == nil || !strings.Contains(err.Error(), "billet signin b.example court@subaud.io") {
		t.Fatalf("err %v, want it to say billet signin b.example court@subaud.io", err)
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

// A refresh Cognito refuses says to sign in again and names Cognito's
// reason, so a reused token doesn't read as an expired sign-in.
func TestARefusedRefreshNamesCognitosReason(t *testing.T) {
	t.Setenv("BILLET_HOME", t.TempDir())
	r := &rotatingCognito{current: "refresh-2"}
	if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": {
		Email: "court@subaud.io", Region: "eu-west-1", ClientID: "client-9",
		Access: "access-1", Refresh: "refresh-1", Expires: time.Now(), Ends: time.Now().Add(24 * time.Hour),
	}}}); err != nil {
		t.Fatal(err)
	}
	_, _, err := (&Auth{Cognito: r}).fresh(context.Background(), "")
	if !errors.Is(err, ErrSignIn) || !strings.Contains(err.Error(), "RefreshTokenReuseException") ||
		strings.Contains(err.Error(), "has ended") {
		t.Fatalf("err %v", err)
	}
}

// A throttled refresh, or one that can't reach Cognito, is not a reason
// to sign in again: it is an error the caller tries again after, and
// session.json keeps the refresh token.
func TestARefreshThatFailsOtherwiseIsNotErrSignIn(t *testing.T) {
	for _, fail := range []error{
		&CognitoError{Type: "TooManyRequestsException", Message: "Rate exceeded", Status: 400},
		&CognitoError{Type: "InternalErrorException", Message: "", Status: 500},
		errors.New("dial tcp: no route to host"),
	} {
		a, f := withFake(t)
		f.fail = fail
		if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": {
			Email: "court@subaud.io", Region: "eu-west-1", ClientID: "client-9",
			Access: "access-1", Refresh: "refresh-1", Expires: time.Now(), Ends: time.Now().Add(24 * time.Hour),
		}}}); err != nil {
			t.Fatal(err)
		}
		_, _, err := a.fresh(context.Background(), "")
		if err == nil || errors.Is(err, ErrSignIn) || !strings.Contains(err.Error(), fail.Error()) {
			t.Fatalf("%v: err %v", fail, err)
		}
		if stored := readSessions(t).Sessions["b.example"]; stored.Refresh != "refresh-1" {
			t.Fatalf("%v: stored %+v", fail, stored)
		}
	}
}

func TestSignoutRevokesAndRemovesTheEntry(t *testing.T) {
	a, f := withFake(t)
	if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": {
		Email: "court@subaud.io", Region: "eu-west-1", ClientID: "client-9", Refresh: "refresh-1",
	}}}); err != nil {
		t.Fatal(err)
	}
	key, revoked, err := a.SignOut(context.Background(), "")
	if err != nil || key != "b.example" || !revoked {
		t.Fatalf("signout %q %v %v", key, revoked, err)
	}
	if len(f.calls) != 1 || f.calls[0] != "revoke eu-west-1 client-9 refresh-1" {
		t.Fatalf("calls %q", f.calls)
	}
	if s := readSessions(t); len(s.Sessions) != 0 || s.Default != "" {
		t.Fatalf("left %+v", s)
	}
	if _, _, err := a.SignOut(context.Background(), ""); err == nil || err.Error() != "not signed in to any billet deployment" {
		t.Fatalf("second signout err %v", err)
	}
}

func TestWhoAmIIsTheDefaultSignIn(t *testing.T) {
	a, _ := withFake(t)
	if _, _, err := a.WhoAmI(); err == nil || !strings.Contains(err.Error(), "not signed in to any billet deployment: run billet signin") {
		t.Fatalf("err %v", err)
	}
	if err := saveSessions(sessionFile{Default: "b.example", Sessions: map[string]Session{"b.example": {Email: "court@subaud.io"}}}); err != nil {
		t.Fatal(err)
	}
	key, s, err := a.WhoAmI()
	if err != nil || key != "b.example" || s.Email != "court@subaud.io" {
		t.Fatalf("whoami %q %+v %v", key, s, err)
	}
}

// The real client sends Cognito's JSON API calls with no AWS signature, and
// turns an error answer into its type and message.
func TestCognitoHTTPSendsTheEmailCodeSignIn(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Header.Get("X-Amz-Target")+" "+r.Header.Get("Content-Type")+" "+r.Header.Get("Authorization")+" "+string(b))
		switch r.Header.Get("X-Amz-Target") {
		case "AWSCognitoIdentityProviderService.InitiateAuth":
			_, _ = w.Write([]byte(`{"ChallengeName":"EMAIL_OTP","Session":"s1","ChallengeParameters":{"USERNAME":"u1"}}`))
		case "AWSCognitoIdentityProviderService.RespondToAuthChallenge":
			_, _ = w.Write([]byte(`{"AuthenticationResult":{"AccessToken":"a","RefreshToken":"r","ExpiresIn":3600}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"com.amazonaws#NotAuthorizedException","message":"Invalid Refresh Token"}`))
		}
	}))
	defer srv.Close()
	c := cognitoHTTP{Client: srv.Client(), Endpoint: func(region string) string { return srv.URL + "/" + region }}
	ctx := context.Background()
	sess, user, err := c.StartEmailOTP(ctx, "eu-west-1", "client-9", "court@subaud.io")
	if err != nil || sess != "s1" || user != "u1" {
		t.Fatalf("start: %q %q %v", sess, user, err)
	}
	tok, err := c.AnswerEmailOTP(ctx, "eu-west-1", "client-9", user, sess, "123456")
	if err != nil || tok != (Tokens{Access: "a", Refresh: "r", ExpiresIn: 3600}) {
		t.Fatalf("answer: %+v %v", tok, err)
	}
	if _, err := c.Refresh(ctx, "eu-west-1", "client-9", "r"); err == nil || err.Error() != "NotAuthorizedException: Invalid Refresh Token" {
		t.Fatalf("refresh err %v", err)
	}
	want := []string{
		`AWSCognitoIdentityProviderService.InitiateAuth application/x-amz-json-1.1  {"AuthFlow":"USER_AUTH","AuthParameters":{"PREFERRED_CHALLENGE":"EMAIL_OTP","USERNAME":"court@subaud.io"},"ClientId":"client-9"}`,
		`AWSCognitoIdentityProviderService.RespondToAuthChallenge application/x-amz-json-1.1  {"ChallengeName":"EMAIL_OTP","ChallengeResponses":{"EMAIL_OTP_CODE":"123456","USERNAME":"u1"},"ClientId":"client-9","Session":"s1"}`,
		`AWSCognitoIdentityProviderService.GetTokensFromRefreshToken application/x-amz-json-1.1  {"ClientId":"client-9","RefreshToken":"r"}`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The access token goes as a cookie, so billet speaks plain http only to
// this machine (a test server); any other http address is refused before a
// request leaves.
func TestAPlainHTTPAddressIsRefusedUnlessItIsThisMachine(t *testing.T) {
	a, f := withFake(t)
	if _, err := a.StartSignIn(context.Background(), "http://billet.example.com", "court@subaud.io"); err == nil ||
		!strings.Contains(err.Error(), "https") || len(f.calls) != 0 {
		t.Fatalf("err %v, cognito calls %q", err, f.calls)
	}
	if err := saveSessions(sessionFile{Default: "http://192.0.2.1", Sessions: map[string]Session{"http://192.0.2.1": {
		Email: "court@subaud.io", Access: "token-1", Refresh: "r", Expires: time.Now().Add(time.Hour),
	}}}); err != nil {
		t.Fatal(err)
	}
	c, err := a.Person(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(context.Background(), http.MethodGet, "/api/workspaces", nil); err == nil ||
		!strings.Contains(err.Error(), "https") || strings.Contains(err.Error(), "could not reach") {
		t.Fatalf("err %v; want a refusal before any request", err)
	}
	for _, ok := range []string{"http://127.0.0.1:8080", "http://localhost:9", "http://[::1]:9", "billet.subaud.io", "https://billet.subaud.io/"} {
		if _, err := deploymentURL(addressKey(ok)); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
}

// Every way a person's sign-in can be unusable is ErrSignIn, with billet's
// words unchanged; a server that can't be reached is not.
func TestAnUnusableSignInIsErrSignIn(t *testing.T) {
	a, f := withFake(t)
	_, err := a.Person(context.Background(), "https://nowhere.example")
	if !errors.Is(err, ErrSignIn) || err.Error() != "not signed in to nowhere.example: run billet signin nowhere.example <email> and type the code it emails" {
		t.Fatalf("not signed in: %v", err)
	}
	var exit *tools.ExitError
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("not signed in is no longer an exit 1: %v", err)
	}
	signedInTo(t, a, "https://x.example", time.Now().Add(-time.Minute))
	f.refuse = true
	if _, err := a.Person(context.Background(), "https://x.example"); !errors.Is(err, ErrSignIn) {
		t.Fatalf("a refused refresh: %v", err)
	}
	srv, _ := recordingServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"your sign-in has ended"}`))
	})
	signedInTo(t, a, srv.URL, time.Now().Add(time.Hour))
	c, err := a.Person(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(context.Background(), http.MethodGet, "/x", nil); !errors.Is(err, ErrSignIn) {
		t.Fatalf("a 401: %v", err)
	}
	down := Machine("http://127.0.0.1:1", func(context.Context, *http.Request, string) error { return nil }, nil)
	if _, err := down.Call(context.Background(), http.MethodGet, "/x", nil); err == nil || errors.Is(err, ErrSignIn) {
		t.Fatalf("could not reach: %v, want an error that is not ErrSignIn", err)
	}
}

// expiredSignIn stores a sign-in to b.example whose access token has run
// out, with the given refresh token.
func expiredSignIn(t *testing.T, refresh string) {
	t.Helper()
	if err := updateSessions(func(all *sessionFile) error {
		all.Sessions["b.example"] = Session{Email: "court@subaud.io", Region: "eu-west-1", ClientID: "client-9",
			Access: "access-1", Refresh: refresh, Expires: time.Now().Add(-time.Minute), Ends: time.Now().Add(24 * time.Hour)}
		all.Default = "b.example"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// A refresh token Cognito refused is asked about once: every later call,
// from any process, says to sign in again with Cognito's reason and makes
// no call to Cognito.
func TestARefusedRefreshTokenIsAskedAboutOnce(t *testing.T) {
	t.Setenv("BILLET_HOME", t.TempDir())
	r := &rotatingCognito{current: "refresh-2"} // refresh-1 is spent
	expiredSignIn(t, "refresh-1")
	for i := range 4 {
		a := &Auth{Cognito: r} // one per process
		_, _, err := a.fresh(context.Background(), "")
		if !errors.Is(err, ErrSignIn) || !strings.Contains(err.Error(),
			"the sign-in to b.example was refused (RefreshTokenReuseException: Refresh token reuse detected): run billet signin b.example court@subaud.io") {
			t.Fatalf("call %d: err %v", i+1, err)
		}
	}
	if len(r.calls) != 1 {
		t.Fatalf("cognito calls %q, want one", r.calls)
	}
	if _, s, err := (&Auth{Cognito: r}).WhoAmI(); err != nil || s.Email != "court@subaud.io" || !strings.Contains(s.Refused, "RefreshTokenReuseException") {
		t.Fatalf("whoami %+v, err %v", s, err)
	}
}

// A new sign-in to the address replaces the refused one: its refresh token
// is asked about again.
func TestANewSignInAfterARefusedRefreshWorksAgain(t *testing.T) {
	a, f := withFake(t)
	f.refuse = true
	expiredSignIn(t, "refresh-1")
	if _, _, err := a.fresh(context.Background(), ""); !errors.Is(err, ErrSignIn) {
		t.Fatalf("err %v", err)
	}
	expiredSignIn(t, "refresh-9") // as Finish writes it: a whole new entry
	f.refuse, f.refreshOut = false, Tokens{Access: "access-2", Refresh: "refresh-10", ExpiresIn: 3600}
	_, s, err := (&Auth{Cognito: f}).fresh(context.Background(), "")
	if err != nil || s.Access != "access-2" || s.Refused != "" {
		t.Fatalf("after the new sign-in: %+v, err %v", s, err)
	}
	if want := "refresh eu-west-1 client-9 refresh-9"; len(f.calls) != 2 || f.calls[1] != want {
		t.Fatalf("cognito calls %q, want a second: %s", f.calls, want)
	}
}

// A throttled refresh is not a refusal: nothing is recorded and the next
// call asks Cognito again.
func TestAThrottledRefreshIsAskedAgain(t *testing.T) {
	a, f := withFake(t)
	f.fail = &CognitoError{Type: "TooManyRequestsException", Message: "Rate exceeded", Status: 400}
	expiredSignIn(t, "refresh-1")
	if _, _, err := a.fresh(context.Background(), ""); err == nil || errors.Is(err, ErrSignIn) {
		t.Fatalf("throttled: err %v", err)
	}
	if stored := readSessions(t).Sessions["b.example"]; stored.Refused != "" {
		t.Fatalf("stored %+v", stored)
	}
	f.fail, f.refreshOut = nil, Tokens{Access: "access-2", Refresh: "refresh-2", ExpiresIn: 3600}
	_, s, err := (&Auth{Cognito: f}).fresh(context.Background(), "")
	if err != nil || s.Access != "access-2" || len(f.calls) != 2 {
		t.Fatalf("next: access %q, err %v, calls %q", s.Access, err, f.calls)
	}
}
