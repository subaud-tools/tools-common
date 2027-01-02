package testenv_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/testenv"
)

// childEnv marks the test binary run as the child of TestMainMovesTheLiveAddresses.
const childEnv = "TESTENV_TEST_CHILD"

// TestMainChild is the child's side: it prints what Main left it, and starts a
// tmux server when asked. It does nothing in a normal run.
func TestMainChild(t *testing.T) {
	if os.Getenv(childEnv) == "" {
		t.Skip("run by TestMainMovesTheLiveAddresses")
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "HOME", "TMUX_TMPDIR", "CARGO_HOME", "MUSTER_NO_AUTOSPAWN", "GOCACHE"} {
		v, ok := os.LookupEnv(k)
		fmt.Printf("%s=%v:%s\n", k, ok, v)
	}
	// Only whether these are set: a value could be a live one.
	for _, k := range []string{"GIT_DIR", "DIAZO_HOME", "SUBAUD_TOKEN", "CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR"} {
		_, ok := os.LookupEnv(k)
		fmt.Printf("%s=%v:set\n", k, ok)
	}
	if os.Getenv(childEnv) == "tmux" {
		if err := exec.Command("tmux", "new-session", "-d", "-s", "child").Run(); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("tmux", "display-message", "-p", "-t", "child", "#{pid}").Output()
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("TMUXPID=true:%s\n", strings.TrimSpace(string(out)))
	}
}

// runChild runs this test binary's TestMainChild in a process of its own, so
// Main's changes to the environment stay out of this one.
func runChild(t *testing.T, mode string, extra ...string) map[string]string {
	t.Helper()
	return runChildFrom(t, os.Environ(), mode, extra...)
}

// runChildFrom is runChild with base as the child's environment.
func runChildFrom(t *testing.T, base []string, mode string, extra ...string) map[string]string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestMainChild$", "-test.v")
	cmd.Env = append(append([]string{}, base...), childEnv+"="+mode)
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		var said []string // its output less the variables
		for _, l := range strings.Split(string(out), "\n") {
			if !strings.Contains(l, "=true:") && !strings.Contains(l, "=false:") {
				said = append(said, l)
			}
		}
		t.Fatalf("child: %v\n%s", err, strings.Join(said, "\n"))
	}
	got := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok || strings.Contains(k, " ") {
			continue
		}
		if set, val, ok := strings.Cut(v, ":"); ok {
			if set == "true" {
				got[k] = val
			} else {
				got[k] = "<unset>"
			}
		}
	}
	return got
}

func TestMainMovesTheLiveAddresses(t *testing.T) {
	real := t.TempDir()
	got := runChild(t, "plain",
		"GIT_DIR="+filepath.Join(real, ".git"),
		"XDG_CONFIG_HOME="+filepath.Join(real, "config"),
		"DIAZO_HOME="+filepath.Join(real, "diazo"),
		"CARGO_HOME="+filepath.Join(real, "cargo"),
		"CLAUDE_CONFIG_DIR="+filepath.Join(real, "claude"),
		"PI_CODING_AGENT_DIR="+filepath.Join(real, "pi"),
		"SUBAUD_TOKEN=secret")
	home := got["HOME"]
	if home == "" || strings.HasPrefix(home, real) {
		t.Fatal("HOME is not a temp folder of Main's")
	}
	if !strings.HasPrefix(got["XDG_CONFIG_HOME"], home+string(filepath.Separator)) {
		t.Error("XDG_CONFIG_HOME is not in Main's folder")
	}
	if got["TMUX_TMPDIR"] != filepath.Join(home, "t") {
		t.Error("TMUX_TMPDIR is not in Main's folder")
	}
	for _, k := range []string{"GIT_DIR", "DIAZO_HOME", "SUBAUD_TOKEN", "CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR"} {
		if got[k] != "<unset>" {
			t.Errorf("%s is still set", k)
		}
	}
	if got["CARGO_HOME"] != filepath.Join(real, "cargo") {
		t.Error("CARGO_HOME was not kept")
	}
	if got["MUSTER_NO_AUTOSPAWN"] != "1" {
		t.Error("MUSTER_NO_AUTOSPAWN is not 1")
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("Main left its temp folder %s: %v", home, err)
	}
}

func TestMainKeepsTheGoCachesWhereGoEnvSaysTheyAre(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go")
	}
	// With GOCACHE unset, go env derives it from HOME and the XDG folders,
	// which Main moves: Main must read it first and set it.
	var base []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); k != "GOCACHE" {
			base = append(base, kv)
		}
	}
	cmd := exec.Command("go", "env", "GOCACHE")
	cmd.Env = base
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go env GOCACHE: %v", err)
	}
	want := strings.TrimSpace(string(out))
	if got := runChildFrom(t, base, "plain")["GOCACHE"]; got != want {
		t.Errorf("GOCACHE = %q, want it kept at %s", got, want)
	}
}

func TestMainStopsTheTmuxServersItsTestsStarted(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	// A decoy TMUX stands in for the live server a session's tests run under:
	// Main must drop it, or the child's tmux starts its server at the decoy,
	// outside Main's folder, and is never stopped. Whatever the child left is
	// stopped here by its socket, never by pid: a pid can name a live server.
	decoy := filepath.Join(t.TempDir(), "live")
	var childTmp string
	t.Cleanup(func() {
		socks := []string{decoy}
		if childTmp != "" {
			more, _ := filepath.Glob(filepath.Join(childTmp, "tmux-*", "*"))
			socks = append(socks, more...)
		}
		for _, s := range socks {
			if _, err := os.Stat(s); err == nil {
				_ = exec.Command("tmux", "-S", s, "kill-server").Run()
			}
		}
	})
	got := runChild(t, "tmux", "TMUX="+decoy+",1,0", "TMUX_PANE=%1")
	childTmp = got["TMUX_TMPDIR"]
	if _, err := os.Stat(decoy); err == nil {
		t.Errorf("the child's tmux used the decoy TMUX %s", decoy)
	}
	pid, err := strconv.Atoi(got["TMUXPID"])
	if err != nil {
		t.Fatal("child printed no tmux pid")
	}
	// The server is the child's grandchild: once it exits it is reaped by
	// init, so a signal 0 that finds nothing means it stopped. kill-server
	// returns before the server has exited, so give it a moment. The signal
	// only reports; it never stops anything.
	for deadline := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Errorf("tmux server %d still running after Main", pid)
			break
		}
	}
}

func lookup(env []string, k string) (string, bool) {
	v, ok := "", false
	for _, kv := range env {
		if key, val, found := strings.Cut(kv, "="); found && key == k {
			v, ok = val, true
		}
	}
	return v, ok
}

// Each variable that names a live place, or holds a secret, goes or is pointed
// into the test's own folder. A failure names the variable, never its value.
func TestEnvDropsTheLiveAddresses(t *testing.T) {
	home := t.TempDir()
	moved := []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR",
		"BILLET_HOME", "SUBAUD_HOME", "MUSTER_HOME", "TMUX_TMPDIR"}
	gone := []string{"SUBAUD_TOKEN", "PAGE_PUBLIC_DOMAIN", "TMUX", "TMUX_PANE", "DIAZO_HOME", "CODEX_HOME", "A_LATER_TOOL_HOME",
		"CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "PI_CODING_AGENT_SESSION_DIR", "CASEBOOK_CONFIG", "GALLEY_LEDGER_DIR",
		"GALLEY_LIVE_DIR", "SCRATCH_DIR", "SCRATCH_FILE", "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"}
	base := []string{"PATH=/bin", "JAVA_HOME=/opt/java"}
	for _, k := range append(slices.Clone(moved), gone...) {
		base = append(base, k+"=/real/"+k)
	}
	env := testenv.Env(base, home)
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); strings.Contains(v, "/real/") {
			t.Errorf("Env kept the live %s", k)
		}
	}
	for k, want := range map[string]string{"PATH": "/bin", "JAVA_HOME": "/opt/java", "MUSTER_NO_AUTOSPAWN": "1", "HOME": home, "TMUX_TMPDIR": filepath.Join(home, "t")} {
		if got, _ := lookup(env, k); got != want {
			t.Errorf("%s is not as it should be", k)
		}
	}
	for _, k := range moved {
		if got, _ := lookup(env, k); got != home && !strings.HasPrefix(got, home+string(filepath.Separator)) {
			t.Errorf("%s is not in the test's own folder", k)
		}
	}
	for _, k := range gone {
		if _, ok := lookup(env, k); ok {
			t.Errorf("%s is still set", k)
		}
	}
}

// Env drops only the git selectors: a test's git keeps the pathspec and
// prompt variables it was given, and gets none it wasn't.
func TestEnvDropsOnlyTheGitSelectors(t *testing.T) {
	env := testenv.Env([]string{"GIT_DIR=/x", "GIT_LITERAL_PATHSPECS=1", "GIT_AUTHOR_NAME=a"}, t.TempDir())
	if _, ok := lookup(env, "GIT_DIR"); ok {
		t.Error("GIT_DIR kept")
	}
	for k, want := range map[string]string{"GIT_LITERAL_PATHSPECS": "1", "GIT_AUTHOR_NAME": "a"} {
		if got, _ := lookup(env, k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if v, ok := lookup(env, "GIT_TERMINAL_PROMPT"); ok {
		t.Errorf("GIT_TERMINAL_PROMPT = %q, want it unset", v)
	}
}
