package billet_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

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
// folder is ~/<workspace>, or the whole machine on a workspace machine, and the
// next change writes the list. A folder beside the joined one isn't in it, one
// reached through a link is, a workspace left goes alone, also while another
// tool changes the list, and a file that can't be read, or a join that names no
// workspace, is an error: taken for no join, a tool would write where billet
// never gets it.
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
	link := filepath.Join(home, "link")
	if err := errors.Join(os.MkdirAll(filepath.Join(home, "acme", "web"), 0o700), os.Symlink(filepath.Join(home, "acme"), link)); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{filepath.Join(link, "web"), filepath.Join(link, "new")} {
		if _, ok := js.For(folder); !ok {
			t.Errorf("%s, in the joined folder through a link, counts as outside it", folder)
		}
	}
	if _, ok := (billet.Joins{{Workspace: "acme", Folder: link}}).For(filepath.Join(home, "acme", "web")); !ok {
		t.Error("a folder in one joined through a link counts as outside it")
	}
	// Muster is done leaving acme while tools is being joined: neither change is
	// lost. Without the lock it would be done well before the other writes.
	tools2 := billet.Join{Address: "https://billet.example", Workspace: "tools", Folder: filepath.Join(home, "tools")}
	var left chan error
	err = billet.ChangeJoins(func(js *billet.Joins) error {
		left = make(chan error, 1)
		go func() { left <- billet.DoneEjecting("acme", wire.Muster) }()
		time.Sleep(200 * time.Millisecond)
		*js = append(*js, tools2)
		return nil
	})
	if left != nil {
		err = errors.Join(err, <-left)
	}
	if err != nil {
		t.Fatal(err)
	}
	if left, err := billet.LoadJoins(); err != nil || len(left) != 1 || !sameJoin(left[0], tools2) {
		t.Fatalf("after leaving acme: %+v, %v; want the join of tools left", left, err)
	}

	writeJoinJSON(t, `{"address":"https://billet.example","workspace":"acme","agent":"/run/billet/state.sock"}`)
	js, err = billet.LoadJoins()
	if err != nil {
		t.Fatal(err)
	}
	if j, ok := js.For("/work/project"); !ok || j.Folder != "/" || j.Agent != "/run/billet/state.sock" {
		t.Errorf("a workspace machine's old form holds /work/project: %v, by %+v; want the whole machine, through its agent", ok, j)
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
			if _, err := os.ReadFile(path); err == nil {
				t.Log("skipped: this user reads a file whatever its permissions (root)")
				continue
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
