package handoff_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/handoff"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

const billetB = "https://billet-b.example.com"

// wrapped is a collection's store a test wraps to fail a step, embedded
// under this name so its Collection method stays a method.
type wrapped = storetest.Collection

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

func unsigned(context.Context, *http.Request, string) error { return nil }

// destinations are the places a handoff test moves the device's collection
// to: another local database, and billet through the store's test server.
var destinations = []struct {
	name string
	open func(t *testing.T) storetest.Collection
}{
	{"local", func(t *testing.T) storetest.Collection { return place(t, billetB, false) }},
	{"billet", func(t *testing.T) storetest.Collection {
		srv := storetest.NewServer(t)
		st, err := billet.OpenCollection(billet.Machine(srv.URL, unsigned, nil), "alice", wire.Kempt, billet.StoreOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	}},
}

// toEach runs fn once for each destination.
func toEach(t *testing.T, fn func(t *testing.T, dst storetest.Collection)) {
	for _, d := range destinations {
		t.Run(d.name, func(t *testing.T) { fn(t, d.open(t)) })
	}
}

func writeData(st store.Store, sk, data string) error {
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: sk}, Data: json.RawMessage(data)}}}})
	return err
}

func write(st store.Store, sk string) error { return writeData(st, sk, `{"sk":"`+sk+`"}`) }

// source is the device's collection with records and a file.
func source(t *testing.T) *local.Store {
	t.Helper()
	src := place(t, wire.Local, true)
	for _, sk := range []string{"b", "a", "c"} {
		if err := write(src, sk); err != nil {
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

func digest(t *testing.T, p handoff.Place) wire.Digest {
	t.Helper()
	d, err := p.Digest(context.Background(), wire.CollectionDigestRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// nothingChanged: the source is still the authority at 1, taking writes,
// and the destination is not.
func nothingChanged(t *testing.T, src *local.Store, dst storetest.Collection) {
	t.Helper()
	if c := header(t, src); c.Authority != wire.Local || c.Handoff != 1 || c.Moving != "" {
		t.Fatalf("the source after a failed handoff: %+v", c)
	}
	if err := write(src, "after"); err != nil {
		t.Fatalf("the source takes no write after a failed handoff: %v", err)
	}
	if err := write(dst, "after"); !errors.Is(err, &wire.Error{Code: wire.CodeMoved}) && !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the destination took a write: %v", err)
	}
}

func TestAMatchingCopyMovesAuthority(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		src := source(t)
		want := digest(t, src)
		c, err := handoff.Run(context.Background(), src, dst)
		if err != nil || c.Authority != dst.Name() || c.Handoff != 2 || c.Moving != "" || c.Owner != "alice" {
			t.Fatalf("Run = %+v, %v", c, err)
		}
		if got := digest(t, dst); got != want {
			t.Fatalf("the destination's digest = %+v, want %+v", got, want)
		}
		if c := header(t, src); c.Authority != dst.Name() || c.Handoff != 2 {
			t.Fatalf("the source's header = %+v", c)
		}
		if err := write(dst, "d"); err != nil {
			t.Fatalf("a write to the new authority: %v", err)
		}
	})
}

// editing writes to the source while the destination imports: during the
// first copy, when the source still takes edits, and during the catch-up,
// when it refuses them as busy.
type editing struct {
	wrapped
	src             *local.Store
	copied, catchUp error
}

func (e *editing) Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error {
	if r.First && r.Collection.Moving == "" {
		e.copied = write(e.src, "during")
		if _, err := e.src.PutFile(ctx, "layers/a.md", []byte("# a, edited")); err != nil && e.copied == nil {
			e.copied = err
		}
	}
	if r.Collection.Moving != "" {
		e.catchUp = write(e.src, "frozen")
	}
	return e.wrapped.Import(ctx, r, files)
}

// The destination copies the collection while the source takes edits; the
// source refuses edits as busy only once the copy is done, while the
// destination catches up, and the edits made during the copy reach the
// destination. The copy left behind keeps its records and takes no more:
// an edit made there would reach nobody.
func TestEditsDuringTheCopyReachTheDestination(t *testing.T) {
	ctx := context.Background()
	src, dst := source(t), place(t, billetB, false)
	e := &editing{wrapped: dst, src: src}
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
	if got, want := digest(t, dst), digest(t, src); got != want {
		t.Fatalf("the destination's digest = %+v, want %+v", got, want)
	}
	var we *wire.Error
	if err := write(src, "late"); !errors.As(err, &we) || we.Code != wire.CodeMoved || we.Where != dst.Name() {
		t.Fatalf("a write to the copy left behind: %v, want moved to %s", err, dst.Name())
	}
	if it, err := src.Get(ctx, wire.Key{PK: "layer", SK: "a"}); err != nil || string(it.Data) != `{"sk":"a"}` {
		t.Fatalf("the copy left behind lost its record: %+v, %v", it, err)
	}
}

// lossy drops the last item of the first copy's first page: the copy won't
// match.
type lossy struct{ wrapped }

func (l lossy) Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error {
	if r.First && len(r.Items) > 0 {
		r.Items = r.Items[:len(r.Items)-1]
	}
	return l.wrapped.Import(ctx, r, files)
}

// garbling changes what one record says on the way: as many records arrive.
type garbling struct{ wrapped }

func (g garbling) Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error {
	for i := range r.Items {
		if r.Items[i].PK == "layer" {
			r.Items[i].Data = json.RawMessage(`{"sk":"something else"}`)
			break
		}
	}
	return g.wrapped.Import(ctx, r, files)
}

func TestACopyThatDoesNotMatchChangesNothing(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		src := source(t)
		_, err := handoff.Run(context.Background(), src, lossy{dst})
		var m *handoff.Mismatch
		if !errors.As(err, &m) || m.From.Items != 4 || m.To.Items != 3 {
			t.Fatalf("Run = %v, want a mismatch of 4 records against 3", err)
		}
		nothingChanged(t, src, dst)
	})
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		src := source(t)
		_, err := handoff.Run(context.Background(), src, garbling{dst})
		var m *handoff.Mismatch
		if !errors.As(err, &m) || m.From.Items != m.To.Items {
			t.Fatalf("Run with a record that says something else = %v, want a mismatch", err)
		}
		nothingChanged(t, src, dst)
	})
}

// An aborted handoff leaves the copy the destination kept from before as it
// was: the import went to a staging area beside it, and the abort dropped
// that.
func TestAnAbortedHandoffLeavesTheDestinationsCopy(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		ctx := context.Background()
		src := source(t)
		if _, err := handoff.Run(ctx, src, dst); err != nil {
			t.Fatal(err)
		}
		if _, err := handoff.Run(ctx, dst, src); err != nil {
			t.Fatal(err)
		}
		kept, before := header(t, dst), digest(t, dst)
		if err := writeData(src, "a", `{"sk":"a, edited"}`); err != nil {
			t.Fatal(err)
		}
		if err := write(src, "x"); err != nil {
			t.Fatal(err)
		}
		if _, err := handoff.Run(ctx, src, lossy{dst}); !errors.As(err, new(*handoff.Mismatch)) {
			t.Fatalf("Run = %v, want a mismatch", err)
		}
		if c := header(t, dst); c != kept {
			t.Fatalf("the destination's header = %+v, want %+v", c, kept)
		}
		if got := digest(t, dst); got != before {
			t.Fatalf("the destination's copy changed: %+v, want %+v", got, before)
		}
		if it, err := dst.Get(ctx, wire.Key{PK: "layer", SK: "a"}); err != nil || string(it.Data) != `{"sk":"a"}` {
			t.Fatalf("the destination's record a = %s, %v", it.Data, err)
		}
		if _, err := dst.Get(ctx, wire.Key{PK: "layer", SK: "x"}); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("the aborted copy's record reached the destination: %v", err)
		}
	})
}

// A take names the attempt it finishes: one for an attempt another import
// replaced, or one aborted, is refused, and the destination doesn't become
// the authority.
func TestATakeForAnAbortedOrSupersededAttemptIsRefused(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		ctx := context.Background()
		src := source(t)
		head := digest(t, src).Seq
		begun, err := src.Begin(ctx, wire.CollectionBeginRequest{Handoff: 1, To: dst.Name(), Attempt: "2-x"})
		if err != nil {
			t.Fatal(err)
		}
		if err := dst.Import(ctx, wire.CollectionImportRequest{Collection: begun, Attempt: "2-x", Head: head, First: true, Done: true, Items: []wire.Item{}}, nil); err != nil {
			t.Fatal(err)
		}
		other := begun
		other.Attempt = "2-y"
		if err := dst.Import(ctx, wire.CollectionImportRequest{Collection: other, Attempt: "2-y", Head: head, First: true, Done: true, Items: []wire.Item{}}, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := dst.Take(ctx, wire.CollectionTakeRequest{Handoff: 2, From: wire.Local, Attempt: "2-x"}); err == nil {
			t.Fatal("a take for a superseded attempt was taken")
		}
		if _, err := dst.Abort(ctx, wire.CollectionAbortRequest{Handoff: 1, Attempt: "2-y"}); err != nil {
			t.Fatal(err)
		}
		if _, err := dst.Abort(ctx, wire.CollectionAbortRequest{Handoff: 1, Attempt: "2-y"}); err != nil {
			t.Fatalf("an abort again: %v", err)
		}
		if _, err := dst.Take(ctx, wire.CollectionTakeRequest{Handoff: 2, From: wire.Local, Attempt: "2-y"}); err == nil {
			t.Fatal("a take for an aborted attempt was taken")
		}
		if err := write(dst, "d"); err == nil {
			t.Fatal("the destination took a write")
		}
	})
}

// Two handoffs run at once to one destination leave exactly one authority.
func TestTwoRunsAtOnceLeaveOneAuthority(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		ctx := context.Background()
		src := source(t)
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _ = handoff.Run(ctx, src, dst)
			}()
		}
		wg.Wait()
		authorities := 0
		for _, p := range []handoff.Place{src, dst} {
			if c, err := p.Collection(ctx); err == nil && c.Authority == p.Name() {
				authorities++
			}
		}
		if authorities != 1 {
			t.Fatalf("%d authorities after two runs at once, want 1", authorities)
		}
	})
}

// lostBegin begins on the source, but its answer is lost.
type lostBegin struct{ *local.Store }

func (l lostBegin) Begin(ctx context.Context, r wire.CollectionBeginRequest) (wire.Collection, error) {
	_, _ = l.Store.Begin(ctx, r)
	return wire.Collection{}, errOut
}

func TestABeginWhoseAnswerIsLostChangesNothing(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		src := source(t)
		if _, err := handoff.Run(context.Background(), lostBegin{src}, dst); !errors.Is(err, store.ErrUnavailable) {
			t.Fatalf("Run = %v, want unavailable", err)
		}
		nothingChanged(t, src, dst)
	})
}

// unreachable answers every call unavailable.
type unreachable struct{ wrapped }

var errOut = &wire.Error{Code: wire.CodeUnavailable, Message: "no network"}

func (unreachable) Collection(context.Context) (wire.Collection, error) {
	return wire.Collection{}, errOut
}
func (unreachable) Import(context.Context, wire.CollectionImportRequest, map[string][]byte) error {
	return errOut
}
func (unreachable) Digest(context.Context, wire.CollectionDigestRequest) (wire.Digest, error) {
	return wire.Digest{}, errOut
}
func (unreachable) Take(context.Context, wire.CollectionTakeRequest) (wire.Collection, error) {
	return wire.Collection{}, errOut
}
func (unreachable) Abort(context.Context, wire.CollectionAbortRequest) (wire.Collection, error) {
	return wire.Collection{}, errOut
}

func TestAnUnreachableDestinationChangesNothing(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		src := source(t)
		if _, err := handoff.Run(context.Background(), src, unreachable{dst}); !errors.Is(err, store.ErrUnavailable) {
			t.Fatalf("Run = %v, want unavailable", err)
		}
		nothingChanged(t, src, dst)
	})
}

// stops fails its first Take, as a handoff stopped between finish and take
// over.
type stops struct {
	wrapped
	took *atomic.Int32
}

func (s stops) Take(ctx context.Context, r wire.CollectionTakeRequest) (wire.Collection, error) {
	if s.took.Add(1) == 1 {
		return wire.Collection{}, errOut
	}
	return s.wrapped.Take(ctx, r)
}

func TestAHandoffStoppedAfterFinishCompletesWhenRunAgain(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		ctx := context.Background()
		src := source(t)
		p := stops{dst, &atomic.Int32{}}
		if _, err := handoff.Run(ctx, src, p); !errors.Is(err, store.ErrUnavailable) {
			t.Fatalf("Run = %v, want the take's error", err)
		}
		if c := header(t, src); c.Authority != dst.Name() || c.Handoff != 2 {
			t.Fatalf("the source after finish: %+v", c)
		}
		if err := write(dst, "d"); err == nil {
			t.Fatal("the destination took a write before taking over")
		}
		c, err := handoff.Run(ctx, src, p)
		if err != nil || c.Authority != dst.Name() || c.Handoff != 2 {
			t.Fatalf("Run again = %+v, %v", c, err)
		}
		if err := write(dst, "d"); err != nil {
			t.Fatalf("a write to the new authority: %v", err)
		}
	})
}

// The place that gave up authority keeps its copy, read only: a write to
// it is refused as moved, naming the new authority, and its records stay.
func TestAStaleCopyRefusesAWrite(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		ctx := context.Background()
		src := source(t)
		if _, err := handoff.Run(ctx, src, dst); err != nil {
			t.Fatal(err)
		}
		err := write(src, "late")
		var we *wire.Error
		if !errors.As(err, &we) || we.Code != wire.CodeMoved || we.Where != dst.Name() {
			t.Fatalf("a write to the old copy: %v, want moved to %s", err, dst.Name())
		}
		if _, err := src.Get(ctx, wire.Key{PK: "layer", SK: "a"}); err != nil {
			t.Fatalf("the old copy lost its records: %v", err)
		}
	})
}

// racingFinish puts a second handoff's first import into dst just before the
// source finishes: the copy the first handoff compared is sealed, so the
// import is refused and the first handoff takes over with it.
type racingFinish struct {
	wrapped
	dst storetest.Collection
	err error
}

func (r *racingFinish) Finish(ctx context.Context, req wire.CollectionFinishRequest) (wire.Collection, error) {
	other := wire.Collection{Tool: wire.Kempt, Owner: "alice", Authority: wire.Local, Handoff: 1}
	r.err = r.dst.Import(ctx, wire.CollectionImportRequest{Collection: other, Attempt: "2-other", Head: 1, First: true, Done: true, Items: []wire.Item{}}, nil)
	return r.wrapped.Finish(ctx, req)
}

func TestAnImportAfterTheSealIsRefused(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		ctx := context.Background()
		src := source(t)
		r := &racingFinish{wrapped: src, dst: dst}
		c, err := handoff.Run(ctx, r, dst)
		if err != nil || c.Authority != dst.Name() {
			t.Fatalf("Run = %+v, %v", c, err)
		}
		if !errors.Is(r.err, store.ErrBusy) {
			t.Fatalf("another attempt's import after the seal: %v, want busy", r.err)
		}
		if got, want := digest(t, dst), digest(t, src); got != want {
			t.Fatalf("the destination's copy = %+v, want the source's %+v", got, want)
		}
		if h := header(t, src); h.Authority != dst.Name() {
			t.Fatalf("the source = %+v", h)
		}
	})
}

// sealOrphan leaves a sealed attempt on dst whose source was aborted.
func sealOrphan(t *testing.T, src *local.Store, dst storetest.Collection, attempt string) {
	t.Helper()
	ctx := context.Background()
	head := digest(t, src).Seq
	begun, err := src.Begin(ctx, wire.CollectionBeginRequest{Handoff: 1, To: dst.Name(), Attempt: attempt})
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.Import(ctx, wire.CollectionImportRequest{Collection: begun, Attempt: attempt, Head: head, First: true, Done: true, Items: []wire.Item{}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.Digest(ctx, wire.CollectionDigestRequest{Attempt: attempt, Seal: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Abort(ctx, wire.CollectionAbortRequest{Handoff: 1, Attempt: attempt}); err != nil {
		t.Fatal(err)
	}
}

// A take for a sealed attempt the source never finished (it aborted) is
// refused: the source's header shows no finish.
func TestATakeWithoutTheSourcesFinishIsRefused(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		ctx := context.Background()
		src := source(t)
		sealOrphan(t, src, dst, "2-x")
		if _, err := dst.Take(ctx, wire.CollectionTakeRequest{Handoff: 2, From: wire.Local, Attempt: "2-x", Source: header(t, src)}); err == nil {
			t.Fatal("a take with no finish at the source was taken")
		}
		if err := write(dst, "d"); err == nil {
			t.Fatal("the destination took a write")
		}
		if err := write(src, "d"); err != nil {
			t.Fatalf("the source after the refused take: %v", err)
		}
	})
}

// A sealed attempt left behind by a handoff whose source aborted doesn't
// block the next handoff: Run sees the source isn't moving by it and drops
// it.
func TestASealedAttemptLeftBehindDoesNotBlockTheNextHandoff(t *testing.T) {
	toEach(t, func(t *testing.T, dst storetest.Collection) {
		src := source(t)
		sealOrphan(t, src, dst, "2-x")
		if c, err := handoff.Run(context.Background(), src, dst); err != nil || c.Authority != dst.Name() {
			t.Fatalf("Run = %+v, %v", c, err)
		}
		if got, want := digest(t, dst), digest(t, src); got != want {
			t.Fatalf("the destination's copy = %+v, want %+v", got, want)
		}
	})
}
