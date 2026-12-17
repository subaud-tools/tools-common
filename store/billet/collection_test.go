package billet

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/subaud-tools/tools-common/store/handoff"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

func openCollectionOn(t *testing.T, origin string) *Store {
	t.Helper()
	st, err := OpenCollection(Machine(origin, unsigned, nil), storetest.CollectionOwner, wire.Kempt, StoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestCollectionConformance(t *testing.T) {
	storetest.RunCollection(t, func(t *testing.T) storetest.Collection {
		srv := storetest.NewServer(t)
		srv.NewCollection(storetest.CollectionOwner, wire.Kempt)
		return openCollectionOn(t, srv.URL)
	})
}

// Only the owner calls their person scope: anyone else is refused.
func TestOnlyTheOwnerCallsTheirCollection(t *testing.T) {
	srv := storetest.NewServer(t)
	srv.NewCollection(storetest.CollectionOwner, wire.Kempt)
	st := openCollectionOn(t, srv.URL)
	srv.CallAs("bob")
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: "a"}, Data: json.RawMessage(`{}`)}}}})
	if !errors.Is(err, &wire.Error{Code: wire.CodeForbidden}) {
		t.Fatalf("bob's write to alice's collection: %v, want forbidden", err)
	}
}

// The device's collection moves to billet and back, each time only once
// both copies' digests match; the copy left behind refuses writes, naming
// the new authority, and the store follows a move at its own place.
func TestACollectionMovesToBilletAndBack(t *testing.T) {
	ctx := context.Background()
	srv := storetest.NewServer(t)
	dev, err := local.OpenCollection(ctx, filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, storetest.CollectionOwner,
		local.CollectionOptions{Options: local.Options{Now: storetest.Clock(t).Now}, Place: wire.Local, Create: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dev.Close() }()
	put := func(st interface {
		Write(context.Context, wire.WriteRequest) (int64, error)
	}, sk string) error {
		_, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: sk}, Data: json.RawMessage(`{"v": "` + sk + `"}`)}}}})
		return err
	}
	for _, sk := range []string{"b", "a"} {
		if err := put(dev, sk); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := dev.PutFile(ctx, "layers/a.md", []byte("# a")); err != nil {
		t.Fatal(err)
	}
	remote := openCollectionOn(t, srv.URL)
	if c, err := handoff.Run(ctx, dev, remote); err != nil || c.Authority != srv.URL || c.Handoff != 2 {
		t.Fatalf("to billet = %+v, %v", c, err)
	}
	var we *wire.Error
	if err := put(dev, "c"); !errors.As(err, &we) || we.Code != wire.CodeMoved || we.Where != srv.URL {
		t.Fatalf("a write to the device's old copy: %v, want moved to billet", err)
	}
	if err := put(remote, "c"); err != nil {
		t.Fatalf("a write to billet: %v", err)
	}
	if b, _, err := remote.GetFile(ctx, "layers/a.md"); err != nil || string(b) != "# a" {
		t.Fatalf("billet's file = %q, %v", b, err)
	}
	if c, err := handoff.Run(ctx, remote, dev); err != nil || c.Authority != wire.Local || c.Handoff != 3 {
		t.Fatalf("back to the device = %+v, %v", c, err)
	}
	if err := put(remote, "d"); !errors.As(err, &we) || we.Code != wire.CodeMoved || we.Where != wire.Local {
		t.Fatalf("a write to billet's old copy: %v, want moved to the device", err)
	}
	if it, err := dev.Get(ctx, wire.Key{PK: "layer", SK: "c"}); err != nil || it.Seq != 4 {
		t.Fatalf("the write made on billet, back on the device: %+v, %v", it, err)
	}
}

// A write that names its handoff number goes out with it, for the place to
// refuse when it isn't the collection's: the client fills in only a
// number left out.
func TestAWriteNamingItsHandoffIsSentAsItIs(t *testing.T) {
	srv := storetest.NewServer(t)
	srv.NewCollection(storetest.CollectionOwner, wire.Kempt)
	st := openCollectionOn(t, srv.URL)
	w := wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: "a"}, Data: json.RawMessage(`{}`)}}}, Handoff: 5}
	if _, err := st.Write(context.Background(), w); !errors.Is(err, &wire.Error{Code: wire.CodeMoved}) {
		t.Fatalf("a write naming handoff 5 to a collection at 1: %v, want moved", err)
	}
	w.Handoff = 0
	if _, err := st.Write(context.Background(), w); err != nil {
		t.Fatalf("a write naming no number: %v", err)
	}
}

// The digest doesn't depend on how a record's JSON is escaped: data with
// & < > digests the same kept locally and kept through the state API, which
// escapes them on the way.
func TestTheDigestIgnoresJSONEscaping(t *testing.T) {
	ctx := context.Background()
	srv := storetest.NewServer(t)
	srv.NewCollection(storetest.CollectionOwner, wire.Kempt)
	remote := openCollectionOn(t, srv.URL)
	dev, err := local.OpenCollection(ctx, filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, storetest.CollectionOwner,
		local.CollectionOptions{Options: local.Options{Now: storetest.Clock(t).Now}, Place: wire.Local, Create: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dev.Close() }()
	w := wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: "a"}, Data: json.RawMessage(`{"z": 1, "a": "x & y < z > w é"}`)}}}}
	for _, st := range []interface {
		Write(context.Context, wire.WriteRequest) (int64, error)
	}{dev, remote} {
		if _, err := st.Write(ctx, w); err != nil {
			t.Fatal(err)
		}
	}
	onDevice, err := dev.Digest(ctx, wire.CollectionDigestRequest{})
	if err != nil {
		t.Fatal(err)
	}
	onBillet, err := remote.Digest(ctx, wire.CollectionDigestRequest{})
	if err != nil || onBillet != onDevice {
		t.Fatalf("billet's digest = %+v, %v; the device's %+v", onBillet, err, onDevice)
	}
}
