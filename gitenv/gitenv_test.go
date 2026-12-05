package gitenv_test

import (
	"slices"
	"testing"

	"github.com/subaud-tools/tools-common/gitenv"
)

func TestCleanDropsEverySelectorAndKeepsTheRest(t *testing.T) {
	env := []string{"PATH=/bin", "GIT_AUTHOR_NAME=a", "GIT_CONFIG_GLOBAL=/g"}
	for _, s := range gitenv.Selectors {
		env = append(env, s+"=/elsewhere")
	}
	got := gitenv.Clean(env)
	want := []string{"PATH=/bin", "GIT_AUTHOR_NAME=a", "GIT_CONFIG_GLOBAL=/g"}
	if !slices.Equal(got, want) {
		t.Fatalf("Clean = %q, want %q", got, want)
	}
}
