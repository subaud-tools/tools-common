package gitenv

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// githubRepo matches the whole of a GitHub remote URL in one of its own
// forms, https://github.com/o/r, git@github.com:o/r or
// ssh://git@github.com/o/r, each with an optional .git; owner and repo as
// GitHub allows them.
var githubRepo = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?)/([A-Za-z0-9._-]+?)(?:\.git)?$`)

// OwnerRepo is owner/name of a GitHub remote URL, or "" for any other URL.
func OwnerRepo(remote string) string {
	m := githubRepo.FindStringSubmatch(remote)
	if m == nil || m[2] == "." || m[2] == ".." {
		return ""
	}
	return m[1] + "/" + m[2]
}

// NoOrigin is PushURL's refusal for a clone with no origin.
type NoOrigin struct{ Dir string }

func (e *NoOrigin) Error() string { return e.Dir + " has no origin" }

// Rewritten is PushURL's refusal for a push URL an insteadOf or
// pushInsteadOf rule (Rule, its config key) would rewrite again: git would
// send a push or a fetch of it somewhere else, which wasn't the URL checked.
type Rewritten struct{ URL, Rule string }

func (e *Rewritten) Error() string { return "git rewrites " + e.URL + " again (" + e.Rule + ")" }

// PushURL is the URL git pushes the clone at dir's origin to, pushurl and
// pushInsteadOf applied. A clone with no origin is a *NoOrigin, and a URL a
// rule would rewrite again a *Rewritten.
func PushURL(ctx context.Context, dir string, opts Options) (string, error) {
	u, err := Run(ctx, dir, opts, "remote", "get-url", "--push", "origin")
	if err != nil {
		return "", &NoOrigin{Dir: dir}
	}
	// -z: each entry is key, newline, value, NUL. Exit 1: no rules.
	rules, err := Run(ctx, dir, opts, "config", "-z", "--get-regexp", `^url\..*\.(push)?insteadof$`)
	var ge *Error
	if err != nil && (!errors.As(err, &ge) || ge.Code != 1) {
		return "", err
	}
	for _, entry := range strings.Split(rules, "\x00") {
		if key, prefix, ok := strings.Cut(entry, "\n"); ok && prefix != "" && strings.HasPrefix(u, prefix) {
			return "", &Rewritten{URL: u, Rule: key}
		}
	}
	return u, nil
}

// RemoteHead is the commit branch points at on the URL git pushes the
// clone at dir's origin to (PushURL), read with git ls-remote; "" when it
// has none.
func RemoteHead(ctx context.Context, dir string, opts Options, branch string) (string, error) {
	remote, err := PushURL(ctx, dir, opts)
	if err != nil {
		return "", err
	}
	ref := "refs/heads/" + branch
	ls, err := Run(ctx, dir, opts, "ls-remote", remote, ref)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(ls, "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == ref {
			return f[0], nil
		}
	}
	return "", nil
}

// DefaultBranch is the default branch (HEAD) of the repo the clone at dir's
// origin pushes to, read with git ls-remote --symref from the same URL
// RemoteHead reads, so a branch and its commit come from one repo; "" when
// the remote names none.
func DefaultBranch(ctx context.Context, dir string, opts Options) (string, error) {
	remote, err := PushURL(ctx, dir, opts)
	if err != nil {
		return "", err
	}
	ls, err := Run(ctx, dir, opts, "ls-remote", "--symref", remote, "HEAD")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(ls, "\n") {
		if ref, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok {
			b, _, _ := strings.Cut(ref, "\t")
			return b, nil
		}
	}
	return "", nil
}

// PushBranch pushes the clone at dir's local branch to the same branch on
// the URL git pushes its origin to (PushURL), never forced, and returns the
// commit it pushed. No hooks: the branch's own checks run on its pull
// request. A branch that moved on the remote is rejected and the error says
// so.
func PushBranch(ctx context.Context, dir string, opts Options, branch string) (string, error) {
	sha, err := Run(ctx, dir, opts, "rev-parse", "--verify", "-q", "refs/heads/"+branch+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("%s has no branch %s", dir, branch)
	}
	remote, err := PushURL(ctx, dir, opts)
	if err != nil {
		return sha, err
	}
	_, err = Run(ctx, dir, opts, "-c", "push.followTags=false", "-c", "push.recurseSubmodules=no",
		"push", "-q", "--no-verify", "--no-follow-tags", remote, sha+":refs/heads/"+branch)
	return sha, err
}

// WorktreeOf is the worktree of the clone at repo that has branch checked
// out, or "" when none has.
func WorktreeOf(ctx context.Context, repo string, opts Options, branch string) (string, error) {
	out, err := Run(ctx, repo, opts, "worktree", "list", "--porcelain")
	if err != nil {
		return "", fmt.Errorf("%s is not a git clone: %w", repo, err)
	}
	wt := ""
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			wt = p
		} else if line == "branch refs/heads/"+branch {
			return wt, nil
		}
	}
	return "", nil
}
