package castroots

import (
	"strings"
	"testing"
)

// fakeHome expands ~ as /home/pat, as billet-agent expands as the person.
func fakeHome(s string) string {
	if rest, ok := strings.CutPrefix(s, "~"); ok {
		return "/home/pat" + rest
	}
	return s
}

func TestWithWorkspaceLeavesAFolderAlreadyIn(t *testing.T) {
	data := []byte("# mine\nproject:~/tw\n")
	got, changed, err := WithWorkspace(data, "~/tw", "", "", fakeHome)
	if err != nil {
		t.Fatal(err)
	}
	if changed || string(got) != string(data) {
		t.Fatalf("WithWorkspace = %q, %v; want the file unchanged", got, changed)
	}
}

func TestWithWorkspaceWritesANamedLineWithTheGivenHome(t *testing.T) {
	data := []byte("~/GitHub")
	got, changed, err := WithWorkspace(data, "~/tw", "timewalk", "", fakeHome)
	if err != nil {
		t.Fatal(err)
	}
	if want := "~/GitHub\nworkspace(timewalk):~/tw\n"; !changed || string(got) != want {
		t.Fatalf("WithWorkspace = %q, %v; want %q, true", got, changed, want)
	}
}

func TestWithPlaceRewritesThePlansLine(t *testing.T) {
	data := []byte("workspace(timewalk):~/tw\n# where it publishes\nplans(timewalk):a/b\n~/GitHub\n")
	got, changed, err := WithPlace(data, "timewalk", "c/d")
	if err != nil {
		t.Fatal(err)
	}
	if want := "workspace(timewalk):~/tw\n# where it publishes\nplans(timewalk):c/d\n~/GitHub\n"; !changed || string(got) != want {
		t.Fatalf("WithPlace = %q, %v; want %q, true", got, changed, want)
	}
}

func TestWithPlaceAddsOneAfterTheWorkspacesLines(t *testing.T) {
	data := []byte("workspace(timewalk):~/tw\n~/GitHub\nworkspace(timewalk):~/tw-web\nworkspace:~/other\n")
	got, changed, err := WithPlace(data, "timewalk", "a/b")
	if err != nil {
		t.Fatal(err)
	}
	if want := "workspace(timewalk):~/tw\n~/GitHub\nworkspace(timewalk):~/tw-web\nplans(timewalk):a/b\nworkspace:~/other\n"; !changed || string(got) != want {
		t.Fatalf("WithPlace = %q, %v; want %q, true", got, changed, want)
	}
}
