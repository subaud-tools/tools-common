package who

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"testing"
)

// gitHome gives the test its own home, billet config and global git
// config, whose user.name is name.
func gitHome(t *testing.T, name string) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("BILLET_HOME", filepath.Join(h, "billet"))
	cfg := filepath.Join(h, ".gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = "+name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return h
}

// joinAt writes a billet join whose folder is folder.
func joinAt(t *testing.T, h, folder string) {
	t.Helper()
	dir := filepath.Join(h, "billet", "config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"joins":[{"address":"https://billet.example","workspace":"acme","folder":"` + folder + `"}]}`
	if err := os.WriteFile(filepath.Join(dir, "join.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNameIsTheLogin(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		folder string
	}{
		{"no join", ""},
		{"laptop join", "/tmp"},
		{"workspace machine join", "/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := gitHome(t, "Not The Login")
			if tc.folder != "" {
				joinAt(t, h, tc.folder)
			}
			got, err := Name(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got != u.Username {
				t.Fatalf("Name = %q, want the login %q (not git's user.name)", got, u.Username)
			}
		})
	}
}
