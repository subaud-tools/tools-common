package handoff_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/handoff"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

const billetB = "https://billet-b.example.com"

func place(t *testing.T, name string, create bool) *local.Store {
	t.Helper()
	st, err := local.OpenCollection(context.Background(), filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, "alice",
		local.CollectionOptions{Options: local.Options{Now: storetest.Clock(t).Now}, Place: name, Create: create})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func write(t *testing.T, st store.Store, sk string) error {
	t.Helper()
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: sk}, Data: json.RawMessage(`{"sk":"` + sk + `"}`)}}}})
	return err
}

// source is the device's collection with records and a file.
func source(t *testing.T) *local.Store {
	t.Helper()
	src := place(t, wire.Local, true)
	for _, sk := range []string{"b", "a", "c"} {
		if err := write(t, src, sk); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := src.PutFile(context.Background(), "layers/a.md", []byte("# a")); err != nil {
		t.Fatal(err)
	}
	return src
}

func header(t *testing.T, p handoff.Place) wire.Collection {
	t.Helper()
	c, err := p.Collection(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// nothingChanged: the source is still the authority at 1, taking writes,
// and the destination is not.
func nothingChanged(t *testing.T, src, dst *local.Store) {
	t.Helper()
	if c := header(t, src); c.Authority != wire.Local || c.Handoff != 1 || c.Moving != "" {
		t.Fatalf("the source after a failed handoff: %+v", c)
	}
	if err := write(t, src, "after"); err != nil {
		t.Fatalf("the source takes no write after a failed handoff: %v", err)
	}
	if err := write(t, dst, "after"); !errors.Is(err, &wire.Error{Code: wire.CodeMoved}) && !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the destination took a write: %v", err)
	}
}

func TestAMatchingCopyMovesAuthority(t *testing.T) {
	ctx := context.Background()
	src, dst := source(t), place(t, billetB, false)
	want, _ := src.Digest(ctx)
	c, err := handoff.Run(ctx, src, dst)
	if err != nil || c != (wire.Collection{Tool: wire.Kempt, Owner: "alice", Authority: billetB, Handoff: 2}) {
		t.Fatalf("Run = %+v, %v", c, err)
	}
	if got, _ := dst.Digest(ctx); got != want {
		t.Fatalf("the destination's digest = %+v, want %+v", got, want)
	}
	if c := header(t, src); c.Authority != billetB || c.Handoff != 2 {
		t.Fatalf("the source's header = %+v", c)
	}
	if err := write(t, dst, "d"); err != nil {
		t.Fatalf("a write to the new authority: %v", err)
	}
}

// editing writes to the source while the destination imports: during the
// first copy, when the source still takes edits, and during the catch-up,
// when it refuses them as busy.
type editing struct {
	*local.Store
	src             *local.Store
	t               *testing.T
	copied, catchUp error
}

func (e *editing) Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error {
	if r.First && r.Collection.Moving == "" {
		e.copied = write(e.t, e.src, "during")
		if _, err := e.src.PutFile(ctx, "layers/a.md", []byte("# a, edited")); err != nil && e.copied == nil {
			e.copied = err
		}
	}
	if r.Collection.Moving != "" {
		e.catchUp = write(e.t, e.src, "frozen")
	}
	return e.Store.Import(ctx, r, files)
}

// The destination copies the collection while the source takes edits; the
// source refuses edits as busy only once the copy is done, while the
// destination catches up, and the edits made during the copy reach the
// destination.
func TestEditsDuringTheCopyReachTheDestination(t *testing.T) {
	ctx := context.Background()
	src, dst := source(t), place(t, billetB, false)
	e := &editing{Store: dst, src: src, t: t}
	if _, err := handoff.Run(ctx, src, e); err != nil {
		t.Fatal(err)
	}
	if e.copied != nil {
		t.Fatalf("an edit during the copy: %v, want it taken", e.copied)
	}
	if !errors.Is(e.catchUp, store.ErrBusy) {
		t.Fatalf("an edit during the catch-up: %v, want busy", e.catchUp)
	}
	if _, err := dst.Get(ctx, wire.Key{PK: "layer", SK: "during"}); err != nil {
		t.Fatalf("the edit made during the copy isn't at the destination: %v", err)
	}
	if b, _, err := dst.GetFile(ctx, "layers/a.md"); err != nil || string(b) != "# a, edited" {
		t.Fatalf("the file edited during the copy, at the destination: %q, %v", b, err)
	}
	if _, err := dst.Get(ctx, wire.Key{PK: "layer", SK: "frozen"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an edit refused as busy reached the destination: %v", err)
	}
	want, _ := src.Digest(ctx)
	if got, _ := dst.Digest(ctx); got != want {
		t.Fatalf("the destination's digest = %+v, want %+v", got, want)
	}
}

// Import drops the last item of each page: the copy won't match.
type lossy struct{ *local.Store }

func (l lossy) Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error {
	if r.First && len(r.Items) > 0 {
		r.Items = r.Items[:len(r.Items)-1]
	}
	return l.Store.Import(ctx, r, files)
}

func TestACopyThatDoesNotMatchChangesNothing(t *testing.T) {
	src, dst := source(t), place(t, billetB, false)
	_, err := handoff.Run(context.Background(), src, lossy{dst})
	var m *handoff.Mismatch
	if !errors.As(err, &m) || m.From.Items != 4 || m.To.Items != 3 {
		t.Fatalf("Run = %v, want a mismatch of 4 records against 3", err)
	}
	nothingChanged(t, src, dst)
}

// unreachable answers every call unavailable.
type unreachable struct{ *local.Store }

var errOut = &wire.Error{Code: wire.CodeUnavailable, Message: "no network"}

func (unreachable) Collection(context.Context) (wire.Collection, error) {
	return wire.Collection{}, errOut
}
func (unreachable) Import(context.Context, wire.CollectionImportRequest, map[string][]byte) error {
	return errOut
}
func (unreachable) Digest(context.Context) (wire.Digest, error) { return wire.Digest{}, errOut }
func (unreachable) Take(context.Context, wire.CollectionTakeRequest) (wire.Collection, error) {
	return wire.Collection{}, errOut
}

func TestAnUnreachableDestinationChangesNothing(t *testing.T) {
	src, dst := source(t), place(t, billetB, false)
	if _, err := handoff.Run(context.Background(), src, unreachable{dst}); !errors.Is(err, store.ErrUnavailable) {
		t.Fatalf("Run = %v, want unavailable", err)
	}
	nothingChanged(t, src, dst)
}

// stops fails its first Take, as a handoff stopped between finish and take
// over.
type stops struct {
	*local.Store
	took *atomic.Int32
}

func (s stops) Take(ctx context.Context, r wire.CollectionTakeRequest) (wire.Collection, error) {
	if s.took.Add(1) == 1 {
		return wire.Collection{}, errOut
	}
	return s.Store.Take(ctx, r)
}

func TestAHandoffStoppedAfterFinishCompletesWhenRunAgain(t *testing.T) {
	ctx := context.Background()
	src, dst := source(t), place(t, billetB, false)
	p := stops{dst, &atomic.Int32{}}
	if _, err := handoff.Run(ctx, src, p); !errors.Is(err, store.ErrUnavailable) {
		t.Fatalf("Run = %v, want the take's error", err)
	}
	if c := header(t, src); c.Authority != billetB || c.Handoff != 2 {
		t.Fatalf("the source after finish: %+v", c)
	}
	if err := write(t, dst, "d"); !errors.Is(err, &wire.Error{Code: wire.CodeMoved}) {
		t.Fatalf("the destination took a write before taking over: %v", err)
	}
	c, err := handoff.Run(ctx, src, p)
	if err != nil || c.Authority != billetB || c.Handoff != 2 {
		t.Fatalf("Run again = %+v, %v", c, err)
	}
	if err := write(t, dst, "d"); err != nil {
		t.Fatalf("a write to the new authority: %v", err)
	}
}

// The place that gave up authority keeps its copy, read only: a write to
// it is refused as moved, naming the new authority, and its records stay.
func TestAStaleCopyRefusesAWrite(t *testing.T) {
	ctx := context.Background()
	src, dst := source(t), place(t, billetB, false)
	if _, err := handoff.Run(ctx, src, dst); err != nil {
		t.Fatal(err)
	}
	err := write(t, src, "late")
	var we *wire.Error
	if !errors.As(err, &we) || we.Code != wire.CodeMoved || we.Where != billetB {
		t.Fatalf("a write to the old copy: %v, want moved to %s", err, billetB)
	}
	if _, err := src.Get(ctx, wire.Key{PK: "layer", SK: "a"}); err != nil {
		t.Fatalf("the old copy lost its records: %v", err)
	}
}
