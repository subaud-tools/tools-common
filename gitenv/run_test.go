package gitenv_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/gitenv"
)

var ctx = context.Background()

// From casebook's gitx: the environment given is git's, and a failure is an
// *Error with git's exit code and stderr.
func TestRunUsesTheEnvGivenAndReportsErrors(t *testing.T) {
	dir, _ := repo(t)
	out, err := gitenv.Run(ctx, dir, gitenv.Options{Env: append(os.Environ(), "GIT_EDITOR=true")}, "var", "GIT_EDITOR")
	if err != nil || out != "true" {
		t.Fatalf("GIT_EDITOR = %q, %v", out, err)
	}
	_, err = gitenv.Run(ctx, dir, gitenv.Options{}, "rev-parse", "--verify", "nope")
	var ge *gitenv.Error
	if !errors.As(err, &ge) || ge.Code == 0 || ge.Stderr == "" || strings.Join(ge.Args, " ") != "rev-parse --verify nope" {
		t.Fatalf("got %#v", err)
	}
	if !strings.HasPrefix(err.Error(), "git rev-parse --verify nope: exit ") {
		t.Fatalf("error reads %q", err)
	}
}

func TestRunWithNoEnvUsesTheProcessEnvironment(t *testing.T) {
	dir, _ := repo(t)
	t.Setenv("GIT_EDITOR", "from-env")
	if out, err := gitenv.Run(ctx, dir, gitenv.Options{}, "var", "GIT_EDITOR"); err != nil || out != "from-env" {
		t.Fatalf("GIT_EDITOR = %q, %v", out, err)
	}
}

// An Env given is the whole environment: nothing of the process's is added.
func TestRunTakesTheEnvAsGiven(t *testing.T) {
	dir, _ := repo(t)
	t.Setenv("GIT_EDITOR", "from-env")
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1", "EDITOR=ed"}
	if out, err := gitenv.Run(ctx, dir, gitenv.Options{Env: env}, "var", "GIT_EDITOR"); err != nil || out != "ed" {
		t.Fatalf("GIT_EDITOR = %q, %v", out, err)
	}
}

func TestRunFeedsStdin(t *testing.T) {
	dir, _ := repo(t)
	out, err := gitenv.Run(ctx, dir, gitenv.Options{Stdin: strings.NewReader("hello\n")}, "hash-object", "--stdin")
	if err != nil || out != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Fatalf("hash-object = %q, %v", out, err)
	}
}

// Only the trailing newlines go: leading and inner spaces are git's output.
func TestRunTrimsOnlyTheTrailingNewline(t *testing.T) {
	dir, _ := repo(t)
	git(t, dir, "config", "x.y", "  padded  ")
	if out, err := gitenv.Run(ctx, dir, gitenv.Options{}, "config", "--get", "x.y"); err != nil || out != "  padded  " {
		t.Fatalf("x.y = %q, %v", out, err)
	}
}

// From diazo's publish: a git whose ssh hangs, with a child of its own
// holding git's output open, ends when its context does.
func TestARunWhoseSSHHangsEndsWithItsContext(t *testing.T) {
	clone, _ := repo(t)
	ssh := filepath.Join(t.TempDir(), "ssh")
	write(t, ssh, "#!/bin/sh\nsleep 600 &\nwait\n")
	if err := os.Chmod(ssh, 0o700); err != nil { //nolint:gosec // G302: the test's own script
		t.Fatal(err)
	}
	t.Setenv("GIT_SSH_COMMAND", ssh)
	cctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := gitenv.Run(cctx, clone, gitenv.Options{}, "ls-remote", "ssh://git@hang.invalid/x.git")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a hung git answered no error")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("git still waits 10s after its context ended")
	}
}
