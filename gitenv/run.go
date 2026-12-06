package gitenv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// waitDelay is how long a git killed with its context may hold its output
// open before Wait gives up on it.
const waitDelay = 2 * time.Second

// Options is how Run starts git.
type Options struct {
	// Env is git's whole environment, as given; nil is os.Environ(). Pass
	// Clean or CleanAll of it to drop what points git elsewhere.
	Env []string
	// Stdin is git's input; nil is none.
	Stdin io.Reader
}

// Error is a failed git command: its arguments, its stderr and its exit
// code (-1 when it didn't run or was killed). Err is the error the command
// returned.
type Error struct {
	Args   []string
	Stderr string
	Code   int
	Err    error
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: exit %d: %s", strings.Join(e.Args, " "), e.Code, strings.TrimSpace(e.Stderr))
}

// Unwrap is the error the command returned.
func (e *Error) Unwrap() error { return e.Err }

// Run runs git with args in dir and returns its stdout with only the
// trailing newlines trimmed (on failure too), or an *Error. On Unix git runs
// in a process group of its own: when ctx ends the whole group is killed,
// ssh and any child it started with it, and Wait stops waiting on output a
// child still holds after two seconds, so a hung ssh under git ls-remote or
// git fetch never outlives its context.
func Run(ctx context.Context, dir string, opts Options, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // G204: git, with the caller's arguments
	cmd.Dir = dir
	cmd.Env = opts.Env
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Stdin = opts.Stdin
	ownGroup(cmd)
	cmd.WaitDelay = waitDelay
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	out := strings.TrimRight(stdout.String(), "\n")
	if err != nil {
		code := -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		return out, &Error{Args: args, Stderr: stderr.String(), Code: code, Err: err}
	}
	return out, nil
}
