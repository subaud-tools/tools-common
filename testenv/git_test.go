package testenv_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/subaud-tools/tools-common/testenv"
)

func TestGitRepoIsItsOwnRepository(t *testing.T) {
	dir := testenv.GitRepo(t)
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output()
	if err != nil || string(out) != "true\n" {
		t.Fatalf("%s is not a work tree: %v %q", dir, err, out)
	}
}

func TestAssertGitDirInFailsWithGitDirAtAnotherRepo(t *testing.T) {
	other := testenv.GitRepo(t)
	dir := testenv.GitRepo(t)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	if f := run(t, func(tb testing.TB) { testenv.AssertGitDirIn(tb, dir) }); !f.Failed() {
		t.Fatal("AssertGitDirIn passed with GIT_DIR at another repo")
	}
	if f := run(t, func(tb testing.TB) { testenv.GitRepo(tb) }); !f.Failed() {
		t.Fatal("GitRepo passed with GIT_DIR at another repo")
	}
}
