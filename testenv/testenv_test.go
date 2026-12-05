package testenv_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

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
	for _, k := range []string{"GIT_DIR", "XDG_CONFIG_HOME", "HOME", "TMUX_TMPDIR", "DIAZO_HOME", "CARGO_HOME", "MUSTER_NO_AUTOSPAWN", "SUBAUD_TOKEN", "GOCACHE"} {
		v, ok := os.LookupEnv(k)
		fmt.Printf("%s=%v:%s\n", k, ok, v)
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
	cmd := exec.Command(os.Args[0], "-test.run=^TestMainChild$", "-test.v")
	cmd.Env = append(os.Environ(), childEnv+"="+mode)
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child: %v\n%s", err, out)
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
	gocache := os.Getenv("GOCACHE")
	got := runChild(t, "plain",
		"GIT_DIR="+filepath.Join(real, ".git"),
		"XDG_CONFIG_HOME="+filepath.Join(real, "config"),
		"DIAZO_HOME="+filepath.Join(real, "diazo"),
		"CARGO_HOME="+filepath.Join(real, "cargo"),
		"SUBAUD_TOKEN=secret")
	if got["GIT_DIR"] != "<unset>" {
		t.Errorf("GIT_DIR = %q, want unset", got["GIT_DIR"])
	}
	home := got["HOME"]
	if home == "" || strings.HasPrefix(home, real) {
		t.Fatalf("HOME = %q, want a temp folder of Main's", home)
	}
	if c := got["XDG_CONFIG_HOME"]; !strings.HasPrefix(c, home+string(filepath.Separator)) {
		t.Errorf("XDG_CONFIG_HOME = %q, want a folder in %s", c, home)
	}
	if got["TMUX_TMPDIR"] != filepath.Join(home, "t") {
		t.Errorf("TMUX_TMPDIR = %q, want %s", got["TMUX_TMPDIR"], filepath.Join(home, "t"))
	}
	if got["DIAZO_HOME"] != "<unset>" {
		t.Errorf("DIAZO_HOME = %q, want unset", got["DIAZO_HOME"])
	}
	if got["SUBAUD_TOKEN"] != "<unset>" {
		t.Errorf("SUBAUD_TOKEN = %q, want unset", got["SUBAUD_TOKEN"])
	}
	if got["CARGO_HOME"] != filepath.Join(real, "cargo") {
		t.Errorf("CARGO_HOME = %q, want it kept", got["CARGO_HOME"])
	}
	if got["MUSTER_NO_AUTOSPAWN"] != "1" {
		t.Errorf("MUSTER_NO_AUTOSPAWN = %q, want 1", got["MUSTER_NO_AUTOSPAWN"])
	}
	if gocache != "" && got["GOCACHE"] != gocache {
		t.Errorf("GOCACHE = %q, want it kept at %s", got["GOCACHE"], gocache)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("Main left its temp folder %s: %v", home, err)
	}
}

func TestMainStopsTheTmuxServersItsTestsStarted(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux")
	}
	// A decoy TMUX stands in for the live server a session's tests run under:
	// Main must drop it, or the child's tmux starts its server at the decoy,
	// outside Main's folder, and is never stopped.
	decoy := filepath.Join(t.TempDir(), "live")
	got := runChild(t, "tmux", "TMUX="+decoy+",1,0", "TMUX_PANE=%1")
	pid, err := strconv.Atoi(got["TMUXPID"])
	if err != nil {
		t.Fatalf("child printed no tmux pid: %v", got)
	}
	// The server is the child's grandchild: once it exits it is reaped by
	// init, so a signal 0 that finds nothing means it stopped.
	if err := syscall.Kill(pid, 0); err == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Errorf("tmux server %d still running after Main", pid)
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

func TestEnvDropsTheLiveAddresses(t *testing.T) {
	home := t.TempDir()
	base := []string{
		"PATH=/bin",
		"HOME=/real/home",
		"XDG_CONFIG_HOME=/real/config",
		"BILLET_HOME=/real/billet",
		"SUBAUD_TOKEN=secret",
		"SUBAUD_HOME=/real/subaud",
		"PAGE_PUBLIC_DOMAIN=example.tools",
		"DIAZO_HOME=/real/diazo",
		"JAVA_HOME=/opt/java",
		"GIT_DIR=/real/.git",
		"TMUX=/real/tmux-1000/cast-tools,42,0",
		"TMUX_PANE=%7",
	}
	env := testenv.Env(base, home)
	for _, kv := range env {
		if strings.Contains(kv, "/real/") || strings.Contains(kv, "secret") || strings.Contains(kv, "example.tools") {
			t.Errorf("Env kept %s", kv)
		}
	}
	for k, want := range map[string]string{"PATH": "/bin", "HOME": home, "JAVA_HOME": "/opt/java", "TMUX_TMPDIR": filepath.Join(home, "t"), "MUSTER_NO_AUTOSPAWN": "1"} {
		if got, _ := lookup(env, k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "BILLET_HOME", "SUBAUD_HOME"} {
		if got, _ := lookup(env, k); !strings.HasPrefix(got, home+string(filepath.Separator)) {
			t.Errorf("%s = %q, want a folder in %s", k, got, home)
		}
	}
	for _, k := range []string{"SUBAUD_TOKEN", "PAGE_PUBLIC_DOMAIN", "DIAZO_HOME", "GIT_DIR", "TMUX", "TMUX_PANE"} {
		if v, ok := lookup(env, k); ok {
			t.Errorf("%s = %q, want it gone", k, v)
		}
	}
}
