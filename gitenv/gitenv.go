// Package gitenv runs git for the family's tools: the environment variables
// that point git at a repository other than the one -C names, the clean
// lists that drop them, Run (git in a process group of its own, killed with
// its context), and the remote helpers diazo's moves use (the URL a push
// goes to, the remote's default branch and heads, a push with no hooks and
// no force, a branch's worktree).
package gitenv

import "strings"

// Selectors are git rev-parse --local-env-vars, less the config ones, plus
// the namespace and a receive hook's quarantine. A git hook exports some of
// them, so a tool run from a hook would read the hook's repo.
var Selectors = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_INDEX_FILE",
	"GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_GRAFT_FILE", "GIT_SHALLOW_FILE", "GIT_NO_REPLACE_OBJECTS",
	"GIT_REPLACE_REF_BASE", "GIT_PREFIX", "GIT_NAMESPACE", "GIT_QUARANTINE_PATH",
}

// Pathspecs are the variables that change how git reads a path it is given.
var Pathspecs = []string{
	"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS",
}

// prompt is the variable Clean and CleanAll set, so git never asks for
// credentials on a terminal.
const prompt = "GIT_TERMINAL_PROMPT"

// Clean returns env without the Selectors, the Pathspecs and any
// GIT_TERMINAL_PROMPT, then with GIT_TERMINAL_PROMPT=0.
func Clean(env []string) []string {
	return keep(env, func(k string) bool {
		return k != prompt && !contains(Selectors, k) && !contains(Pathspecs, k)
	})
}

// CleanAll returns env without every GIT_* variable but the GIT_CONFIG*
// ones (the author, the ssh command, the trace and the editor go too), then
// with GIT_TERMINAL_PROMPT=0.
func CleanAll(env []string) []string {
	return keep(env, func(k string) bool {
		return !strings.HasPrefix(k, "GIT_") || strings.HasPrefix(k, "GIT_CONFIG")
	})
}

// keep is env's entries whose name ok keeps, then the prompt off.
func keep(env []string, ok func(string) bool) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); ok(k) {
			out = append(out, kv)
		}
	}
	return append(out, prompt+"=0")
}

func contains(list []string, k string) bool {
	for _, s := range list {
		if s == k {
			return true
		}
	}
	return false
}
