package toolkeys

// The billet vault: billet-agent's secrets socket on a workspace, the
// billet command on a laptop. Moved from creel (tackle internal/creel),
// unchanged in behaviour: the socket speaks HTTP on a unix socket and
// billet-agent tells who is asking by the connection's peer uid; `billet
// secret NAME` writes the value to a pipe, exit 2 not found, exit 3 signed
// out.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

const (
	// secretsSocketPath is billet-agent's secrets socket. Its existing is how
	// toolkeys knows it is on a billet workspace.
	secretsSocketPath = "/run/billet-secrets.sock" //nolint:gosec // G101: a socket path, not a credential
	// secretRoute takes GET ?name=NAME (and &person=LOGIN for the service
	// user) and answers 200 with the raw value, or 404 naming only the key.
	secretRoute = "/secret"
	// billetSecretSubcommand is `billet secret NAME` (stdout not a terminal:
	// the value; exit 2 not found, exit 3 signed out) and `billet secret set
	// NAME` (the value on stdin) and `billet secret remove NAME` (exit 2 not
	// there).
	billetSecretSubcommand = "secret"
	// maxSecret bounds a secret read from billet.
	maxSecret = 64 << 10
	// exitNotFound and exitSignedOut are billet secret's exit codes.
	exitNotFound  = 2
	exitSignedOut = 3
)

// secretsSocket is the socket path used; tests point it at a stand-in.
var secretsSocket = secretsSocketPath

// billetCommand is the billet CLI asked on a laptop; tests use PATH.
var billetCommand = "billet"

// billetSecretTimeout is how long `billet secret` may take (a token refresh
// with the network down must not hang the caller).
const billetSecretTimeout = 30 * time.Second

// errSignIn is billet signed out: never read as not set.
func errSignIn(name string) error {
	return fmt.Errorf("could not reach %s in your billet vault: billet is signed out; sign in to billet (billet login) and try again", name)
}

// unixClient is an HTTP client whose every request goes to the socket at path.
func unixClient(path string) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		},
	}}
}

// readVault reads name from billet-agent's secrets socket, for person when
// person isn't "". A 404 is not set. An error names only the key (and an
// HTTP status), never a body: a 200's body is the value.
func readVault(ctx context.Context, name, person string) (string, bool, error) {
	client := unixClient(secretsSocket)
	client.Timeout = 30 * time.Second
	q := url.Values{"name": {name}}
	if person != "" {
		q.Set("person", person)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://billet"+secretRoute+"?"+q.Encode(), nil)
	if err != nil {
		return "", false, fmt.Errorf("could not read %s from your billet vault", name)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("could not read %s from your billet vault: billet-agent's secrets socket did not answer", name)
	}
	b, rerr := io.ReadAll(io.LimitReader(resp.Body, maxSecret+1))
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", false, nil
	case resp.StatusCode != http.StatusOK:
		return "", false, fmt.Errorf("could not read %s from your billet vault: billet-agent answered %d", name, resp.StatusCode)
	case rerr != nil || len(b) > maxSecret:
		return "", false, fmt.Errorf("could not read %s from your billet vault", name)
	}
	return string(b), true, nil
}

// runBillet runs `billet secret args...` with stdin, stdout through a pipe
// and stderr discarded; argv holds only the subcommand and the name. An
// error names the key and billet's exit status, never its output.
func runBillet(ctx context.Context, name string, stdin io.Reader, args ...string) ([]byte, error) {
	bin, err := exec.LookPath(billetCommand)
	if err != nil {
		return nil, fmt.Errorf("could not reach %s in your billet vault: billet is not installed on this device, though it is joined to a billet workspace", name)
	}
	ctx, cancel := context.WithTimeout(ctx, billetSecretTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, append([]string{billetSecretSubcommand}, args...)...) //nolint:gosec // billet from PATH, with a validated name
	cmd.Stdin = stdin
	cmd.Stderr = io.Discard     // never read, never kept
	cmd.WaitDelay = time.Second // a stalled child's own children can't hold its pipe open
	out := &boundedWriter{max: maxSecret + 1, over: cancel}
	cmd.Stdout = out
	err = cmd.Run()
	var ee *exec.ExitError
	switch {
	case out.overflow:
		return nil, fmt.Errorf("could not read %s from billet: its answer is too long", name)
	case ctx.Err() != nil:
		return nil, fmt.Errorf("could not reach %s in billet: `billet secret` did not answer within %s", name, billetSecretTimeout)
	case errors.As(err, &ee) && ee.ExitCode() == exitSignedOut:
		return nil, errSignIn(name)
	case errors.As(err, &ee):
		return nil, &exitError{name: name, code: ee.ExitCode()}
	case err != nil:
		return nil, fmt.Errorf("could not reach %s in billet: `billet secret` did not run", name)
	}
	return out.buf.Bytes(), nil
}

// boundedWriter keeps at most max bytes; a write past that drops the rest,
// sets overflow and calls over (which kills the process), so an endless
// answer is never buffered.
type boundedWriter struct {
	buf      bytes.Buffer
	max      int
	overflow bool
	over     func()
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	if w.overflow {
		return 0, errTooLong
	}
	if w.buf.Len()+len(p) > w.max {
		w.overflow = true
		w.over()
		return 0, errTooLong
	}
	return w.buf.Write(p)
}

// errTooLong stops the copy from billet's stdout; it holds no output.
var errTooLong = errors.New("answer too long")

// exitError is `billet secret` exiting other than 0 or 3.
type exitError struct {
	name string
	code int
}

func (e *exitError) Error() string {
	return fmt.Sprintf("could not reach %s in billet: `billet secret` exited with status %d", e.name, e.code)
}

// billetSecret asks `billet secret NAME` on a laptop for the person's own
// secret: exit 2 is not set, exit 3 an error saying to sign in.
func billetSecret(ctx context.Context, name string) (string, bool, error) {
	out, err := runBillet(ctx, name, nil, name)
	var ee *exitError
	switch {
	case errors.As(err, &ee) && ee.code == exitNotFound:
		return "", false, nil
	case err != nil:
		return "", false, err
	case len(out) > maxSecret:
		return "", false, fmt.Errorf("could not read %s from billet: its answer is too long", name)
	}
	// A newline billet may print after the value is not part of it.
	return strings.TrimSuffix(string(out), "\n"), true, nil
}

// billetSecretSet saves value as the person's secret name with `billet
// secret set NAME`, the value on its standard input.
func billetSecretSet(ctx context.Context, name, value string) error {
	if len(value) > maxSecret {
		return fmt.Errorf("could not save %s: a secret is at most %d bytes", name, maxSecret)
	}
	if _, err := runBillet(ctx, name, bytes.NewReader([]byte(value)), "set", name); err != nil {
		return err
	}
	return nil
}

// billetSecretRemove deletes the person's secret name with `billet secret
// remove NAME`: exit 2 is not there, exit 3 an error saying to sign in.
func billetSecretRemove(ctx context.Context, name string) (bool, error) {
	_, err := runBillet(ctx, name, nil, "remove", name)
	var ee *exitError
	switch {
	case errors.As(err, &ee) && ee.code == exitNotFound:
		return false, nil
	case err != nil:
		return false, err
	}
	return true, nil
}
