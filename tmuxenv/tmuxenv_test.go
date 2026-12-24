package tmuxenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// withRun fakes tmux through the Exec seam: fn gets tmux's argv (the socket
// flag included) and answers with stdout, or an error whose text becomes
// tmux's stderr and exit status 1.
func withRun(t *testing.T, fn func(args ...string) (string, error)) {
	t.Helper()
	prev := Exec
	Exec = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		out, err := fn(args...)
		if err != nil {
			return exec.CommandContext(ctx, "sh", "-c", `printf '%s' "$1" >&2; exit 1`, "sh", err.Error())
		}
		return exec.CommandContext(ctx, "sh", "-c", `printf '%s' "$1"`, "sh", out)
	}
	t.Cleanup(func() { Exec = prev })
}

// record fakes tmux answering out to every call and returns the argv of each.
func record(t *testing.T, out string) *[][]string {
	t.Helper()
	var calls [][]string
	withRun(t, func(args ...string) (string, error) {
		calls = append(calls, append([]string(nil), args...))
		return out, nil
	})
	return &calls
}

var ctx = context.Background()

func TestRunNamesTheSocketByPathOrByName(t *testing.T) {
	calls := record(t, "")
	_, _ = Run(ctx, "/tmp/tmux-1/cast-x", "list-sessions")
	_, _ = Run(ctx, "cast-x", "list-sessions")
	_, _ = Run(ctx, "", "list-sessions")
	want := [][]string{
		{"-S", "/tmp/tmux-1/cast-x", "list-sessions"},
		{"-L", "cast-x", "list-sessions"},
		{"list-sessions"},
	}
	if !reflect.DeepEqual(*calls, want) {
		t.Fatalf("argv = %q, want %q", *calls, want)
	}
}

func TestRunTrimsOneTrailingNewline(t *testing.T) {
	withRun(t, func(_ ...string) (string, error) { return "a\nb\n\n", nil })
	got, err := Run(ctx, "", "list-sessions")
	if err != nil || got != "a\nb\n" {
		t.Fatalf("Run = %q, %v; want %q", got, err, "a\nb\n")
	}
}

func TestRunErrorNamesCommandAndTmuxMessage(t *testing.T) {
	orig := Exec
	t.Cleanup(func() { Exec = orig })
	Exec = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return orig(ctx, "sh", "-c", "echo 'no current client' >&2; exit 1")
	}
	_, err := Run(ctx, "", "switch-client", "-t", "=a/b")
	if err == nil {
		t.Fatal("want an error")
	}
	if want := "tmux switch-client -t =a/b: no current client"; err.Error() != want {
		t.Fatalf("got %q, want %q", err, want)
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("errors.As does not find the exit error in %v", err)
	}
	var te *Error
	if !errors.As(err, &te) || te.Stderr != "no current client\n" {
		t.Fatalf("errors.As does not find the tmux error with its stderr in %#v", err)
	}
}

func TestRunErrorFallsBackToExitStatus(t *testing.T) {
	orig := Exec
	t.Cleanup(func() { Exec = orig })
	Exec = func(ctx context.Context, _ string, _ ...string) *exec.Cmd { return orig(ctx, "sh", "-c", "exit 1") }
	_, err := Run(ctx, "", "has-session", "-t", "=x")
	if err == nil || err.Error() != "tmux has-session -t =x: exit status 1" {
		t.Fatalf("got %v", err)
	}
}

func TestQueryEmptyOnBadSocket(t *testing.T) {
	// A socket that cannot exist yields "" (degradation), never a panic.
	if got := Query(ctx, "/nonexistent/cast-nope", "=nope", "#{session_name}"); got != "" {
		t.Fatalf("want empty, got %q", got)
	}
}

func TestSocketFromEnvResolvesSymlinks(t *testing.T) {
	home := t.TempDir()
	if r, err := filepath.EvalSymlinks(home); err == nil {
		home = r
	}
	realDir := filepath.Join(home, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "link")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(link, "default")
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX", sock+",123,0")
	if want := filepath.Join(realDir, "default"); SocketFromEnv() != want {
		t.Fatalf("SocketFromEnv = %q, want canonical %q", SocketFromEnv(), want)
	}
	// A path that can't be resolved is kept as it is.
	t.Setenv("TMUX", "/nonexistent/s,1,0")
	if got := SocketFromEnv(); got != "/nonexistent/s" {
		t.Fatalf("SocketFromEnv = %q, want the unresolved path", got)
	}
	t.Setenv("TMUX", "")
	if got := SocketFromEnv(); got != "" {
		t.Fatalf("SocketFromEnv outside tmux = %q, want empty", got)
	}
}

func TestSocketDirHonoursTmuxTmpdir(t *testing.T) {
	t.Setenv("TMUX_TMPDIR", "/var/t")
	if got := SocketDir(501); got != "/var/t/tmux-501" {
		t.Fatalf("SocketDir = %q", got)
	}
	t.Setenv("TMUX_TMPDIR", "")
	if got := SocketDir(0); got != "/tmp/tmux-0" {
		t.Fatalf("SocketDir = %q", got)
	}
}

func TestLabelOption(t *testing.T) {
	t.Setenv("MUSTER_LABEL_OPTION", "")
	if got := LabelOption(); got != "@claude_task" {
		t.Fatalf("LabelOption = %q", got)
	}
	t.Setenv("MUSTER_LABEL_OPTION", "@work")
	if got := LabelOption(); got != "@work" {
		t.Fatalf("LabelOption = %q", got)
	}
}

func TestIsSessionAlive(t *testing.T) {
	withRun(t, func(_ ...string) (string, error) { return "1784000000", nil })
	if !IsSessionAlive(ctx, "/s", "$1", 1784000000) {
		t.Fatal("want alive when the session exists and its creation time matches")
	}
	// created=0 (legacy row) never reads alive, even though the session
	// exists: an unprovable incarnation can't attribute a live session.
	if IsSessionAlive(ctx, "/s", "$1", 0) {
		t.Fatal("want dead on created=0: an unprovable incarnation must never read alive")
	}
	if IsSessionAlive(ctx, "/s", "$1", 1770000000) {
		t.Fatal("want dead on a creation-time mismatch: same session ID, but a new server incarnation recycled it")
	}
	withRun(t, func(_ ...string) (string, error) { return "", fmt.Errorf("no such session") })
	if IsSessionAlive(ctx, "/s", "$1", 0) || IsSessionAlive(ctx, "/s", "$1", 1784000000) {
		t.Fatal("want dead when the session is gone, whatever the recorded creation time")
	}
	if IsSessionAlive(ctx, "", "$1", 0) || IsSessionAlive(ctx, "/s", "", 0) {
		t.Fatal("empty socket/session must be dead")
	}
}

func TestSessionLabelManualVsAuto(t *testing.T) {
	withRun(t, func(_ ...string) (string, error) { return "1:frontend", nil })
	if l, m := SessionLabel(ctx, "/s", "$1"); l != "frontend" || !m {
		t.Fatalf("manual: got (%q,%v)", l, m)
	}
	withRun(t, func(_ ...string) (string, error) { return ":some auto topic", nil })
	if l, m := SessionLabel(ctx, "/s", "$1"); l != "some auto topic" || m {
		t.Fatalf("auto: got (%q,%v)", l, m)
	}
}

// tmux 3.4 and 3.5a print a control byte in a format as text (\037), so the
// label and its flag are told apart on the tmux that is installed, for labels
// holding the separator itself too.
func TestSessionLabelOnRealTmux(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	dir, err := os.MkdirTemp("", "tmuxenv-label-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	sock := filepath.Join(dir, "s")
	defer func() { _, _ = Run(ctx, sock, "kill-server") }()
	target, err := Run(ctx, sock, "new-session", "-d", "-P", "-F", "#{session_id}", "-c", dir, "sleep", "60")
	if err != nil {
		t.Fatal(err)
	}
	if l, m := SessionLabel(ctx, sock, target); l != "" || m {
		t.Errorf("no label: got (%q,%v)", l, m)
	}
	for _, label := range []string{"api", "1:api: v2", `a\037b`} {
		for flag, manual := range map[string]bool{"1": true, "": false} {
			for name, v := range map[string]string{LabelOption(): label, LabelOption() + "_manual": flag} {
				if _, err := Run(ctx, sock, "set-option", "-t", target, name, v); err != nil {
					t.Fatal(err)
				}
			}
			if l, m := SessionLabel(ctx, sock, target); l != label || m != manual {
				t.Errorf("label %q flag %q: got (%q,%v)", label, flag, l, m)
			}
		}
	}
}

func TestSessionAttached(t *testing.T) {
	withRun(t, func(_ ...string) (string, error) { return "1", nil })
	if !SessionAttached(ctx, "/s", "$1") {
		t.Fatal("want attached when #{session_attached} reports 1")
	}
	withRun(t, func(_ ...string) (string, error) { return "2", nil })
	if !SessionAttached(ctx, "/s", "$1") {
		t.Fatal("want attached when #{session_attached} reports 2 (multiple clients)")
	}
	withRun(t, func(_ ...string) (string, error) { return "0", nil })
	if SessionAttached(ctx, "/s", "$1") {
		t.Fatal("want not-attached when #{session_attached} reports 0")
	}
	withRun(t, func(_ ...string) (string, error) { return "", fmt.Errorf("no such session") })
	if SessionAttached(ctx, "/s", "$1") {
		t.Fatal("want not-attached when the query fails (e.g. dead session)")
	}
	if SessionAttached(ctx, "", "$1") || SessionAttached(ctx, "/s", "") {
		t.Fatal("empty socket/session must never report attached")
	}
}

func TestCurrentSessionNameAsksTheAmbientSession(t *testing.T) {
	calls := record(t, "work")
	if got := CurrentSessionName(ctx); got != "work" {
		t.Fatalf("CurrentSessionName = %q", got)
	}
	want := [][]string{{"display-message", "-p", "#{session_name}"}}
	if !reflect.DeepEqual(*calls, want) {
		t.Fatalf("argv = %q, want %q", *calls, want)
	}
	withRun(t, func(_ ...string) (string, error) { return "", fmt.Errorf("no server running") })
	if got := CurrentSessionName(ctx); got != "" {
		t.Fatalf("CurrentSessionName on failure = %q, want empty", got)
	}
}

func TestSessionOptionsGetSetUnset(t *testing.T) {
	calls := record(t, "v")
	if got := CurrentSessionOption(ctx, "@muster_inbox"); got != "v" {
		t.Fatalf("CurrentSessionOption = %q", got)
	}
	if got := SessionOption(ctx, "/tmp/cast-x", "$3", "@muster_inbox"); got != "v" {
		t.Fatalf("SessionOption = %q", got)
	}
	if err := SetSessionOption(ctx, "@claude_task", "a"); err != nil {
		t.Fatal(err)
	}
	if err := UnsetSessionOption(ctx, "@claude_task"); err != nil {
		t.Fatal(err)
	}
	if err := SetSessionOptionOn(ctx, "/tmp/cast-x", "$3", "@claude_task", "nfl-3"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"show-options", "-qv", "@muster_inbox"},
		{"-S", "/tmp/cast-x", "display-message", "-p", "-t", "$3", "#{@muster_inbox}"},
		{"set-option", "@claude_task", "a"},
		{"set-option", "-u", "@claude_task"},
		{"-S", "/tmp/cast-x", "set-option", "-t", "$3", "@claude_task", "nfl-3"},
	}
	if !reflect.DeepEqual(*calls, want) {
		t.Fatalf("argv = %q\nwant %q", *calls, want)
	}
}

func TestPaneAliveClassifiesFailures(t *testing.T) {
	for _, tc := range []struct {
		stderr string
		ended  bool
	}{
		{"no server running on /private/tmp/tmux-501/hail", true},
		{"error connecting to /private/tmp/tmux-501/hail (No such file or directory)", true},
		{"can't find pane: %9", true},
		{"no such session: x", true},
		{"some other tmux failure", false},
	} {
		withRun(t, func(_ ...string) (string, error) { return "", errors.New(tc.stderr) })
		live, err := PaneAlive(ctx, "/s", "x:1")
		if live {
			t.Errorf("%q: live, want not live", tc.stderr)
		}
		if tc.ended != (err == nil) {
			t.Errorf("%q: err = %v, want ended=%v", tc.stderr, err, tc.ended)
		}
	}
	withRun(t, func(_ ...string) (string, error) { return "", errors.New("no server running on /s") })
	_, err := Run(ctx, "/s", "list-windows")
	if !IsNoServer(err) {
		t.Fatalf("IsNoServer(%v) = false", err)
	}
	if live, err := PaneAlive(ctx, "/s", ""); live || err != nil {
		t.Fatalf("empty target: live=%v err=%v", live, err)
	}
}

func TestPaneAlive(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	dir, err := os.MkdirTemp("", "tmuxenv-pane-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	sock := filepath.Join(dir, "s")
	defer func() { _, _ = Run(ctx, sock, "kill-server") }()
	target, err := Run(ctx, sock, "new-session", "-d", "-P", "-F", "#{session_name}:#{window_index}", "-s", "demo", "-c", dir, "sleep", "60")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(ctx, sock, "set-option", "-w", "-t", target, "remain-on-exit", "on"); err != nil {
		t.Fatal(err)
	}
	if live, err := PaneAlive(ctx, sock, target); err != nil || !live {
		t.Fatalf("live=%v err=%v", live, err)
	}
	if live, err := PaneAlive(ctx, sock, "missing:99"); err != nil || live {
		t.Fatalf("missing: live=%v err=%v", live, err)
	}
	if _, err := Run(ctx, sock, "respawn-pane", "-k", "-t", target, "true"); err != nil {
		t.Fatal(err)
	}
	if live, err := PaneAlive(ctx, filepath.Join(dir, "none"), target); err != nil || live {
		t.Fatalf("no server: live=%v err=%v", live, err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		live, err := PaneAlive(ctx, sock, target)
		if err != nil {
			t.Fatal(err)
		}
		if !live {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("dead pane still alive")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
