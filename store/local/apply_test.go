package local_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/sqlitedb"
	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

func openLocal(t *testing.T) *local.Store {
	t.Helper()
	st, err := local.Open(context.Background(), filepath.Join(t.TempDir(), "diazo.db"), wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func item(sk string, seq int64, data string) wire.Item {
	return wire.Item{Key: wire.Key{PK: "p", SK: sk}, Seq: seq, Data: json.RawMessage(data)}
}

func batch(seq int64, items ...wire.Item) wire.Batch {
	b := wire.Batch{Seq: seq}
	for _, it := range items {
		b.Changes = append(b.Changes, wire.Change{Item: it})
	}
	return b
}

// next reads one batch from f, or fails after a second.
func next(t *testing.T, f store.Feed) wire.Batch {
	t.Helper()
	select {
	case b, ok := <-f.C():
		if !ok {
			t.Fatalf("feed closed: %v", f.Err())
		}
		return b
	case <-time.After(time.Second):
		t.Fatal("no batch")
	}
	return wire.Batch{}
}

func show(b wire.Batch) string {
	var parts []string
	for _, c := range b.Changes {
		s := fmt.Sprintf("%s@%d", c.Item.SK, c.Item.Seq)
		if c.Item.Deleted {
			s += " deleted"
		}
		parts = append(parts, s)
	}
	return fmt.Sprintf("%d: %s", b.Seq, strings.Join(parts, ", "))
}

// A batch of billet's lands at one copy sequence each, the next of the
// copy's own, keeps billet's sequence as the follow cursor, and reaches a
// feed at the copy's sequence.
func TestApplyLandsABatchAtTheCopysNextSequence(t *testing.T) {
	st := openLocal(t)
	ctx := context.Background()
	if err := st.SetFollow(ctx, local.Follow{Address: "https://billet.example", Workspace: "ws"}); err != nil {
		t.Fatal(err)
	}
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	next(t, f) // the empty snapshot
	if seq, err := st.Apply(ctx, batch(5, item("a", 5, `1`), item("b", 5, `2`)), nil); err != nil || seq != 1 {
		t.Fatalf("Apply = %d, %v; want copy sequence 1", seq, err)
	}
	if seq, err := st.Apply(ctx, batch(9, wire.Item{Key: wire.Key{PK: "p", SK: "a"}, Seq: 9, Deleted: true}), nil); err != nil || seq != 2 {
		t.Fatalf("Apply = %d, %v; want copy sequence 2", seq, err)
	}
	for _, want := range []string{"1: a@1, b@1", "2: a@2 deleted"} {
		if got := show(next(t, f)); got != want {
			t.Fatalf("feed gave %q, want %q", got, want)
		}
	}
	if it, err := st.Get(ctx, wire.Key{PK: "p", SK: "b"}); err != nil || it.Seq != 1 || string(it.Data) != "2" {
		t.Fatalf("b = %+v, %v; want 2 at 1", it, err)
	}
	if _, err := st.Get(ctx, wire.Key{PK: "p", SK: "a"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a: %v, want deleted", err)
	}
	if head, err := st.Head(ctx); err != nil || head != 2 {
		t.Fatalf("Head = %d, %v; want 2", head, err)
	}
	if cursor, err := st.Cursor(ctx); err != nil || cursor != 9 {
		t.Fatalf("Cursor = %d, %v; want billet's 9", cursor, err)
	}
}

// schemaSum is the schema steps make in an empty database, as a short sum.
func schemaSum(t *testing.T, steps []sqlitedb.Step) string {
	t.Helper()
	ctx := context.Background()
	db, err := sqlitedb.Open(ctx, filepath.Join(t.TempDir(), "schema.db"), sqlitedb.Options{Migrations: steps})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var schema string
	if err := db.QueryRowContext(ctx, `SELECT group_concat(sql, char(10)) FROM (SELECT sql FROM sqlite_master WHERE sql IS NOT NULL ORDER BY name)`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(schema))
	return hex.EncodeToString(sum[:4])
}

// A copy made before the copy kept its own sequence keeps every number it
// has: its items read at the sequences they had, its cursor is its old
// head, and billet's next batch lands at the head plus one. A step that is
// out has run on people's databases and is never changed: one edited in place
// would leave theirs without what the new version expects. A new step goes at
// the end, and its schema's sum after these.
func TestACopyFromBeforeKeepsItsNumbers(t *testing.T) {
	ctx := context.Background()
	out := []string{"b6a793aa", "1f0c327b", "5f2b0322", "688ae539", "73a93921", "463a6296", "6e88e807", "5f786a4f"}
	for i, want := range out {
		if got := schemaSum(t, local.Migrations[:i+1]); got != want {
			t.Errorf("step %d, which is out, was changed: its schema's sum is %s, was %s", i+1, got, want)
		}
	}
	path := filepath.Join(t.TempDir(), "diazo.db")
	db, err := sqlitedb.Open(ctx, path, sqlitedb.Options{Migrations: local.Migrations[:3]})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO store_items(tool, pk, sk, data, seq) VALUES ('diazo', 'p', 'a', '1', 3), ('diazo', 'p', 'b', '2', 7)`,
		`INSERT INTO store_counter(tool, seq) VALUES ('diazo', 7)`,
		`INSERT INTO store_follow(tool, address, workspace, filled) VALUES ('diazo', 'https://billet.example', 'ws', 1)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := local.Open(ctx, path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for sk, want := range map[string]int64{"a": 3, "b": 7} {
		if it, err := st.Get(ctx, wire.Key{PK: "p", SK: sk}); err != nil || it.Seq != want {
			t.Fatalf("%s = %+v, %v; want it at %d", sk, it, err, want)
		}
	}
	if cursor, err := st.Cursor(ctx); err != nil || cursor != 7 {
		t.Fatalf("Cursor = %d, %v; want 7", cursor, err)
	}
	// b at billet's 7 is held: billet's 7 again changes nothing.
	if seq, err := st.Apply(ctx, batch(7, item("b", 7, `2`)), nil); err != nil || seq != 0 {
		t.Fatalf("Apply of b at 7 again = %d, %v; want nothing landed", seq, err)
	}
	if seq, err := st.Apply(ctx, batch(9, item("a", 9, `3`)), nil); err != nil || seq != 8 {
		t.Fatalf("Apply at billet's 9 = %d, %v; want copy sequence 8", seq, err)
	}
	if it, err := st.Get(ctx, wire.Key{PK: "p", SK: "a"}); err != nil || it.Seq != 8 || string(it.Data) != "3" {
		t.Fatalf("a = %+v, %v; want 3 at 8", it, err)
	}
}

// A batch applied again, or one older than what the store holds, changes
// nothing and reaches no feed.
func TestApplyingABatchAgainChangesNothing(t *testing.T) {
	st := openLocal(t)
	ctx := context.Background()
	b := batch(3, item("a", 3, `"new"`))
	if _, err := st.Apply(ctx, b, nil); err != nil {
		t.Fatal(err)
	}
	f, err := st.Changes(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if seq, err := st.Apply(ctx, b, nil); err != nil || seq != 0 {
		t.Fatalf("Apply again = %d, %v; want nothing landed", seq, err)
	}
	if seq, err := st.Apply(ctx, batch(2, item("a", 2, `"old"`)), nil); err != nil || seq != 0 {
		t.Fatalf("Apply of an older batch = %d, %v; want nothing landed", seq, err)
	}
	if it, err := st.Get(ctx, wire.Key{PK: "p", SK: "a"}); err != nil || it.Seq != 1 || string(it.Data) != `"new"` {
		t.Fatalf("a = %+v, %v; want new at 1", it, err)
	}
	if head, _ := st.Head(ctx); head != 1 {
		t.Fatalf("Head = %d, want 1", head)
	}
	select {
	case b := <-f.C():
		t.Fatalf("a replay reached the feed: %s", show(b))
	case <-time.After(50 * time.Millisecond):
	}
}

// A printed file's bytes come with its pointer, and go with its tombstone.
func TestApplyKeepsAFilesBytesWithItsPointer(t *testing.T) {
	st := openLocal(t)
	ctx := context.Background()
	ptr := wire.Item{Key: wire.FileKey("plans/a.md"), Seq: 4, Data: json.RawMessage(`{"path":"plans/a.md","hash":"h","size":3}`)}
	if _, err := st.Apply(ctx, batch(4, ptr), map[string][]byte{"plans/a.md": []byte("# a")}); err != nil {
		t.Fatal(err)
	}
	data, it, err := st.GetFile(ctx, "plans/a.md")
	if err != nil || string(data) != "# a" || it.Seq != 1 {
		t.Fatalf("GetFile = %q, %+v, %v; want # a at 1", data, it, err)
	}
	// A pointer that changes without bytes (a commit recorded) keeps them.
	ptr.Seq, ptr.Data = 5, json.RawMessage(`{"path":"plans/a.md","hash":"h","size":3,"commit":"c1"}`)
	if _, err := st.Apply(ctx, batch(5, ptr), nil); err != nil {
		t.Fatal(err)
	}
	if data, it, err := st.GetFile(ctx, "plans/a.md"); err != nil || string(data) != "# a" || it.Seq != 2 {
		t.Fatalf("GetFile after the commit = %q, %+v, %v", data, it, err)
	}
	if _, err := st.Apply(ctx, batch(6, wire.Item{Key: wire.FileKey("plans/a.md"), Seq: 6, Deleted: true}), nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.GetFile(ctx, "plans/a.md"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetFile after the tombstone: %v, want not found", err)
	}
	if n := st.FileCount(ctx); n != 0 {
		t.Fatalf("%d files' bytes left after the tombstone", n)
	}
}

// A copy names the billet address and workspace it follows; once that
// record is cleared, a plain write numbers on from the copy's last sequence.
func TestAWriteAfterTheFollowRecordIsClearedNumbersOnFromTheCopy(t *testing.T) {
	st := openLocal(t)
	ctx := context.Background()
	if _, ok, err := st.Follow(ctx); ok || err != nil {
		t.Fatalf("a new store follows something (%v)", err)
	}
	want := local.Follow{Address: "https://billet.example", Workspace: "ws"}
	if err := st.SetFollow(ctx, want); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := st.Follow(ctx); !ok || err != nil || got != want {
		t.Fatalf("Follow = %+v, %v, %v; want %+v", got, ok, err, want)
	}
	snap := wire.Batch{Seq: 6, Snapshot: true, Changes: []wire.Change{{Item: item("a", 4, `1`)}, {Item: item("b", 8, `2`)}}}
	if _, err := st.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := st.Follow(ctx); !got.Filled {
		t.Fatal("a snapshot applied didn't mark the copy filled")
	}
	if _, err := st.Apply(ctx, batch(11, item("c", 11, `3`)), nil); err != nil {
		t.Fatal(err)
	}
	staged, err := st.Stage(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "w"}, Data: json.RawMessage(`5`)}}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClearFollow(ctx); err != nil {
		t.Fatal(err)
	}
	// A change still waiting for billet stays as an item of the local
	// database.
	if w, err := st.Waiting(ctx); err != nil || w.Changes != 0 {
		t.Fatalf("Waiting after the clear = %+v, %v; want none", w, err)
	}
	if it, err := st.Get(ctx, wire.Key{PK: "p", SK: "w"}); err != nil || it.Seq != staged.Seq {
		t.Fatalf("the waiting change's item after the clear = %+v, %v", it, err)
	}
	if _, ok, err := st.Follow(ctx); ok || err != nil {
		t.Fatalf("still following after the clear (%v)", err)
	}
	seq, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "d"}, Data: json.RawMessage(`4`)}}}})
	if err != nil || seq != 4 {
		t.Fatalf("Write = %d, %v; want 4, after the copy's 3", seq, err)
	}
}
