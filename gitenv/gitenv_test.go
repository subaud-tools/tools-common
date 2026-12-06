package gitenv_test

import (
	"slices"
	"testing"

	"github.com/subaud-tools/tools-common/gitenv"
)

func TestCleanDropsEverySelectorAndPathspecAndTurnsThePromptOff(t *testing.T) {
	env := []string{"PATH=/bin", "GIT_AUTHOR_NAME=a", "GIT_CONFIG_GLOBAL=/g", "GIT_TERMINAL_PROMPT=1"}
	for _, s := range gitenv.Selectors {
		env = append(env, s+"=/elsewhere")
	}
	for _, s := range []string{"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS"} {
		env = append(env, s+"=1")
	}
	got := gitenv.Clean(env)
	want := []string{"PATH=/bin", "GIT_AUTHOR_NAME=a", "GIT_CONFIG_GLOBAL=/g", "GIT_TERMINAL_PROMPT=0"}
	if !slices.Equal(got, want) {
		t.Fatalf("Clean = %q, want %q", got, want)
	}
}

func TestSelectorsAreTheFourteen(t *testing.T) {
	if len(gitenv.Selectors) != 14 {
		t.Fatalf("%d selectors: %q", len(gitenv.Selectors), gitenv.Selectors)
	}
}

// winddown's rule: every GIT_* but the config ones, then no prompt.
func TestCleanAllDropsEveryGitVariableButConfig(t *testing.T) {
	env := []string{"PATH=/bin", "GIT_AUTHOR_NAME=a", "GIT_SSH_COMMAND=ssh", "GIT_DIR=/x",
		"GIT_CONFIG_GLOBAL=/g", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=1", "MYGIT_X=1"}
	got := gitenv.CleanAll(env)
	want := []string{"PATH=/bin", "GIT_CONFIG_GLOBAL=/g", "GIT_CONFIG_NOSYSTEM=1", "MYGIT_X=1", "GIT_TERMINAL_PROMPT=0"}
	if !slices.Equal(got, want) {
		t.Fatalf("CleanAll = %q, want %q", got, want)
	}
}
