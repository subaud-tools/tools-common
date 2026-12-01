// Package billet is the store's way to a billet deployment: a person's
// sign-in (session.json in billet's config folder, one sign-in per
// deployment address, Cognito's emailed code, refreshed five minutes before
// the access token ends) and the signed call to the deployment's API, as
// the person or as a workspace machine.
//
// It links no AWS SDK, so billet's local binary can use it: a machine's
// SigV4 signer is in the rolesign package, passed to Machine.
package billet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

// DefaultRefreshBefore: a sign-in whose access token has less than this
// left gets new tokens before it is used, and so does each call of a
// long-lived client.
const DefaultRefreshBefore = 5 * time.Minute

// SignInLife is the app client's refresh token validity: how long a sign-in
// lasts on this machine.
const SignInLife = 30 * 24 * time.Hour

// SessionFile is session.json in billet's config folder: one sign-in per
// deployment address, and the address used when given none.
type SessionFile struct {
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
}

// SessionsPath is session.json's path.
func SessionsPath() string { return filepath.Join(tools.ConfigDir("billet"), "session.json") }

// LoadSessions reads session.json; a missing file is no sign-ins.
func LoadSessions() (SessionFile, error) {
	s := SessionFile{Sessions: map[string]Session{}}
	b, err := os.ReadFile(SessionsPath())
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("read %s: %w", SessionsPath(), err)
	}
	if s.Sessions == nil {
		s.Sessions = map[string]Session{}
	}
	return s, nil
}

// SaveSessions writes session.json, readable by this user alone.
func SaveSessions(s SessionFile) error {
	if err := tools.EnsureDir(tools.ConfigDir("billet")); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return tools.WriteFileAtomic(SessionsPath(), append(b, '\n'), 0o600)
}

// AddressKey is how an address is stored: without https:// or a trailing
// slash. An http:// address keeps its scheme (DeploymentURL allows only
// this machine's).
func AddressKey(address string) string {
	return strings.TrimSuffix(strings.TrimPrefix(address, "https://"), "/")
}

// DeploymentURL is the deployment's origin for a stored address: https, or
// plain http to this machine alone (a test server). The access token goes
// as a cookie, so any other http address is refused before a request leaves.
func DeploymentURL(key string) (string, error) {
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

// SignInAgain is the error given when there is no usable sign-in for
// address: what happened, then the command that fixes it.
func SignInAgain(what, address, email string) error {
	if email == "" {
		email = "<email>"
	}
	if address == "" {
		address = "<address>"
	}
	return tools.Exitf(1, "%s: run billet signin %s %s and type the code it emails", what, address, email)
}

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
