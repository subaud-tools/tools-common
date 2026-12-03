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
	"syscall"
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

// The first joined open copies the local database into billet, renames it
// aside with its date, and puts billet's copy at the tool's path, returning
// only once that copy holds billet's state, with its progress reported; the
// second finds a copy and imports nothing.
func TestTheFirstJoinedOpenImportsAndRenamesAndTheSecondImportsNothing(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	dir := t.TempDir()
	path := filepath.Join(dir, "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"p1": `1`, "p2": `2`, "p3": `3`})
	joined(t, srv.URL)

	var progress []int
	st := open(t, wire.Diazo, path, join.Options{Progress: func(n int) { progress = append(progress, n) }})
	for sk, want := range map[string]string{"p1": "1", "p2": "2", "p3": "3"} {
		if it, err := get(t, st, sk); err != nil || string(it.Data) != want {
			t.Errorf("the copy's %s = %+v, %v; want %s as it returns", sk, it, err, want)
		}
	}
	if len(progress) == 0 || progress[len(progress)-1] != 3 {
		t.Errorf("progress %v, want it to end at the 3 items applied", progress)
	}
	_ = st.Close() // the tool stops before it starts again
	remote := onServer(t, srv, wire.Diazo)
	for sk, want := range map[string]string{"p1": "1", "p2": "2", "p3": "3"} {
		if it, err := get(t, remote, sk); err != nil || string(it.Data) != want {
			t.Errorf("billet's %s = %+v, %v; want %s", sk, it, err, want)
		}
	}
	if f := following(t, path); f.Workspace != "ws" || f.Address != srv.URL || !f.Filled {
		t.Errorf("the database at %s follows %+v, want billet's ws, filled", path, f)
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

// A joined tool opened again answers from its copy at once: no call to
// billet before it returns.
func TestASecondJoinedOpenMakesNoCallBeforeItAnswers(t *testing.T) {
	const delay = 50 * time.Millisecond
	srv := storetest.NewServer(t, storetest.Delay(delay))
	signedIn(t, srv.URL)
	joined(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := open(t, wire.Diazo, path, join.Options{})
	put(t, st, "p1", `1`)
	_ = st.Close()

	// The server counts a call as it arrives, before its delay, so a call
	// made before the read returned is counted below.
	srv.ResetCalls()
	st = open(t, wire.Diazo, path, join.Options{})
	it, err := get(t, st, "p1")
	if err != nil || string(it.Data) != "1" {
		t.Fatalf("p1 = %+v, %v", it, err)
	}
	if c := srv.Calls(); c[wire.OpGet]+c[wire.OpQuery]+c[wire.OpChanges]+c[wire.OpWrite] != 0 {
		t.Fatalf("the open and its first read made calls %v", c)
	}
}

// A copy that follows another workspace is set aside like a joined
// database, and a fresh copy of this workspace is filled.
func TestACopyOfAnotherWorkspaceIsSetAsideAndFilledAfresh(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	joined(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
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
		t.Errorf("old: %v; want ws's item gone with its copy", err)
	}
	if f := following(t, path+".joined-2026-12-01"); f.Workspace != "ws" {
		t.Errorf("set aside: a copy following %+v, want ws's", f)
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

// Eject keeps the tool's copy, every item and printed file of it, as its
// local database, which local.Open opens with no follow record; a tool with
// no copy yet fills one and keeps it; billet's copy stays, and the setting
// goes once every tool is done.
func TestEjectKeepsTheCopyAndTheSettingGoesWhenEveryToolIsDone(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	dir := t.TempDir()
	joined(t, srv.URL)
	path := filepath.Join(dir, "diazo.db")
	st := open(t, wire.Diazo, path, join.Options{})
	put(t, st, "p1", `"mine"`)
	put(t, st, "p2", `"theirs"`)
	put(t, st, "p3", `"gone"`)
	if _, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "plan", SK: "p3"}}}}); err != nil {
		t.Fatal(err)
	}
	putFile(t, st, "plans/a.md", "# a", "c1")
	_ = st.Close()
	put(t, onServer(t, srv, wire.Muster), "t1", `"muster's"`)
	joined(t, srv.URL, wire.Diazo, wire.Muster)

	st = open(t, wire.Diazo, path, join.Options{})
	for sk, want := range map[string]string{"p1": `"mine"`, "p2": `"theirs"`} {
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
	j, ok, err := loadJoin()
	if err != nil || !ok || !j.Ejecting || !slices.Equal(j.ToCopy, []wire.Tool{wire.Muster}) {
		t.Fatalf("setting = %+v, %v, %v; want ejecting with muster left", j, ok, err)
	}
	_ = st.Close()
	if _, ok, err := followRecord(t, path); ok || err != nil {
		t.Fatalf("the kept database still follows billet (%v)", err)
	}
	plain, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if seq := put(t, plain, "p4", `4`); seq != 7 {
		t.Errorf("a local write after eject took sequence %d, want 7, after billet's 6", seq)
	}
	_ = plain.Close()

	open(t, wire.Diazo, path, join.Options{}) // done already: opens its local database
	muster := open(t, wire.Muster, filepath.Join(dir, "muster.db"), join.Options{})
	if it, err := get(t, muster, "t1"); err != nil || string(it.Data) != `"muster's"` {
		t.Errorf("muster, with no copy before, kept %+v, %v", it, err)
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

// Eject never overwrites a local database that is already there.
func TestEjectRefusesToOverwriteALocalDatabase(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"old": `"kept"`})
	joined(t, srv.URL, wire.Diazo)
	_, err := join.Open(context.Background(), wire.Diazo, path, join.Options{Now: now})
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

// Only one process of a tool has its store at a time: a second open while
// the first holds it is refused clearly, and works once the first closes.
func TestASecondOpenWhileTheStoreIsHeldIsRefused(t *testing.T) {
	t.Setenv("BILLET_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "diazo.db")
	st, err := join.Open(context.Background(), wire.Diazo, path, join.Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	err = openErr(wire.Diazo, path, join.Options{})
	if err == nil || !strings.Contains(err.Error(), "diazo is already running on this machine") {
		t.Fatalf("second open = %v, want diazo is already running", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := openErr(wire.Diazo, path, join.Options{}); err != nil {
		t.Fatalf("open after close: %v", err)
	}
}

// Two processes starting a joined tool at once: one imports, the other is
// told the tool is already running; neither breaks the import.
func TestTwoConcurrentOpensOneSucceeds(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	localDB(t, path, wire.Diazo, map[string]string{"p1": `1`})
	joined(t, srv.URL)
	start := make(chan struct{})
	errs := make(chan error, 2)
	stores := make(chan store.Store, 2)
	for range 2 {
		go func() {
			<-start
			st, err := join.Open(context.Background(), wire.Diazo, path, join.Options{Now: now})
			if err == nil {
				stores <- st
			}
			errs <- err
		}()
	}
	close(start)
	var ok, running int
	for range 2 {
		switch err := <-errs; {
		case err == nil:
			ok++
		case strings.Contains(err.Error(), "diazo is already running on this machine"):
			running++
		default:
			t.Errorf("open: %v", err)
		}
	}
	close(stores)
	for st := range stores {
		_ = st.Close()
	}
	if ok+running != 2 || ok < 1 {
		t.Fatalf("%d opened, %d told it's running; want at least one open and the rest told", ok, running)
	}
	if _, err := get(t, onServer(t, srv, wire.Diazo), "p1"); err != nil {
		t.Fatalf("p1 not imported: %v", err)
	}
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
	if err := openErr(wire.Diazo, path, join.Options{}); err == nil {
		t.Fatal("an import billet refused succeeded")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the database left %s: %v", path, err)
	}
	if m, _ := filepath.Glob(path + ".joined-*"); len(m) != 0 {
		t.Fatalf("renamed aside: %v", m)
	}
}

// A database left with a live -wal (its process died before a checkpoint)
// imports every item, the WAL's too, and its -wal and -shm go aside with
// it: the tool's path holds billet's copy.
func TestAnImportWithALiveWALMovesItsFilesAside(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	dir := t.TempDir()
	live := filepath.Join(t.TempDir(), "live.db")
	st, err := local.Open(context.Background(), live, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	put(t, st, "p1", `1`)
	put(t, st, "p2", `2`)
	path := filepath.Join(dir, "diazo.db")
	for _, s := range []string{"", "-wal", "-shm"} {
		b, err := os.ReadFile(live + s)
		if err != nil {
			t.Fatalf("no %s to copy: %v", live+s, err)
		}
		if err := os.WriteFile(path+s, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_ = st.Close()
	joined(t, srv.URL)
	// A reader still has it open, so closing the import's own connection
	// can't checkpoint the -wal away: it is live when the database moves.
	reader, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()

	if err := openErr(wire.Diazo, path, join.Options{}); err != nil {
		t.Fatal(err)
	}
	if f := following(t, path); f.Workspace != "ws" {
		t.Errorf("the database at %s follows %+v: want billet's copy, not the old database", path, f)
	}
	remote := onServer(t, srv, wire.Diazo)
	for _, sk := range []string{"p1", "p2"} {
		if _, err := get(t, remote, sk); err != nil {
			t.Errorf("%s not imported: %v", sk, err)
		}
	}
	for _, s := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + ".joined-2026-12-01" + s); err != nil {
			t.Errorf("the %s didn't move with the database: %v", s, err)
		}
	}
	_ = reader.Close()
	aside, err := local.Open(context.Background(), path+".joined-2026-12-01", wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = aside.Close() }()
	if _, err := get(t, aside, "p2"); err != nil {
		t.Fatalf("the database kept aside lost p2: %v", err)
	}
}

// A database kept aside the same day is never replaced: the next is .2.
func TestASecondJoinTheSameDayKeepsBothAside(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	path := filepath.Join(t.TempDir(), "diazo.db")
	if err := os.WriteFile(path+".joined-2026-12-01", []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	localDB(t, path, wire.Diazo, map[string]string{"p1": `1`})
	joined(t, srv.URL)
	if err := openErr(wire.Diazo, path, join.Options{}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path + ".joined-2026-12-01"); err != nil || string(b) != "first" {
		t.Fatalf("the first kept database changed: %q, %v", b, err)
	}
	if _, err := os.Stat(path + ".joined-2026-12-01.2"); err != nil {
		t.Fatalf("no .2: %v", err)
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
	path := filepath.Join(t.TempDir(), "diazo.db")
	if err := openErr(wire.Diazo, path, join.Options{}); err == nil {
		t.Fatal("an eject cut off succeeded")
	}
	m, _ := filepath.Glob(path + "*")
	if m = slices.DeleteFunc(m, func(p string) bool { return p == path+".lock" }); len(m) != 0 {
		t.Fatalf("left behind: %v", m)
	}
	if j, ok, err := loadJoin(); err != nil || !ok || !slices.Equal(j.ToCopy, []wire.Tool{wire.Diazo}) {
		t.Fatalf("setting %+v, %v, %v; want diazo still to copy", j, ok, err)
	}
}

// Eject refuses while a -wal or -shm of an earlier database is at the
// tool's path, and says what it found without telling anyone to move it.
func TestEjectRefusesALeftoverWALOrSHM(t *testing.T) {
	for _, s := range []string{"-wal", "-shm"} {
		t.Run(s, func(t *testing.T) {
			srv := storetest.NewServer(t)
			signedIn(t, srv.URL)
			path := filepath.Join(t.TempDir(), "diazo.db")
			if err := os.WriteFile(path+s, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			joined(t, srv.URL, wire.Diazo)
			err := openErr(wire.Diazo, path, join.Options{})
			if err == nil || !strings.Contains(err.Error(), path+s) || !strings.Contains(err.Error(), "never imported") ||
				strings.Contains(err.Error(), "move it") {
				t.Fatalf("Open = %v; want a refusal naming %s, saying it was never imported", err, path+s)
			}
			if b, _ := os.ReadFile(path + s); string(b) != "old" {
				t.Fatal("the leftover changed")
			}
		})
	}
}

// Two tools finishing their eject at once both come off the list, and the
// setting goes.
func TestConcurrentDoneEjectingBothLand(t *testing.T) {
	t.Setenv("BILLET_HOME", t.TempDir())
	for i := range 30 {
		if err := saveJoin(billet.Join{Address: "a", Workspace: "ws", Ejecting: true, ToCopy: []wire.Tool{wire.Diazo, wire.Muster}}); err != nil {
			t.Fatal(err)
		}
		errs := make(chan error, 2)
		for _, tool := range wire.Tools {
			go func() { errs <- billet.DoneEjecting("ws", tool) }()
		}
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
		if j, ok, err := loadJoin(); ok || err != nil {
			t.Fatalf("round %d: the setting is still there: %+v, %v", i, j, err)
		}
	}
}

// billet join's change to the setting waits for the setting's lock, the
// one DoneEjecting holds, so a tool's eject finishing never deletes it.
func TestChangeJoinWaitsForTheSettingsLock(t *testing.T) {
	t.Setenv("BILLET_HOME", t.TempDir())
	if err := os.MkdirAll(tools.ConfigDir("billet"), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(tools.ConfigDir("billet"), "join.json.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- billet.ChangeJoins(func(js *billet.Joins) error {
			*js = billet.Joins{{Address: "a", Workspace: "new", Folder: "/"}}
			return nil
		})
	}()
	select {
	case err := <-done:
		t.Fatalf("ChangeJoins went ahead while the lock was held: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if j, ok, _ := loadJoin(); !ok || j.Workspace != "new" {
		t.Fatalf("setting %+v, want the new one", j)
	}
}

// joinedList is the setting's list of tools that have opened billet.
func joinedList(t *testing.T) []wire.Tool {
	t.Helper()
	j, ok, err := loadJoin()
	if err != nil || !ok {
		t.Fatalf("no join setting: %v", err)
	}
	return j.Joined
}

// Each tool that opens billet's backend while joined goes on the setting's
// list, so an eject waits only on those.
func TestTwoToolsOpenedJoinedBothGoOnTheList(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	joined(t, srv.URL)
	dir := t.TempDir()
	open(t, wire.Diazo, filepath.Join(dir, "diazo.db"), join.Options{})
	open(t, wire.Muster, filepath.Join(dir, "muster.db"), join.Options{})
	if got := joinedList(t); !slices.Equal(got, []wire.Tool{wire.Diazo, wire.Muster}) {
		t.Fatalf("joined %v, want diazo and muster", got)
	}
}

// A tool opened again is on the list once.
func TestAToolOpenedTwiceIsOnTheListOnce(t *testing.T) {
	srv := storetest.NewServer(t)
	signedIn(t, srv.URL)
	joined(t, srv.URL)
	path := filepath.Join(t.TempDir(), "muster.db")
	_ = open(t, wire.Muster, path, join.Options{}).Close()
	open(t, wire.Muster, path, join.Options{})
	if got := joinedList(t); !slices.Equal(got, []wire.Tool{wire.Muster}) {
		t.Fatalf("joined %v, want muster once", got)
	}
}
