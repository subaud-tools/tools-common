package local_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
// was made and deleted elsewhere) is handed on after the swap. A change made
// after the swap comes after those made while the copy was filling, so a page
// that has seen those still hears of it.
func TestARefusalIsReadyAfterARefill(t *testing.T) {
	ctx := context.Background()
	cur := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := cur.Apply(ctx, batch(1, item("a", 1, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	p := refuseAbsent(t, cur, "k", 0)
	fresh := refill(t, cur)
	stage(t, cur, "x", `1`, nil)
	during := stage(t, cur, "y", `1`, nil)
	snap := batch(5, item("a", 1, `1`))
	snap.Snapshot = true
	if _, err := fresh.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Carry(ctx, cur); err != nil {
		t.Fatal(err)
	}
	wantReady(t, fresh, p.Ref)
	if next := stage(t, fresh, "z", `1`, nil); next.Seq <= during.Seq {
		t.Fatalf("a change after the refill is at %d, not past %d made before it: a page that saw that one misses it", next.Seq, during.Seq)
	}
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

// changeID is a pending change's id in store_waiting.
func changeID(t *testing.T, p store.Pending) int64 {
	t.Helper()
	id, err := strconv.ParseInt(p.Ref, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// stageFile stages path's bytes body on st.
func stageFile(t *testing.T, st *local.Store, path, body string) store.Pending {
	t.Helper()
	p, err := st.StageFile(context.Background(), path, []byte(body), time.Now())
	if err != nil {
		t.Fatalf("StageFile %s: %v", path, err)
	}
	return p
}

// stageOps stages ops on st as one change.
func stageOps(t *testing.T, st *local.Store, ops ...wire.Op) store.Pending {
	t.Helper()
	p, err := st.Stage(context.Background(), wire.WriteRequest{Ops: ops}, time.Now())
	if err != nil {
		t.Fatalf("Stage %+v: %v", ops, err)
	}
	return p
}

// sendOrder reads st's waiting changes as the sender does, answering each
// as billet would at the next sequence, and gives their ids in the order
// Next handed them.
func sendOrder(t *testing.T, st *local.Store) []int64 {
	t.Helper()
	ctx := context.Background()
	var ids []int64
	for bseq := int64(100); ; bseq++ {
		f, ok, err := st.Next(ctx)
		if err != nil {
			t.Fatalf("Next after %v: %v", ids, err)
		}
		if !ok {
			return ids
		}
		ids = append(ids, f.ID)
		if err := st.Answered(ctx, f.ID, bseq); err != nil {
			t.Fatal(err)
		}
	}
}

func wantOrder(t *testing.T, got []int64, want ...store.Pending) {
	t.Helper()
	var ids []int64
	for _, p := range want {
		ids = append(ids, changeID(t, p))
	}
	if fmt.Sprint(got) != fmt.Sprint(ids) {
		t.Fatalf("sent %v, want %v", got, ids)
	}
}

// Record changes go to billet ahead of earlier files they don't depend on,
// in their own order; the files follow, in theirs.
func TestARecordGoesAheadOfEarlierFiles(t *testing.T) {
	st := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	f1 := stageFile(t, st, "shots/a.png", "a")
	r1 := stage(t, st, "x", `1`, nil)
	f2 := stageFile(t, st, "shots/b.png", "b")
	r2 := stage(t, st, "y", `2`, nil)
	r3 := stage(t, st, "x", `3`, &wire.Condition{Seq: r1.Seq})
	wantOrder(t, sendOrder(t, st), r1, r2, r3, f1, f2)
}

// A record change resting on an earlier file's change (a pointer change on
// its sequence) waits behind that file, and so does every later record
// change; a file it doesn't depend on still goes after them.
func TestARecordOnAnEarlierFileWaitsBehindIt(t *testing.T) {
	st := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	f1 := stageFile(t, st, "spec.md", "spec")
	f2 := stageFile(t, st, "shots/b.png", "b")
	ptr := fileItem(t, "spec.md", "spec", "c0ffee", 0)
	c := stageOps(t, st, wire.Op{Put: &wire.Item{Key: ptr.Key, Data: ptr.Data}, If: &wire.Condition{Seq: f1.Seq}})
	r := stage(t, st, "x", `1`, nil)
	wantOrder(t, sendOrder(t, st), f1, c, r, f2)
}

// A record change that writes an earlier file's pointer key with no
// condition, a delete or a pointer change, waits behind that file: a
// deleted file never comes back, and a pointer never lands before its
// file.
func TestARecordWritingAnEarlierFilesPointerWaitsBehindIt(t *testing.T) {
	ptr := fileItem(t, "spec.md", "spec", "c0ffee", 0)
	k := wire.FileKey("spec.md")
	for name, op := range map[string]wire.Op{
		"delete":  {Delete: &k},
		"pointer": {Put: &wire.Item{Key: ptr.Key, Data: ptr.Data}},
	} {
		t.Run(name, func(t *testing.T) {
			st := following(t, filepath.Join(t.TempDir(), "diazo.db"))
			f := stageFile(t, st, "spec.md", "spec")
			c := stageOps(t, st, op)
			r := stage(t, st, "x", `1`, nil)
			wantOrder(t, sendOrder(t, st), f, c, r)
		})
	}
}

// A record change refused while an earlier file still waits is handed to
// the tool once that file is answered, and after the file's own refusal
// when billet refuses it too: refusals go back in the order the changes
// were made.
func TestARefusedRecordIsHandedBackInOrder(t *testing.T) {
	ctx := context.Background()
	for _, fileRefused := range []bool{false, true} {
		t.Run(fmt.Sprintf("file refused %v", fileRefused), func(t *testing.T) {
			st := following(t, filepath.Join(t.TempDir(), "diazo.db"))
			f := stageFile(t, st, "shots/a.png", "a")
			r := stage(t, st, "x", `1`, nil)
			next, ok, err := st.Next(ctx)
			if err != nil || !ok || next.ID != changeID(t, r) {
				t.Fatalf("Next = %+v, %v, %v; want the record %s", next, ok, err, r.Ref)
			}
			if err := st.Refuse(ctx, next.ID, &wire.Error{Code: wire.CodeBadRequest, Message: "no"}, 0); err != nil {
				t.Fatal(err)
			}
			if rs, _, err := st.Ready(ctx); err != nil || len(rs) != 0 {
				t.Fatalf("Ready with the earlier file unanswered = %+v, %v; want none yet", rs, err)
			}
			want := []string{r.Ref}
			if fileRefused {
				if err := st.Refuse(ctx, changeID(t, f), &wire.Error{Code: wire.CodeTooLarge, Message: "big"}, 0); err != nil {
					t.Fatal(err)
				}
				want = []string{f.Ref, r.Ref}
			} else if err := st.Answered(ctx, changeID(t, f), 7); err != nil {
				t.Fatal(err)
			}
			rs, ids, err := st.Ready(ctx)
			var got []string
			for _, x := range rs {
				got = append(got, x.Ref)
			}
			if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("Ready = %v, %v; want %v", got, err, want)
			}
			for _, id := range ids {
				if err := st.Settle(ctx, id); err != nil {
					t.Fatal(err)
				}
			}
			if rs, _, err := st.Ready(ctx); err != nil || len(rs) != 0 {
				t.Fatalf("Ready once settled = %+v, %v; want none", rs, err)
			}
		})
	}
}

// A record refused while an earlier file waits, carried through a refill,
// keeps its id to itself: a change staged in the fresh copy numbers past
// it, and its own refusal is kept beside the carried one.
func TestACarriedRefusalsIDIsNotReused(t *testing.T) {
	ctx := context.Background()
	cur := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := cur.Apply(ctx, batch(1, item("a", 1, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	f := stageFile(t, cur, "shots/a.png", "a")
	r := stage(t, cur, "x", `1`, nil)
	if err := cur.Refuse(ctx, changeID(t, r), &wire.Error{Code: wire.CodeBadRequest, Message: "no"}, 0); err != nil {
		t.Fatal(err)
	}
	fresh := refill(t, cur)
	snap := batch(1, item("a", 1, `1`))
	snap.Snapshot = true
	if _, err := fresh.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Carry(ctx, cur); err != nil {
		t.Fatal(err)
	}
	r2 := stage(t, fresh, "y", `2`, nil)
	if changeID(t, r2) <= changeID(t, r) {
		t.Errorf("the fresh copy's change got id %s, at or below the carried refusal's %s", r2.Ref, r.Ref)
	}
	next, ok, err := fresh.Next(ctx)
	if err != nil || !ok || next.ID != changeID(t, r2) {
		t.Fatalf("Next = %+v, %v, %v; want the new record %s", next, ok, err, r2.Ref)
	}
	if err := fresh.Refuse(ctx, next.ID, &wire.Error{Code: wire.CodeBadRequest, Message: "no"}, 0); err != nil {
		t.Fatalf("Refuse of the new record: %v", err)
	}
	if err := fresh.Answered(ctx, changeID(t, f), 7); err != nil {
		t.Fatal(err)
	}
	rs, _, err := fresh.Ready(ctx)
	var got []string
	for _, x := range rs {
		got = append(got, x.Ref)
	}
	if err != nil || fmt.Sprint(got) != fmt.Sprint([]string{r.Ref, r2.Ref}) {
		t.Fatalf("Ready = %v, %v; want %s then %s", got, err, r.Ref, r2.Ref)
	}
}
