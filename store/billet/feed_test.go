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
		srv := storetest.NewServer(t)
		srv.SnapshotItems(2) // every snapshot of more than two items is paged
		return openOn(t, srv.URL, "ws", fast)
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

// openLive opens a feed from cursor 0 on an empty store and reads its empty
// snapshot, so the feed is past it and on to the socket.
func openLive(t *testing.T, st store.Store) store.Feed {
	t.Helper()
	f := openFeed(t, st, 0)
	if b := next(t, f); !b.Snapshot || len(b.Changes) != 0 {
		t.Fatalf("first batch %+v, want an empty snapshot", b)
	}
	return f
}

// A snapshot whose connection is cut at its second page starts again from
// the first: the tool gets it once, whole, and a write made during it
// arrives in it or after it.
func TestASnapshotCutMidwayStartsAgainFromTheFirstPage(t *testing.T) {
	srv := storetest.NewServer(t)
	srv.SnapshotItems(2)
	st := openOn(t, srv.URL, "ws", fast)
	putN(t, st, 0, 5)
	var calls atomic.Int32
	srv.OnChanges(func(after int64) error {
		if after == 0 && calls.Add(1) == 2 {
			putN(t, st, 5, 1) // a write during the snapshot
		}
		return nil
	})
	srv.DropAtSnapshotPage(2)
	f := openFeed(t, st, 0)
	snap := next(t, f)
	if !snap.Snapshot || len(snap.Changes) < 5 {
		t.Fatalf("first batch %d (snapshot %v) holds %d items, want the snapshot of 5 or 6", snap.Seq, snap.Snapshot, len(snap.Changes))
	}
	seen := map[string]bool{}
	for _, c := range snap.Changes {
		if seen[c.Item.SK] {
			t.Fatalf("snapshot holds %s twice", c.Item.SK)
		}
		seen[c.Item.SK] = true
	}
	for cursor := snap.Seq; cursor < 6; {
		b := next(t, f)
		if b.Snapshot || b.Seq <= cursor {
			t.Fatalf("batch %d (snapshot %v) after %d", b.Seq, b.Snapshot, cursor)
		}
		cursor = b.Seq
		for _, c := range b.Changes {
			seen[c.Item.SK] = true
		}
	}
	if !seen["k005"] {
		t.Fatal("the write made during the snapshot never arrived")
	}
	if n := srv.Snapshots(); n != 2 {
		t.Fatalf("%d snapshots begun, want 2: the cut one started again from its first page", n)
	}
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
	f := openFeed(t, st, 1)
	wantSeqs(t, f, 2, 9)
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
	f := openFeed(t, st, 1)
	wantSeqs(t, f, 2, 3)
	srv.DropSockets() // the reconnect's catch-up gets one more
	wantSeqs(t, f, 4, 4)
}

func TestAKeyOnlyChangeIsFilledWithAGet(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	f := openLive(t, st)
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
	f := openLive(t, st)
	srv.Push(wire.Push{Type: wire.PushReload, Error: &wire.Error{Code: wire.CodeReload, From: 3}})
	wantReload(t, f)
}

func TestAFeedPingsAndRetriesAFailedConnect(t *testing.T) {
	srv := storetest.NewServer(t)
	opts := fast
	opts.Ping = 10 * time.Millisecond
	st := openOn(t, srv.URL, "ws", opts)
	f := openLive(t, st)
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
	f := openLive(t, st)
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

// A push that arrives ahead of one before it (seq 4 before 3) is caught up
// through the changes route first: 3 and 4 come once each, in order.
func TestAnOutOfOrderPushIsCaughtUpNotLost(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	putN(t, st, 0, 2)
	f := openFeed(t, st, 2)
	srv.HoldPushes()
	putN(t, st, 2, 2)
	srv.ReleasePushes(true)
	wantSeqs(t, f, 3, 4)
}

// bigWrite writes p/big (key-only when pushed) and p/small in one write.
func bigWrite(t *testing.T, st store.Store) int64 {
	t.Helper()
	big := json.RawMessage(`"` + strings.Repeat("x", wire.PushInlineMax) + `"`)
	seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{
		{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "big"}, Data: big}},
		{Put: &wire.Item{Key: wire.Key{PK: "p", SK: "small"}, Data: json.RawMessage(`1`)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return seq
}

// A key-only change whose get finds nothing is dropped from its batch: a
// later batch carries the delete. No change reaches the tool key-only.
func TestAKeyOnlyChangeWhoseItemIsGoneIsDropped(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	f := openLive(t, st)
	srv.OnGet(func(r *wire.GetResponse) { r.Item = nil })
	seq := bigWrite(t, st)
	b := next(t, f)
	if b.Seq != seq || len(b.Changes) != 1 || b.Changes[0].Item.SK != "small" || b.Changes[0].KeyOnly {
		t.Fatalf("batch %d = %+v, want only p/small", b.Seq, b.Changes)
	}
}

// A get that returns an item older than its change starts the session over
// from the cursor; the batch then comes once, whole, from the changes route.
func TestAKeyOnlyChangeFilledWithAnOlderItemStartsOver(t *testing.T) {
	srv := storetest.NewServer(t)
	st := openOn(t, srv.URL, "ws", fast)
	f := openLive(t, st)
	var stale atomic.Bool
	stale.Store(true)
	srv.OnGet(func(r *wire.GetResponse) {
		if r.Item != nil && stale.Swap(false) {
			r.Item.Seq--
			r.Item.Data = json.RawMessage(`"old"`)
		}
	})
	seq := bigWrite(t, st)
	wantSeqs(t, f, seq, seq)
	if srv.Tickets() < 2 {
		t.Fatalf("%d tickets: the session did not start over", srv.Tickets())
	}
}

// A socket whose pings go unanswered is closed and opened again.
func TestAHalfOpenSocketIsReplaced(t *testing.T) {
	srv := storetest.NewServer(t)
	opts := fast
	opts.Ping, opts.PongTimeout = 10*time.Millisecond, 30*time.Millisecond
	st := openOn(t, srv.URL, "ws", opts)
	f := openLive(t, st)
	srv.AnswerPings(false)
	deadline := time.Now().Add(5 * time.Second)
	for srv.Tickets() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if srv.Tickets() < 3 {
		t.Fatalf("%d tickets: a silent socket was kept", srv.Tickets())
	}
	srv.AnswerPings(true)
	putN(t, st, 0, 1)
	wantSeqs(t, f, 1, 1)
}

// wantEnd reads until the feed ends and returns Err.
func wantEnd(t *testing.T, f store.Feed) error {
	t.Helper()
	for {
		select {
		case _, ok := <-f.C():
			if !ok {
				return f.Err()
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the feed did not end")
		}
	}
}

// On a reconnect, a 404 or 403 from the ticket or changes route ends the
// feed with that refusal; a 5xx is retried.
func TestWhichRefusalsEndTheFeed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ticket bool
		err    error
		want   error
	}{
		{"ticket 404", true, &wire.Error{Code: wire.CodeNotFound, Message: "no grant"}, store.ErrNotFound},
		{"changes 403", false, &wire.Error{Code: wire.CodeForbidden, Message: "another workspace"}, &wire.Error{Code: wire.CodeForbidden}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := storetest.NewServer(t)
			st := openOn(t, srv.URL, "ws", fast)
			f := openLive(t, st)
			if tc.ticket {
				srv.OnTicket(func() error { return tc.err })
			} else {
				srv.OnChanges(func(int64) error { return tc.err })
			}
			srv.DropSockets()
			if err := wantEnd(t, f); !errors.Is(err, tc.want) {
				t.Fatalf("Err = %v, want %v", err, tc.want)
			}
		})
	}
	t.Run("5xx retried", func(t *testing.T) {
		srv := storetest.NewServer(t)
		st := openOn(t, srv.URL, "ws", fast)
		f := openLive(t, st)
		var n atomic.Int32
		srv.OnChanges(func(int64) error {
			if n.Add(1) <= 3 {
				return errors.New("a 500")
			}
			return nil
		})
		srv.DropSockets()
		putN(t, st, 0, 1)
		wantSeqs(t, f, 1, 1)
	})
}

// A person whose sign-in ends mid-feed: the reconnect ends the feed with
// ErrSignIn rather than retrying forever.
func TestAnEndedSignInEndsTheFeed(t *testing.T) {
	srv := storetest.NewServer(t)
	a, fc := withFake(t)
	fc.refuse = true
	a.RefreshBefore = 50 * time.Millisecond
	signedInTo(t, a, srv.URL, time.Now().Add(400*time.Millisecond))
	c, err := a.Person(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	st, err := Open(c, "ws", wire.Diazo, fast)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	f := openLive(t, st)
	time.Sleep(400 * time.Millisecond)
	srv.DropSockets()
	if err := wantEnd(t, f); !errors.Is(err, ErrSignIn) {
		t.Fatalf("Err = %v, want ErrSignIn", err)
	}
}
