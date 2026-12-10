// Package billet is the store's way to a billet deployment: a person's
// sign-in (session.json in billet's config folder, one sign-in per
// deployment address, Cognito's emailed code, refreshed five minutes before
// the access token ends) and the signed call to the deployment's API, as
// the person or as a workspace machine.
//
// It links no AWS SDK, so billet's local binary can use it: a machine's
// calls are signed by the Signer given to Machine.
package billet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

// defaultRefreshBefore: a sign-in whose access token has less than this
// left gets new tokens before it is used, and so does each call of a
// long-lived client.
const defaultRefreshBefore = 5 * time.Minute

// signInLife is the app client's refresh token validity: how long a sign-in
// lasts on this machine.
const signInLife = 30 * 24 * time.Hour

// sessionFile is session.json in billet's config folder: one sign-in per
// deployment address, and the address used when given none.
type sessionFile struct {
	Default  string             `json:"default,omitempty"`
	Sessions map[string]Session `json:"sessions"`
}

// Session is one deployment's sign-in.
type Session struct {
	Email    string    `json:"email"`
	Region   string    `json:"region"`
	ClientID string    `json:"clientId"`
	Access   string    `json:"accessToken"`
	Refresh  string    `json:"refreshToken"`
	Expires  time.Time `json:"expires"` // the access token's
	Ends     time.Time `json:"ends"`    // the sign-in's: billet signin again after
	// Refused is Cognito's reason for refusing this entry's refresh token
	// ("RefreshTokenReuseException: Refresh token reuse detected"), kept so
	// the token is asked about once: only a new sign-in, which replaces the
	// entry, mends it. Empty for a sign-in in use.
	Refused string `json:"refused,omitempty"`
}

// sessionsPath is session.json's path.
func sessionsPath() string { return filepath.Join(tools.ConfigDir("billet"), "session.json") }

// loadSessions reads session.json; a missing file is no sign-ins.
func loadSessions() (sessionFile, error) {
	s := sessionFile{Sessions: map[string]Session{}}
	b, err := os.ReadFile(sessionsPath())
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("read %s: %w", sessionsPath(), err)
	}
	if s.Sessions == nil {
		s.Sessions = map[string]Session{}
	}
	return s, nil
}

// saveSessions writes session.json, readable by this user alone.
func saveSessions(s sessionFile) error {
	if err := tools.EnsureDir(tools.ConfigDir("billet")); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return tools.WriteFileAtomic(sessionsPath(), append(b, '\n'), 0o600)
}

// lockSessions holds session.json's lock file until the returned func is
// called. Every write of session.json takes it around its read and write,
// so none loses another's change (a default set, a rotated refresh token).
func lockSessions() (func(), error) {
	if err := tools.EnsureDir(tools.ConfigDir("billet")); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(sessionsPath()+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

// updateSessions reads session.json, lets fn change it and writes it, all
// under the lock. An error from fn writes nothing.
func updateSessions(fn func(*sessionFile) error) error {
	unlock, err := lockSessions()
	if err != nil {
		return err
	}
	defer unlock()
	all, err := loadSessions()
	if err != nil {
		return err
	}
	if err := fn(&all); err != nil {
		return err
	}
	return saveSessions(all)
}

// SignIn is one of this machine's sign-ins as session.json has it.
type SignIn struct {
	// Address is the deployment's address as stored: without https:// or
	// a trailing slash.
	Address string
	// Email is who signed in.
	Email string
	// Ends is when the sign-in ends; one that has passed is still listed.
	Ends time.Time
	// Default says the address is the one used when given none.
	Default bool
}

// SignIns is every sign-in in session.json, by address, as it is stored:
// nothing is refreshed and nothing is called.
func (a *Auth) SignIns() ([]SignIn, error) {
	all, err := loadSessions()
	if err != nil {
		return nil, err
	}
	out := make([]SignIn, 0, len(all.Sessions))
	for key, s := range all.Sessions {
		out = append(out, SignIn{Address: key, Email: s.Email, Ends: s.Ends, Default: key == all.Default})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out, nil
}

// SetDefault makes address the one used when given none. An address with
// no sign-in is refused, and session.json is left as it is.
func (a *Auth) SetDefault(address string) error {
	key := addressKey(address)
	return updateSessions(func(all *sessionFile) error {
		if _, ok := all.Sessions[key]; !ok {
			return tools.Exitf(1, "not signed in to %s", orUnknown(key))
		}
		all.Default = key
		return nil
	})
}

// addressKey is how an address is stored: without https:// or a trailing
// slash. An http:// address keeps its scheme (deploymentURL allows only
// this machine's).
func addressKey(address string) string {
	return strings.TrimSuffix(strings.TrimPrefix(address, "https://"), "/")
}

// deploymentURL is the deployment's origin for a stored address: https, or
// plain http to this machine alone (a test server). The access token goes
// as a cookie, so any other http address is refused before a request leaves.
func deploymentURL(key string) (string, error) {
	rest, plain := strings.CutPrefix(key, "http://")
	if !plain {
		return "https://" + key, nil
	}
	u, err := url.Parse(key)
	if err == nil && u.Host == rest {
		switch u.Hostname() {
		case "127.0.0.1", "::1", "localhost":
			return key, nil
		}
	}
	return "", tools.Exitf(1, "%s is plain http: billet sends your sign-in only over https (give the address without http://)", key)
}

// ErrSignIn matches (errors.Is) every error that says to sign in again: not
// signed in, a sign-in that has ended, a refused token refresh, or the
// API's 401 to a person. A server that can't be reached is not ErrSignIn.
var ErrSignIn = errors.New("sign in again")

// refusedSignIn is the error for a sign-in whose refresh token Cognito
// refused, with Cognito's reason.
func refusedSignIn(key string, s Session) error {
	return signInAgain("the sign-in to "+key+" was refused ("+s.Refused+")", key, s.Email)
}

// signInAgain is the error given when there is no usable sign-in for
// address: what happened, then the command that fixes it.
func signInAgain(what, address, email string) error {
	if email == "" {
		email = "<email>"
	}
	if address == "" {
		address = "<address>"
	}
	return signInError{tools.Exitf(1, "%s: run billet signin %s %s and type the code it emails", what, address, email)}
}

// signInError is billet's exit-1 message that matches ErrSignIn.
type signInError struct{ exit *tools.ExitError }

func (e signInError) Error() string        { return e.exit.Msg }
func (e signInError) Unwrap() error        { return e.exit }
func (e signInError) Is(target error) bool { return target == ErrSignIn }

func expiry(seconds int) time.Time {
	if seconds <= 0 {
		seconds = 3600
	}
	return time.Now().Add(time.Duration(seconds) * time.Second)
}

func orUnknown(address string) string {
	if address == "" {
		return "any billet deployment"
	}
	return address
}
