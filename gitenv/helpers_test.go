package gitenv_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/testenv"
)

// isolateGit clears every GIT_* variable (a hook running the tests sets
// GIT_DIR and GIT_INDEX_FILE) and points git at an empty config, so the
// temp repos are the only ones the tests touch.
func isolateGit(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			_ = os.Unsetenv(k)
		}
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil { //nolint:gosec // G306: a test file
		t.Fatal(err)
	}
}

// repo is a clone with one commit on main and a bare origin it was pushed
// to. It returns the clone and the origin.
func repo(t *testing.T) (string, string) {
	t.Helper()
	isolateGit(t)
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	clone := filepath.Join(root, "clone")
	git(t, root, "init", "-q", "--bare", "-b", "main", origin)
	git(t, root, "init", "-q", "-b", "main", clone)
	testenv.AssertGitDirIn(t, clone)
	git(t, clone, "config", "user.name", "Test")
	git(t, clone, "config", "user.email", "test@example.com")
	git(t, clone, "remote", "add", "origin", origin)
	write(t, filepath.Join(clone, "main.go"), "package main\n")
	git(t, clone, "add", "main.go")
	git(t, clone, "commit", "-q", "-m", "first")
	git(t, clone, "push", "-q", "origin", "main")
	return clone, origin
}

// bare makes another bare repo beside origin.
func bare(t *testing.T, origin, name string) string {
	t.Helper()
	b := filepath.Join(filepath.Dir(origin), name)
	git(t, filepath.Dir(origin), "init", "-q", "--bare", "-b", "main", b)
	return b
}
