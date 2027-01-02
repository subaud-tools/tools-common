package billet_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/wire"
)

// configured gives the test its own billet config folder and home.
func configured(t *testing.T) string {
	t.Helper()
	t.Setenv("BILLET_HOME", t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func writeJoinJSON(t *testing.T, body string) {
	t.Helper()
	dir := tools.ConfigDir("billet")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "join.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// join.json in the single form billet wrote before reads as one join whose
// folder is ~/<workspace>, and the next change writes the list. A folder
// beside the joined one isn't in it, a workspace left goes alone, and a file
// that can't be read, or a join that names no workspace, is an error: taken
// for no join, a tool would write where billet never gets it.
func TestTheOldSingleFormReadsAsOneJoin(t *testing.T) {
	home := configured(t)
	writeJoinJSON(t, `{"address":"https://billet.example","workspace":"acme","ejecting":true,"toCopy":["muster"],"joined":["diazo","muster"]}`)
	js, err := billet.LoadJoins()
	if err != nil {
		t.Fatal(err)
	}
	want := billet.Join{
		Address: "https://billet.example", Workspace: "acme", Folder: filepath.Join(home, "acme"),
		Ejecting: true, ToCopy: []wire.Tool{wire.Muster}, Joined: []wire.Tool{wire.Diazo, wire.Muster},
	}
	if len(js) != 1 || !sameJoin(js[0], want) {
		t.Fatalf("joins %+v, want one: %+v", js, want)
	}
	if err := billet.ChangeJoins(func(*billet.Joins) error { return nil }); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(tools.ConfigDir("billet"), "join.json"))
	if err != nil {
		t.Fatal(err)
	}
	if again, err := billet.LoadJoins(); err != nil || len(again) != 1 || !sameJoin(again[0], want) {
		t.Fatalf("after a change: %+v, %v; file %s", again, err, b)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil || top["joins"] == nil || top["address"] != nil {
		t.Fatalf("the change kept the old form:\n%s", b)
	}

	if _, ok := js.For(filepath.Join(home, "acme", "web")); !ok {
		t.Error("a folder in the joined one counts as outside it")
	}
	if _, ok := js.For(filepath.Join(home, "acme-private")); ok {
		t.Error("a folder beside the joined one counts as inside it")
	}
	tools2 := billet.Join{Address: "https://billet.example", Workspace: "tools", Folder: filepath.Join(home, "tools")}
	if err := billet.ChangeJoins(func(js *billet.Joins) error { *js = append(*js, tools2); return nil }); err != nil {
		t.Fatal(err)
	}
	if err := billet.DoneEjecting("acme", wire.Muster); err != nil {
		t.Fatal(err)
	}
	if left, err := billet.LoadJoins(); err != nil || len(left) != 1 || !sameJoin(left[0], tools2) {
		t.Fatalf("after leaving acme: %+v, %v; want the join of tools left", left, err)
	}

	path := filepath.Join(tools.ConfigDir("billet"), "join.json")
	for what, body := range map[string]string{
		"a damaged file":                 `{"joins":[{"address":"https://billet.example","workspace":"ac`,
		"a join of no workspace":         `{"joins":[{"address":"https://billet.example","folder":"/tmp"}]}`,
		"an old form with nothing in it": `{"address":"","workspace":""}`,
		"a file that can't be read":      `{"joins":[]}`,
	} {
		writeJoinJSON(t, body)
		if what == "a file that can't be read" {
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
		}
		if js, err := billet.LoadJoins(); err == nil {
			t.Errorf("%s reads as the joins %+v, want an error", what, js)
		}
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// A workspace machine's old setting, written by billet-agent with its
// socket, is the whole machine: folder /.
func TestTheOldFormWithAnAgentIsTheWholeMachine(t *testing.T) {
	configured(t)
	writeJoinJSON(t, `{"address":"https://billet.example","workspace":"acme","agent":"/run/billet/state.sock"}`)
	js, err := billet.LoadJoins()
	if err != nil || len(js) != 1 || js[0].Folder != "/" {
		t.Fatalf("joins %+v, %v; want one with folder /", js, err)
	}
}

func sameJoin(a, b billet.Join) bool {
	return a.Address == b.Address && a.Workspace == b.Workspace && a.Folder == b.Folder && a.Agent == b.Agent &&
		a.Ejecting == b.Ejecting && slices.Equal(a.ToCopy, b.ToCopy) && slices.Equal(a.Joined, b.Joined)
}

// Two joins saved read back as they were, in order; with none there is
// no file and an empty list.
func TestTwoJoinsSavedReadBack(t *testing.T) {
	configured(t)
	if js, err := billet.LoadJoins(); err != nil || len(js) != 0 {
		t.Fatalf("no file: %+v, %v", js, err)
	}
	want := billet.Joins{
		{Address: "https://billet.example", Workspace: "acme", Folder: "/home/c/work/acme", Joined: []wire.Tool{wire.Diazo}},
		{Address: "https://billet.example", Workspace: "tools", Folder: "/home/c/tools", Agent: "/s.sock"},
	}
	if err := billet.SaveJoins(want); err != nil {
		t.Fatal(err)
	}
	got, err := billet.LoadJoins()
	if err != nil || len(got) != 2 || !sameJoin(got[0], want[0]) || !sameJoin(got[1], want[1]) {
		t.Fatalf("read back %+v, %v; want %+v", got, err, want)
	}
}

// For is the join whose folder holds the folder, the longest when one
// sits inside another; none for a folder in no join. A folder / holds
// every folder.
func TestForPicksTheLongestPrefix(t *testing.T) {
	js := billet.Joins{
		{Workspace: "work", Folder: "/home/c/work"},
		{Workspace: "acme", Folder: "/home/c/work/acme/"},
	}
	for folder, want := range map[string]string{
		"/home/c/work/acme":         "acme",
		"/home/c/work/acme/web/src": "acme",
		"/home/c/work/acme2":        "work",
		"/home/c/work/./other/..":   "work",
		"/home/c/workshop":          "",
		"/home/c":                   "",
	} {
		j, ok := js.For(folder)
		if ok != (want != "") || j.Workspace != want {
			t.Errorf("For(%s) = %q, %v; want %q", folder, j.Workspace, ok, want)
		}
	}
	machine := billet.Joins{{Workspace: "acme", Folder: "/"}}
	if j, ok := machine.For("/anything/at/all"); !ok || j.Workspace != "acme" {
		t.Errorf("folder / missed: %+v, %v", j, ok)
	}
}

// Overlaps names the join a new folder would sit inside, or around, and
// none for a folder beside every join.
func TestOverlapsCatchesInsideAndAround(t *testing.T) {
	js := billet.Joins{{Workspace: "acme", Folder: "/home/c/work/acme"}}
	for folder, want := range map[string]string{
		"/home/c/work/acme/web": "acme",
		"/home/c/work":          "acme",
		"/home/c/work/acme":     "acme",
		"/home/c/work/acme2":    "",
		"/home/c/tools":         "",
	} {
		j, ok := js.Overlaps(folder)
		if ok != (want != "") || j.Workspace != want {
			t.Errorf("Overlaps(%s) = %q, %v; want %q", folder, j.Workspace, ok, want)
		}
	}
}

// DoneEjecting for one workspace takes the tool off that join's list, and
// removes that join alone once its list is empty; the file goes with the
// last join.
func TestDoneEjectingRemovesOnlyThatJoin(t *testing.T) {
	configured(t)
	if err := billet.SaveJoins(billet.Joins{
		{Address: "a", Workspace: "acme", Folder: "/w/acme", Ejecting: true, ToCopy: []wire.Tool{wire.Diazo, wire.Muster}},
		{Address: "a", Workspace: "tools", Folder: "/w/tools", ToCopy: []wire.Tool{wire.Diazo}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := billet.DoneEjecting("acme", wire.Diazo); err != nil {
		t.Fatal(err)
	}
	js, _ := billet.LoadJoins()
	if len(js) != 2 || !slices.Equal(js[0].ToCopy, []wire.Tool{wire.Muster}) || !slices.Equal(js[1].ToCopy, []wire.Tool{wire.Diazo}) {
		t.Fatalf("after diazo: %+v", js)
	}
	if err := billet.DoneEjecting("acme", wire.Muster); err != nil {
		t.Fatal(err)
	}
	js, _ = billet.LoadJoins()
	if len(js) != 1 || js[0].Workspace != "tools" {
		t.Fatalf("after muster: %+v, want tools alone", js)
	}
	if err := billet.ChangeJoins(func(js *billet.Joins) error { (*js)[0].Ejecting = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := billet.DoneEjecting("tools", wire.Diazo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tools.ConfigDir("billet"), "join.json")); !os.IsNotExist(err) {
		t.Fatalf("join.json is still there with no join: %v", err)
	}
}

// For and Overlaps see through a symlink on either side: a folder reached
// through a linked parent is in the join of its real path, and back.
func TestForAndOverlapsResolveSymlinks(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real", "work")
	if err := os.MkdirAll(filepath.Join(real, "acme", "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	byReal := billet.Joins{{Workspace: "acme", Folder: filepath.Join(real, "acme")}}
	if j, ok := byReal.For(filepath.Join(link, "acme", "web")); !ok || j.Workspace != "acme" {
		t.Errorf("For through the link = %+v, %v; want acme", j, ok)
	}
	if j, ok := byReal.Overlaps(link); !ok || j.Workspace != "acme" {
		t.Errorf("Overlaps of the link = %+v, %v; want acme, which it holds", j, ok)
	}
	byLink := billet.Joins{{Workspace: "acme", Folder: filepath.Join(link, "acme")}}
	if j, ok := byLink.For(filepath.Join(real, "acme", "web")); !ok || j.Workspace != "acme" {
		t.Errorf("For of the real path, joined through the link = %+v, %v; want acme", j, ok)
	}
	for _, parent := range []string{link, real} {
		child := filepath.Join(parent, "acme", "sub")
		if j, ok := byLink.For(child); !ok || j.Workspace != "acme" {
			t.Errorf("For of missing %s = %q, %v; want acme, true", child, j.Workspace, ok)
		}
	}
	// A saved join can name a folder that hasn't been made yet.
	pending := filepath.Join(link, "tools")
	physical, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	byPhysical := billet.Joins{{Workspace: "tools", Folder: filepath.Join(physical, "tools")}}
	if j, ok := byPhysical.For(pending); !ok || j.Workspace != "tools" {
		t.Errorf("For pending alias of physical join = %+v, %v; want tools", j, ok)
	}
	byMissing := billet.Joins{{Workspace: "tools", Folder: pending}}
	for _, path := range []string{pending, filepath.Join(pending, "web")} {
		if j, ok := byMissing.For(path); !ok || j.Workspace != "tools" {
			t.Errorf("For of pending join %s = %q, %v; want tools, true", path, j.Workspace, ok)
		}
	}
	if j, ok := byLink.For(filepath.Join(link, "acme2")); ok {
		t.Errorf("For of sibling acme2 = %+v, true; want no join", j)
	}
}

// A join with no folder is refused when read, naming its workspace.
func TestAJoinWithNoFolderIsRefused(t *testing.T) {
	configured(t)
	writeJoinJSON(t, `{"joins":[{"address":"a","workspace":"acme","folder":"/w/acme"},{"address":"a","workspace":"tools"}]}`)
	if js, err := billet.LoadJoins(); err == nil || !strings.Contains(err.Error(), "tools") {
		t.Fatalf("LoadJoins = %+v, %v; want a refusal naming tools", js, err)
	}
}

// A join that names no workspace or no deployment, in either form, is
// refused naming join.json: the exact file an old muster wrote over the
// new form on two billet machines among them.
func TestAJoinWithNoWorkspaceIsRefused(t *testing.T) {
	for name, body := range map[string]string{
		"old form, as seen": `{"address":"","workspace":"","joined":["muster"]}`,
		"old, no address":   `{"address":"","workspace":"acme"}`,
		"new, no workspace": `{"joins":[{"address":"https://billet.example","workspace":"","folder":"/"}]}`,
		"new, no address":   `{"joins":[{"address":"","workspace":"acme","folder":"/"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			configured(t)
			writeJoinJSON(t, body)
			js, err := billet.LoadJoins()
			if err == nil || !strings.Contains(err.Error(), "join.json") || !strings.Contains(err.Error(), "names no workspace") {
				t.Fatalf("LoadJoins = %+v, %v; want a refusal naming join.json that says it names no workspace", js, err)
			}
		})
	}
}
