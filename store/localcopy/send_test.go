package localcopy_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/localcopy"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// send makes a change of one put of sk with the copy, conditioned on c.
func send(t *testing.T, st store.Store, sk, data string, c *wire.Condition) store.Pending {
	t.Helper()
	p, err := st.Send(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key(sk), Data: json.RawMessage(data)}, If: c}}})
	if err != nil {
		t.Fatalf("Send %s: %v", sk, err)
	}
	return p
}

// wantShows checks every read of the copy shows sk with data at seq.
func wantShows(t *testing.T, st *localcopy.Store, sk, data string, seq int64) {
	t.Helper()
	ctx := context.Background()
	if it, err := st.Get(ctx, key(sk)); err != nil || it.Seq != seq || string(it.Data) != data {
		t.Fatalf("Get %s = %+v, %v; want %s at %d", sk, it, err, data, seq)
	}
	r, err := st.Query(ctx, wire.QueryRequest{PK: "p", Prefix: sk})
	if err != nil || len(r.Items) != 1 || r.Items[0].Seq != seq || string(r.Items[0].Data) != data {
		t.Fatalf("Query %s = %+v, %v; want %s at %d", sk, r, err, data, seq)
	}
	found := false
	if err := st.Each(ctx, func(it wire.Item) error {
		if it.SK == sk {
			found = it.Seq == seq && string(it.Data) == data
		}
		return nil
	}); err != nil || !found {
		t.Fatalf("Each didn't show %s at %d (%v)", sk, seq, err)
	}
}

func wantWaiting(t *testing.T, st store.Store, n int) {
	t.Helper()
	w, err := st.Waiting(context.Background())
	if err != nil || w.Changes != n || (n > 0) == w.Oldest.IsZero() {
		t.Fatalf("Waiting = %+v, %v; want %d", w, err, n)
	}
}

// A Send returns at once while billet is out of reach, and every read and
// a feed from before it show the change at the sequence it answered.
func TestASendAnswersWhileBilletIsOutOfReach(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	<-f.C() // the empty snapshot
	srv.Offline(true)
	start := time.Now()
	p := send(t, st, "a", `1`, &wire.Condition{Absent: true})
	if took := time.Since(start); took >= delay {
		t.Errorf("Send took %s, a call's worth", took)
	}
	if p.Ref == "" || p.Seq == 0 {
		t.Fatalf("Pending = %+v, want a change and its sequence", p)
	}
	wantShows(t, st, "a", `1`, p.Seq)
	if b := <-f.C(); b.Seq != p.Seq || len(b.Changes) != 1 || b.Changes[0].Item.SK != "a" {
		t.Fatalf("feed gave %+v, want a at %d", b, p.Seq)
	}
	wantWaiting(t, st, 1)
	// Its conditions are the copy's: a second put if absent is refused.
	if _, err := st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("a"), Data: json.RawMessage(`2`)}, If: &wire.Condition{Absent: true}}}}); !errors.Is(err, store.ErrConditionFailed) {
		t.Fatalf("a second Send if absent: %v, want ErrConditionFailed", err)
	}
	// Deletes alone, and a file's bytes, don't go through Send.
	if _, err := st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "p", SK: "a"}}}}); !errors.Is(err, store.ErrBadRequest) {
		t.Fatalf("a Send of a delete alone: %v, want ErrBadRequest", err)
	}
	ptr, _ := json.Marshal(wire.FilePointer{Path: "a.md", Hash: "h", Size: 1})
	if _, err := st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.FileKey("a.md"), Data: ptr}}}}); !errors.Is(err, store.ErrBadRequest) {
		t.Fatalf("a Send of a new file's pointer: %v, want ErrBadRequest", err)
	}
	wantWaiting(t, st, 1)
}

// A waiting change outlives a restart: the copy opened again, still out
// of reach, shows it and still has it waiting.
func TestAWaitingChangeOutlivesARestart(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	srv.Offline(true)
	p := send(t, st, "a", `1`, nil)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st = reopen(t, srv, path)
	wantShows(t, st, "a", `1`, p.Seq)
	wantWaiting(t, st, 1)
}

// A copy filled again from billet's snapshot keeps the changes that wait.
func TestARefillKeepsAWaitingChange(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	put(t, st, "a", `1`)
	put(t, st, "b", `2`)
	srv.Offline(true)
	send(t, st, "w", `"waits"`, nil)
	_ = st.Close()
	srv.Offline(false)
	other := remote(t, srv)
	b, err := other.Get(context.Background(), key("b"))
	if err != nil {
		t.Fatal(err)
	}
	cursor := b.Seq
	if _, err := other.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "p", SK: "b"}}}}); err != nil {
		t.Fatal(err)
	}
	srv.OnChanges(func(after int64) error {
		if after == cursor {
			return &wire.Error{Code: wire.CodeReload, From: cursor + 1, Message: "too far behind"}
		}
		return nil
	})

	st = reopen(t, srv, path)
	ctx := context.Background()
	wait(t, "the refilled copy", func() bool {
		_, err := st.Get(ctx, key("b"))
		return errors.Is(err, store.ErrNotFound)
	})
	if it, err := st.Get(ctx, key("w")); err != nil || string(it.Data) != `"waits"` {
		t.Fatalf("the waiting change after the refill = %+v, %v; want it shown", it, err)
	}
}
