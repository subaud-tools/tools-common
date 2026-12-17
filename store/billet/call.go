package billet

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

// Signer signs one request a machine makes, given the hex SHA-256 of its
// body.
type Signer func(ctx context.Context, req *http.Request, payloadHash string) error

// Client makes signed calls to a billet deployment's API, as a signed-in
// person (Auth.Person) or as a workspace machine (Machine). Every request
// carries X-Billet; one with a body carries its SHA-256 as
// x-amz-content-sha256 (CloudFront signs each request to the API's function
// with it) and a JSON content type. A Client is safe to share between
// goroutines.
type Client struct {
	http   *http.Client
	origin string // a machine's; a person's comes from their address

	// A person's: the sign-in, refreshed when near its end. mu guards
	// address and session, so calls from several goroutines refresh once.
	auth    *Auth
	mu      sync.Mutex
	address string
	session Session

	// A machine's.
	sign Signer
}

// Person is a client that calls the deployment at address ("" is the
// default) as the person signed in to it, with the access token as the
// billet_at cookie (the API reads it there; CloudFront overwrites any
// Authorization header with its own signature). An access token near its
// end is refreshed now and before each later call.
func (a *Auth) Person(ctx context.Context, address string) (*Client, error) {
	key, s, err := a.fresh(ctx, address)
	if err != nil {
		return nil, err
	}
	return &Client{http: a.http(), auth: a, address: key, session: s}, nil
}

// Machine is a client that calls the API at origin (the function URL a
// workspace machine is given) signed by sign; with sign nil every Call is
// an error. hc nil is a client with a
// 30-second timeout.
func Machine(origin string, sign Signer, hc *http.Client) *Client {
	if hc == nil {
		hc = defaultHTTP
	}
	return &Client{http: hc, origin: strings.TrimSuffix(origin, "/"), sign: sign}
}

// Address is the person's deployment address (as stored), or the
// machine's origin.
func (c *Client) Address() string {
	if c.auth != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.address
	}
	return c.origin
}

// person is the sign-in to call with, refreshed first when its access
// token has less than refreshBefore left.
func (c *Client) person(ctx context.Context) (string, Session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Until(c.session.Expires) < c.auth.refreshBefore() {
		key, s, err := c.auth.fresh(ctx, c.address)
		if err != nil {
			return "", Session{}, err
		}
		c.address, c.session = key, s
	}
	return c.address, c.session, nil
}

// maxAnswer is the most of an answer Call reads: a longer one is an error.
const maxAnswer = 8 << 20

// Call sends one request and returns the API's JSON answer; body nil sends
// no body. An answer over 8 MiB is an error. A refusal is an error carrying
// the API's own text: a busy refusal is a *BusyRefusal with its reasons, a
// person's 401 says to sign in again, and any other is a *Refusal with its
// status.
func (c *Client) Call(ctx context.Context, method, path string, body any) ([]byte, error) {
	return c.call(ctx, method, path, body, false)
}

// call is Call; pinned, it calls only an https origin (plain http only on
// this computer) and follows no redirect: a redirect answers as a refusal.
func (c *Client) call(ctx context.Context, method, path string, body any, pinned bool) ([]byte, error) {
	var address string
	var session Session
	if c.auth != nil {
		a, s, err := c.person(ctx)
		if err != nil {
			return nil, err
		}
		address, session = a, s
	}
	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = b
	}
	origin := c.origin
	if c.auth != nil {
		o, err := deploymentURL(address)
		if err != nil {
			return nil, err
		}
		origin = o
	}
	hc := c.http
	if pinned {
		if err := pinnedOrigin(origin); err != nil {
			return nil, err
		}
		noRedirect := *hc
		noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		hc = &noRedirect
	}
	req, err := http.NewRequestWithContext(ctx, method, origin+path, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Billet", "1")
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("x-amz-content-sha256", hash)
		req.Header.Set("Content-Type", "application/json")
	}
	if c.auth != nil {
		// A JWT is cookie-safe as it is (base64url and dots).
		req.Header.Set("Cookie", "billet_at="+session.Access)
	} else if c.sign == nil {
		return nil, fmt.Errorf("sign the request to %s: no signer", c.origin)
	} else if err := c.sign(ctx, req, hash); err != nil {
		return nil, fmt.Errorf("sign the request to %s: %w", c.origin, err)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, tools.Exitf(1, "could not reach %s: %v", c.Address(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return nil, err
	}
	if len(answer) > maxAnswer {
		return nil, fmt.Errorf("%s %s: the answer is over 8 MiB", method, path)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return answer, nil
	}
	var refused struct {
		Error   string   `json:"error"`
		Busy    bool     `json:"busy"`
		Reasons []string `json:"reasons"`
	}
	_ = json.Unmarshal(answer, &refused)
	if refused.Busy && refused.Error != "" {
		return nil, &BusyRefusal{Msg: refused.Error, Reasons: refused.Reasons}
	}
	if refused.Error == "" {
		refused.Error = fmt.Sprintf("%s %s: HTTP %d", method, path, resp.StatusCode)
	}
	if resp.StatusCode == http.StatusUnauthorized && c.auth != nil {
		return nil, signInAgain(refused.Error, address, session.Email)
	}
	return nil, &Refusal{Status: resp.StatusCode, exit: tools.Exitf(1, "%s", refused.Error), body: answer}
}

// pinnedOrigin refuses an origin that is not https, or plain http on this
// computer, as deploymentURL does for a person's.
func pinnedOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err == nil && u.Host != "" {
		switch u.Scheme {
		case "https":
			return nil
		case "http":
			switch u.Hostname() {
			case "127.0.0.1", "::1", "localhost":
				return nil
			}
		}
	}
	return tools.Exitf(1, "%s is not an https address: a billet's key is read only over https", origin)
}

// Refusal is the API refusing a request with Status, other than a person's
// 401 or a busy refusal: it exits 1 with the API's text, as its
// *tools.ExitError.
type Refusal struct {
	Status int
	exit   *tools.ExitError
	body   []byte // the answer, which the store backend reads a wire.Error from
}

func (e *Refusal) Error() string { return e.exit.Msg }

// Unwrap is the *tools.ExitError the refusal exits with.
func (e *Refusal) Unwrap() error { return e.exit }

// BusyRefusal is the API refusing to stop or replace a machine whose
// agents are working, with diazo's reasons.
type BusyRefusal struct {
	Msg     string
	Reasons []string
}

func (e *BusyRefusal) Error() string { return e.Msg }
