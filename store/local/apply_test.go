package local_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// A batch of billet's lands at billet's sequences, moves the store's
// sequence to the batch's, and reaches a feed as it was.
func TestApplyLandsABatchAtBilletsSequences(t *testing.T) {
	st := openLocal(t)
	ctx := context.Background()
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	next(t, f) // the empty snapshot
	if err := st.Apply(ctx, batch(5, item("a", 5, `1`), item("b", 5, `2`)), nil); err != nil {
		t.Fatal(err)
	}
	if err := st.Apply(ctx, batch(9, wire.Item{Key: wire.Key{PK: "p", SK: "a"}, Seq: 9, Deleted: true}), nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"5: a@5, b@5", "9: a@9 deleted"} {
		if got := show(next(t, f)); got != want {
			t.Fatalf("feed gave %q, want %q", got, want)
		}
	}
	if it, err := st.Get(ctx, wire.Key{PK: "p", SK: "b"}); err != nil || it.Seq != 5 || string(it.Data) != "2" {
		t.Fatalf("b = %+v, %v; want 2 at 5", it, err)
	}
	if _, err := st.Get(ctx, wire.Key{PK: "p", SK: "a"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a: %v, want deleted", err)
	}
	if head, err := st.Head(ctx); err != nil || head != 9 {
		t.Fatalf("Head = %d, %v; want 9", head, err)
	}
}

// A batch applied again, or one older than what the store holds, changes
// nothing and reaches no feed.
func TestApplyingABatchAgainChangesNothing(t *testing.T) {
	st := openLocal(t)
	ctx := context.Background()
	b := batch(3, item("a", 3, `"new"`))
	if err := st.Apply(ctx, b, nil); err != nil {
		t.Fatal(err)
	}
	f, err := st.Changes(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := st.Apply(ctx, b, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.Apply(ctx, batch(2, item("a", 2, `"old"`)), nil); err != nil {
		t.Fatal(err)
	}
	if it, err := st.Get(ctx, wire.Key{PK: "p", SK: "a"}); err != nil || it.Seq != 3 || string(it.Data) != `"new"` {
		t.Fatalf("a = %+v, %v; want new at 3", it, err)
	}
	if head, _ := st.Head(ctx); head != 3 {
		t.Fatalf("Head = %d, want 3", head)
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
	if err := st.Apply(ctx, batch(4, ptr), map[string][]byte{"plans/a.md": []byte("# a")}); err != nil {
		t.Fatal(err)
	}
	data, it, err := st.GetFile(ctx, "plans/a.md")
	if err != nil || string(data) != "# a" || it.Seq != 4 {
		t.Fatalf("GetFile = %q, %+v, %v; want # a at 4", data, it, err)
	}
	// A pointer that changes without bytes (a commit recorded) keeps them.
	ptr.Seq, ptr.Data = 5, json.RawMessage(`{"path":"plans/a.md","hash":"h","size":3,"commit":"c1"}`)
	if err := st.Apply(ctx, batch(5, ptr), nil); err != nil {
		t.Fatal(err)
	}
	if data, it, err := st.GetFile(ctx, "plans/a.md"); err != nil || string(data) != "# a" || it.Seq != 5 {
		t.Fatalf("GetFile after the commit = %q, %+v, %v", data, it, err)
	}
	if err := st.Apply(ctx, batch(6, wire.Item{Key: wire.FileKey("plans/a.md"), Seq: 6, Deleted: true}), nil); err != nil {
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
// record is cleared, a plain write numbers on from billet's last sequence.
func TestAWriteAfterTheFollowRecordIsClearedNumbersOnFromBillet(t *testing.T) {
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
	if err := st.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := st.Follow(ctx); !got.Filled {
		t.Fatal("a snapshot applied didn't mark the copy filled")
	}
	if err := st.Apply(ctx, batch(11, item("c", 11, `3`)), nil); err != nil {
		t.Fatal(err)
	}
	if err := st.ClearFollow(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.Follow(ctx); ok || err != nil {
		t.Fatalf("still following after the clear (%v)", err)
	}
	seq, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "d"}, Data: json.RawMessage(`4`)}}}})
	if err != nil || seq != 12 {
		t.Fatalf("Write = %d, %v; want 12, after billet's 11", seq, err)
	}
}
