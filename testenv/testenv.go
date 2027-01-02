// Package testenv keeps a test run out of the live setup: the shared billet
// store, a tool's real state, the repository a git hook runs in, the live
// tmux and the muster bus. Each is reached through an environment variable a
// test inherits, and this package holds the one list of them.
//
// Every test package calls Main from its TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }
//
// Code that starts a child process for a test builds its environment with Env.
package testenv

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// moved are the variables that name a live place, each pointed at a folder
// in the run's own root ("" is the root itself). TMUX_TMPDIR stays short: a
// macOS socket path is limited to 104 bytes.
var moved = []struct{ name, rel string }{
	{"HOME", ""},
	{"XDG_CONFIG_HOME", ".config"},
	{"XDG_STATE_HOME", filepath.Join(".local", "state")},
	{"XDG_DATA_HOME", filepath.Join(".local", "share")},
	{"XDG_CACHE_HOME", ".cache"},
	{"XDG_RUNTIME_DIR", "run"},
	{"BILLET_HOME", "billet"},
	{"SUBAUD_HOME", "subaud"},
	{"MUSTER_HOME", "muster"},
	{"TMUX_TMPDIR", "t"},
}

// set are the variables given a fixed value: muster never starts a daemon
// that outlives the run.
var set = []struct{ name, value string }{
	{"MUSTER_NO_AUTOSPAWN", "1"},
}

// blanked are dropped outright. So is every other variable ending in _HOME
// (DIAZO_HOME, CAST_HOME, CODEX_HOME, and any a tool adds later: tools-common
// derives a tool's home variable from its name), except the toolchain homes
// in keep. A missing keep entry makes a test fail, never leak. TMUX goes
// too: a tmux client with TMUX set talks to the server it names, the live
// one when tests run inside a session, whatever TMUX_TMPDIR says. The rest
// name a person's live files without ending in _HOME: where Claude Code keeps
// its files (CLAUDE_CONFIG_DIR) and pi its own and its sessions
// (PI_CODING_AGENT_DIR, PI_CODING_AGENT_SESSION_DIR), and casebook's config,
// galley's ledger and live sessions, and scratch's pads. Without them each is
// looked for under HOME or an XDG folder, which are moved.
var blanked = []string{
	"SUBAUD_TOKEN", "PAGE_PUBLIC_DOMAIN", "TMUX", "TMUX_PANE",
	"CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "PI_CODING_AGENT_SESSION_DIR",
	"CASEBOOK_CONFIG", "GALLEY_LEDGER_DIR", "GALLEY_LIVE_DIR", "SCRATCH_DIR", "SCRATCH_FILE",
}

var keep = []string{"CARGO_HOME", "RUSTUP_HOME", "JAVA_HOME", "PNPM_HOME"}

// Env returns base with every live address moved under home (HOME is home
// itself, XDG_CONFIG_HOME is home/.config, TMUX_TMPDIR is home/t, ...), the
// git selectors, the blanked variables and the tools' _HOME variables
// dropped, and MUSTER_NO_AUTOSPAWN=1, for a child process a test
// starts. It creates the folders it names (0700), best effort, so tmux and
// the like find them.
func Env(base []string, home string) []string {
	out := make([]string, 0, len(base)+len(moved)+len(set))
	for _, kv := range withoutSelectors(base) {
		k, _, _ := strings.Cut(kv, "=")
		if !dropped(k) {
			out = append(out, kv)
		}
	}
	for _, v := range moved {
		dir := filepath.Join(home, v.rel)
		_ = os.MkdirAll(dir, 0o700)
		out = append(out, v.name+"="+dir)
	}
	for _, v := range set {
		out = append(out, v.name+"="+v.value)
	}
	return out
}

// dropped says whether Env leaves k out of the base: it is moved, set or
// blanked, or a _HOME not on the keep list.
func dropped(k string) bool {
	for _, v := range moved {
		if k == v.name {
			return true
		}
	}
	for _, v := range set {
		if k == v.name {
			return true
		}
	}
	for _, b := range blanked {
		if k == b {
			return true
		}
	}
	if !strings.HasSuffix(k, "_HOME") {
		return false
	}
	for _, kp := range keep {
		if k == kp {
			return false
		}
	}
	return true
}

// Main runs m with the process environment from Env, rooted in a temp folder
// of its own, and returns the exit code. The Go caches stay where they were
// (read with go env before HOME moves), so builds a test runs reuse them.
// After the tests it stops every tmux server started under its TMUX_TMPDIR and
// removes the folder.
func Main(m *testing.M) int {
	if err := keepGoCaches(); err != nil {
		fmt.Fprintln(os.Stderr, "testenv:", err)
		return 1
	}
	root, err := os.MkdirTemp("", "testenv-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testenv:", err)
		return 1
	}
	env := Env(os.Environ(), root)
	os.Clearenv()
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		_ = os.Setenv(k, v)
	}
	code := m.Run()
	stopTmux(filepath.Join(root, "t"))
	_ = os.RemoveAll(root)
	return code
}

// keepGoCaches sets GOPATH, GOCACHE and GOMODCACHE to where go env says they
// are now. With no go on PATH there is nothing to keep.
func keepGoCaches() error {
	if _, err := exec.LookPath("go"); err != nil {
		return nil //nolint:nilerr // no go: no test of this run builds anything
	}
	keys := []string{"GOPATH", "GOCACHE", "GOMODCACHE"}
	out, err := exec.Command("go", append([]string{"env"}, keys...)...).Output()
	if err != nil {
		return fmt.Errorf("go env: %w", err)
	}
	for i, v := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if i < len(keys) && v != "" {
			_ = os.Setenv(keys[i], v)
		}
	}
	return nil
}

// stopTmux kills the tmux server behind every socket under dir.
func stopTmux(dir string) {
	socks, _ := filepath.Glob(filepath.Join(dir, "tmux-*", "*"))
	for _, s := range socks {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = exec.CommandContext(ctx, "tmux", "-S", s, "kill-server").Run()
		cancel()
	}
}
