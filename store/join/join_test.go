package join_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

// loadJoin is the machine's one join; false with none.
func loadJoin() (billet.Join, bool, error) {
	js, err := billet.LoadJoins()
	if err != nil || len(js) == 0 {
		return billet.Join{}, false, err
	}
	return js[0], true, nil
}

// saveJoin makes j, with folder / when it has none, the machine's one join.
func saveJoin(j billet.Join) error {
	if j.Folder == "" {
		j.Folder = "/"
	}
	return billet.SaveJoins(billet.Joins{j})
}

func joined(t *testing.T, origin string, ejecting ...wire.Tool) {
	t.Helper()
	j := billet.Join{Address: origin, Workspace: "ws"}
	if len(ejecting) > 0 {
		j.Ejecting, j.ToCopy = true, ejecting
	}
	if err := saveJoin(j); err != nil {
		t.Fatal(err)
	}
}

// copyAt is the path of a join's copy for a tool whose local database is
// in dir: <dir>/<address as one path segment>/<workspace>.db.
func copyAt(dir, origin, ws string) string {
	return filepath.Join(dir, strings.ReplaceAll(strings.TrimPrefix(origin, "http://"), ":", "_"), ws+".db")
}

// all says every item belongs to every folder.
func all(wire.Item, string) bool { return true }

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
		{Put: &wire.Item{Key: wire.Key{PK: "plan", SK: sk}, Index1: &wire.Key{PK: "list", SK: sk}, Data: json.RawMessage(data)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return seq
}

// get is sk in st, which must be in the list put puts it in too: a tool draws
// its page from such lists, so an item missing there is gone to the person.
func get(t *testing.T, st store.Store, sk string) (wire.Item, error) {
	t.Helper()
	it, err := st.Get(context.Background(), wire.Key{PK: "plan", SK: sk})
	if err == nil && !inList(t, st, it.Key) {
		t.Errorf("%s isn't in the list it belongs in", sk)
	}
	return it, err
}

// inList says whether the list holds k.
func inList(t *testing.T, st store.Store, k wire.Key) bool {
	t.Helper()
	r, err := st.Query(context.Background(), wire.QueryRequest{Index: wire.Index1, PK: "list"})
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(r.Items, func(it wire.Item) bool { return it.Key == k })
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
	if opts.Now == nil {
		opts.Now = now
	}
	st, err := join.Open(context.Background(), tool, path, opts)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// count is how many live items the local database at path holds.
func count(t *testing.T, path string) int {
	t.Helper()
	st, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	n := 0
	if err := st.Each(context.Background(), func(wire.Item) error { n++; return nil }); err != nil {
		t.Fatal(err)
	}
	return n
}

// following is the follow record of the database at path.
func following(t *testing.T, path string) local.Follow {
	t.Helper()
	st, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	f, _, err := st.Follow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A machine that moves to another workspace opens that workspace's own
// copy, filled afresh; the first workspace's copy stays where it is.
func TestAnotherWorkspaceGetsItsOwnCopy(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	joined(t, srv.URL)
	dir := t.TempDir()
	path := filepath.Join(dir, "diazo.db")
	first := open(t, wire.Diazo, path, join.Options{})
	put(t, first, "old", `"ws's"`)
	_ = first.Close()
	if err := saveJoin(billet.Join{Address: srv.URL, Workspace: "ws2"}); err != nil {
		t.Fatal(err)
	}
	ws2, err := billet.Open(billet.Machine(srv.URL, func(context.Context, *http.Request, string) error { return nil }, nil), "ws2", wire.Diazo, billet.StoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws2.Close() })
	put(t, ws2, "new", `"ws2's"`)

	st := open(t, wire.Diazo, path, join.Options{})
	if it, err := get(t, st, "new"); err != nil || string(it.Data) != `"ws2's"` {
		t.Errorf("new = %+v, %v; want ws2's item", it, err)
	}
	if _, err := get(t, st, "old"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("old: %v; want ws's item only in ws's copy", err)
	}
	if f := following(t, copyAt(dir, srv.URL, "ws")); f.Workspace != "ws" {
		t.Errorf("ws's copy follows %+v, want ws's, where it was", f)
	}
}

// An import cut off midway leaves some items in billet; the next open
// writes only those still absent, so none is written twice and none that
// changed in billet since is overwritten, a printed file included.
func TestAnInterruptedImportResumesWithoutDuplicates(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"p1": `1`, "p2": `2`, "p3": `3`})
	src, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, src, "plans/a.md", "# a", "c1")
	putFile(t, src, "plans/b.md", "# b, local", "")
	_ = src.Close()
	remote := onServer(t, srv, wire.Diazo)
	putFile(t, remote, "plans/b.md", "# b, billet's", "cb")
	put(t, remote, "p1", `1`)
	seq2 := put(t, remote, "p2", `"changed in billet"`)
	joined(t, srv.URL)

	open(t, wire.Diazo, path, join.Options{Belongs: all})
	if it, err := get(t, remote, "p2"); err != nil || it.Seq != seq2 || string(it.Data) != `"changed in billet"` {
		t.Errorf("p2 = %+v, %v; want billet's own, untouched at %d", it, err, seq2)
	}
	if it, err := get(t, remote, "p3"); err != nil || string(it.Data) != "3" {
		t.Errorf("p3 = %+v, %v; want it imported", it, err)
	}
	wantFile(t, remote, "plans/a.md", "# a", "c1")
	wantFile(t, remote, "plans/b.md", "# b, billet's", "cb")
	r, err := remote.Query(context.Background(), wire.QueryRequest{PK: "plan"})
	if err != nil || len(r.Items) != 3 {
		t.Fatalf("billet holds %d items (%v), want 3", len(r.Items), err)
	}
}

// Eject brings the tool's copy, every item and printed file of it, what
// billet never got included, into the plain local database at the tool's
// path, where what was there already stays, and sets the copy aside; a
// tool whose copy was never whole fills it and brings it in; billet's copy stays,
// and the setting goes once every tool is done.
func TestEjectBringsTheCopyIntoThePlainDatabaseAndTheSettingGoesWhenEveryToolIsDone(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	dir := t.TempDir()
	path := filepath.Join(dir, "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"here": `"from before"`, "both": `"this device's"`})
	joined(t, srv.URL)
	st := open(t, wire.Diazo, path, join.Options{})
	put(t, st, "both", `"billet's"`)
	put(t, st, "p1", `"mine"`)
	put(t, st, "p2", `"theirs"`)
	put(t, st, "p3", `"gone"`)
	if _, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "plan", SK: "p3"}}}}); err != nil {
		t.Fatal(err)
	}
	putFile(t, st, "plans/a.md", "# a", "c1")
	srv.Offline(true)
	if _, err := st.Send(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "plan", SK: "unsent"}, Index1: &wire.Key{PK: "list", SK: "unsent"}, Data: json.RawMessage(`"waits"`)}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SendFile(context.Background(), "plans/unsent.md", []byte("# waits")); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	srv.Offline(false)
	put(t, onServer(t, srv, wire.Muster), "t1", `"muster's"`)
	// Leaving waits for every tool that opened its store in the workspace, by
	// the list the join keeps of them.
	j, _, err := loadJoin()
	if err != nil {
		t.Fatal(err)
	}
	joined(t, srv.URL, append(j.Joined, wire.Muster)...)

	st = open(t, wire.Diazo, path, join.Options{})
	wantFile(t, st, "plans/unsent.md", "# waits", "")
	for sk, want := range map[string]string{"p1": `"mine"`, "p2": `"theirs"`, "unsent": `"waits"`, "here": `"from before"`, "both": `"this device's"`} {
		if it, err := get(t, st, sk); err != nil || string(it.Data) != want {
			t.Errorf("local %s = %+v, %v; want %s kept", sk, it, err, want)
		}
	}
	if _, err := get(t, st, "p3"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("p3: %v; want still deleted", err)
	}
	wantFile(t, st, "plans/a.md", "# a", "c1")
	if _, err := get(t, onServer(t, srv, wire.Diazo), "p2"); err != nil {
		t.Errorf("billet lost p2: %v", err)
	}
	var ok bool
	j, ok, err = loadJoin()
	if err != nil || !ok || !j.Ejecting || !slices.Equal(j.ToCopy, []wire.Tool{wire.Muster}) {
		t.Fatalf("setting = %+v, %v, %v; want ejecting with muster left", j, ok, err)
	}
	_ = st.Close()
	if _, ok, err := followRecord(t, path); ok || err != nil {
		t.Fatalf("the database at %s follows billet (%v); want the plain one", path, err)
	}
	kept := copyAt(dir, srv.URL, "ws")
	if _, err := os.Stat(kept); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the copy is still at %s: %v", kept, err)
	}
	if _, err := os.Stat(kept + ".joined-2026-12-01"); err != nil {
		t.Errorf("the copy wasn't set aside: %v", err)
	}

	again := open(t, wire.Diazo, path, join.Options{}) // done already: the plain database
	if _, err := get(t, again, "p1"); err != nil {
		t.Errorf("opened again, p1: %v", err)
	}
	if _, err := os.Stat(kept); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("opening again made a database at %s: %v", kept, err)
	}
	// muster's copy was cut off as it was first filled: it isn't what billet has.
	mdir := t.TempDir()
	half, err := local.Open(context.Background(), copyAt(mdir, srv.URL, "ws"), wire.Muster, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := half.SetFollow(context.Background(), local.Follow{Address: srv.URL, Workspace: "ws"}); err != nil {
		t.Fatal(err)
	}
	_ = half.Close()
	muster := open(t, wire.Muster, filepath.Join(mdir, "muster.db"), join.Options{})
	if it, err := get(t, muster, "t1"); err != nil || string(it.Data) != `"muster's"` {
		t.Errorf("muster, whose copy was never whole, kept %+v, %v", it, err)
	}
	if _, ok, err := loadJoin(); ok || err != nil {
		t.Fatalf("the setting is still there (%v) once every tool is done", err)
	}
}

// followRecord reads the follow record of the database at path.
func followRecord(t *testing.T, path string) (local.Follow, bool, error) {
	t.Helper()
	st, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	return st.Follow(context.Background())
}

// Eject never overwrites a local database that is already there: an older
// version's own, whose items go into billet once the folder is joined, or what
// SQLite kept beside one that is gone, which can hold changes never saved into it.
func TestEjectRefusesToOverwriteALocalDatabase(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	dir := t.TempDir()
	cp := copyAt(dir, srv.URL, "ws")
	if err := os.MkdirAll(filepath.Dir(cp), 0o700); err != nil {
		t.Fatal(err)
	}
	localDB(t, cp, wire.Diazo, map[string]string{"old": `"kept"`})
	joined(t, srv.URL, wire.Diazo)
	_, err := join.Open(context.Background(), wire.Diazo, filepath.Join(dir, "diazo.db"), join.Options{Now: now})
	if err == nil || !strings.Contains(err.Error(), cp) {
		t.Fatalf("Open = %v, want a refusal naming %s", err, cp)
	}
	st, err := local.Open(context.Background(), cp, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if it, err := get(t, st, "old"); err != nil || string(it.Data) != `"kept"` {
		t.Fatalf("the local database changed: %+v, %v", it, err)
	}
	_ = st.Close()
	joined(t, srv.URL)
	open(t, wire.Diazo, filepath.Join(dir, "diazo.db"), join.Options{})
	if it, err := get(t, onServer(t, srv, wire.Diazo), "old"); err != nil || string(it.Data) != `"kept"` {
		t.Fatalf("once joined, billet has %+v, %v; want the local database's item", it, err)
	}

	for _, beside := range []string{"-wal", "-shm"} {
		dir := t.TempDir()
		left := copyAt(dir, srv.URL, "ws") + beside
		if err := os.MkdirAll(filepath.Dir(left), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(left, []byte("unsaved"), 0o600); err != nil {
			t.Fatal(err)
		}
		joined(t, srv.URL, wire.Diazo)
		if err := openErr(wire.Diazo, filepath.Join(dir, "diazo.db"), join.Options{}); err == nil || !strings.Contains(err.Error(), left) {
			t.Errorf("Open = %v, want a refusal naming %s", err, left)
		}
		if b, err := os.ReadFile(left); err != nil || string(b) != "unsaved" {
			t.Errorf("what was left at %s is now %q, %v", left, b, err)
		}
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
	if _, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: it.Key, Index1: &wire.Key{PK: "list", SK: path}, Data: b}, If: &wire.Condition{Seq: it.Seq}}}}); err != nil {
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
	if commit != "" && !inList(t, st, it.Key) {
		t.Errorf("%s isn't in the list it belongs in", path)
	}
}

// openErr opens tool's store and returns its error, closing a store that
// opened.
func openErr(tool wire.Tool, path string, opts join.Options) error {
	opts.Now = now
	st, err := join.Open(context.Background(), tool, path, opts)
	if err == nil {
		_ = st.Close()
	}
	return err
}

// An import billet refuses leaves the local database where it was.
func TestAFailedImportLeavesTheDatabase(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(broken.Close)
	signedIn(t, broken.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"p1": `1`})
	joined(t, broken.URL)
	if err := openErr(wire.Diazo, path, join.Options{Belongs: all}); err == nil {
		t.Fatal("an import billet refused succeeded")
	}
	if n := count(t, path); n != 1 {
		t.Fatalf("the database at %s holds %d items, want its 1 kept", path, n)
	}
	if m, _ := filepath.Glob(path + ".joined-*"); len(m) != 0 {
		t.Fatalf("renamed aside: %v", m)
	}
}

// A copy-out billet cuts off leaves nothing at the tool's path and the
// tool still on the list, so its next start tries again.
func TestAFailedEjectLeavesNothingAndKeepsTheToolListed(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	put(t, onServer(t, srv, wire.Diazo), "p1", `"mine"`)
	joined(t, srv.URL, wire.Diazo)
	srv.OnChanges(func(int64) error { return errors.New("cut off") })
	dir := t.TempDir()
	if err := openErr(wire.Diazo, filepath.Join(dir, "diazo.db"), join.Options{}); err == nil {
		t.Fatal("an eject cut off succeeded")
	}
	cp := copyAt(dir, srv.URL, "ws")
	m, _ := filepath.Glob(cp + "*")
	if m = slices.DeleteFunc(m, func(p string) bool { return p == cp+".lock" }); len(m) != 0 {
		t.Fatalf("left behind: %v", m)
	}
	if j, ok, err := loadJoin(); err != nil || !ok || !slices.Equal(j.ToCopy, []wire.Tool{wire.Diazo}) {
		t.Fatalf("setting %+v, %v, %v; want diazo still to copy", j, ok, err)
	}
}

// joinedTo makes js the machine's joins.
func joinedTo(t *testing.T, js ...billet.Join) {
	t.Helper()
	if err := billet.SaveJoins(js); err != nil {
		t.Fatal(err)
	}
}

// twoJoins joins the machine to acme at <home>/acme and tools at
// <home>/tools on the test server at origin, and returns home.
func twoJoins(t *testing.T, origin string) string {
	t.Helper()
	home := t.TempDir()
	joinedTo(t,
		billet.Join{Address: origin, Workspace: "acme", Folder: filepath.Join(home, "acme")},
		billet.Join{Address: origin, Workspace: "tools", Folder: filepath.Join(home, "tools")},
	)
	return home
}

// A copy at the tool's old single path that follows a join moves to that
// join's path the first time it opens, and nothing is imported. With its
// workspace left, it doesn't open as the tool's own database: what is written
// there would reach nobody.
func TestACopyAtTheOldPathMovesToItsJoinsPath(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	dir := t.TempDir()
	path := filepath.Join(dir, "diazo.db")
	joined(t, srv.URL)
	first := open(t, wire.Diazo, path, join.Options{})
	put(t, first, "p1", `1`)
	_ = first.Close()
	cp := copyAt(dir, srv.URL, "ws")
	if err := os.Rename(cp, path); err != nil { // where tools-common before several joins kept it
		t.Fatal(err)
	}

	joinedTo(t)
	if err := openErr(wire.Diazo, path, join.Options{}); err == nil || !strings.Contains(err.Error(), "copy of billet workspace ws") {
		t.Fatalf("Open with the workspace left = %v, want a refusal that says what it is", err)
	}
	joined(t, srv.URL)
	st := open(t, wire.Diazo, path, join.Options{Belongs: all})
	if it, err := get(t, st, "p1"); err != nil || string(it.Data) != "1" {
		t.Fatalf("p1 = %+v, %v", it, err)
	}
	_ = st.Close()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the copy is still at %s: %v", path, err)
	}
	if f := following(t, cp); f.Workspace != "ws" || !f.Filled {
		t.Errorf("%s follows %+v, want ws's filled copy", cp, f)
	}
	if m, _ := filepath.Glob(path + ".joined-*"); len(m) != 0 {
		t.Errorf("kept aside %v, want nothing: a copy is not imported", m)
	}
}

// A join's first open brings into billet only the items, printed files
// too, that Belongs picks for its folder, and takes them out of the local
// database, which stays at its path with the rest; the database kept aside
// holds everything, and never takes the place of one kept before. An item
// edited here after it was read stays. With no Belongs, nothing comes and
// nothing is kept aside. While a store is open no second one opens it, so no two
// import at once. Once the join's folder changes, what belongs to the new one
// comes too.
func TestTheFirstJoinBringsInOnlyWhatBelongs(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	home := twoJoins(t, srv.URL)
	dir := t.TempDir()
	path := filepath.Join(dir, "diazo.db")
	acmeWeb := filepath.Join(home, "acme", "web")
	localDB(t, path, wire.Diazo, map[string]string{
		"a1": `{"folder":"` + acmeWeb + `"}`,
		"a2": `{"folder":"` + acmeWeb + `"}`,
		"o1": `{"folder":"/elsewhere"}`,
	})
	src, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, src, "plans/acme.md", "# acme", "c1")
	putFile(t, src, "plans/other.md", "# other", "")
	_ = src.Close()
	var asked []string
	belongs := func(it wire.Item, folder string) bool {
		asked = append(asked, folder)
		if it.PK == wire.FilePartition {
			return it.SK == "plans/acme.md"
		}
		var p struct{ Folder string }
		_ = json.Unmarshal(it.Data, &p)
		return strings.HasPrefix(p.Folder+"/", folder+"/")
	}

	open(t, wire.Diazo, path, join.Options{Folder: filepath.Join(home, "tools")})
	if m, _ := filepath.Glob(path + ".joined-*"); len(m) != 0 {
		t.Fatalf("with no Belongs, kept aside %v", m)
	}
	if err := os.WriteFile(path+".joined-2026-12-01", []byte("first"), 0o600); err != nil { // an earlier join's, today
		t.Fatal(err)
	}
	edited := `{"folder":"` + acmeWeb + `","edited":true}`
	edit := func() time.Time { // billet has what belongs by now, and it is still here
		mine, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = mine.Close() }()
		put(t, mine, "a2", edited)
		return day
	}
	acme := open(t, wire.Diazo, path, join.Options{Folder: acmeWeb, Belongs: belongs, Now: edit})
	if len(asked) == 0 || asked[0] != filepath.Join(home, "acme") {
		t.Errorf("Belongs was asked about %v, want acme's folder", asked)
	}
	if _, err := get(t, acme, "a1"); err != nil {
		t.Errorf("acme's copy lacks a1: %v", err)
	}
	wantFile(t, acme, "plans/acme.md", "# acme", "c1")
	if _, err := get(t, acme, "o1"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("o1 came to acme: %v", err)
	}
	if _, _, err := acme.GetFile(context.Background(), "plans/other.md"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("plans/other.md came to acme: %v", err)
	}
	plain := open(t, wire.Diazo, path, join.Options{Plain: true})
	if _, err := get(t, plain, "a1"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a1 is still in the local database: %v", err)
	}
	if _, _, err := plain.GetFile(context.Background(), "plans/acme.md"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("plans/acme.md is still in the local database: %v", err)
	}
	if it, err := get(t, plain, "a2"); err != nil || string(it.Data) != edited {
		t.Errorf("a2, edited here while joining = %s, %v; want the edit kept", it.Data, err)
	}
	if _, err := get(t, plain, "o1"); err != nil {
		t.Errorf("o1 left the local database: %v", err)
	}
	wantFile(t, plain, "plans/other.md", "# other", "")
	if b, err := os.ReadFile(path + ".joined-2026-12-01"); err != nil || string(b) != "first" {
		t.Errorf("the database kept before changed: %q, %v", b, err)
	}
	if n := count(t, path+".joined-2026-12-01.2"); n != 5 {
		t.Errorf("the database kept aside holds %d items, want all 5", n)
	}
	remote, err := billet.Open(billet.Machine(srv.URL, func(context.Context, *http.Request, string) error { return nil }, nil), "acme", wire.Diazo, billet.StoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = remote.Close() }()
	if _, err := get(t, remote, "a1"); err != nil {
		t.Errorf("billet lacks a1: %v", err)
	}
	wantFile(t, remote, "plans/acme.md", "# acme", "c1")

	for what, opts := range map[string]join.Options{"acme's": {Folder: acmeWeb, Belongs: belongs}, "the plain": {Plain: true}} {
		if err := openErr(wire.Diazo, path, opts); err == nil || !strings.Contains(err.Error(), "already running") {
			t.Errorf("%s store opened a second time while it is open: %v", what, err)
		}
	}
	if err := errors.Join(acme.Close(), plain.Close()); err != nil {
		t.Fatal(err)
	}
	if err := billet.ChangeJoins(func(js *billet.Joins) error { (*js)[0].Folder = "/elsewhere"; return nil }); err != nil {
		t.Fatal(err)
	}
	open(t, wire.Diazo, path, join.Options{Folder: "/elsewhere", Belongs: belongs})
	if _, err := get(t, remote, "o1"); err != nil {
		t.Errorf("acme's folder is now o1's, and billet lacks o1: %v", err)
	}
}
