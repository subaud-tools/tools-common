package localcopy

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// A refill prepared for the address the copy followed before a move is
// dropped at its swap: the copy keeps following the new address.
func TestARefillForTheOldAddressIsDropped(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a := storetest.NewServer(t)
	a.NewCollection("alice", wire.Kempt)
	unsigned := func(context.Context, *http.Request, string) error { return nil }
	remote, err := billet.OpenCollection(billet.Machine(a.URL, unsigned, nil), "alice", wire.Kempt, billet.StoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cp, err := OpenCollection(ctx, filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, "alice", remote, nil,
		Options{Local: local.Options{Now: storetest.Clock(t).Now}, MinRetry: 20 * time.Millisecond, MaxRetry: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cp.Close() }()
	if err := cp.Fill(ctx, nil); err != nil {
		t.Fatal(err)
	}
	fresh, err := cp.fresh() // for a
	if err != nil {
		t.Fatal(err)
	}
	const moved = "https://billet-b.example.com"
	cp.mu.RLock()
	f, _, err := cp.cur.Follow(ctx)
	if err == nil {
		f.Address = moved
		err = cp.cur.SetFollow(ctx, f)
	}
	cp.mu.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	cp.state.Lock()
	cp.follow.Address = moved
	cp.state.Unlock()
	if _, err := cp.swap(fresh); err == nil {
		t.Fatal("a refill for the old address was swapped in")
	}
	_ = fresh.Close()
	cp.mu.RLock()
	f, _, err = cp.cur.Follow(ctx)
	cp.mu.RUnlock()
	if err != nil || f.Address != moved {
		t.Fatalf("the copy follows %q, %v; want %s", f.Address, err, moved)
	}
}
