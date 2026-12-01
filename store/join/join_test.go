package join_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/join"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// day is the date the tests run on.
var day = time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)

func now() time.Time { return day }

// signedIn gives this test its own billet config folder, signed in to the
// test server at origin as a person.
func signedIn(t *testing.T, origin string) {
	t.Helper()
	t.Setenv("BILLET_HOME", t.TempDir())
	sessions := map[string]any{
		"default": origin,
		"sessions": map[string]any{origin: map[string]any{
			"email": "court@example.com", "accessToken": "at", "refreshToken": "rt",
			"expires": time.Now().Add(time.Hour), "ends": time.Now().Add(24 * time.Hour),
		}},
	}
	b, err := json.Marshal(sessions)
	if err != nil {
		t.Fatal(err)
	}
	dir := tools.ConfigDir("billet")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func joined(t *testing.T, origin string, ejecting ...wire.Tool) {
	t.Helper()
	j := billet.JoinSetting{Address: origin, Workspace: "ws"}
	if len(ejecting) > 0 {
		j.Ejecting, j.ToCopy = true, ejecting
	}
	if err := billet.SaveJoin(j); err != nil {
		t.Fatal(err)
	}
}

// onServer is the tool's store in workspace ws on the test server, opened
// directly.
func onServer(t *testing.T, srv *storetest.Server, tool wire.Tool) store.Store {
	t.Helper()
	st, err := billet.Open(billet.Machine(srv.URL, func(context.Context, *http.Request, string) error { return nil }, nil), "ws", tool, billet.StoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func put(t *testing.T, st store.Store, sk, data string) int64 {
	t.Helper()
	seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{
		{Put: &wire.Item{Key: wire.Key{PK: "plan", SK: sk}, Data: json.RawMessage(data)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return seq
}

func get(t *testing.T, st store.Store, sk string) (wire.Item, error) {
	t.Helper()
	return st.Get(context.Background(), wire.Key{PK: "plan", SK: sk})
}

// localDB writes items into a local database at path, as the tool had it
// before joining.
func localDB(t *testing.T, path string, tool wire.Tool, items map[string]string) {
	t.Helper()
	st, err := local.Open(context.Background(), path, tool, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(items))
	for k := range items {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		put(t, st, k, items[k])
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, tool wire.Tool, path string, opts join.Options) store.Store {
	t.Helper()
	opts.Now = now
	st, err := join.Open(context.Background(), tool, path, opts)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// A joined machine's Open is the billet backend for its workspace, signed
// as the person: what it writes is in billet.
func TestJoinedOpenPicksBillet(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	joined(t, srv.URL)
	st := open(t, wire.Diazo, filepath.Join(t.TempDir(), "diazo.db"), join.Options{})
	put(t, st, "p1", `"mine"`)
	if it, err := get(t, onServer(t, srv, wire.Diazo), "p1"); err != nil || string(it.Data) != `"mine"` {
		t.Fatalf("billet has %+v, %v; want the joined store's write", it, err)
	}
}

// The first joined open copies the local database into billet and renames
// it aside with its date; the second finds no database and imports nothing.
func TestTheFirstJoinedOpenImportsAndRenamesAndTheSecondImportsNothing(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	dir := t.TempDir()
	path := filepath.Join(dir, "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"p1": `1`, "p2": `2`, "p3": `3`})
	joined(t, srv.URL)

	open(t, wire.Diazo, path, join.Options{})
	remote := onServer(t, srv, wire.Diazo)
	for sk, want := range map[string]string{"p1": "1", "p2": "2", "p3": "3"} {
		if it, err := get(t, remote, sk); err != nil || string(it.Data) != want {
			t.Errorf("billet's %s = %+v, %v; want %s", sk, it, err, want)
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the local database is still at %s: %v", path, err)
	}
	if _, err := os.Stat(path + ".joined-2026-12-01"); err != nil {
		t.Errorf("no database kept aside: %v", err)
	}
	head := put(t, remote, "probe", `0`)

	open(t, wire.Diazo, path, join.Options{})
	if next := put(t, remote, "probe", `0`); next != head+1 {
		t.Fatalf("the second open wrote to billet: sequence %d after %d", next, head)
	}
}

// An import cut off midway leaves some items in billet; the next open
// writes only those still absent, so none is written twice and none that
// changed in billet since is overwritten.
func TestAnInterruptedImportResumesWithoutDuplicates(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"p1": `1`, "p2": `2`, "p3": `3`})
	remote := onServer(t, srv, wire.Diazo)
	put(t, remote, "p1", `1`)
	seq2 := put(t, remote, "p2", `"changed in billet"`)
	joined(t, srv.URL)

	open(t, wire.Diazo, path, join.Options{})
	if it, err := get(t, remote, "p2"); err != nil || it.Seq != seq2 || string(it.Data) != `"changed in billet"` {
		t.Errorf("p2 = %+v, %v; want billet's own, untouched at %d", it, err, seq2)
	}
	if it, err := get(t, remote, "p3"); err != nil || string(it.Data) != "3" {
		t.Errorf("p3 = %+v, %v; want it imported", it, err)
	}
	r, err := remote.Query(context.Background(), wire.QueryRequest{PK: "plan"})
	if err != nil || len(r.Items) != 3 {
		t.Fatalf("billet holds %d items (%v), want 3", len(r.Items), err)
	}
}

func mine(it wire.Item) bool { return strings.HasPrefix(string(it.Data), `"mine`) }

// Eject copies only the items the tool's rule says are yours into a fresh
// local database, leaves billet's copy, takes the tool off the list, and
// removes the setting once the last tool is done.
func TestEjectCopiesOutOnlyOwnedItemsAndTheSettingGoesWhenEveryToolIsDone(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	dir := t.TempDir()
	diazo := onServer(t, srv, wire.Diazo)
	put(t, diazo, "p1", `"mine 1"`)
	put(t, diazo, "p2", `"theirs"`)
	put(t, diazo, "p3", `"mine 3"`)
	if _, err := diazo.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "plan", SK: "p3"}}}}); err != nil {
		t.Fatal(err)
	}
	put(t, onServer(t, srv, wire.Muster), "t1", `"mine t"`)
	joined(t, srv.URL, wire.Diazo, wire.Muster)

	path := filepath.Join(dir, "diazo.db")
	st := open(t, wire.Diazo, path, join.Options{Owns: mine})
	if _, ok := st.(*local.Store); !ok {
		t.Fatalf("an ejected tool opened %T, want the local backend", st)
	}
	if it, err := get(t, st, "p1"); err != nil || string(it.Data) != `"mine 1"` {
		t.Errorf("local p1 = %+v, %v; want it copied", it, err)
	}
	for _, sk := range []string{"p2", "p3"} {
		if _, err := get(t, st, sk); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("local %s: %v; want not copied", sk, err)
		}
	}
	if _, err := get(t, diazo, "p2"); err != nil {
		t.Errorf("billet lost p2: %v", err)
	}
	j, ok, err := billet.LoadJoin()
	if err != nil || !ok || !j.Ejecting || !slices.Equal(j.ToCopy, []wire.Tool{wire.Muster}) {
		t.Fatalf("setting = %+v, %v, %v; want ejecting with muster left", j, ok, err)
	}
	_ = st.Close()

	open(t, wire.Diazo, path, join.Options{Owns: mine}) // done already: opens its local database
	open(t, wire.Muster, filepath.Join(dir, "muster.db"), join.Options{Owns: mine})
	if _, ok, err := billet.LoadJoin(); ok || err != nil {
		t.Fatalf("the setting is still there (%v) once every tool is done", err)
	}
}

// Eject never overwrites a local database that is already there.
func TestEjectRefusesToOverwriteALocalDatabase(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"old": `"kept"`})
	joined(t, srv.URL, wire.Diazo)
	_, err := join.Open(context.Background(), wire.Diazo, path, join.Options{Owns: mine, Now: now})
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("Open = %v, want a refusal naming %s", err, path)
	}
	st, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if it, err := get(t, st, "old"); err != nil || string(it.Data) != `"kept"` {
		t.Fatalf("the local database changed: %+v, %v", it, err)
	}
}

// putFile puts a printed file into st and, when commit is set, records it
// on the pointer as a tool does.
func putFile(t *testing.T, st store.Store, path, data, commit string) {
	t.Helper()
	ctx := context.Background()
	it, err := st.PutFile(ctx, path, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if commit == "" {
		return
	}
	var p wire.FilePointer
	if err := json.Unmarshal(it.Data, &p); err != nil {
		t.Fatal(err)
	}
	p.Commit = commit
	b, _ := json.Marshal(p)
	if _, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: it.Key, Data: b}, If: &wire.Condition{Seq: it.Seq}}}}); err != nil {
		t.Fatal(err)
	}
}

// wantFile checks the file at path in st has data and its pointer commit.
func wantFile(t *testing.T, st store.Store, path, data, commit string) {
	t.Helper()
	got, it, err := st.GetFile(context.Background(), path)
	if err != nil {
		t.Errorf("GetFile %s: %v", path, err)
		return
	}
	var p wire.FilePointer
	_ = json.Unmarshal(it.Data, &p)
	if string(got) != data || p.Commit != commit {
		t.Errorf("%s = %q at commit %q, want %q at %q", path, got, p.Commit, data, commit)
	}
}

// Joining copies each printed file with its bytes and its pointer's commit,
// only where billet has no file at that path.
func TestTheJoinImportCopiesPrintedFilesAbsentOnly(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	src, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, src, "plans/a.md", "# a", "c1")
	putFile(t, src, "plans/b.md", "# b, local", "")
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	remote := onServer(t, srv, wire.Diazo)
	putFile(t, remote, "plans/b.md", "# b, billet's", "cb")
	joined(t, srv.URL)

	open(t, wire.Diazo, path, join.Options{})
	wantFile(t, remote, "plans/a.md", "# a", "c1")
	wantFile(t, remote, "plans/b.md", "# b, billet's", "cb")
}

// Ejecting copies the printed files whose pointer items the tool's rule
// says are yours, with their bytes and commits, and no others.
func TestEjectCopiesOutOnlyOwnedPrintedFiles(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	remote := onServer(t, srv, wire.Diazo)
	putFile(t, remote, "mine/a.md", "# mine", "c1")
	putFile(t, remote, "theirs/b.md", "# theirs", "")
	joined(t, srv.URL, wire.Diazo)
	owns := func(it wire.Item) bool { return it.PK == wire.FilePartition && strings.HasPrefix(it.SK, "mine/") }

	st := open(t, wire.Diazo, filepath.Join(t.TempDir(), "diazo.db"), join.Options{Owns: owns})
	wantFile(t, st, "mine/a.md", "# mine", "c1")
	if _, _, err := st.GetFile(context.Background(), "theirs/b.md"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("theirs/b.md: %v, want not copied", err)
	}
	wantFile(t, remote, "theirs/b.md", "# theirs", "")
}
