package local_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// following opens a copy that follows billet at path.
func following(t *testing.T, path string) *local.Store {
	t.Helper()
	st, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SetFollow(context.Background(), local.Follow{Address: "https://billet", Workspace: "w"}); err != nil {
		t.Fatal(err)
	}
	return st
}

func stage(t *testing.T, st *local.Store, sk, data string, c *wire.Condition) store.Pending {
	t.Helper()
	p, err := st.Stage(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "p", SK: sk}, Data: json.RawMessage(data)}, If: c}}}, time.Now())
	if err != nil {
		t.Fatalf("Stage %s: %v", sk, err)
	}
	return p
}

// refill opens a fresh copy beside cur numbering on from cur's head, as
// the follower does before the snapshot downloads.
func refill(t *testing.T, cur *local.Store) *local.Store {
	t.Helper()
	ctx := context.Background()
	head, err := cur.Head(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fresh := following(t, filepath.Join(t.TempDir(), "refill.db"))
	if err := fresh.SetHead(ctx, head); err != nil {
		t.Fatal(err)
	}
	return fresh
}

// Changes sent while a refill's snapshot downloads are carried into the
// fresh copy without its sequence falling behind them: the next change
// numbers past them, and a condition on the sequence it replaced fails.
func TestACarryNumbersOnPastTheCarriedChanges(t *testing.T) {
	ctx := context.Background()
	cur := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := cur.Apply(ctx, batch(1, item("a", 1, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	fresh := refill(t, cur)
	stage(t, cur, "x", `1`, nil)
	y := stage(t, cur, "y", `1`, nil)
	snap := batch(1, item("a", 1, `1`))
	snap.Snapshot = true
	if _, err := fresh.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Carry(ctx, cur); err != nil {
		t.Fatal(err)
	}
	p := stage(t, fresh, "y", `2`, &wire.Condition{Seq: y.Seq})
	if p.Seq <= y.Seq {
		t.Fatalf("the change after the carry is at %d, want past y's %d", p.Seq, y.Seq)
	}
	_, err := fresh.Stage(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "y"}, Data: json.RawMessage(`3`)}, If: &wire.Condition{Seq: y.Seq}}}}, time.Now())
	if !errors.Is(err, store.ErrConditionFailed) {
		t.Fatalf("a change on y's replaced sequence %d: %v, want ErrConditionFailed", y.Seq, err)
	}
}

// refuseAbsent stages a put of k if absent on st and has billet refuse it
// on that condition, billet holding k at target.
func refuseAbsent(t *testing.T, st *local.Store, sk string, target int64) store.Pending {
	t.Helper()
	p := stage(t, st, sk, `1`, &wire.Condition{Absent: true})
	id, _ := strconv.ParseInt(p.Ref, 10, 64)
	op := 0
	if err := st.Refuse(context.Background(), id, &wire.Error{Code: wire.CodeConditionFailed, Op: &op, Message: sk + " is present"}, target); err != nil {
		t.Fatal(err)
	}
	if rs, _, err := st.Ready(context.Background()); err != nil || len(rs) != 0 {
		t.Fatalf("Ready right after the refusal = %+v, %v; want none yet", rs, err)
	}
	return p
}

func wantReady(t *testing.T, st *local.Store, ref string) {
	t.Helper()
	rs, _, err := st.Ready(context.Background())
	if err != nil || len(rs) != 1 || rs[0].Ref != ref {
		t.Fatalf("Ready = %+v, %v; want the refusal of %s", rs, err, ref)
	}
}

// A refusal whose key the refill's snapshot doesn't hold (billet's item
// was made and deleted elsewhere) is handed on after the swap.
func TestARefusalIsReadyAfterARefill(t *testing.T) {
	ctx := context.Background()
	cur := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := cur.Apply(ctx, batch(1, item("a", 1, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	p := refuseAbsent(t, cur, "k", 0)
	fresh := refill(t, cur)
	snap := batch(5, item("a", 1, `1`))
	snap.Snapshot = true
	if _, err := fresh.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Carry(ctx, cur); err != nil {
		t.Fatal(err)
	}
	wantReady(t, fresh, p.Ref)
}

// A refusal whose key billet's later changes never show (made and
// deleted elsewhere) waits while the copy applies billet's changes below
// billet's sequence of the key when it refused, and is handed on once the
// follower reaches it.
func TestARefusalIsReadyOnceTheCopyReachesItsTarget(t *testing.T) {
	ctx := context.Background()
	st := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := st.Apply(ctx, batch(1, item("a", 1, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	p := refuseAbsent(t, st, "k", 5)
	for _, b := range []wire.Batch{batch(3, item("b", 3, `1`)), batch(4, item("c", 4, `1`))} {
		if _, err := st.Apply(ctx, b, nil); err != nil {
			t.Fatal(err)
		}
		if rs, _, err := st.Ready(ctx); err != nil || len(rs) != 0 {
			t.Fatalf("Ready at cursor %d = %+v, %v; want none below the target 5", b.Seq, rs, err)
		}
	}
	if _, err := st.Apply(ctx, batch(5, item("d", 5, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	wantReady(t, st, p.Ref)
}

// A change of deletes alone is staged as a tombstone over the copy, goes
// to billet conditioned on billet's sequence, survives a refill, and is
// done once billet's tombstone is in.
func TestADeleteAloneIsStagedCarriedAndDone(t *testing.T) {
	ctx := context.Background()
	cur := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	held, err := cur.Apply(ctx, batch(1, item("a", 1, `1`)), nil)
	if err != nil {
		t.Fatal(err)
	}
	fresh := refill(t, cur)
	p, err := cur.Stage(ctx, wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "p", SK: "a"}, If: &wire.Condition{Seq: held}}}}, time.Now())
	if err != nil {
		t.Fatalf("Stage of a delete alone: %v", err)
	}
	if it, err := cur.Get(ctx, wire.Key{PK: "p", SK: "a"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get a after the delete = %+v, %v; want ErrNotFound", it, err)
	}
	snap := batch(1, item("a", 1, `1`))
	snap.Snapshot = true
	if _, err := fresh.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Carry(ctx, cur); err != nil {
		t.Fatal(err)
	}
	if it, err := fresh.Get(ctx, wire.Key{PK: "p", SK: "a"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get a after the refill = %+v, %v; want the delete still shown", it, err)
	}
	f, ok, err := fresh.Next(ctx)
	if err != nil || !ok || strconv.FormatInt(f.ID, 10) != p.Ref || len(f.Write.Ops) != 1 || f.Write.Ops[0].Delete == nil || f.Write.Ops[0].If == nil || f.Write.Ops[0].If.Seq != 1 {
		t.Fatalf("Next = %+v, %v, %v; want the delete conditioned on billet's 1", f, ok, err)
	}
	if err := fresh.Answered(ctx, f.ID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.Apply(ctx, batch(2, wire.Item{Key: wire.Key{PK: "p", SK: "a"}, Seq: 2, Deleted: true}), nil); err != nil {
		t.Fatal(err)
	}
	if w, err := fresh.Waiting(ctx); err != nil || w.Changes != 0 {
		t.Fatalf("Waiting = %+v, %v; want none", w, err)
	}
	if it, err := fresh.Get(ctx, wire.Key{PK: "p", SK: "a"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get a once done = %+v, %v; want ErrNotFound", it, err)
	}
	// billet's later put lands over the done tombstone.
	if _, err := fresh.Apply(ctx, batch(3, item("a", 3, `9`)), nil); err != nil {
		t.Fatal(err)
	}
	if it, err := fresh.Get(ctx, wire.Key{PK: "p", SK: "a"}); err != nil || string(it.Data) != "9" {
		t.Fatalf("Get a after billet's later put = %+v, %v; want 9", it, err)
	}
}

// A file SendFile staged survives a refill with its bytes, and still goes
// to billet as a file.
func TestAStagedFileIsCarried(t *testing.T) {
	ctx := context.Background()
	cur := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := cur.Apply(ctx, batch(1, item("a", 1, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	fresh := refill(t, cur)
	p, err := cur.StageFile(ctx, "shots/a.png", []byte("png"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	snap := batch(1, item("a", 1, `1`))
	snap.Snapshot = true
	if _, err := fresh.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Carry(ctx, cur); err != nil {
		t.Fatal(err)
	}
	if b, it, err := fresh.GetFile(ctx, "shots/a.png"); err != nil || string(b) != "png" || it.Seq != p.Seq {
		t.Fatalf("GetFile after the refill = %q, %+v, %v; want png at %d", b, it, err, p.Seq)
	}
	f, ok, err := fresh.Next(ctx)
	if err != nil || !ok || f.File == nil || f.File.Path != "shots/a.png" || string(f.File.Data) != "png" {
		t.Fatalf("Next = %+v, %v, %v; want the file", f, ok, err)
	}
}

// fileItem is billet's pointer item for path's bytes body at seq, with
// commit.
func fileItem(t *testing.T, path, body, commit string, seq int64) wire.Item {
	t.Helper()
	sum := sha256.Sum256([]byte(body))
	data, err := json.Marshal(wire.FilePointer{Path: path, Hash: hex.EncodeToString(sum[:]), Size: int64(len(body)), Commit: commit})
	if err != nil {
		t.Fatal(err)
	}
	return wire.Item{Key: wire.FileKey(path), Data: data, Seq: seq}
}

// A file and a later same-hash write to its pointer, both answered, whose
// catch-up brings only the later pointer (the file's own change
// superseded, and its bytes not fetched as the copy showed them): the
// copy keeps the file's bytes once both are done.
func TestAFileSupersededInCatchUpKeepsItsBytes(t *testing.T) {
	ctx := context.Background()
	st := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := st.Apply(ctx, batch(1, item("a", 1, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	p, err := st.StageFile(ctx, "shots/a.png", []byte("png"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, it, err := st.GetFile(ctx, "shots/a.png")
	if err != nil {
		t.Fatal(err)
	}
	commit := fileItem(t, "shots/a.png", "png", "c0ffee", 0)
	c, err := st.Stage(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: it.Key, Data: commit.Data}, If: &wire.Condition{Seq: p.Seq}}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for ref, bseq := range map[string]int64{p.Ref: 2, c.Ref: 3} {
		id, _ := strconv.ParseInt(ref, 10, 64)
		if err := st.Answered(ctx, id, bseq); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Apply(ctx, batch(3, fileItem(t, "shots/a.png", "png", "c0ffee", 3)), nil); err != nil {
		t.Fatal(err)
	}
	if w, err := st.Waiting(ctx); err != nil || w.Changes != 0 {
		t.Fatalf("Waiting = %+v, %v; want none", w, err)
	}
	b, got, err := st.GetFile(ctx, "shots/a.png")
	if err != nil || string(b) != "png" || !strings.Contains(string(got.Data), "c0ffee") {
		t.Fatalf("GetFile once both are done = %q, %+v, %v; want png with the commit", b, got, err)
	}
}

// A file waiting when the copy is ejected stays as local data, its bytes
// with its pointer.
func TestAWaitingFileStaysAfterEject(t *testing.T) {
	ctx := context.Background()
	st := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := st.StageFile(ctx, "shots/a.png", []byte("png"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.ClearFollow(ctx); err != nil {
		t.Fatal(err)
	}
	if b, _, err := st.GetFile(ctx, "shots/a.png"); err != nil || string(b) != "png" {
		t.Fatalf("GetFile after the eject = %q, %v; want png", b, err)
	}
}
