package localcopy_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/handoff"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/localcopy"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

func collectionOn(t *testing.T, address string) *billet.Store {
	t.Helper()
	st, err := billet.OpenCollection(billet.Machine(address, unsigned, nil), "alice", wire.Kempt, fast)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func layer(sk string) wire.WriteRequest {
	return wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "layer", SK: sk}, Data: json.RawMessage(`{"sk":"` + sk + `"}`)}}}}
}

// A copy following a collection on billet A goes on following it once it
// moved to billet B: the changes waiting when A refuses them as moved go
// to B, in the order they were made, and the copy follows B's changes.
func TestACopyFollowsItsCollectionToItsNewAuthority(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, b := storetest.NewServer(t), storetest.NewServer(t)
	a.NewCollection("alice", wire.Kempt)
	dial := func(_ context.Context, address string) (*billet.Client, error) {
		if address != b.URL {
			return nil, fmt.Errorf("no billet at %s", address)
		}
		return billet.Machine(address, unsigned, nil), nil
	}
	cp, err := localcopy.OpenCollection(ctx, filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, "alice", collectionOn(t, a.URL), dial,
		localcopy.Options{Local: local.Options{Now: storetest.Clock(t).Now}, MinRetry: 20 * time.Millisecond, MaxRetry: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cp.Close() }()
	if err := cp.Fill(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := cp.Write(ctx, layer("before")); err != nil {
		t.Fatalf("a write to A: %v", err)
	}

	if _, err := handoff.Run(ctx, collectionOn(t, a.URL), collectionOn(t, b.URL)); err != nil {
		t.Fatal(err)
	}
	var seqs []int64
	for _, sk := range []string{"first", "second"} {
		if _, err := cp.Send(ctx, layer(sk)); err != nil {
			t.Fatal(err)
		}
	}
	for {
		w, err := cp.Waiting(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if w.Changes == 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("%d changes still wait", w.Changes)
		case <-time.After(20 * time.Millisecond):
		}
	}
	atB := collectionOn(t, b.URL)
	for _, sk := range []string{"first", "second"} {
		it, err := atB.Get(ctx, wire.Key{PK: "layer", SK: sk})
		if err != nil {
			t.Fatalf("%s on B: %v", sk, err)
		}
		seqs = append(seqs, it.Seq)
	}
	if seqs[0] >= seqs[1] {
		t.Fatalf("B took the changes out of order: %v", seqs)
	}
	// A write goes to B and comes back through B's feed.
	if _, err := cp.Write(ctx, layer("after")); err != nil {
		t.Fatalf("a write after the move: %v", err)
	}
	if _, err := cp.Get(ctx, wire.Key{PK: "layer", SK: "after"}); err != nil {
		t.Fatalf("the copy doesn't hold B's write: %v", err)
	}
}

// A move the copy can't follow (an address it can't dial, or back to the
// device) never drops a waiting change: it stays waiting, is never handed
// back as refused, and goes out once the copy can follow.
func TestAMoveTheCopyCanNotFollowKeepsItsChangesWaiting(t *testing.T) {
	for _, to := range []string{"billet", "device"} {
		t.Run(to, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			a, b := storetest.NewServer(t), storetest.NewServer(t)
			a.NewCollection("alice", wire.Kempt)
			var reachable atomic.Bool
			dial := func(_ context.Context, address string) (*billet.Client, error) {
				if address != b.URL || !reachable.Load() {
					return nil, fmt.Errorf("no billet at %s", address)
				}
				return billet.Machine(address, unsigned, nil), nil
			}
			cp, err := localcopy.OpenCollection(ctx, filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, "alice", collectionOn(t, a.URL), dial,
				localcopy.Options{Local: local.Options{Now: storetest.Clock(t).Now}, MinRetry: 20 * time.Millisecond, MaxRetry: 50 * time.Millisecond})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cp.Close() }()
			var refused atomic.Int32
			cp.OnRefused(func(context.Context, store.Refusal) error { refused.Add(1); return nil })
			if err := cp.Fill(ctx, nil); err != nil {
				t.Fatal(err)
			}
			var dst handoff.Place = collectionOn(t, b.URL)
			if to == "device" {
				dev, err := local.OpenCollection(ctx, filepath.Join(t.TempDir(), "device.db"), wire.Kempt, "alice", local.CollectionOptions{Place: wire.Local})
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = dev.Close() }()
				dst = dev
			}
			if _, err := handoff.Run(ctx, collectionOn(t, a.URL), dst); err != nil {
				t.Fatal(err)
			}
			for _, sk := range []string{"first", "second"} {
				if _, err := cp.Send(ctx, layer(sk)); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(400 * time.Millisecond) // many tries
			if w, err := cp.Waiting(ctx); err != nil || w.Changes != 2 || refused.Load() != 0 {
				t.Fatalf("after a move the copy can't follow: %d waiting, %d refused, %v; want 2 and 0", w.Changes, refused.Load(), err)
			}
			if to == "device" {
				return
			}
			reachable.Store(true)
			for {
				w, err := cp.Waiting(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if w.Changes == 0 {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatalf("%d changes still wait once B can be reached", w.Changes)
				case <-time.After(20 * time.Millisecond):
				}
			}
			for _, sk := range []string{"first", "second"} {
				if _, err := collectionOn(t, b.URL).Get(ctx, wire.Key{PK: "layer", SK: sk}); err != nil {
					t.Fatalf("%s on B: %v", sk, err)
				}
			}
		})
	}
}

// A copy that only reads learns of a move from its feed: the old place
// answers it moved, and the copy follows the collection to its new
// authority and holds what is written there.
func TestACopyThatOnlyReadsFollowsAMove(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, b := storetest.NewServer(t), storetest.NewServer(t)
	a.NewCollection("alice", wire.Kempt)
	dial := func(_ context.Context, address string) (*billet.Client, error) {
		if address != b.URL {
			return nil, fmt.Errorf("no billet at %s", address)
		}
		return billet.Machine(address, unsigned, nil), nil
	}
	cp, err := localcopy.OpenCollection(ctx, filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, "alice", collectionOn(t, a.URL), dial,
		localcopy.Options{Local: local.Options{Now: storetest.Clock(t).Now}, MinRetry: 20 * time.Millisecond, MaxRetry: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cp.Close() }()
	if err := cp.Fill(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := handoff.Run(ctx, collectionOn(t, a.URL), collectionOn(t, b.URL)); err != nil {
		t.Fatal(err)
	}
	if _, err := collectionOn(t, b.URL).Write(ctx, layer("on-b")); err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := cp.Get(ctx, wire.Key{PK: "layer", SK: "on-b"}); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("the copy never held the write made at the collection's new authority")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// openFollowing opens a copy of alice's collection on a, dialling only the
// addresses can says, and waits for it to fill.
func openFollowing(t *testing.T, ctx context.Context, a *storetest.Server, can func(string) bool) *localcopy.Store {
	t.Helper()
	dial := func(_ context.Context, address string) (*billet.Client, error) {
		if !can(address) {
			return nil, fmt.Errorf("no billet at %s", address)
		}
		return billet.Machine(address, unsigned, nil), nil
	}
	cp, err := localcopy.OpenCollection(ctx, filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, "alice", collectionOn(t, a.URL), dial,
		localcopy.Options{Local: local.Options{Now: storetest.Clock(t).Now}, MinRetry: 20 * time.Millisecond, MaxRetry: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cp.Close() })
	if err := cp.Fill(ctx, nil); err != nil {
		t.Fatal(err)
	}
	return cp
}

// drained waits until no change of cp's waits.
func drained(t *testing.T, ctx context.Context, cp *localcopy.Store) {
	t.Helper()
	for {
		w, err := cp.Waiting(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if w.Changes == 0 {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("%d changes still wait", w.Changes)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// A write that names a handoff number goes to billet with it, through the
// copy's translation, and the collection refuses a stale one.
func TestACopysWriteKeepsItsHandoffNumber(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a := storetest.NewServer(t)
	a.NewCollection("alice", wire.Kempt)
	cp := openFollowing(t, ctx, a, func(string) bool { return false })
	w := layer("stale")
	w.Handoff = 5
	_, err := cp.Write(ctx, w)
	var we *wire.Error
	if !errors.As(err, &we) || we.Code != wire.CodeMoved {
		t.Fatalf("a write naming handoff 5 to a collection at 1: %v, want moved", err)
	}
	if _, err := collectionOn(t, a.URL).Get(ctx, wire.Key{PK: "layer", SK: "stale"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the stale write was taken: %v", err)
	}
}

// stopsTake fails its first Take: the collection waits between finish and
// take over.
type stopsTake struct {
	*billet.Store
	took atomic.Int32
}

func (s *stopsTake) Take(ctx context.Context, r wire.CollectionTakeRequest) (wire.Collection, error) {
	if s.took.Add(1) == 1 {
		return wire.Collection{}, &wire.Error{Code: wire.CodeUnavailable, Message: "cut"}
	}
	return s.Store.Take(ctx, r)
}

// An edit queued while the collection waits between finish and take over
// is never dropped: the copy follows it to the destination, waits there,
// and the edit lands once the destination takes over.
func TestAnEditQueuedBeforeTheTakeOverLandsAfterIt(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, b := storetest.NewServer(t), storetest.NewServer(t)
	a.NewCollection("alice", wire.Kempt)
	cp := openFollowing(t, ctx, a, func(addr string) bool { return addr == b.URL })
	var refused atomic.Int32
	cp.OnRefused(func(context.Context, store.Refusal) error { refused.Add(1); return nil })
	dst := &stopsTake{Store: collectionOn(t, b.URL)}
	if _, err := handoff.Run(ctx, collectionOn(t, a.URL), dst); err == nil {
		t.Fatal("the take over didn't stop")
	}
	if _, err := cp.Send(ctx, layer("between")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond) // many tries
	if w, _ := cp.Waiting(ctx); w.Changes != 1 || refused.Load() != 0 {
		t.Fatalf("between finish and take over: %d waiting, %d refused; want 1 and 0", w.Changes, refused.Load())
	}
	if _, err := handoff.Run(ctx, collectionOn(t, a.URL), dst); err != nil {
		t.Fatal(err)
	}
	drained(t, ctx, cp)
	if _, err := collectionOn(t, b.URL).Get(ctx, wire.Key{PK: "layer", SK: "between"}); err != nil {
		t.Fatalf("the edit at the new authority: %v", err)
	}
	if refused.Load() != 0 {
		t.Fatalf("%d refused", refused.Load())
	}
}

// After the collection moved away and back to its place, a queued change
// that named no number goes in at the number held when it is sent; one the
// tool queued naming the old number is handed back as refused, once.
func TestAQueuedChangesHandoffNumber(t *testing.T) {
	for _, named := range []bool{false, true} {
		t.Run(fmt.Sprintf("named=%v", named), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			a, b := storetest.NewServer(t), storetest.NewServer(t)
			a.NewCollection("alice", wire.Kempt)
			cp := openFollowing(t, ctx, a, func(string) bool { return false })
			var refused atomic.Int32
			cp.OnRefused(func(context.Context, store.Refusal) error { refused.Add(1); return nil })
			if _, err := cp.Write(ctx, layer("first")); err != nil { // the copy holds number 1
				t.Fatal(err)
			}
			if _, err := handoff.Run(ctx, collectionOn(t, a.URL), collectionOn(t, b.URL)); err != nil {
				t.Fatal(err)
			}
			if _, err := handoff.Run(ctx, collectionOn(t, b.URL), collectionOn(t, a.URL)); err != nil {
				t.Fatal(err)
			}
			w := layer("queued")
			if named {
				w.Handoff = 1
			}
			if _, err := cp.Send(ctx, w); err != nil {
				t.Fatal(err)
			}
			drained(t, ctx, cp)
			time.Sleep(100 * time.Millisecond) // a refusal reaches the tool
			_, err := collectionOn(t, a.URL).Get(ctx, wire.Key{PK: "layer", SK: "queued"})
			switch {
			case !named && (err != nil || refused.Load() != 0):
				t.Fatalf("a change naming no number: %v, %d refused; want it at a", err, refused.Load())
			case named && (!errors.Is(err, store.ErrNotFound) || refused.Load() != 1):
				t.Fatalf("a change naming the old number: %v, %d refused; want it refused once", err, refused.Load())
			}
		})
	}
}
