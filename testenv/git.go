package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/gitenv"
)

// GitRepo makes a repository with git init in a temp folder of the test's,
// and fails the test when git, run in it, would use another repository
// (AssertGitDirIn).
func GitRepo(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-q", dir)
	cmd.Env = withoutSelectors(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init %s: %v\n%s", dir, err, out)
	}
	AssertGitDirIn(t, dir)
	return dir
}

// AssertGitDirIn fails the test when git -C dir rev-parse --absolute-git-dir,
// run with the test's environment, names a git folder outside dir: a GIT_DIR
// a hook exported, or a folder that is no repository of its own.
func AssertGitDirIn(t testing.TB, dir string) {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--absolute-git-dir").CombinedOutput()
	if err != nil {
		t.Fatalf("git -C %s rev-parse --absolute-git-dir: %v\n%s", dir, err, out)
	}
	gitDir := resolve(strings.TrimSpace(string(out)))
	rel, err := filepath.Rel(resolve(dir), gitDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("git in %s uses %s, outside it: a git variable points at another repository", dir, gitDir)
	}
}

// resolve is p with its symlinks resolved (macOS's /var is /private/var), or
// p as is when it can't be.
func resolve(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// withoutSelectors is env without gitenv's Selectors, and nothing else
// changed: a test's git keeps the rest of what it was given.
func withoutSelectors(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); !slices.Contains(gitenv.Selectors, k) {
			out = append(out, kv)
		}
	}
	return out
}
