package castroots

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// home gives the test its own home folder and cast settings, and returns
// the home with its symlinks resolved (a macOS temp folder is under /var,
// which is /private/var).
func home(t *testing.T) string {
	t.Helper()
	h, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	return h
}

func writeHomeRoots(t *testing.T, h, body string) {
	t.Helper()
	mkdir(t, filepath.Join(h, ".config", "cast"))
	if err := os.WriteFile(Path(), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readRoots(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const todaysFile = `# Added by the migration from the old Mac (same roots as there).
workspace:~/dotfiles
workspace:~/bettor-help
~/GitHub/
workspace:~/learning-with-court
workspace:~/subaud-start
`

func TestTodaysFileReadsAsBefore(t *testing.T) {
	h := home(t)
	for _, d := range []string{"dotfiles", "bettor-help", "GitHub/tools-workspace/tackle", "GitHub/other", "learning-with-court", "subaud-start/docs"} {
		mkdir(t, filepath.Join(h, d))
	}
	writeHomeRoots(t, h, todaysFile)

	wantLines := []Line{
		{Kind: KindWorkspace, Path: "~/dotfiles"},
		{Kind: KindWorkspace, Path: "~/bettor-help"},
		{Kind: KindRoot, Path: "~/GitHub/"},
		{Kind: KindWorkspace, Path: "~/learning-with-court"},
		{Kind: KindWorkspace, Path: "~/subaud-start"},
	}
	if got := Parse([]byte(todaysFile)); !slices.Equal(got, wantLines) {
		t.Fatalf("Parse = %+v, want %+v", got, wantLines)
	}

	r, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(h, "GitHub")}; !slices.Equal(r.Roots, want) {
		t.Errorf("Roots = %v, want %v", r.Roots, want)
	}
	single := []string{"dotfiles", "bettor-help", "learning-with-court", "subaud-start"}
	var wantFolders []string
	for _, n := range single {
		wantFolders = append(wantFolders, filepath.Join(h, n))
	}
	if !slices.Equal(r.Workspaces, wantFolders) {
		t.Errorf("Workspaces = %v, want %v", r.Workspaces, wantFolders)
	}
	if want := append([]string{filepath.Join(h, "GitHub/other"), filepath.Join(h, "GitHub/tools-workspace")}, wantFolders...); !slices.Equal(r.Folders(), want) {
		t.Errorf("Folders = %v, want %v", r.Folders(), want)
	}
	for dir, want := range map[string]string{
		"dotfiles":                      "dotfiles",
		"bettor-help":                   "bettor-help",
		"learning-with-court":           "learning-with-court",
		"subaud-start/docs":             "subaud-start",
		"GitHub/tools-workspace/tackle": "tools-workspace",
		"GitHub/other":                  "other",
	} {
		if got, ok := r.NameFor(filepath.Join(h, dir)); !ok || got != want {
			t.Errorf("NameFor(%s) = %q, %v; want %q", dir, got, ok, want)
		}
	}
	if got, ok := r.NameFor(filepath.Join(h, "GitHub")); ok {
		t.Errorf("NameFor(GitHub) = %q, want none", got)
	}
	for _, n := range append(single, "tools-workspace", "other") {
		want := filepath.Join(h, n)
		if !slices.Contains(single, n) {
			want = filepath.Join(h, "GitHub", n)
		}
		if got, ok := r.DirFor(n); !ok || got != want {
			t.Errorf("DirFor(%s) = %q, %v; want %q", n, got, ok, want)
		}
	}
	if len(r.Named) != len(single) {
		t.Fatalf("Named = %+v, want %d workspaces", r.Named, len(single))
	}
	for i, n := range single {
		w := r.Named[i]
		if w.Name != n || !slices.Equal(w.Folders, []string{filepath.Join(h, n)}) || w.Place != "" {
			t.Errorf("Named[%d] = %+v, want %s with its one folder and no place", i, w, n)
		}
	}
}

func TestNamedLinesParse(t *testing.T) {
	got := Parse([]byte("workspace(shop):~/code/shop-api\nworkspace(shop): ~/code/shop-web\nplans(shop):acme/shop-plans\nworkspace:~/dotfiles\n~/GitHub\n"))
	want := []Line{
		{Kind: KindWorkspace, Path: "~/code/shop-api", Name: "shop"},
		{Kind: KindWorkspace, Path: "~/code/shop-web", Name: "shop"},
		{Kind: KindPlans, Name: "shop", Place: "acme/shop-plans"},
		{Kind: KindWorkspace, Path: "~/dotfiles"},
		{Kind: KindRoot, Path: "~/GitHub"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Parse = %+v, want %+v", got, want)
	}
}

// A line that only looks like a named one is read as it was before named
// lines: a bare path.
func TestNamedLinesNeedAPlainName(t *testing.T) {
	for _, line := range []string{"workspace(my shop):~/x", "workspace():~/x", "plans(shop):acme", "plans(shop):acme/a/b", "plans(sh op):acme/plans"} {
		got, ok := ParseLine(line)
		if want := (Line{Kind: KindRoot, Path: line}); !ok || got != want {
			t.Errorf("ParseLine(%q) = %+v, %v; want %+v", line, got, ok, want)
		}
	}
	if _, ok := ParseLine("workspace(shop):"); ok {
		t.Error("a named line with no path was read")
	}
}

func TestNamedLinesLoadOneWorkspaceOfSeveralFolders(t *testing.T) {
	h := home(t)
	api := mkdir(t, filepath.Join(h, "code/shop-api"))
	web := mkdir(t, filepath.Join(h, "code/shop-web"))
	docs := mkdir(t, filepath.Join(h, "code/shop-api/docs"))
	dot := mkdir(t, filepath.Join(h, "dotfiles"))
	mkdir(t, filepath.Join(h, "GitHub/shop"))
	mkdir(t, filepath.Join(h, "GitHub/other"))
	writeHomeRoots(t, h, "plans(shop):acme/shop-plans\nworkspace(shop):~/code/shop-api\n~/GitHub\nworkspace(shop):~/code/shop-web\nworkspace(shop):~/code/gone\nworkspace(handbook):~/code/shop-api/docs\nworkspace:~/dotfiles\nplans(nobody):acme/none\n")

	r, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []Workspace{
		{Name: "shop", Folders: []string{api, web}, Place: "acme/shop-plans"},
		{Name: "handbook", Folders: []string{docs}},
		{Name: "dotfiles", Folders: []string{dot}},
	}
	if !equalWorkspaces(r.Named, want) {
		t.Errorf("Named = %+v, want %+v", r.Named, want)
	}
	if want := []string{api, web, docs, dot}; !slices.Equal(r.Workspaces, want) {
		t.Errorf("Workspaces = %v, want %v", r.Workspaces, want)
	}
	for dir, want := range map[string]string{
		api:                               "shop",
		filepath.Join(web, "src"):         "shop",
		filepath.Join(api, "cmd"):         "shop",
		docs:                              "handbook",
		filepath.Join(docs, "a", "b"):     "handbook",
		dot:                               "dotfiles",
		filepath.Join(h, "GitHub/shop/x"): "shop",
	} {
		if got, ok := r.NameFor(dir); !ok || got != want {
			t.Errorf("NameFor(%s) = %q, %v; want %q", dir, got, ok, want)
		}
	}
	if got, ok := r.DirFor("shop"); !ok || got != api {
		t.Errorf("DirFor(shop) = %q, %v; want %q", got, ok, api)
	}
	if got, ok := r.DirFor("handbook"); !ok || got != docs {
		t.Errorf("DirFor(handbook) = %q, %v; want %q", got, ok, docs)
	}

	all, err := Workspaces()
	if err != nil {
		t.Fatal(err)
	}
	want[0].Folders = []string{api, web, filepath.Join(h, "GitHub/shop")}
	want = append(want, Workspace{Name: "other", Folders: []string{filepath.Join(h, "GitHub/other")}})
	if !equalWorkspaces(all, want) {
		t.Errorf("Workspaces() = %+v, want %+v", all, want)
	}
}

// The deepest folder wins whichever line comes first.
func TestNamedLinesDeepestFolderWins(t *testing.T) {
	h := home(t)
	inner := mkdir(t, filepath.Join(h, "a/b"))
	writeHomeRoots(t, h, "workspace(inner):~/a/b\nworkspace(outer):~/a\n")
	r, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := r.NameFor(filepath.Join(inner, "c")); got != "inner" {
		t.Errorf("NameFor(a/b/c) = %q, want inner", got)
	}
	if got, _ := r.NameFor(filepath.Join(h, "a/z")); got != "outer" {
		t.Errorf("NameFor(a/z) = %q, want outer", got)
	}
}

func equalWorkspaces(a, b []Workspace) bool {
	return slices.EqualFunc(a, b, func(x, y Workspace) bool {
		return x.Name == y.Name && x.Place == y.Place && slices.Equal(x.Folders, y.Folders)
	})
}

func TestAddWorkspaceMakesTheFile(t *testing.T) {
	h := home(t)
	mkdir(t, filepath.Join(h, "code/shop-api"))
	if err := AddWorkspace("~/code/shop-api", "shop", "acme/shop-plans"); err != nil {
		t.Fatal(err)
	}
	if got, want := readRoots(t), "workspace(shop):~/code/shop-api\nplans(shop):acme/shop-plans\n"; got != want {
		t.Fatalf("roots = %q, want %q", got, want)
	}
	r, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []Workspace{{Name: "shop", Folders: []string{filepath.Join(h, "code/shop-api")}, Place: "acme/shop-plans"}}
	if !equalWorkspaces(r.Named, want) {
		t.Fatalf("Named = %+v, want %+v", r.Named, want)
	}
}

func TestAddWorkspaceKeepsEveryOtherLine(t *testing.T) {
	h := home(t)
	for _, d := range []string{"code/shop-api", "code/shop-web", "dotfiles", "plain"} {
		mkdir(t, filepath.Join(h, d))
	}
	before := "# mine\n\n  workspace:~/dotfiles  \n~/GitHub/\nproject: ~/old\n# no newline at the end"
	writeHomeRoots(t, h, before)

	if err := AddWorkspace("~/code/shop-api", "shop", "acme/shop-plans"); err != nil {
		t.Fatal(err)
	}
	// A second folder of a workspace already written adds no plans line.
	if err := AddWorkspace("~/code/shop-web/", "shop", "acme/elsewhere"); err != nil {
		t.Fatal(err)
	}
	// A folder named as its own base name is written the plain way.
	if err := AddWorkspace("~/plain", "plain", ""); err != nil {
		t.Fatal(err)
	}
	want := before + "\nworkspace(shop):~/code/shop-api\nplans(shop):acme/shop-plans\nworkspace(shop):~/code/shop-web/\nworkspace:~/plain\n"
	if got := readRoots(t); got != want {
		t.Fatalf("roots = %q, want %q", got, want)
	}
	entries, err := os.ReadDir(filepath.Dir(Path()))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the settings folder holds %d files, want only roots", len(entries))
	}
}

func TestAddWorkspaceNamedAsItsFolderWithAPlace(t *testing.T) {
	h := home(t)
	mkdir(t, filepath.Join(h, "shop"))
	if err := AddWorkspace("~/shop", "", "acme/shop-plans"); err != nil {
		t.Fatal(err)
	}
	if got, want := readRoots(t), "workspace:~/shop\nplans(shop):acme/shop-plans\n"; got != want {
		t.Fatalf("roots = %q, want %q", got, want)
	}
}

func TestAddWorkspaceWritesNothingForAFolderAlreadyIn(t *testing.T) {
	h := home(t)
	api := mkdir(t, filepath.Join(h, "code/shop-api"))
	mkdir(t, filepath.Join(h, "dotfiles"))
	before := "workspace(shop):~/code/shop-api\nworkspace:~/dotfiles"
	writeHomeRoots(t, h, before)
	old := mtimeBack(t)

	for _, c := range [][2]string{{api, "shop"}, {"~/code/shop-api/", "shop"}, {"$HOME/dotfiles", "dotfiles"}, {"~/dotfiles", ""}} {
		if err := AddWorkspace(c[0], c[1], "acme/shop-plans"); err != nil {
			t.Fatalf("AddWorkspace(%s, %s): %v", c[0], c[1], err)
		}
	}
	if got := readRoots(t); got != before {
		t.Fatalf("roots = %q, want it untouched", got)
	}
	if fi, err := os.Stat(Path()); err != nil || !fi.ModTime().Equal(old) {
		t.Errorf("the roots file was written again")
	}
}

// mtimeBack sets the roots file's time an hour back and returns it.
func mtimeBack(t *testing.T) (old time.Time) {
	t.Helper()
	fi, err := os.Stat(Path())
	if err != nil {
		t.Fatal(err)
	}
	old = fi.ModTime().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(Path(), old, old); err != nil {
		t.Fatal(err)
	}
	return old
}

func TestAddWorkspaceRefuses(t *testing.T) {
	h := home(t)
	mkdir(t, filepath.Join(h, "code/shop-api/docs"))
	mkdir(t, filepath.Join(h, "code/my shop"))
	if err := os.WriteFile(filepath.Join(h, "code/file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	before := "workspace(shop):~/code/shop-api\n"
	writeHomeRoots(t, h, before)

	for _, c := range []struct{ folder, name, place, says string }{
		{"~/code/missing", "shop", "", "is not a folder"},
		{"~/code/file", "shop", "", "is not a folder"},
		{"", "shop", "", "no folder"},
		{"code/shop-api", "shop", "", "is not a folder"},
		{"~/code/shop-api", "store", "", "shop"},
		{"~/code/shop-api/", "shop-api", "", "shop"},
		{"~/code/shop-api/docs", "my shop", "", "letters"},
		{"~/code/shop-api/docs", "handbook", "acme", "owner/repo"},
		{"~/code/my shop", "", "acme/plans", "letters"},
	} {
		err := AddWorkspace(c.folder, c.name, c.place)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("AddWorkspace(%q, %q, %q) = %v, want an error saying %q", c.folder, c.name, c.place, err, c.says)
		}
	}
	if err := AddWorkspace("~/code/shop-api", "store", ""); !errors.Is(err, ErrHeld) {
		t.Errorf("a folder another workspace holds: err = %v, want ErrHeld", err)
	}
	if got := readRoots(t); got != before {
		t.Fatalf("roots = %q, want it untouched", got)
	}
	// A folder inside another workspace's folder is its own workspace.
	if err := AddWorkspace("~/code/shop-api/docs", "handbook", ""); err != nil {
		t.Fatal(err)
	}
	// A folder whose base name is no plain name is still a workspace: line.
	if err := AddWorkspace("~/code/my shop", "", ""); err != nil {
		t.Fatal(err)
	}
	if got, want := readRoots(t), before+"workspace(handbook):~/code/shop-api/docs\nworkspace:~/code/my shop\n"; got != want {
		t.Fatalf("roots = %q, want %q", got, want)
	}
}

// A roots file that is a link (kept in a dotfiles repo) stays a link.
func TestAddWorkspaceWritesThroughALink(t *testing.T) {
	h := home(t)
	mkdir(t, filepath.Join(h, "shop"))
	real := filepath.Join(mkdir(t, filepath.Join(h, "dotfiles")), "roots")
	if err := os.WriteFile(real, []byte("~/GitHub\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mkdir(t, filepath.Dir(Path()))
	if err := os.Symlink(real, Path()); err != nil {
		t.Fatal(err)
	}
	if err := AddWorkspace("~/shop", "store", ""); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(real)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), "~/GitHub\nworkspace(store):~/shop\n"; got != want {
		t.Fatalf("the linked file = %q, want %q", got, want)
	}
	if fi, err := os.Lstat(Path()); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the roots file is no longer a link")
	}
	if fi, err := os.Stat(real); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the file's mode changed")
	}
}
