package localcopy_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/localcopy"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// delay is billet's round trip over the internet, as the copy's tests see
// it.
const delay = 50 * time.Millisecond

func unsigned(context.Context, *http.Request, string) error { return nil }

// fast retries quickly, so a test that cuts billet off doesn't wait a
// second for each try.
var fast = billet.StoreOptions{MinBackoff: 20 * time.Millisecond, MaxBackoff: 200 * time.Millisecond, PongTimeout: time.Second}

// remote is the tool's store in workspace ws on srv, opened directly.
func remote(t *testing.T, srv *storetest.Server) *billet.Store {
	t.Helper()
	return remoteThrough(t, srv, nil)
}

// remoteThrough is remote with its calls through client.
func remoteThrough(t *testing.T, srv *storetest.Server, client *http.Client) *billet.Store {
	t.Helper()
	st, err := billet.Open(billet.Machine(srv.URL, unsigned, client), "ws", wire.Diazo, fast)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// reopen opens the copy at path, following ws on srv, without waiting for
// it to fill.
func reopen(t *testing.T, srv *storetest.Server, path string) *localcopy.Store {
	t.Helper()
	return reopenThrough(t, srv, path, nil)
}

// reopenThrough is reopen with the copy's calls through client.
func reopenThrough(t *testing.T, srv *storetest.Server, path string, client *http.Client) *localcopy.Store {
	t.Helper()
	st, err := localcopy.Open(context.Background(), path, wire.Diazo, remoteThrough(t, srv, client),
		local.Follow{Address: srv.URL, Workspace: "ws"},
		localcopy.Options{Local: local.Options{Now: storetest.Clock(t).Now}, MinRetry: 20 * time.Millisecond, MaxRetry: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// filled opens a copy at path and waits for it to hold billet's snapshot.
func filled(t *testing.T, srv *storetest.Server, path string) *localcopy.Store {
	t.Helper()
	st := reopen(t, srv, path)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := st.Fill(ctx, nil); err != nil {
		t.Fatalf("Fill: %v", err)
	}
	return st
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) store.Store {
		t.Parallel() // each subtest has its own slow server
		srv := storetest.NewServer(t, storetest.Delay(delay))
		return filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	})
}

func key(sk string) wire.Key { return wire.Key{PK: "p", SK: sk} }

// listed is the put of sk with data, in the list every item here belongs in.
func listed(sk, data string) *wire.Item {
	return &wire.Item{Key: key(sk), Index1: &wire.Key{PK: "list", SK: sk}, Data: json.RawMessage(data)}
}

// wantListed checks that the list shows sk with data: a tool draws its page
// from such lists, so an item missing there is gone to the person.
func wantListed(t *testing.T, st store.Store, sk, data string) {
	t.Helper()
	r, err := st.Query(context.Background(), wire.QueryRequest{Index: wire.Index1, PK: "list"})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range r.Items {
		if it.SK == sk && string(it.Data) == data {
			return
		}
	}
	t.Fatalf("%s with %s isn't in the list it belongs in: %+v", sk, data, r.Items)
}

func put(t *testing.T, st store.Store, sk, data string) int64 {
	t.Helper()
	seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: listed(sk, data)}}})
	if err != nil {
		t.Fatalf("write %s: %v", sk, err)
	}
	return seq
}

// wantCalls checks billet got exactly want since the last reset.
func wantCalls(t *testing.T, srv *storetest.Server, what string, want map[wire.StateOp]int) {
	t.Helper()
	if got := srv.Calls(); !maps.Equal(got, want) {
		t.Fatalf("%s made calls %v, want %v", what, got, want)
	}
}

// The calls billet gets on the hot paths: none for any read, none before a
// restarted copy answers its first read, one for a write, two for a
// printed file (its put, and the follower's fetch of its bytes).
func TestTheCallBudget(t *testing.T) {
	// Slow enough that a busy device's own work never takes as long as a call.
	const delay = 500 * time.Millisecond
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	ctx := context.Background()

	srv.ResetCalls()
	put(t, st, "a", `1`)
	wantCalls(t, srv, "a write", map[wire.StateOp]int{wire.OpWrite: 1})

	srv.ResetCalls()
	ptr, err := st.PutFile(ctx, "plans/a.md", []byte("# a"))
	if err != nil {
		t.Fatal(err)
	}
	wantCalls(t, srv, "a printed file", map[wire.StateOp]int{wire.OpFilePut: 1, wire.OpFileCommit: 1, wire.OpFileGet: 1})

	srv.ResetCalls()
	if it, err := st.Get(ctx, key("a")); err != nil || string(it.Data) != "1" {
		t.Fatalf("Get = %+v, %v", it, err)
	}
	if r, err := st.Query(ctx, wire.QueryRequest{PK: "p"}); err != nil || len(r.Items) != 1 {
		t.Fatalf("Query = %+v, %v", r, err)
	}
	if b, it, err := st.GetFile(ctx, "plans/a.md"); err != nil || string(b) != "# a" || it.Seq != ptr.Seq {
		t.Fatalf("GetFile = %q, %+v, %v", b, it, err)
	}
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if snap := <-f.C(); !snap.Snapshot || len(snap.Changes) != 2 {
		t.Fatalf("the copy's snapshot = %+v", snap)
	}
	_ = f.Close()
	wantCalls(t, srv, "reads", map[wire.StateOp]int{})

	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	srv.ResetCalls()
	start := time.Now()
	again := reopen(t, srv, path)
	it, err := again.Get(ctx, key("a"))
	took := time.Since(start)
	if err != nil || string(it.Data) != "1" {
		t.Fatalf("the restarted copy's first read = %+v, %v", it, err)
	}
	if took >= delay {
		t.Errorf("the restarted copy took %s to answer its first read, a call's worth", took)
	}
	if c := srv.Calls(); c[wire.OpGet]+c[wire.OpQuery]+c[wire.OpFileGet] != 0 {
		t.Errorf("the restarted copy's first read made calls %v", c)
	}
}

// A write returns with its change already in the copy, and a tool's feed
// on the copy hands on each write in order.
func TestAWriteIsInTheCopyWhenItReturns(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	<-f.C() // the empty snapshot
	var seqs []int64
	for i := range 3 {
		sk := fmt.Sprint("k", i)
		seq := put(t, st, sk, fmt.Sprint(i))
		if it, err := st.Get(ctx, key(sk)); err != nil || it.Seq != seq {
			t.Fatalf("%s straight after its write = %+v, %v; want it at %d", sk, it, err, seq)
		}
		seqs = append(seqs, seq)
	}
	for i, want := range seqs {
		b := <-f.C()
		if b.Seq != want || len(b.Changes) != 1 || b.Changes[0].Item.SK != fmt.Sprint("k", i) {
			t.Fatalf("feed batch %d = %+v, want k%d at %d", i, b, i, want)
		}
	}
}

// wait polls cond until it holds, or fails after five seconds.
func wait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("still waiting for %s", what)
		}
	}
}

// A copy opened again catches up from its saved cursor with the writes
// made while it was closed.
func TestARestartCatchesUpFromTheCursor(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	put(t, st, "a", `1`)
	_ = st.Close()
	other := remote(t, srv)
	put(t, other, "a", `2`)
	put(t, other, "b", `3`)
	before := srv.Snapshots()

	st = reopen(t, srv, path)
	wait(t, "the copy to catch up", func() bool {
		it, err := st.Get(context.Background(), key("b"))
		return err == nil && string(it.Data) == "3"
	})
	if it, err := st.Get(context.Background(), key("a")); err != nil || string(it.Data) != "2" {
		t.Fatalf("a = %+v, %v; want billet's 2", it, err)
	}
	if n := srv.Snapshots(); n != before {
		t.Fatalf("the restart read %d snapshots, want none: it goes on from its cursor", n-before)
	}
}

// Offline, reads still answer from the copy, a printed file's bytes too,
// and a write says billet is unreachable.
func TestOfflineReadsAnswerAndWritesAreUnavailable(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	put(t, st, "a", `1`)
	if _, err := st.PutFile(context.Background(), "spec.md", []byte("spec")); err != nil {
		t.Fatal(err)
	}
	srv.Offline(true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if it, err := st.Get(ctx, key("a")); err != nil || string(it.Data) != "1" {
		t.Fatalf("offline Get = %+v, %v", it, err)
	}
	if b, _, err := st.GetFile(ctx, "spec.md"); err != nil || string(b) != "spec" {
		t.Fatalf("offline GetFile = %q, %v", b, err)
	}
	if _, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("b"), Data: json.RawMessage(`2`)}}}}); !errors.Is(err, store.ErrUnavailable) {
		t.Fatalf("offline Write: %v, want ErrUnavailable", err)
	}
	if _, err := st.PutFile(ctx, "b.md", []byte("b")); !errors.Is(err, store.ErrUnavailable) {
		t.Fatalf("offline PutFile: %v, want ErrUnavailable", err)
	}
	// Back online, the follower catches up and writes go through.
	srv.Offline(false)
	put(t, st, "c", `3`)
}

// A copy too far behind for billet to catch up is filled again beside the
// old one and swapped in: reads answer from the old copy until then, an
// item deleted meanwhile is gone after, and a tool's feed is told to read
// everything again.
func TestAReloadRefillsTheCopy(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	put(t, st, "a", `1`)
	put(t, st, "b", `2`)
	_ = st.Close()
	other := remote(t, srv)
	b, err := other.Get(context.Background(), key("b"))
	if err != nil {
		t.Fatal(err)
	}
	cursor := b.Seq // billet's, where the copy follows from
	if _, err := other.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "p", SK: "b"}}}}); err != nil {
		t.Fatal(err)
	}
	put(t, other, "c", `3`)
	srv.OnChanges(func(after int64) error {
		if after == cursor {
			return &wire.Error{Code: wire.CodeReload, From: cursor + 2, Message: "too far behind"}
		}
		return nil
	})

	st = reopen(t, srv, path)
	ctx := context.Background()
	if _, err := st.Get(ctx, key("b")); err != nil {
		t.Fatalf("before the swap b = %v; want the old copy's", err)
	}
	a, err := st.Get(ctx, key("a"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	wait(t, "the refilled copy", func() bool {
		if _, err := st.Get(ctx, key("a")); err != nil {
			t.Fatalf("a read during the refill: %v", err)
		}
		_, err := st.Get(ctx, key("b"))
		return errors.Is(err, store.ErrNotFound)
	})
	if it, err := st.Get(ctx, key("c")); err != nil || string(it.Data) != "3" {
		t.Fatalf("c after the refill = %+v, %v", it, err)
	}
	if it, err := st.Get(ctx, key("a")); err != nil || it.Seq <= a.Seq {
		t.Fatalf("a after the refill = %+v, %v; want it past the old copy's %d: the fresh copy numbers on", it, err, a.Seq)
	}
	for range f.C() {
	}
	if !errors.Is(f.Err(), store.ErrReload) {
		t.Fatalf("a feed from before the swap ended with %v, want ErrReload", f.Err())
	}
	if m, _ := filepath.Glob(path + ".refill*"); len(m) != 0 {
		t.Fatalf("left beside the copy: %v", m)
	}
}

// Close ends the follower and every feed: no socket is left open on
// billet, a feed's channel closes, and the copy opens no new feed.
func TestCloseLeavesNoFollowerOrFeed(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx := context.Background()
	feeds := make([]store.Feed, 2)
	for i := range feeds {
		f, err := st.Changes(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}
		feeds[i] = f
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	for i, f := range feeds {
		for range f.C() {
		}
		if f.Err() != nil {
			t.Errorf("feed %d ended with %v, want nil after Close", i, f.Err())
		}
	}
	if _, err := st.Changes(ctx, 0); err == nil {
		t.Error("Changes after Close opened a feed")
	}
	wait(t, "the follower's socket to close", func() bool { return srv.Sockets() == 0 })
}

// wantLateEcho checks err is the copy's late-echo error for the write
// billet took at bseq: billet's sequence on a *store.LateEcho, still
// ErrUnavailable, with sequence 0 returned.
func wantLateEcho(t *testing.T, seq int64, err error, bseq int64) {
	t.Helper()
	var late *store.LateEcho
	if !errors.As(err, &late) || late.Billet != bseq {
		t.Fatalf("Write = %d, %v; want a *store.LateEcho at billet's %d", seq, err, bseq)
	}
	if !errors.Is(err, store.ErrUnavailable) || seq != 0 {
		t.Fatalf("Write = %d, %v; want 0 and ErrUnavailable", seq, err)
	}
	if want := fmt.Sprintf("billet wrote it at %d, but ", bseq); !strings.Contains(err.Error(), want) {
		t.Fatalf("Write's error %q doesn't say %q", err, want)
	}
}

// billetSeq is the sequence billet holds sk at, once it holds it.
func billetSeq(t *testing.T, srv *storetest.Server, sk string) int64 {
	t.Helper()
	var it wire.Item
	wait(t, "billet's copy of "+sk, func() bool {
		var err error
		it, err = remote(t, srv).Get(context.Background(), key(sk))
		return err == nil
	})
	return it.Seq
}

// A Write billet took whose echo doesn't reach the copy before ctx ends,
// or before the store closes, says billet's sequence as a *store.LateEcho.
func TestALateEchoSaysBilletsSequence(t *testing.T) {
	t.Run("ctx ends", func(t *testing.T) {
		srv := storetest.NewServer(t, storetest.Delay(delay))
		st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
		defer blind(srv)()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		seq, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("a"), Data: json.RawMessage(`1`)}}}})
		wantLateEcho(t, seq, err, billetSeq(t, srv, "a"))
	})
	t.Run("store closes", func(t *testing.T) {
		srv := storetest.NewServer(t, storetest.Delay(delay))
		st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
		defer blind(srv)()
		type answer struct {
			seq int64
			err error
		}
		got := make(chan answer, 1)
		go func() {
			seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("a"), Data: json.RawMessage(`1`)}}}})
			got <- answer{seq, err}
		}()
		bseq := billetSeq(t, srv, "a")
		time.Sleep(2 * delay) // billet's answer reaches the copy
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
		a := <-got
		wantLateEcho(t, a.seq, a.err, bseq)
	})
}
