package gitenv_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/gitenv"
)

func clean() gitenv.Options { return gitenv.Options{Env: gitenv.Clean(os.Environ())} }

// Only github.com's own https and ssh forms name a repo; anything else,
// a look-alike host or github.com inside a path, is refused.
func TestOwnerRepoReadsOnlyGitHubsOwnForms(t *testing.T) {
	for _, c := range [][2]string{
		{"https://github.com/subaud-tools/diazo.git", "subaud-tools/diazo"},
		{"https://github.com/subaud-tools/diazo", "subaud-tools/diazo"},
		{"git@github.com:subaud-tools/tools-ops.git", "subaud-tools/tools-ops"},
		{"git@github.com:subaud-tools/tools-ops", "subaud-tools/tools-ops"},
		{"ssh://git@github.com/subaud-tools/tools-ops.git", "subaud-tools/tools-ops"},
		{"/tmp/origin.git", ""},
		{"https://notgithub.com/subaud-tools/diazo.git", ""},
		{"git@notgithub.com:subaud-tools/diazo.git", ""},
		{"https://evil.example/github.com/subaud-tools/x", ""},
		{"/srv/mirror/github.com/subaud-tools/diazo.git", ""},
		{"https://github.com.evil.example/subaud-tools/x", ""},
		{"https://github.com/subaud-tools/diazo/extra", ""},
		{"https://user@github.com/subaud-tools/diazo.git", ""},
		{"https://github.com/subaud-tools/..", ""},
		{"file:///tmp/github.com/subaud-tools/diazo.git", ""},
	} {
		if got := gitenv.OwnerRepo(c[0]); got != c[1] {
			t.Errorf("OwnerRepo(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestPushURLIsOriginsURL(t *testing.T) {
	clone, origin := repo(t)
	if u, err := gitenv.PushURL(ctx, clone, clean()); err != nil || u != origin {
		t.Fatalf("PushURL = %q, %v; want %s", u, err, origin)
	}
}

// git pushes origin to its pushurl: that is the URL.
func TestPushURLIsThePushurl(t *testing.T) {
	clone, origin := repo(t)
	pushTo := bare(t, origin, "push.git")
	git(t, clone, "config", "remote.origin.pushurl", pushTo)
	if u, err := gitenv.PushURL(ctx, clone, clean()); err != nil || u != pushTo {
		t.Fatalf("PushURL = %q, %v; want %s", u, err, pushTo)
	}
}

// pushInsteadOf rewrites where a push goes: the rewritten URL is the one.
func TestPushURLAppliesAPushInsteadOf(t *testing.T) {
	clone, origin := repo(t)
	pushTo := bare(t, origin, "rewritten.git")
	git(t, clone, "config", "url."+pushTo+".pushInsteadOf", origin)
	if u, err := gitenv.PushURL(ctx, clone, clean()); err != nil || u != pushTo {
		t.Fatalf("PushURL = %q, %v; want %s", u, err, pushTo)
	}
}

// A push URL that would be rewritten again goes somewhere unchecked: refused.
func TestAPushURLRewrittenAgainIsRefused(t *testing.T) {
	clone, origin := repo(t)
	pushTo, further := bare(t, origin, "rewritten.git"), bare(t, origin, "further.git")
	git(t, clone, "config", "url."+pushTo+".pushInsteadOf", origin)
	git(t, clone, "config", "url."+further+".pushInsteadOf", pushTo)
	_, err := gitenv.PushURL(ctx, clone, clean())
	var rw *gitenv.Rewritten
	if !errors.As(err, &rw) || rw.URL != pushTo || rw.Rule != "url."+further+".pushinsteadof" {
		t.Fatalf("err %#v, want a rewrite of %s", err, pushTo)
	}
	if _, err := gitenv.PushBranch(ctx, clone, clean(), "main"); !errors.As(err, &rw) {
		t.Fatalf("PushBranch: %v, want the rewrite refused", err)
	}
}

func TestAPushURLWithNoOriginIsRefused(t *testing.T) {
	clone, _ := repo(t)
	git(t, clone, "remote", "remove", "origin")
	_, err := gitenv.PushURL(ctx, clone, clean())
	var no *gitenv.NoOrigin
	if !errors.As(err, &no) || no.Dir != clone {
		t.Fatalf("err %#v, want no origin in %s", err, clone)
	}
}

func TestPushBranchPushesWithoutForce(t *testing.T) {
	clone, origin := repo(t)
	git(t, clone, "checkout", "-q", "-b", "feat/x")
	write(t, filepath.Join(clone, "x.go"), "package main\n")
	git(t, clone, "add", "x.go")
	git(t, clone, "commit", "-q", "-m", "x")
	sha, err := gitenv.PushBranch(ctx, clone, clean(), "feat/x")
	if err != nil || sha != git(t, origin, "rev-parse", "feat/x") {
		t.Fatalf("pushed %s (%v)", sha, err)
	}
	if head, err := gitenv.RemoteHead(ctx, clone, clean(), "feat/x"); err != nil || head != sha {
		t.Fatalf("remote head %q (%v), want %s", head, err, sha)
	}
	git(t, clone, "reset", "-q", "--hard", "HEAD^")
	write(t, filepath.Join(clone, "y.go"), "package main\n")
	git(t, clone, "add", "y.go")
	git(t, clone, "commit", "-q", "-m", "y")
	if _, err := gitenv.PushBranch(ctx, clone, clean(), "feat/x"); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("a diverged push: %v, want rejected", err)
	}
	if got := git(t, origin, "rev-parse", "feat/x"); got != sha {
		t.Fatalf("origin's feat/x moved to %s", got)
	}
	if head, _ := gitenv.RemoteHead(ctx, clone, clean(), "nope"); head != "" {
		t.Fatalf("a missing branch reads %q", head)
	}
	if _, err := gitenv.PushBranch(ctx, clone, clean(), "nope"); err == nil || err.Error() != clone+" has no branch nope" {
		t.Fatalf("pushing a missing branch: %v", err)
	}
}

// The family's clones run `just verify` in a pre-push hook: PushBranch
// runs no hooks.
func TestPushBranchRunsNoPrePushHook(t *testing.T) {
	clone, origin := repo(t)
	hook := filepath.Join(clone, ".git", "hooks", "pre-push")
	write(t, hook, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil { //nolint:gosec // G302: the test's own hook
		t.Fatal(err)
	}
	git(t, clone, "checkout", "-q", "-b", "feat/y")
	if _, err := gitenv.PushBranch(ctx, clone, clean(), "feat/y"); err != nil {
		t.Fatal(err)
	}
	git(t, origin, "rev-parse", "feat/y")
}

func TestDefaultBranchIsTheRemotesHead(t *testing.T) {
	clone, origin := repo(t)
	if b, err := gitenv.DefaultBranch(ctx, clone, clean()); err != nil || b != "main" {
		t.Fatalf("DefaultBranch = %q, %v", b, err)
	}
	git(t, clone, "push", "-q", "origin", "main:trunk")
	git(t, origin, "symbolic-ref", "HEAD", "refs/heads/trunk")
	if b, err := gitenv.DefaultBranch(ctx, clone, clean()); err != nil || b != "trunk" {
		t.Fatalf("DefaultBranch = %q, %v", b, err)
	}
}

func TestWorktreeOfFindsTheWorktreeWithTheBranch(t *testing.T) {
	clone, _ := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, clone, "worktree", "add", "-q", "-b", "feat/z", wt)
	got, err := gitenv.WorktreeOf(ctx, clone, clean(), "feat/z")
	if err != nil || resolved(got) != resolved(wt) {
		t.Fatalf("WorktreeOf = %q, %v; want %s", got, err, wt)
	}
	if got, err := gitenv.WorktreeOf(ctx, clone, clean(), "main"); err != nil || resolved(got) != resolved(clone) {
		t.Fatalf("WorktreeOf main = %q, %v; want %s", got, err, clone)
	}
	if got, err := gitenv.WorktreeOf(ctx, clone, clean(), "nope"); err != nil || got != "" {
		t.Fatalf("WorktreeOf nope = %q, %v", got, err)
	}
	notClone := t.TempDir()
	if _, err := gitenv.WorktreeOf(ctx, notClone, clean(), "main"); err == nil || !strings.HasPrefix(err.Error(), notClone+" is not a git clone: ") {
		t.Fatalf("WorktreeOf outside a clone: %v", err)
	}
}

func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
