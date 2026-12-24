package billet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

// Tokens are what a sign-in or refresh returns. Refresh is empty when
// Cognito issued no new refresh token.
type Tokens struct {
	Access    string
	Refresh   string
	ExpiresIn int // seconds
}

// Cognito is the user pool's sign-in calls a person's machine makes, with
// no AWS credentials: the app client is public.
type Cognito interface {
	// StartEmailOTP starts a sign-in that emails a code. It returns the
	// challenge's session and the username to answer it with.
	StartEmailOTP(ctx context.Context, region, clientID, email string) (sess, username string, err error)
	AnswerEmailOTP(ctx context.Context, region, clientID, username, sess, code string) (Tokens, error)
	Refresh(ctx context.Context, region, clientID, refreshToken string) (Tokens, error)
	Revoke(ctx context.Context, region, clientID, refreshToken string) error
}

// Auth is this machine's sign-ins to billet deployments, kept in
// session.json. Its zero value calls Cognito and the deployments over a
// 30-second HTTP client.
type Auth struct {
	// Cognito makes the sign-in calls; nil calls Cognito's JSON API over HTTP.
	Cognito Cognito
	// HTTP makes the calls to deployments and to Cognito; nil is a client
	// with a 30-second timeout.
	HTTP *http.Client
	// RefreshBefore is how much life an access token needs to be used as
	// it is; 0 is five minutes.
	RefreshBefore time.Duration
}

// refreshTimeout bounds a refresh, which its caller's context doesn't stop.
const refreshTimeout = 30 * time.Second

var defaultHTTP = &http.Client{Timeout: 30 * time.Second}

func (a *Auth) http() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return defaultHTTP
}

func (a *Auth) cognito() Cognito {
	if a.Cognito != nil {
		return a.Cognito
	}
	return cognitoHTTP{Client: a.http()}
}

func (a *Auth) refreshBefore() time.Duration {
	if a.RefreshBefore > 0 {
		return a.RefreshBefore
	}
	return defaultRefreshBefore
}

// PendingSignIn is a sign-in waiting for the code Cognito emailed.
type PendingSignIn struct {
	// Address is the deployment's address as stored: without https:// or
	// a trailing slash.
	Address string
	// Email is where the code went.
	Email string

	auth              *Auth
	region, clientID  string
	session, username string
}

// StartSignIn reads the deployment's sign-in settings and asks Cognito to
// email a code to email.
func (a *Auth) StartSignIn(ctx context.Context, address, email string) (*PendingSignIn, error) {
	key, email := addressKey(address), strings.TrimSpace(email)
	origin, err := deploymentURL(key)
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Region   string `json:"region"`
		ClientID string `json:"clientId"`
	}
	if err := a.getJSON(ctx, origin+"/api/auth/config", &cfg); err != nil {
		return nil, tools.Exitf(1, "could not read %s's sign-in settings: %v", key, err)
	}
	if cfg.Region == "" || cfg.ClientID == "" {
		return nil, tools.Exitf(1, "%s did not say which sign-in service it uses: is its billet up to date?", key)
	}
	sess, username, err := a.cognito().StartEmailOTP(ctx, cfg.Region, cfg.ClientID, email)
	if err != nil {
		return nil, tools.Exitf(1, "could not start the sign-in: %v", err)
	}
	return &PendingSignIn{Address: key, Email: email, auth: a, region: cfg.Region, clientID: cfg.ClientID,
		session: sess, username: username}, nil
}

// Finish answers the challenge with the emailed code, stores the sign-in
// for 30 days and makes its address the default.
func (p *PendingSignIn) Finish(ctx context.Context, code string) (Session, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return Session{}, tools.Exitf(1, "no code typed")
	}
	t, err := p.auth.cognito().AnswerEmailOTP(ctx, p.region, p.clientID, p.username, p.session, code)
	if err != nil || t.Access == "" || t.Refresh == "" {
		return Session{}, tools.Exitf(1, "the code was not accepted: %v", err)
	}
	s := Session{Email: p.Email, Region: p.region, ClientID: p.clientID,
		Access: t.Access, Refresh: t.Refresh, Expires: expiry(t.ExpiresIn), Ends: time.Now().Add(signInLife)}
	if err := updateSessions(func(all *sessionFile) error {
		all.Sessions[p.Address] = s
		all.Default = p.Address
		return nil
	}); err != nil {
		return Session{}, err
	}
	return s, nil
}

// SignOut ends the sign-in to address ("" is the default): it asks Cognito
// to revoke the refresh token and removes the entry whatever Cognito says.
// revoked says whether Cognito agreed.
func (a *Auth) SignOut(ctx context.Context, address string) (key string, revoked bool, err error) {
	all, err := loadSessions()
	if err != nil {
		return "", false, err
	}
	key = all.Default
	if address != "" {
		key = addressKey(address)
	}
	s, ok := all.Sessions[key]
	if !ok {
		return key, false, tools.Exitf(1, "not signed in to %s", orUnknown(key))
	}
	revokeErr := a.cognito().Revoke(ctx, s.Region, s.ClientID, s.Refresh)
	if err := updateSessions(func(all *sessionFile) error {
		delete(all.Sessions, key)
		if all.Default == key {
			all.Default = ""
		}
		return nil
	}); err != nil {
		return key, false, err
	}
	return key, revokeErr == nil, nil
}

// WhoAmI is the default sign-in and its address.
func (a *Auth) WhoAmI() (string, Session, error) {
	all, err := loadSessions()
	if err != nil {
		return "", Session{}, err
	}
	s, ok := all.Sessions[all.Default]
	if !ok {
		return all.Default, Session{}, signInAgain("not signed in to "+orUnknown(all.Default), all.Default, "")
	}
	return all.Default, s, nil
}

// fresh is the sign-in for address ("" is the default) with an access
// token good for at least refreshBefore: one with less left gets new tokens
// from Cognito (refresh), and the rotated refresh token is saved. A refresh
// Cognito refuses says to sign in again, naming Cognito's reason, and is
// recorded in session.json: every later call, from any process, says the
// same without calling Cognito, until a new sign-in replaces the entry. One
// that fails otherwise (throttled, unreachable) is an error that is not
// ErrSignIn, and is not recorded.
func (a *Auth) fresh(ctx context.Context, address string) (string, Session, error) {
	all, err := loadSessions()
	if err != nil {
		return "", Session{}, err
	}
	key := all.Default
	if address != "" {
		key = addressKey(address)
	}
	s, ok := all.Sessions[key]
	if !ok || s.Refresh == "" {
		return key, Session{}, signInAgain("not signed in to "+orUnknown(key), key, "")
	}
	if time.Until(s.Expires) >= a.refreshBefore() {
		return key, s, nil
	}
	if s.Refused != "" {
		return key, Session{}, refusedSignIn(key, s)
	}
	return a.refresh(ctx, key)
}

// refresh trades key's refresh token for new tokens, holding session.json's
// lock from its read to its write. billet's app client rotates refresh
// tokens: each refresh issues a new one and leaves only the newest usable,
// and a spent one used again revokes the sign-in. So only one process
// refreshes at a time, and one that waited on the lock uses the tokens the
// other stored rather than spending the refresh token a second time.
func (a *Auth) refresh(ctx context.Context, key string) (string, Session, error) {
	unlock, err := lockSessions()
	if err != nil {
		return key, Session{}, err
	}
	defer unlock()
	all, err := loadSessions()
	if err != nil {
		return key, Session{}, err
	}
	s, ok := all.Sessions[key]
	if !ok || s.Refresh == "" {
		return key, Session{}, signInAgain("not signed in to "+orUnknown(key), key, "")
	}
	if time.Until(s.Expires) >= a.refreshBefore() {
		return key, s, nil // refreshed by another while this one waited
	}
	if s.Refused != "" {
		return key, Session{}, refusedSignIn(key, s) // refused to another while this one waited
	}
	if !s.Ends.IsZero() && time.Now().After(s.Ends) {
		return key, Session{}, signInAgain("the sign-in to "+key+" has ended", key, s.Email)
	}
	if err := ctx.Err(); err != nil {
		return key, Session{}, err // the caller gave up while this one waited: nothing is spent
	}
	// Once asked, Cognito may have spent the refresh token whether or not the
	// answer is read. So a caller giving up (a closed page, a deadline) doesn't
	// stop the call: its answer is stored, or the next refresh would use the
	// spent token and end the sign-in.
	spend, done := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
	defer done()
	t, err := a.cognito().Refresh(spend, s.Region, s.ClientID, s.Refresh)
	if err == nil && t.Access == "" {
		err = &CognitoError{Type: "NoTokens", Message: "the refresh answered with no access token", Status: http.StatusBadRequest}
	}
	if err != nil {
		if refusedRefresh(err) {
			// Recorded so no process asks Cognito about this refresh token
			// again. A failed write changes nothing but that: the next call
			// asks once more.
			s.Refused = err.Error()
			all.Sessions[key] = s
			_ = saveSessions(all)
			return key, Session{}, refusedSignIn(key, s)
		}
		return key, Session{}, fmt.Errorf("refresh the sign-in to %s: %w", key, err)
	}
	s.Access, s.Expires = t.Access, expiry(t.ExpiresIn)
	if t.Refresh != "" {
		s.Refresh = t.Refresh
	}
	all.Sessions[key] = s
	if err := saveSessions(all); err != nil {
		return key, Session{}, err
	}
	return key, s, nil
}

// refusedRefresh says Cognito refused the refresh token itself (expired,
// revoked, reused): only a new sign-in mends it. A throttle, Cognito's own
// failure or a network error is not a refusal; the caller tries again.
func refusedRefresh(err error) bool {
	var ce *CognitoError
	if !errors.As(err, &ce) {
		return false
	}
	switch ce.Type {
	case "TooManyRequestsException", "LimitExceededException", "InternalErrorException":
		return false
	}
	return ce.Status >= 400 && ce.Status < 500
}

// getJSON reads a JSON answer from a deployment.
func (a *Auth) getJSON(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := a.http().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// CognitoError is Cognito's answer to a call it refused: its exception type
// (RefreshTokenReuseException, NotAuthorizedException, ...), its message and
// the HTTP status. A Cognito's Refresh returns one for a refusal: a 4xx that
// is not a throttle says to sign in again, and any other error is one the
// caller tries again after.
type CognitoError struct {
	Type    string
	Message string
	Status  int
}

func (e *CognitoError) Error() string { return e.Type + ": " + e.Message }

// cognitoHTTP calls Cognito's JSON API directly. The four calls a public
// app client makes take no AWS signature, so it needs no AWS SDK (billet's
// local binary links none).
type cognitoHTTP struct {
	// Client makes the calls; nil is a client with a 30-second timeout.
	Client *http.Client
	// Endpoint is the API's URL for a region; nil is Cognito's own.
	Endpoint func(region string) string
}

type authResult struct {
	AuthenticationResult *struct {
		AccessToken  string `json:"AccessToken"`
		RefreshToken string `json:"RefreshToken"`
		ExpiresIn    int    `json:"ExpiresIn"`
	} `json:"AuthenticationResult"`
	ChallengeName       string            `json:"ChallengeName"`
	ChallengeParameters map[string]string `json:"ChallengeParameters"`
	Session             string            `json:"Session"`
}

func (r authResult) tokens() (Tokens, error) {
	a := r.AuthenticationResult
	if a == nil || a.AccessToken == "" {
		return Tokens{}, fmt.Errorf("cognito answered with no tokens (challenge %q)", r.ChallengeName)
	}
	return Tokens{Access: a.AccessToken, Refresh: a.RefreshToken, ExpiresIn: a.ExpiresIn}, nil
}

// StartEmailOTP starts a USER_AUTH sign-in with an emailed code.
func (c cognitoHTTP) StartEmailOTP(ctx context.Context, region, clientID, email string) (string, string, error) {
	var r authResult
	err := c.call(ctx, region, "InitiateAuth", map[string]any{
		"AuthFlow": "USER_AUTH", "ClientId": clientID,
		"AuthParameters": map[string]string{"USERNAME": email, "PREFERRED_CHALLENGE": "EMAIL_OTP"},
	}, &r)
	if err != nil {
		return "", "", err
	}
	if r.ChallengeName != "EMAIL_OTP" {
		return "", "", fmt.Errorf("cognito asked for %q, not an emailed code", r.ChallengeName)
	}
	username := r.ChallengeParameters["USERNAME"]
	if username == "" {
		username = email
	}
	return r.Session, username, nil
}

// AnswerEmailOTP answers the challenge with the emailed code.
func (c cognitoHTTP) AnswerEmailOTP(ctx context.Context, region, clientID, username, sess, code string) (Tokens, error) {
	var r authResult
	if err := c.call(ctx, region, "RespondToAuthChallenge", map[string]any{
		"ChallengeName": "EMAIL_OTP", "ClientId": clientID, "Session": sess,
		"ChallengeResponses": map[string]string{"USERNAME": username, "EMAIL_OTP_CODE": code},
	}, &r); err != nil {
		return Tokens{}, err
	}
	return r.tokens()
}

// Refresh trades the refresh token for new tokens.
func (c cognitoHTTP) Refresh(ctx context.Context, region, clientID, refreshToken string) (Tokens, error) {
	var r authResult
	if err := c.call(ctx, region, "GetTokensFromRefreshToken", map[string]any{
		"ClientId": clientID, "RefreshToken": refreshToken,
	}, &r); err != nil {
		return Tokens{}, err
	}
	return r.tokens()
}

// Revoke revokes the refresh token and the access tokens it issued.
func (c cognitoHTTP) Revoke(ctx context.Context, region, clientID, refreshToken string) error {
	return c.call(ctx, region, "RevokeToken", map[string]any{"ClientId": clientID, "Token": refreshToken}, nil)
}

// call makes one Cognito API call; an error answer becomes its type and message.
func (c cognitoHTTP) call(ctx context.Context, region, target string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	url := "https://cognito-idp." + region + ".amazonaws.com/"
	if c.Endpoint != nil {
		url = c.Endpoint(region)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AWSCognitoIdentityProviderService."+target)
	client := c.Client
	if client == nil {
		client = defaultHTTP
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Type    string `json:"__type"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(b, &e)
		if i := strings.LastIndex(e.Type, "#"); i >= 0 {
			e.Type = e.Type[i+1:]
		}
		if e.Type == "" {
			e.Type = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return &CognitoError{Type: e.Type, Message: e.Message, Status: resp.StatusCode}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}
