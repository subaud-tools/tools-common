// Package tmuxenv is the family's one way of running tmux: Run against a
// socket named by path or by name, the $TMUX socket with symlinks resolved,
// the per-user socket folder, and the session queries and options muster,
// cast and hail each kept a copy of. Every call goes through Run, and Run
// through Exec, which tests replace.
package tmuxenv

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Exec builds the tmux command Run starts (name is "tmux"). Tests replace it
// to fake tmux or to record its argv.
var Exec = exec.CommandContext

// Run executes tmux against socket, trimming one trailing newline from its
// stdout. A socket with a "/" is a path (-S, as $TMUX gives it), any other is
// a server name under tmux's socket folder (-L), and "" is the ambient or
// default server (no flag). A failure is an *Error naming the command and
// carrying tmux's stderr; most callers use Query, which swallows it.
func Run(ctx context.Context, socket string, args ...string) (string, error) {
	full := args
	if socket != "" {
		full = append([]string{socketFlag(socket), socket}, args...)
	}
	out, err := Exec(ctx, "tmux", full...).Output()
	if err != nil {
		e := &Error{Args: full, Err: err}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			e.Stderr = string(ee.Stderr)
		}
		err = e
	}
	return strings.TrimSuffix(string(out), "\n"), err
}

// Error is a tmux command that failed: its argv (after "tmux"), what tmux
// printed on stderr, and the exec error it unwraps to.
type Error struct {
	Args   []string
	Stderr string
	Err    error
}

// Error reads "tmux <args>: <tmux's stderr>", or the exit status when tmux
// printed nothing.
func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = e.Err.Error()
	}
	return "tmux " + strings.Join(e.Args, " ") + ": " + msg
}

func (e *Error) Unwrap() error { return e.Err }

// socketFlag is the tmux flag that names socket: -S for a full path, -L for
// a server name under tmux's socket folder.
func socketFlag(socket string) string {
	if strings.Contains(socket, "/") {
		return "-S"
	}
	return "-L"
}

// Query runs `display-message -p -t <target> <format>` on socket and returns
// the value, or "" on any failure (dead socket, missing session, no tmux) and
// for an empty socket or target.
func Query(ctx context.Context, socket, target, format string) string {
	if socket == "" || target == "" {
		return ""
	}
	out, err := Run(ctx, socket, "display-message", "-p", "-t", target, format)
	if err != nil {
		return ""
	}
	return out
}

// SocketFromEnv returns the tmux socket path from $TMUX
// ("<socket>,<pid>,<idx>"), symlinks resolved, or "" outside tmux.
func SocketFromEnv() string {
	return SocketFrom(os.Getenv("TMUX"))
}

// SocketFrom is the tmux socket path a $TMUX value names, symlinks
// resolved, or "" for an empty value: SocketFromEnv for a session's $TMUX
// given instead of read from this process.
func SocketFrom(tmux string) string {
	if tmux == "" {
		return ""
	}
	p, _, _ := strings.Cut(tmux, ",")
	return CanonicalSocketPath(p)
}

// CanonicalSocketPath resolves symlinks in a tmux socket path (macOS's /tmp
// is /private/tmp) so every path to one socket reads as the same string. A
// path that can't be resolved (not there yet, permission denied) is returned
// unchanged: an unresolved value beats none.
func CanonicalSocketPath(p string) string {
	if p == "" {
		return p
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// SocketDir is the folder holding uid's tmux server sockets:
// $TMUX_TMPDIR/tmux-<uid> when TMUX_TMPDIR is set, else /tmp/tmux-<uid>,
// tmux's own rule.
func SocketDir(uid int) string {
	d := os.Getenv("TMUX_TMPDIR")
	if d == "" {
		d = "/tmp"
	}
	return filepath.Join(d, "tmux-"+strconv.Itoa(uid))
}

// LabelOption is the tmux session option holding a session's work label:
// $MUSTER_LABEL_OPTION, else "@claude_task".
func LabelOption() string {
	if v := os.Getenv("MUSTER_LABEL_OPTION"); v != "" {
		return v
	}
	return "@claude_task"
}

// SessionLabel reads the label option and its manual flag for target (a pane
// or session) on socket. manual is true only when <option>_manual is "1".
// The flag comes first and the value is cut once, so a label may hold a ":";
// tmux 3.4 and 3.5a print a control byte as text, so none can separate them.
func SessionLabel(ctx context.Context, socket, target string) (label string, manual bool) {
	opt := LabelOption()
	raw := Query(ctx, socket, target, "#{"+opt+"_manual}:#{"+opt+"}")
	flag, label, _ := strings.Cut(raw, ":")
	return label, flag == "1"
}

// CurrentSessionName is the ambient session's name (no socket or target, so
// tmux goes by $TMUX), or "" when tmux can't say.
func CurrentSessionName(ctx context.Context) string {
	out, err := Run(ctx, "", "display-message", "-p", "#{session_name}")
	if err != nil {
		return ""
	}
	return out
}

// CurrentSessionOption reads a tmux user option's raw value for the ambient
// session (by $TMUX, as in a hook or shell started from a pane), or "" when
// tmux isn't reachable or the option is unset.
func CurrentSessionOption(ctx context.Context, name string) string {
	out, err := Run(ctx, "", "show-options", "-qv", name)
	if err != nil {
		return ""
	}
	return out
}

// SessionOption reads a tmux user option's raw value for target on socket,
// the counterpart of CurrentSessionOption for a process whose $TMUX is gone.
func SessionOption(ctx context.Context, socket, target, name string) string {
	return Query(ctx, socket, target, "#{"+name+"}")
}

// SetSessionOption sets a tmux user option on the ambient session.
func SetSessionOption(ctx context.Context, name, value string) error {
	_, err := Run(ctx, "", "set-option", name, value)
	return err
}

// UnsetSessionOption unsets a tmux user option on the ambient session.
func UnsetSessionOption(ctx context.Context, name string) error {
	_, err := Run(ctx, "", "set-option", "-u", name)
	return err
}

// SetSessionOptionOn sets a tmux user option on target on socket, the
// counterpart of SetSessionOption for a process whose $TMUX is gone.
func SetSessionOptionOn(ctx context.Context, socket, target, name, value string) error {
	_, err := Run(ctx, socket, "set-option", "-t", target, name, value)
	return err
}

// IsSessionAlive reports whether the session sessionID on socket is still
// there as the same incarnation. tmux reuses session IDs across server
// restarts, so the session's #{session_created} must equal created; created
// 0 can prove no incarnation and never reads alive.
func IsSessionAlive(ctx context.Context, socket, sessionID string, created int64) bool {
	if socket == "" || sessionID == "" || created == 0 {
		return false
	}
	out := Query(ctx, socket, sessionID, "#{session_created}")
	if out == "" {
		return false // session gone (or tmux unreachable): dead either way
	}
	return out == strconv.FormatInt(created, 10)
}

// SessionAttached reports whether at least one tmux client is attached to
// sessionID on socket. A failed query (dead session, no socket) reads as not
// attached.
func SessionAttached(ctx context.Context, socket, sessionID string) bool {
	out := Query(ctx, socket, sessionID, "#{session_attached}")
	return out != "" && out != "0"
}

// PaneAlive reports whether target's pane on socket is running. An absent
// server, socket or target, or a dead pane, is not alive and no error; any
// other failure is an error, since it is no evidence the pane ended.
func PaneAlive(ctx context.Context, socket, target string) (bool, error) {
	if target == "" {
		return false, nil
	}
	out, err := Run(ctx, socket, "display-message", "-p", "-t", target, "#{pane_dead}")
	if err != nil {
		stderr := stderrOf(err)
		if IsNoServer(err) || strings.Contains(stderr, "can't find") || strings.Contains(stderr, "no such") {
			return false, nil
		}
		return false, err
	}
	for _, dead := range strings.Split(out, "\n") {
		if dead == "0" {
			return true, nil
		}
	}
	return false, nil
}

// IsNoServer reports whether err is tmux saying its server is not running or
// its socket does not exist: "no server running on <socket>" or
// "error connecting to <socket> (No such file or directory)".
func IsNoServer(err error) bool {
	stderr := stderrOf(err)
	if strings.Contains(stderr, "no server running on ") {
		return true
	}
	return strings.Contains(stderr, "error connecting to ") &&
		strings.Contains(stderr, "(No such file or directory)")
}

// stderrOf is what tmux printed on stderr for a failed Run, or "".
func stderrOf(err error) string {
	var te *Error
	if errors.As(err, &te) {
		return te.Stderr
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(ee.Stderr)
	}
	return ""
}
