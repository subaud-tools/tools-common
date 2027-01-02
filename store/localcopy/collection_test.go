package localcopy_test

import (
	"context"
	"encoding/json"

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
