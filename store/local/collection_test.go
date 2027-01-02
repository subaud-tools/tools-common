package local_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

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
