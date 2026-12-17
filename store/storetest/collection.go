package storetest

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/handoff"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Collection is a collection's store, as both backends open one: a Store
// that also answers the handoff's ops.
type Collection interface {
	store.Store
	handoff.Place
	// Each calls fn with every live record.
	Each(ctx context.Context, fn func(wire.Item) error) error
}

// Elsewhere is the place the collection suite moves a collection to; no
// call reaches it.
const Elsewhere = "https://elsewhere.example.com"

// RunCollection runs the collection suite: the conformance suite (Run) on a
// collection's store, then one subtest per collection behaviour. open
// returns a new collection owned by CollectionOwner, with Kempt's records,
// whose place is its authority at handoff 1.
func RunCollection(t *testing.T, open func(t *testing.T) Collection) {
	t.Run("Store", func(t *testing.T) {
		Run(t, func(t *testing.T) store.Store { return open(t) })
	})
	tests := []struct {
		name string
		fn   func(t *testing.T, c Collection)
	}{
		{"NewCollectionIsTheOwnersHere", newCollectionIsTheOwnersHere},
		{"BegunMoveRefusesWritesAsBusy", begunMoveRefusesWritesAsBusy},
		{"MovedCopyIsReadOnly", movedCopyIsReadOnly},
		{"DigestCoversRecordsAndFiles", digestCoversRecordsAndFiles},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { tc.fn(t, open(t)) })
	}
}

// CollectionOwner owns the collections RunCollection's open returns.
const CollectionOwner = "alice"

func putLayer(sk string) wire.WriteRequest {
	return wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: sk}, Data: json.RawMessage(`{"layer": "` + sk + `"}`)}}}}
}

func newCollectionIsTheOwnersHere(t *testing.T, c Collection) {
	ctx := context.Background()
	h, err := c.Collection(ctx)
	want := wire.Collection{Tool: wire.Kempt, Owner: CollectionOwner, Authority: c.Name(), Handoff: 1}
	if err != nil || h != want {
		t.Fatalf("Collection = %+v, %v; want %+v", h, err, want)
	}
	if _, err := c.Write(ctx, putLayer("a")); err != nil {
		t.Fatalf("the owner's write: %v", err)
	}
	if _, err := c.PutFile(ctx, "a.md", []byte("a")); err != nil {
		t.Fatalf("the owner's file: %v", err)
	}
}

func begunMoveRefusesWritesAsBusy(t *testing.T, c Collection) {
	ctx := context.Background()
	if h, err := c.Begin(ctx, wire.CollectionBeginRequest{Handoff: 1, To: Elsewhere, Attempt: "2-a"}); err != nil || h.Moving != Elsewhere {
		t.Fatalf("Begin = %+v, %v", h, err)
	}
	if _, err := c.Write(ctx, putLayer("a")); !errors.Is(err, store.ErrBusy) {
		t.Fatalf("a write while moving: %v, want busy", err)
	}
	if h, err := c.Abort(ctx, wire.CollectionAbortRequest{Handoff: 1, Attempt: "2-a"}); err != nil || h.Moving != "" {
		t.Fatalf("Abort = %+v, %v", h, err)
	}
	if _, err := c.Write(ctx, putLayer("a")); err != nil {
		t.Fatalf("a write after the abort: %v", err)
	}
}

func movedCopyIsReadOnly(t *testing.T, c Collection) {
	ctx := context.Background()
	if _, err := c.Write(ctx, putLayer("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Begin(ctx, wire.CollectionBeginRequest{Handoff: 1, To: Elsewhere, Attempt: "2-a"}); err != nil {
		t.Fatal(err)
	}
	if h, err := c.Finish(ctx, wire.CollectionFinishRequest{Handoff: 1, To: Elsewhere, Attempt: "2-a"}); err != nil || h.Authority != Elsewhere || h.Handoff != 2 {
		t.Fatalf("Finish = %+v, %v", h, err)
	}
	for name, err := range map[string]error{
		"a write": func() error { _, err := c.Write(ctx, putLayer("b")); return err }(),
		"a file":  func() error { _, err := c.PutFile(ctx, "b.md", []byte("b")); return err }(),
	} {
		var we *wire.Error
		if !errors.As(err, &we) || we.Code != wire.CodeMoved || we.Where != Elsewhere {
			t.Fatalf("%s to the moved copy: %v, want moved to %s", name, err, Elsewhere)
		}
	}
	if _, err := c.Get(ctx, wire.Key{PK: "layer", SK: "a"}); err != nil {
		t.Fatalf("the moved copy's record: %v", err)
	}
}

// The digest is wire.DigestHash over what the store reads back: every
// record in key order with its file's bytes, at the last change number.
func digestCoversRecordsAndFiles(t *testing.T, c Collection) {
	ctx := context.Background()
	for _, sk := range []string{"b", "a"} {
		if _, err := c.Write(ctx, putLayer(sk)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.PutFile(ctx, "a.md", []byte("# a")); err != nil {
		t.Fatal(err)
	}
	var items []wire.Item
	if err := c.Each(ctx, func(it wire.Item) error { items = append(items, it); return nil }); err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(items, func(a, b wire.Item) int {
		return cmp.Or(strings.Compare(a.PK, b.PK), strings.Compare(a.SK, b.SK))
	})
	h := wire.NewDigestHash()
	for _, it := range items {
		var file []byte
		if it.PK == wire.FilePartition {
			b, _, err := c.GetFile(ctx, it.SK)
			if err != nil {
				t.Fatal(err)
			}
			file = b
		}
		if err := h.Add(it, file); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := mustDigest(t, c), h.Digest(3); got != want {
		t.Fatalf("Digest = %+v, want %+v", got, want)
	}
}

func mustDigest(t *testing.T, c Collection) wire.Digest {
	t.Helper()
	d, err := c.Digest(context.Background(), wire.CollectionDigestRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
