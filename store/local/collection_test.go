package local_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

const billetB = "https://billet-b.example.com"

func openCollection(t *testing.T, path, place string, create bool) *local.Store {
	t.Helper()
	st, err := local.OpenCollection(context.Background(), path, wire.Kempt, "alice",
		local.CollectionOptions{Options: local.Options{Now: storetest.Clock(t).Now}, Place: place, Create: create})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func put(sk, data string) wire.Op {
	return wire.Op{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: sk}, Data: json.RawMessage(data)}}
}

func wantCode(t *testing.T, what string, err error, code, where string) {
	t.Helper()
	var we *wire.Error
	if !errors.As(err, &we) || we.Code != code || we.Where != where {
		t.Fatalf("%s: %v, want %s naming %q", what, err, code, where)
	}
}

// A new collection is its owner's, with this place its authority at handoff
// 1; only the owner's writes at that number go in, and one at another number
// is refused as moved, naming where the authority is.
func TestACollectionTakesOnlyItsOwnersWritesAtItsNumber(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "kempt.db")
	st := openCollection(t, path, wire.Local, true)
	c, err := st.Collection(ctx)
	if err != nil || c != (wire.Collection{Tool: wire.Kempt, Owner: "alice", Authority: wire.Local, Handoff: 1}) {
		t.Fatalf("Collection = %+v, %v", c, err)
	}
	if _, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{put("a", `{"v":1}`)}}); err != nil {
		t.Fatalf("the owner's write: %v", err)
	}
	if _, err := st.WriteAs(ctx, "alice", wire.WriteRequest{Ops: []wire.Op{put("b", `{}`)}, Handoff: 1}); err != nil {
		t.Fatalf("a write at handoff 1: %v", err)
	}
	_, err = st.WriteAs(ctx, "bob", wire.WriteRequest{Ops: []wire.Op{put("c", `{}`)}, Handoff: 1})
	wantCode(t, "bob's write", err, wire.CodeForbidden, "")
	_, err = st.PutFileAs(ctx, "bob", 1, "c.md", []byte("bob's"))
	wantCode(t, "bob's file", err, wire.CodeForbidden, "")
	_, err = st.WriteAs(ctx, "", wire.WriteRequest{Ops: []wire.Op{put("c", `{}`)}, Handoff: 1})
	wantCode(t, "a write by nobody", err, wire.CodeForbidden, "")
	_, err = st.WriteAs(ctx, "alice", wire.WriteRequest{Ops: []wire.Op{put("c", `{}`)}, Handoff: 2})
	wantCode(t, "a write at handoff 2", err, wire.CodeMoved, wire.Local)
	_, err = st.WriteAs(ctx, "alice", wire.WriteRequest{Ops: []wire.Op{put("c", `{}`)}})
	wantCode(t, "a write naming no handoff", err, wire.CodeBadRequest, "")
	if _, err := st.Get(ctx, wire.Key{PK: "layer", SK: "c"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a refused write was written: %v", err)
	}
	if _, _, err := st.GetFile(ctx, "c.md"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a refused file was written: %v", err)
	}
	// The plain tool store in the same database is another scope.
	plain, err := local.Open(ctx, path, wire.Kempt, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = plain.Close() }()
	if _, err := plain.Get(ctx, wire.Key{PK: "layer", SK: "a"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the machine's own store sees the collection: %v", err)
	}
}

// A begun move refuses writes as busy until it is aborted.
func TestABegunMoveRefusesWritesAsBusy(t *testing.T) {
	ctx := context.Background()
	st := openCollection(t, filepath.Join(t.TempDir(), "kempt.db"), wire.Local, true)
	if c, err := st.Begin(ctx, wire.CollectionBeginRequest{Handoff: 1, To: billetB, Attempt: "2-a"}); err != nil || c.Moving != billetB {
		t.Fatalf("Begin = %+v, %v", c, err)
	}
	_, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{put("a", `{}`)}})
	wantCode(t, "a write while moving", err, wire.CodeBusy, "")
	if _, err := st.PutFile(ctx, "a.md", []byte("x")); !errors.Is(err, store.ErrBusy) {
		t.Fatalf("a file while moving: %v, want busy", err)
	}
	if c, err := st.Abort(ctx, wire.CollectionAbortRequest{Handoff: 1, Attempt: "2-a"}); err != nil || c.Moving != "" {
		t.Fatalf("Abort = %+v, %v", c, err)
	}
	if _, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{put("a", `{}`)}}); err != nil {
		t.Fatalf("a write after the abort: %v", err)
	}
}

// The handoff's ops move authority: the destination imports the source's
// records and files with their sequences, the two digests agree, the source
// finishes (its copy kept, read only, refusing writes as moved to the
// destination) and the destination takes over at the next number.
func TestTheHandoffOpsMoveAuthority(t *testing.T) {
	ctx := context.Background()
	src := openCollection(t, filepath.Join(t.TempDir(), "kempt.db"), wire.Local, true)
	dst := openCollection(t, filepath.Join(t.TempDir(), "kempt.db"), billetB, false)
	if _, err := dst.Collection(ctx); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a place with no collection: %v, want not_found", err)
	}
	if _, err := src.Write(ctx, wire.WriteRequest{Ops: []wire.Op{put("b", `{"v": 2}`), put("a", `{"v":1}`)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.PutFile(ctx, "layers/a.md", []byte("# a")); err != nil {
		t.Fatal(err)
	}
	c, err := src.Begin(ctx, wire.CollectionBeginRequest{Handoff: 1, To: billetB, Attempt: "2-a"})
	if err != nil {
		t.Fatal(err)
	}
	var items []wire.Item
	files := map[string][]byte{}
	if err := src.Each(ctx, func(it wire.Item) error {
		items = append(items, it)
		if it.PK == wire.FilePartition {
			b, _, err := src.GetFile(ctx, it.SK)
			files[it.SK] = b
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want, err := src.Digest(ctx, wire.CollectionDigestRequest{})
	if err != nil || want.Seq != 2 || want.Items != 3 {
		t.Fatalf("the source's digest = %+v, %v", want, err)
	}
	if err := dst.Import(ctx, wire.CollectionImportRequest{Collection: c, Attempt: "2-a", Head: want.Seq, First: true, Done: true, Items: items}, map[string][]byte{}); err == nil {
		t.Fatal("an import missing a file's bytes was taken")
	}
	if err := dst.Import(ctx, wire.CollectionImportRequest{Collection: c, Attempt: "2-a", Head: want.Seq, First: true, Done: true, Items: items}, files); err != nil {
		t.Fatal(err)
	}
	if got, err := dst.Digest(ctx, wire.CollectionDigestRequest{Attempt: "2-a", Seal: true}); err != nil || got != want {
		t.Fatalf("the destination's digest = %+v, %v; want %+v", got, err, want)
	}
	_, err = dst.Write(ctx, wire.WriteRequest{Ops: []wire.Op{put("c", `{}`)}})
	wantCode(t, "a write to the destination taking over (its sealed copy waits to be taken)", err, wire.CodeBusy, "")

	finished, err := src.Finish(ctx, wire.CollectionFinishRequest{Handoff: 1, To: billetB, Attempt: "2-a"})
	if err != nil || finished.Authority != billetB || finished.Handoff != 2 {
		t.Fatalf("Finish = %+v, %v", finished, err)
	}
	_, err = src.Write(ctx, wire.WriteRequest{Ops: []wire.Op{put("c", `{}`)}})
	wantCode(t, "a write to the old copy", err, wire.CodeMoved, billetB)
	_, err = src.Abort(ctx, wire.CollectionAbortRequest{Handoff: 1, Attempt: "2-a"})
	wantCode(t, "an abort after finish", err, wire.CodeMoved, billetB)
	if it, err := src.Get(ctx, wire.Key{PK: "layer", SK: "a"}); err != nil || string(it.Data) != `{"v":1}` {
		t.Fatalf("the old copy's record: %+v, %v", it, err)
	}

	if c, err := dst.Take(ctx, wire.CollectionTakeRequest{Handoff: 2, From: wire.Local, Attempt: "2-a", Source: finished}); err != nil || c.Authority != billetB || c.Handoff != 2 || c.Moving != "" {
		t.Fatalf("Take = %+v, %v", c, err)
	}
	seq, err := dst.WriteAs(ctx, "alice", wire.WriteRequest{Ops: []wire.Op{put("c", `{}`)}, Handoff: 2})
	if err != nil || seq != 3 {
		t.Fatalf("a write to the new authority = %d, %v; want 3", seq, err)
	}
	if b, _, err := dst.GetFile(ctx, "layers/a.md"); err != nil || string(b) != "# a" {
		t.Fatalf("the destination's file = %q, %v", b, err)
	}
}

// A take landing while Collection reads the destination never makes it
// answer not_found: a sender would drop a waiting edit for it.
func TestCollectionDuringATakeNeverAnswersNotFound(t *testing.T) {
	ctx := context.Background()
	src := openCollection(t, filepath.Join(t.TempDir(), "kempt.db"), wire.Local, true)
	dst := openCollection(t, filepath.Join(t.TempDir(), "kempt.db"), billetB, false)
	if _, err := src.Write(ctx, wire.WriteRequest{Ops: []wire.Op{put("a", `{"v":1}`)}}); err != nil {
		t.Fatal(err)
	}
	c, err := src.Begin(ctx, wire.CollectionBeginRequest{Handoff: 1, To: billetB, Attempt: "2-a"})
	if err != nil {
		t.Fatal(err)
	}
	var items []wire.Item
	if err := src.Each(ctx, func(it wire.Item) error { items = append(items, it); return nil }); err != nil {
		t.Fatal(err)
	}
	want, err := src.Digest(ctx, wire.CollectionDigestRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.Import(ctx, wire.CollectionImportRequest{Collection: c, Attempt: "2-a", Head: want.Seq, First: true, Done: true, Items: items}, map[string][]byte{}); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.Digest(ctx, wire.CollectionDigestRequest{Attempt: "2-a", Seal: true}); err != nil {
		t.Fatal(err)
	}
	finished, err := src.Finish(ctx, wire.CollectionFinishRequest{Handoff: 1, To: billetB, Attempt: "2-a"})
	if err != nil {
		t.Fatal(err)
	}
	took := make(chan error, 1)
	dst.AfterHeaderRead(func() {
		dst.AfterHeaderRead(nil)
		go func() {
			_, err := dst.Take(ctx, wire.CollectionTakeRequest{Handoff: 2, From: wire.Local, Attempt: "2-a", Source: finished})
			took <- err
		}()
		time.Sleep(100 * time.Millisecond) // room for the take to commit, as it would from another caller
	})
	got, err := dst.Collection(ctx)
	if terr := <-took; terr != nil {
		t.Fatalf("Take: %v", terr)
	}
	if errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Collection during the take answered not_found: %v", err)
	}
	var we *wire.Error
	if err != nil && !(errors.As(err, &we) && we.Code == wire.CodeBusy) {
		t.Fatalf("Collection during the take = %+v, %v; want busy or the new header", got, err)
	}
}

// Stage, StageFile and Apply write to a collection only as a write does: a
// frozen collection refuses them as busy, a moved one as moved.
func TestStageAndApplyGoThroughTheCollectionsChecks(t *testing.T) {
	ctx := context.Background()
	st := openCollection(t, filepath.Join(t.TempDir(), "kempt.db"), wire.Local, true)
	now := storetest.Clock(t).Now()
	batch := wire.Batch{Seq: 1, Changes: []wire.Change{{Item: wire.Item{Key: wire.Key{PK: "layer", SK: "b"}, Data: json.RawMessage(`{}`), Seq: 1}}}}
	if _, err := st.Begin(ctx, wire.CollectionBeginRequest{Handoff: 1, To: billetB, Attempt: "2-a"}); err != nil {
		t.Fatal(err)
	}
	_, err := st.Stage(ctx, wire.WriteRequest{Ops: []wire.Op{put("a", `{}`)}}, now)
	wantCode(t, "Stage while moving", err, wire.CodeBusy, "")
	_, err = st.StageFile(ctx, "a.md", []byte("a"), now)
	wantCode(t, "StageFile while moving", err, wire.CodeBusy, "")
	_, err = st.Apply(ctx, batch, nil)
	wantCode(t, "Apply while moving", err, wire.CodeBusy, "")
	if _, err := st.Finish(ctx, wire.CollectionFinishRequest{Handoff: 1, To: billetB, Attempt: "2-a"}); err != nil {
		t.Fatal(err)
	}
	_, err = st.Stage(ctx, wire.WriteRequest{Ops: []wire.Op{put("a", `{}`)}}, now)
	wantCode(t, "Stage once moved", err, wire.CodeMoved, billetB)
	_, err = st.StageFile(ctx, "a.md", []byte("a"), now)
	wantCode(t, "StageFile once moved", err, wire.CodeMoved, billetB)
	_, err = st.Apply(ctx, batch, nil)
	wantCode(t, "Apply once moved", err, wire.CodeMoved, billetB)
}
