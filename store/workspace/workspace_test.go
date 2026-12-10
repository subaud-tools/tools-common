package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/subaud-tools/tools-common/store/billet"
)

// setup gives the test its own home, billet config and cast roots file:
// ~/GitHub is a root.
func setup(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BILLET_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	for _, d := range []string{"GitHub/tools-workspace/tackle", "GitHub/other/x", ".config/cast"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".config/cast/roots"), []byte("~/GitHub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestForJoinedFolderIsTheJoinsWorkspace(t *testing.T) {
	home := setup(t)
	if err := billet.SaveJoins(billet.Joins{{Address: "https://b.example", Workspace: "tools", Folder: filepath.Join(home, "GitHub/tools-workspace")}}); err != nil {
		t.Fatal(err)
	}
	got, err := For(filepath.Join(home, "GitHub/tools-workspace/tackle"))
	if err != nil || got != "tools" {
		t.Fatalf("For = %q, %v; want tools", got, err)
	}
}

func TestForUnjoinedFolderIsItsCastName(t *testing.T) {
	home := setup(t)
	if err := billet.SaveJoins(billet.Joins{{Address: "https://b.example", Workspace: "tools", Folder: filepath.Join(home, "GitHub/tools-workspace")}}); err != nil {
		t.Fatal(err)
	}
	got, err := For(filepath.Join(home, "GitHub/other/x"))
	if err != nil || got != "other" {
		t.Fatalf("For = %q, %v; want other", got, err)
	}
}

func TestForFolderOutsideEveryWorkspace(t *testing.T) {
	home := setup(t)
	_, err := For(home)
	if !errors.Is(err, ErrNoWorkspace) {
		t.Fatalf("For err = %v, want ErrNoWorkspace", err)
	}
}

func TestForFolderOfANamedWorkspaceIsTheWrittenName(t *testing.T) {
	home := setup(t)
	for _, d := range []string{"code/shop-api/cmd", "code/shop-web"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".config/cast/roots"), []byte("~/GitHub\nworkspace(shop):~/code/shop-api\nworkspace(shop):~/code/shop-web\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"code/shop-api/cmd", "code/shop-web"} {
		got, err := For(filepath.Join(home, d))
		if err != nil || got != "shop" {
			t.Errorf("For(%s) = %q, %v; want shop", d, got, err)
		}
	}
}
