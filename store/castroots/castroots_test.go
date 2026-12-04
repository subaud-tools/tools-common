package castroots

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// writeRoots points cast's settings at a fresh folder and writes body as
// its roots file.
func writeRoots(t *testing.T, body string) {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	if err := os.MkdirAll(filepath.Join(cfg, "cast"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "cast", "roots"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseReadsBothWords(t *testing.T) {
	got := Parse([]byte("# comment\n\n~/GitHub\nproject: /srv/one\nworkspace:/srv/two\n"))
	want := []Line{
		{Kind: KindRoot, Path: "~/GitHub"},
		{Kind: KindWorkspace, Path: "/srv/one"},
		{Kind: KindWorkspace, Path: "/srv/two"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Parse = %+v, want %+v", got, want)
	}
}

func TestLoadNamesFolders(t *testing.T) {
	base := t.TempDir()
	root := mkdir(t, filepath.Join(base, "GitHub"))
	mkdir(t, filepath.Join(root, "tools-workspace", "sub"))
	one := mkdir(t, filepath.Join(base, "elsewhere", "one"))
	two := mkdir(t, filepath.Join(base, "elsewhere", "two"))
	writeRoots(t, root+"\nproject:"+one+"\nworkspace: "+two+"\n"+filepath.Join(base, "missing")+"\n")

	r, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{
		filepath.Join(root, "tools-workspace", "sub"): "tools-workspace",
		filepath.Join(one, "deep"):                    "one",
		two:                                           "two",
	} {
		if got, ok := r.NameFor(dir); !ok || got != want {
			t.Errorf("NameFor(%s) = %q, %v; want %q", dir, got, ok, want)
		}
	}
	if got, ok := r.NameFor(base); ok {
		t.Errorf("NameFor(%s) = %q, want none", base, got)
	}
	want := []string{filepath.Join(root, "tools-workspace"), one, two}
	if got := r.Folders(); !slices.Equal(got, want) {
		t.Errorf("Folders = %v, want %v", got, want)
	}
	if got, ok := r.DirFor("two"); !ok || got != two {
		t.Errorf("DirFor(two) = %q, %v", got, ok)
	}
}

func TestLoadWithNoFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := Load(); !errors.Is(err, ErrNoRoots) {
		t.Fatalf("Load err = %v, want ErrNoRoots", err)
	}
	if got := ErrNoRoots.Error(); got != "no workspace roots configured" {
		t.Fatalf("ErrNoRoots = %q, want it to say workspace", got)
	}
}
