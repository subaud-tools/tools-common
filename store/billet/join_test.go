package billet_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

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

func sameJoin(a, b billet.Join) bool {
	return a.Address == b.Address && a.Workspace == b.Workspace && a.Folder == b.Folder && a.Agent == b.Agent &&
		a.Ejecting == b.Ejecting && slices.Equal(a.ToCopy, b.ToCopy) && slices.Equal(a.Joined, b.Joined)
}
