package billet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// fast is the options a test's feed runs on: reconnects in milliseconds.
var fast = StoreOptions{MinBackoff: 5 * time.Millisecond, MaxBackoff: 20 * time.Millisecond}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) store.Store {
		return openOn(t, storetest.NewServer(t).URL, "ws", fast)
	})
}

func putN(t *testing.T, st store.Store, from, n int) {
	t.Helper()
	for i := from; i < from+n; i++ {
		k := fmt.Sprintf("k%03d", i)
		if _, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{
			{Put: &wire.Item{Key: wire.Key{PK: "p", SK: k}, Data: json.RawMessage(`"` + k + `"`)}},
		}}); err != nil {
			t.Fatal(err)
		}
	}
}

// next reads one batch, failing after 10 seconds or on a closed feed.
func next(t *testing.T, f store.Feed) wire.Batch {
	t.Helper()
	select {
	case b, ok := <-f.C():
		if !ok {
			t.Fatalf("feed closed: %v", f.Err())
		}
		return b
	case <-time.After(10 * time.Second):
		t.Fatal("no batch in 10s")
	}
	return wire.Batch{}
}

// wantSeqs reads batches from..to and fails on a gap, a repeat or an extra.
func wantSeqs(t *testing.T, f store.Feed, from, to int64) {
	t.Helper()
	for want := from; want <= to; want++ {
		if b := next(t, f); b.Seq != want {
			t.Fatalf("batch seq %d, want %d (a gap or a repeat)", b.Seq, want)
		}
	}
	select {
	case b, ok := <-f.C():
		if ok {
			t.Fatalf("an extra batch, seq %d", b.Seq)
		}
	case <-time.After(100 * time.Millisecond):
	}
}

func openFeed(t *testing.T, st store.Store, after int64) store.Feed {
	t.Helper()
	f, err := st.Changes(context.Background(), after)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestAFeedDroppedBetweenBatchesMissesAndRepeatsNothing(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	putN(t, st, 0, 3)
	f := openFeed(t, st, 1)
	wantSeqs(t, f, 2, 3)
	putN(t, st, 3, 2)
	wantSeqs(t, f, 4, 5)
	if n := srv.DropSockets(); n != 1 {
		t.Fatalf("dropped %d sockets, want 1", n)
	}
	putN(t, st, 5, 3) // while it reconnects: some by the catch-up, some pushed
	wantSeqs(t, f, 6, 8)
	putN(t, st, 8, 1)
	wantSeqs(t, f, 9, 9)
	if got := srv.Tickets(); got < 2 {
		t.Fatalf("%d tickets, want one per connect (2 or more)", got)
	}
}

func TestAFeedDroppedInsideTheCatchUpMissesAndRepeatsNothing(t *testing.T) {
	srv := storetest.NewServer(t)
	srv.PageBatches(2)
	st := openOn(t, srv.URL, "ws", fast)
	putN(t, st, 0, 9)
	var pages atomic.Int32
	srv.OnChanges(func(after int64) error {
		switch pages.Add(1) {
		case 2: // the socket drops between two pages of the catch-up
			srv.DropSockets()
		case 4: // and a page fails outright
			srv.DropSockets()
			return errors.New("lost")
		}
		return nil
	})
	f := openFeed(t, st, 0)
	wantSeqs(t, f, 1, 9)
	putN(t, st, 9, 1)
	wantSeqs(t, f, 10, 10)
}

// A write that lands after the socket opened and before the catch-up read is
// both read and pushed: it is handed on once.
func TestAWriteDuringTheCatchUpComesOnce(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	putN(t, st, 0, 2)
	var calls atomic.Int32
	srv.OnChanges(func(int64) error {
		if calls.Add(1) <= 2 {
			putN(t, st, 10+int(calls.Load()), 1)
		}
		return nil
	})
	f := openFeed(t, st, 0)
	wantSeqs(t, f, 1, 3)
	srv.DropSockets() // the reconnect's catch-up gets one more
	wantSeqs(t, f, 4, 4)
}

func TestAKeyOnlyChangeIsFilledWithAGet(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	f := openFeed(t, st, 0)
	big := json.RawMessage(`"` + strings.Repeat("x", wire.PushInlineMax) + `"`)
	seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{
		{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "big"}, Data: big}},
		{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "small"}, Data: json.RawMessage(`1`)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	b := next(t, f)
	if b.Seq != seq || len(b.Changes) != 2 {
		t.Fatalf("batch %+v, want seq %d with 2 changes", b.Seq, seq)
	}
	for _, c := range b.Changes {
		if c.KeyOnly || c.Item.Seq != seq || (c.Item.SK == "big" && len(c.Item.Data) != len(big)) {
			t.Fatalf("change %s: key-only %v, seq %d, %d bytes", c.Item.SK, c.KeyOnly, c.Item.Seq, len(c.Item.Data))
		}
	}
	if srv.KeyOnlyPushed() != 1 {
		t.Fatalf("the server pushed %d key-only changes, want 1", srv.KeyOnlyPushed())
	}
}

func wantReload(t *testing.T, f store.Feed) {
	t.Helper()
	select {
	case _, ok := <-f.C():
		if ok {
			t.Fatal("a batch, want the feed to end")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the feed did not end")
	}
	if !errors.Is(f.Err(), store.ErrReload) {
		t.Fatalf("Err = %v, want ErrReload", f.Err())
	}
}

func TestAReloadFromTheChangesRouteEndsTheFeed(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	putN(t, st, 0, 1)
	f := openFeed(t, st, 1)
	srv.OnChanges(func(int64) error { return &wire.Error{Code: wire.CodeReload, From: 7} })
	srv.DropSockets()
	wantReload(t, f)
}

func TestAReloadPushEndsTheFeed(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	f := openFeed(t, st, 0)
	srv.Push(wire.Push{Type: wire.PushReload, Error: &wire.Error{Code: wire.CodeReload, From: 3}})
	wantReload(t, f)
}

func TestAFeedPingsAndRetriesAFailedConnect(t *testing.T) {
	srv := storetest.NewServer(t)
	opts := fast
	opts.Ping = 10 * time.Millisecond
	st := openOn(t, srv.URL, "ws", opts)
	f := openFeed(t, st, 0)
	deadline := time.Now().Add(5 * time.Second)
	for srv.Pings() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if srv.Pings() < 3 {
		t.Fatalf("%d pings, want 3 or more", srv.Pings())
	}
	var refused atomic.Int32
	srv.OnTicket(func() error {
		if refused.Add(1) <= 3 {
			return &wire.Error{Code: wire.CodeBusy}
		}
		return nil
	})
	srv.DropSockets()
	putN(t, st, 0, 1)
	wantSeqs(t, f, 1, 1)
	if refused.Load() < 4 {
		t.Fatalf("%d ticket asks, want 3 refused then one granted", refused.Load())
	}
}

func TestClosingTheStoreEndsItsFeeds(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	f := openFeed(t, st, 0)
	_ = st.Close()
	select {
	case _, ok := <-f.C():
		if ok {
			t.Fatal("a batch from a closed store")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the feed outlived its store")
	}
}
