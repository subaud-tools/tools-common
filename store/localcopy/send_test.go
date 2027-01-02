package localcopy_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/localcopy"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// send makes a change of one put of sk with the copy, conditioned on c.
func send(t *testing.T, st store.Store, sk, data string, c *wire.Condition) store.Pending {
	t.Helper()
	p, err := st.Send(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: listed(sk, data), If: c}}})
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
	// A file's bytes don't go through Send.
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

// unsent is a network that carries every call but the sender's, until on.
type unsent struct{ on atomic.Bool }

func (u *unsent) RoundTrip(r *http.Request) (*http.Response, error) {
	op := wire.StateOp(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
	if !u.on.Load() && (op == wire.OpWrite || strings.HasSuffix(r.URL.Path, "/"+string(wire.OpFilePut))) {
		return nil, errors.New("no network")
	}
	return http.DefaultTransport.RoundTrip(r)
}

// A copy filled again from billet's snapshot keeps the changes that wait, a
// file with its bytes too, and sends them on.
func TestARefillKeepsAWaitingChange(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	put(t, st, "a", `1`)
	put(t, st, "b", `2`)
	srv.Offline(true)
	send(t, st, "w", `"waits"`, nil)
	sendFile(t, st, "shots/w.png", "png")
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

	var net unsent // nothing that waits goes before the copy is filled again
	st = reopenThrough(t, srv, path, &http.Client{Transport: &net})
	ctx := context.Background()
	wait(t, "the refilled copy", func() bool {
		_, err := st.Get(ctx, key("b"))
		return errors.Is(err, store.ErrNotFound)
	})
	if it, err := st.Get(ctx, key("w")); err != nil || string(it.Data) != `"waits"` {
		t.Fatalf("the waiting change after the refill = %+v, %v; want it shown", it, err)
	}
	wantFile(t, st, "shots/w.png", "png", 0)
	wantWaiting(t, st, 2)
	net.on.Store(true)
	online(t, srv, st, "w", `"waits"`)
	inBillet(t, srv, st, "shots/w.png", "png")
}

// online waits until billet holds sk with data, and the copy has nothing
// waiting.
func online(t *testing.T, srv *storetest.Server, st store.Store, sk, data string) {
	t.Helper()
	direct := remote(t, srv)
	wait(t, sk+" in billet", func() bool {
		it, err := direct.Get(context.Background(), key(sk))
		return err == nil && string(it.Data) == data
	})
	wait(t, "nothing waiting", func() bool {
		w, err := st.Waiting(context.Background())
		return err == nil && w.Changes == 0
	})
}

// quiet fails if f hands on a batch within a moment.
func quiet(t *testing.T, f store.Feed) {
	t.Helper()
	select {
	case b := <-f.C():
		t.Fatalf("the feed gave %+v, want nothing more", b)
	case <-time.After(300 * time.Millisecond):
	}
}

// Back in reach, a waiting change goes to billet, and its echo changes
// nothing a tool sees: the item reads at the same sequence, and a feed
// carried one batch for it.
func TestAWaitingChangeReachesBillet(t *testing.T) {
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
	srv.Offline(true)
	p := send(t, st, "a", `1`, &wire.Condition{Absent: true})
	if b := <-f.C(); b.Seq != p.Seq {
		t.Fatalf("feed gave %+v, want a at %d", b, p.Seq)
	}
	srv.Offline(false)
	online(t, srv, st, "a", `1`)
	wantShows(t, st, "a", `1`, p.Seq)
	quiet(t, f)
	// Once done, billet's later changes to it land as any change does.
	put(t, remote(t, srv), "a", `9`)
	wait(t, "billet's later change", func() bool {
		it, err := st.Get(ctx, key("a"))
		return err == nil && string(it.Data) == "9"
	})
}

// Two changes made out of reach, the second on the first's item, both
// land in order once billet is back.
func TestAChangeOnAWaitingChangesItemLands(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	srv.Offline(true)
	first := send(t, st, "a", `1`, &wire.Condition{Absent: true})
	second := send(t, st, "a", `2`, &wire.Condition{Seq: first.Seq})
	wantWaiting(t, st, 2)
	srv.Offline(false)
	online(t, srv, st, "a", `2`)
	wantShows(t, st, "a", `2`, second.Seq)
}

// turnedAway answers the sender, until on, as what stands before billet does
// when it takes nothing: a sign-in that ended, a guard, a proxy.
type turnedAway struct {
	on    atomic.Bool
	tries atomic.Int32
}

func (a *turnedAway) RoundTrip(r *http.Request) (*http.Response, error) {
	if a.on.Load() || !strings.HasSuffix(r.URL.Path, "/"+string(wire.OpWrite)) {
		return http.DefaultTransport.RoundTrip(r)
	}
	codes := []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusBadGateway}
	w := httptest.NewRecorder()
	w.WriteHeader(codes[int(a.tries.Add(1)-1)%len(codes)])
	_, _ = w.WriteString("<title>Sign in</title>")
	return w.Result(), nil
}

// Changes kept through a restart reach billet from the reopened copy, in the
// order they were made: one that changes what an earlier one wrote lands, and
// so does one of what billet held before. None is given up while the sign-in
// has ended, and a change that doesn't wait goes after those that do.
func TestAReopenedCopysChangeReachesBillet(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	put(t, st, "c", `"before"`)
	srv.Offline(true)
	send(t, st, "c", `"edited"`, nil)
	first := send(t, st, "a", `1`, &wire.Condition{Absent: true})
	send(t, st, "b", `"other"`, nil)
	p := send(t, st, "a", `2`, &wire.Condition{Seq: first.Seq})
	time.Sleep(100 * time.Millisecond) // the sender tries, and fails
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	var net turnedAway
	st = reopenThrough(t, srv, path, &http.Client{Transport: &net})
	st.OnRefused(func(_ context.Context, r store.Refusal) error {
		t.Errorf("given up as refused, with only the sign-in gone: %+v", r)
		return nil
	})
	wantShows(t, st, "a", `2`, p.Seq)
	wantListed(t, st, "a", `2`)
	wantWaiting(t, st, 4)
	srv.Offline(false)
	wait(t, "each way to be turned away", func() bool { return net.tries.Load() >= 3 })
	wantWaiting(t, st, 4)
	net.on.Store(true)
	put(t, st, "b", `"newest"`) // it doesn't wait, and the older one still does
	online(t, srv, st, "a", `2`)
	online(t, srv, st, "c", `"edited"`)
	wantShows(t, st, "a", `2`, p.Seq)
	direct := remote(t, srv)
	if it, err := direct.Get(context.Background(), key("b")); err != nil || string(it.Data) != `"newest"` {
		t.Fatalf("b in billet = %s, %v; want the newest: an older change landed over it", it.Data, err)
	}
	wantListed(t, direct, "a", `2`)
}

// billet's answer coming before the change's echo ends the same.
func TestAnAnswerBeforeItsEchoEndsTheSame(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	<-f.C()
	srv.Offline(true)
	p := send(t, st, "a", `1`, nil)
	<-f.C()
	// The follower sees nothing of billet's until the answer is in.
	srv.HoldPushes()
	srv.OnChanges(func(int64) error { return &wire.Error{Code: wire.CodeBusy, Message: "held"} })
	srv.Offline(false)
	online(t, srv, st, "a", `1`)
	wantShows(t, st, "a", `1`, p.Seq)
	srv.OnChanges(nil)
	srv.ReleasePushes(false)
	put(t, remote(t, srv), "a", `9`)
	wait(t, "billet's later change", func() bool {
		it, err := st.Get(ctx, key("a"))
		return err == nil && string(it.Data) == "9"
	})
	if b := <-f.C(); len(b.Changes) != 1 || string(b.Changes[0].Item.Data) != "9" {
		t.Fatalf("the feed gave %+v, want only billet's later change", b)
	}
}

// A Write conditioned on a waiting change's item waits for billet's answer
// to it, and succeeds.
func TestAWriteOnAWaitingChangesItemSucceeds(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	srv.Offline(true)
	p := send(t, st, "a", `1`, nil)
	time.AfterFunc(200*time.Millisecond, func() { srv.Offline(false) })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	seq, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("a"), Data: json.RawMessage(`2`)}, If: &wire.Condition{Seq: p.Seq}}}})
	if err != nil {
		t.Fatalf("Write on the waiting change's item: %v", err)
	}
	online(t, srv, st, "a", `2`)
	wantShows(t, st, "a", `2`, seq)
}

// blind keeps billet's changes from the copy until the func it returns,
// while billet still answers calls.
func blind(srv *storetest.Server) func() {
	srv.HoldPushes()
	srv.OnChanges(func(int64) error { return &wire.Error{Code: wire.CodeBusy, Message: "held"} })
	return func() {
		srv.OnChanges(nil)
		srv.ReleasePushes(false)
	}
}

// handed is a refusal handed to the tool, with what the copy showed of k
// as it was handed.
type handed struct {
	r store.Refusal
	k string
}

// A change billet refuses leaves the copy with the change that rested on
// it, and both are handed to the tool in order, once the copy holds
// billet's version that refused them; a change that rested on neither
// lands.
func TestARefusedChangeIsHandedBack(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	held := put(t, st, "k", `1`)
	got := make(chan handed, 4)
	st.OnRefused(func(ctx context.Context, r store.Refusal) error {
		it, _ := st.Get(ctx, key("k"))
		got <- handed{r: r, k: string(it.Data)}
		return nil
	})
	f, err := st.Changes(ctx, held)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	see := blind(srv)
	put(t, remote(t, srv), "k", `9`)
	srv.Offline(true)
	a := send(t, st, "k", `2`, &wire.Condition{Seq: held})
	b := send(t, st, "k", `3`, &wire.Condition{Seq: a.Seq})
	send(t, st, "c", `4`, nil)
	srv.Offline(false)
	wait(t, "nothing waiting", func() bool {
		w, err := st.Waiting(ctx)
		return err == nil && w.Changes == 0
	})
	// Refused, A and B are gone from the copy, but not handed on: the copy
	// doesn't hold billet's 9 yet.
	if it, err := st.Get(ctx, key("k")); err != nil || string(it.Data) != "1" {
		t.Fatalf("k after the refusal = %+v, %v; want the copy's 1 back", it, err)
	}
	wantListed(t, st, "k", `1`)
	select {
	case h := <-got:
		t.Fatalf("handed %+v before the copy held billet's version", h)
	case <-time.After(200 * time.Millisecond):
	}
	// C landed; someone changes it after, and the copy hears of both at once.
	put(t, remote(t, srv), "c", `8`)
	see()
	next := func() handed {
		t.Helper()
		select {
		case h := <-got:
			return h
		case <-time.After(5 * time.Second):
			t.Fatal("the tool was never told of a refusal")
			return handed{}
		}
	}
	first, second := next(), next()
	if first.r.Ref != a.Ref || !errors.Is(first.r.Err, store.ErrConditionFailed) || first.r.RestedOn != "" || first.k != "9" {
		t.Fatalf("first refusal = %+v, want A's, refused by billet, handed once k is 9", first)
	}
	if second.r.Ref != b.Ref || !errors.Is(second.r.Err, store.ErrConditionFailed) || second.r.RestedOn != a.Ref || second.k != "9" {
		t.Fatalf("second refusal = %+v, want B's, resting on A's %s", second, a.Ref)
	}
	if string(first.r.Write.Ops[0].Put.Data) != "2" || first.r.Made.IsZero() {
		t.Fatalf("A's refusal carries %+v, want the change as Send was given it", first.r)
	}
	// The feed saw k at 2, at 3, then back at 1.
	var ks []string
	for len(ks) < 3 {
		b := <-f.C()
		for _, c := range b.Changes {
			if c.Item.SK == "k" {
				ks = append(ks, string(c.Item.Data))
			}
		}
	}
	if fmt.Sprint(ks) != "[2 3 1]" {
		t.Fatalf("the feed saw k at %v, want [2 3 1]", ks)
	}
	wait(t, "the newer c from billet, in place of this device's own", func() bool {
		it, err := st.Get(ctx, key("c"))
		return err == nil && string(it.Data) == "8"
	})
}

// A refusal with no function to take it is kept through a restart and
// handed on once one is set; one the function returns an error for comes
// again.
func TestARefusalIsKeptUntilTheToolTakesIt(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	ctx := context.Background()
	held := put(t, st, "k", `1`)
	see := blind(srv)
	put(t, remote(t, srv), "k", `9`)
	srv.Offline(true)
	a := send(t, st, "k", `2`, &wire.Condition{Seq: held})
	srv.Offline(false)
	wait(t, "nothing waiting", func() bool {
		w, err := st.Waiting(ctx)
		return err == nil && w.Changes == 0
	})
	see()
	wait(t, "billet's 9", func() bool {
		it, err := st.Get(ctx, key("k"))
		return err == nil && string(it.Data) == "9"
	})
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st = reopen(t, srv, path)
	refs := make(chan string, 4)
	tries := 0
	st.OnRefused(func(_ context.Context, r store.Refusal) error {
		refs <- r.Ref
		if tries++; tries == 1 {
			return errors.New("not now")
		}
		return nil
	})
	for i := range 2 {
		select {
		case ref := <-refs:
			if ref != a.Ref {
				t.Fatalf("handed %s, want A's %s", ref, a.Ref)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("refusal %d never came", i+1)
		}
	}
	select {
	case ref := <-refs:
		t.Fatalf("handed %s again after the tool took it", ref)
	case <-time.After(300 * time.Millisecond):
	}
}

// sendDelete makes a change of one delete of sk with the copy, conditioned
// on c.
func sendDelete(t *testing.T, st store.Store, sk string, c *wire.Condition) store.Pending {
	t.Helper()
	p, err := st.Send(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Delete: &wire.Key{PK: "p", SK: sk}, If: c}}})
	if err != nil {
		t.Fatalf("Send delete %s: %v", sk, err)
	}
	return p
}

// gone waits until billet holds no sk and the copy has nothing waiting.
func gone(t *testing.T, srv *storetest.Server, st store.Store, sk string) {
	t.Helper()
	direct := remote(t, srv)
	wait(t, sk+" gone from billet", func() bool {
		_, err := direct.Get(context.Background(), key(sk))
		return errors.Is(err, store.ErrNotFound)
	})
	wait(t, "nothing waiting", func() bool {
		w, err := st.Waiting(context.Background())
		return err == nil && w.Changes == 0
	})
}

// A change of deletes alone reads as absent in the copy at once, before
// billet answers; once billet is back it holds the tombstone and nothing
// waits.
func TestADeleteAloneSendsAtOnce(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx := context.Background()
	held := put(t, st, "a", `1`)
	srv.Offline(true)
	start := time.Now()
	p := sendDelete(t, st, "a", &wire.Condition{Seq: held})
	if took := time.Since(start); took >= delay {
		t.Errorf("Send took %s, a call's worth", took)
	}
	if p.Ref == "" || p.Seq <= held {
		t.Fatalf("Pending = %+v, want a change past %d", p, held)
	}
	if it, err := st.Get(ctx, key("a")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get a after the delete's Send = %+v, %v; want ErrNotFound", it, err)
	}
	wantWaiting(t, st, 1)
	time.Sleep(100 * time.Millisecond) // the sender tries, and fails
	srv.Offline(false)
	gone(t, srv, st, "a")
	if it, err := st.Get(ctx, key("a")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get a once billet has the delete = %+v, %v; want ErrNotFound", it, err)
	}
	// Once done, billet's later changes to it land as any change does.
	put(t, remote(t, srv), "a", `9`)
	wait(t, "billet's later change", func() bool {
		it, err := st.Get(ctx, key("a"))
		return err == nil && string(it.Data) == "9"
	})
}

// A conditional delete billet refuses puts the key back at billet's
// version and is handed to the tool.
func TestARefusedDeleteAloneIsHandedBack(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx := context.Background()
	held := put(t, st, "k", `1`)
	got := make(chan handed, 2)
	st.OnRefused(func(ctx context.Context, r store.Refusal) error {
		it, _ := st.Get(ctx, key("k"))
		got <- handed{r: r, k: string(it.Data)}
		return nil
	})
	see := blind(srv)
	put(t, remote(t, srv), "k", `9`)
	srv.Offline(true)
	p := sendDelete(t, st, "k", &wire.Condition{Seq: held})
	srv.Offline(false)
	wait(t, "nothing waiting", func() bool {
		w, err := st.Waiting(ctx)
		return err == nil && w.Changes == 0
	})
	if it, err := st.Get(ctx, key("k")); err != nil || string(it.Data) != "1" {
		t.Fatalf("k after the refusal = %+v, %v; want the copy's 1 back", it, err)
	}
	see()
	select {
	case h := <-got:
		if h.r.Ref != p.Ref || !errors.Is(h.r.Err, store.ErrConditionFailed) || h.k != "9" || h.r.Write.Ops[0].Delete == nil {
			t.Fatalf("refusal = %+v, want the delete's, refused by billet, handed once k is 9", h)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the refusal never came")
	}
}

// loseOne answers the first write billet applies (op, or a write when
// op is "") with a cut connection, as an answer lost on the way back.
type loseOne struct {
	op   wire.StateOp
	mu   sync.Mutex
	lost bool
}

func (l *loseOne) RoundTrip(r *http.Request) (*http.Response, error) {
	op := l.op
	if op == "" {
		op = wire.OpWrite
	}
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil || !strings.HasSuffix(r.URL.Path, "/"+string(op)) {
		return resp, err
	}
	l.mu.Lock()
	lose := !l.lost
	l.lost = true
	l.mu.Unlock()
	if !lose {
		return resp, nil
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return nil, errors.New("connection reset: the answer was lost")
}

// A delete-only change sent once with its answer lost is found applied in
// billet, by its tombstones past the sequences it was conditioned on: it
// is not sent twice, nor handed back as refused. One conditioned on
// nothing is sent again, which deletes nothing more.
func TestADeleteAloneWithItsAnswerLostIsFound(t *testing.T) {
	for _, tc := range []struct {
		name         string
		condA, condB bool
		writes       int
	}{
		{"conditional", true, true, 1},
		{"one key conditional", true, false, 1},
		{"unconditional", false, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := storetest.NewServer(t, storetest.Delay(delay))
			l := &loseOne{lost: true}
			st := lossyCopy(t, srv, l)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			a := put(t, st, "a", `1`)
			b := put(t, st, "b", `1`)
			put(t, st, "c", `1`) // billet moves on past the conditions
			refused := make(chan store.Refusal, 1)
			st.OnRefused(func(_ context.Context, r store.Refusal) error {
				refused <- r
				return nil
			})
			ops := []wire.Op{{Delete: &wire.Key{PK: "p", SK: "a"}}, {Delete: &wire.Key{PK: "p", SK: "b"}}}
			if tc.condA {
				ops[0].If = &wire.Condition{Seq: a}
			}
			if tc.condB {
				ops[1].If = &wire.Condition{Seq: b}
			}
			l.mu.Lock()
			l.lost = false
			l.mu.Unlock()
			srv.ResetCalls()
			if _, err := st.Send(ctx, wire.WriteRequest{Ops: ops}); err != nil {
				t.Fatal(err)
			}
			gone(t, srv, st, "a")
			gone(t, srv, st, "b")
			if n := srv.Calls()[wire.OpWrite]; n != tc.writes {
				t.Fatalf("billet got %d writes, want %d", n, tc.writes)
			}
			select {
			case r := <-refused:
				t.Fatalf("handed back %+v, a change billet applied", r)
			case <-time.After(300 * time.Millisecond):
			}
			for _, sk := range []string{"a", "b"} {
				if it, err := st.Get(ctx, key(sk)); !errors.Is(err, store.ErrNotFound) {
					t.Fatalf("Get %s = %+v, %v; want ErrNotFound", sk, it, err)
				}
			}
		})
	}
}

// lossyCopy is a filled copy whose calls to billet go through l.
func lossyCopy(t *testing.T, srv *storetest.Server, l *loseOne) *localcopy.Store {
	t.Helper()
	lossy, err := billet.Open(billet.Machine(srv.URL, unsigned, &http.Client{Transport: l}), "ws", wire.Diazo, fast)
	if err != nil {
		t.Fatal(err)
	}
	st, err := localcopy.Open(context.Background(), filepath.Join(t.TempDir(), "diazo.db"), wire.Diazo, lossy,
		local.Follow{Address: srv.URL, Workspace: "ws"},
		localcopy.Options{Local: local.Options{Now: storetest.Clock(t).Now}, MinRetry: 20 * time.Millisecond, MaxRetry: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := st.Fill(ctx, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func sendFile(t *testing.T, st store.Store, path, body string) store.Pending {
	t.Helper()
	p, err := st.SendFile(context.Background(), path, []byte(body))
	if err != nil {
		t.Fatalf("SendFile %s: %v", path, err)
	}
	return p
}

// wantFile checks the copy shows path with body, at seq when seq isn't 0,
// and returns its pointer item.
func wantFile(t *testing.T, st store.Store, path, body string, seq int64) wire.Item {
	t.Helper()
	got, it, err := st.GetFile(context.Background(), path)
	if err != nil || string(got) != body || (seq != 0 && it.Seq != seq) {
		t.Fatalf("GetFile %s = %q, %+v, %v; want %q at %d", path, got, it, err, body, seq)
	}
	return it
}

// inBillet waits until billet holds path with body and the copy has
// nothing waiting, and returns billet's pointer.
func inBillet(t *testing.T, srv *storetest.Server, st store.Store, path, body string) wire.FilePointer {
	t.Helper()
	direct := remote(t, srv)
	var p wire.FilePointer
	wait(t, path+" in billet", func() bool {
		got, it, err := direct.GetFile(context.Background(), path)
		if err != nil || string(got) != body {
			return false
		}
		return json.Unmarshal(it.Data, &p) == nil
	})
	wait(t, "nothing waiting", func() bool {
		w, err := st.Waiting(context.Background())
		return err == nil && w.Changes == 0
	})
	return p
}

// A file SendFile made reads back from the copy at once, before billet
// answers, and reaches billet once it is back.
func TestAFileSendReadsBackAtOnce(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	srv.Offline(true)
	p := sendFile(t, st, "shots/a.png", "png")
	if p.Ref == "" || p.Seq == 0 {
		t.Fatalf("Pending = %+v, want a change and its sequence", p)
	}
	it := wantFile(t, st, "shots/a.png", "png", p.Seq)
	if g, err := st.Get(context.Background(), it.Key); err != nil || g.Seq != p.Seq {
		t.Fatalf("Get of the pointer = %+v, %v; want it at %d", g, err, p.Seq)
	}
	wantWaiting(t, st, 1)
	time.Sleep(100 * time.Millisecond) // the sender tries, and fails
	srv.Offline(false)
	inBillet(t, srv, st, "shots/a.png", "png")
	wantFile(t, st, "shots/a.png", "png", p.Seq)
}

// With billet's changes held from the copy, SendFile still answers at
// once; once they come, billet holds the bytes and nothing waits.
func TestAFileSendDoesntWaitForBillet(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	see := blind(srv)
	start := time.Now()
	p := sendFile(t, st, "shots/a.png", "png")
	if took := time.Since(start); took >= 100*time.Millisecond {
		t.Errorf("SendFile took %s with billet's changes held", took)
	}
	wantFile(t, st, "shots/a.png", "png", p.Seq)
	see()
	inBillet(t, srv, st, "shots/a.png", "png")
	wait(t, "the echo in the copy", func() bool {
		_, it, err := st.GetFile(context.Background(), "shots/a.png")
		return err == nil && it.Seq == p.Seq
	})
}

// A file and a later write to its pointer, made out of reach, reach
// billet in order: billet's pointer has the file's hash and the commit.
func TestAFileAndALaterPointerWriteGoInOrder(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx := context.Background()
	if _, err := st.PutFile(ctx, "spec.md", []byte("old")); err != nil {
		t.Fatal(err)
	}
	srv.Offline(true)
	p := sendFile(t, st, "spec.md", "new")
	it := wantFile(t, st, "spec.md", "new", p.Seq)
	var ptr wire.FilePointer
	if err := json.Unmarshal(it.Data, &ptr); err != nil {
		t.Fatal(err)
	}
	ptr.Commit = "c0ffee"
	data, _ := json.Marshal(ptr)
	c, err := st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: it.Key, Data: data}, If: &wire.Condition{Seq: p.Seq}}}})
	if err != nil {
		t.Fatalf("Send of the commit: %v", err)
	}
	wantWaiting(t, st, 2)
	srv.Offline(false)
	got := inBillet(t, srv, st, "spec.md", "new")
	wait(t, "the commit in billet", func() bool {
		_, bit, err := remote(t, srv).GetFile(ctx, "spec.md")
		return err == nil && json.Unmarshal(bit.Data, &got) == nil && got.Commit == "c0ffee"
	})
	if got.Hash != ptr.Hash {
		t.Fatalf("billet's pointer = %+v, want the file's hash %s", got, ptr.Hash)
	}
	it = wantFile(t, st, "spec.md", "new", c.Seq)
	if !strings.Contains(string(it.Data), "c0ffee") {
		t.Fatalf("the copy's pointer = %s, want the commit", it.Data)
	}
}

// A file sent with its commit's answer lost is found in billet by its
// hash, and not committed twice; so is a record, which is not handed back as
// refused for being there already, and so is a deletion.
func TestAFileWithItsAnswerLostIsFound(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	l := &loseOne{op: wire.OpFileCommit, lost: true}
	st := lossyCopy(t, srv, l)
	// The same path held before with other bytes: its pointer must not
	// pass for this file.
	if _, err := st.PutFile(context.Background(), "spec.md", []byte("old")); err != nil {
		t.Fatal(err)
	}
	refused := make(chan store.Refusal, 1)
	st.OnRefused(func(_ context.Context, r store.Refusal) error {
		refused <- r
		return nil
	})
	l.mu.Lock()
	l.lost = false
	l.mu.Unlock()
	srv.ResetCalls()
	p := sendFile(t, st, "spec.md", "new")
	inBillet(t, srv, st, "spec.md", "new")
	if n := srv.Calls()[wire.OpFileCommit]; n != 1 {
		t.Fatalf("billet got %d file commits, want the one whose answer was lost", n)
	}
	select {
	case r := <-refused:
		t.Fatalf("handed back %+v", r)
	case <-time.After(300 * time.Millisecond):
	}
	wantFile(t, st, "spec.md", "new", p.Seq)

	l.mu.Lock()
	l.op, l.lost = wire.OpWrite, false
	l.mu.Unlock()
	srv.ResetCalls()
	p = send(t, st, "step", `1`, &wire.Condition{Absent: true})
	online(t, srv, st, "step", `1`)
	if n := srv.Calls()[wire.OpWrite]; n != 1 {
		t.Fatalf("billet got %d writes, want the one whose answer was lost", n)
	}
	select {
	case r := <-refused:
		t.Fatalf("handed back %+v, a change billet has", r)
	case <-time.After(300 * time.Millisecond):
	}
	wantShows(t, st, "step", `1`, p.Seq)

	l.mu.Lock()
	l.lost = false
	l.mu.Unlock()
	srv.ResetCalls()
	sendDelete(t, st, "step", &wire.Condition{Seq: p.Seq})
	gone(t, srv, st, "step")
	if n := srv.Calls()[wire.OpWrite]; n != 1 {
		t.Fatalf("billet got %d writes, want the one deletion whose answer was lost", n)
	}
	select {
	case r := <-refused:
		t.Fatalf("handed back %+v, a deletion billet has", r)
	case <-time.After(300 * time.Millisecond):
	}
}

// A file waiting through a restart reaches billet from the reopened copy.
func TestAWaitingFileOutlivesARestart(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	path := filepath.Join(t.TempDir(), "diazo.db")
	st := filled(t, srv, path)
	srv.Offline(true)
	p := sendFile(t, st, "shots/a.png", "png")
	time.Sleep(100 * time.Millisecond) // the sender tries, and fails
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st = reopen(t, srv, path)
	wantFile(t, st, "shots/a.png", "png", p.Seq)
	wantWaiting(t, st, 1)
	srv.Offline(false)
	inBillet(t, srv, st, "shots/a.png", "png")
	wantFile(t, st, "shots/a.png", "png", p.Seq)
}

// A record change made after files, all out of reach, reaches billet
// ahead of them once billet is back: a plan's step doesn't wait behind
// its run's screenshots.
func TestARecordReachesBilletAheadOfWaitingFiles(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx := context.Background()
	srv.Offline(true)
	paths := []string{"shots/a.png", "shots/b.png", "shots/c.png"}
	for _, p := range paths {
		sendFile(t, st, p, p)
	}
	send(t, st, "step", `1`, nil)
	time.Sleep(100 * time.Millisecond) // the sender tries, and fails
	srv.Offline(false)
	for _, p := range paths {
		inBillet(t, srv, st, p, p)
	}
	direct := remote(t, srv)
	step, err := direct.Get(ctx, key("step"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		ptr, err := direct.Get(ctx, wire.FileKey(p))
		if err != nil {
			t.Fatal(err)
		}
		if ptr.Seq < step.Seq {
			t.Fatalf("billet wrote %s at %d, before the step at %d", p, ptr.Seq, step.Seq)
		}
	}
}

// A refused record change made after a waiting file is handed to the tool
// once, after the file reaches billet; the file still lands.
func TestARefusedRecordBehindAFileIsHandedBackOnce(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx := context.Background()
	got := make(chan string, 4)
	st.OnRefused(func(_ context.Context, r store.Refusal) error {
		got <- r.Ref
		return nil
	})
	see := blind(srv)
	put(t, remote(t, srv), "k", `9`)
	srv.Offline(true)
	sendFile(t, st, "shots/a.png", "png")
	r := send(t, st, "k", `2`, &wire.Condition{Absent: true})
	srv.Offline(false)
	wait(t, "nothing waiting", func() bool {
		w, err := st.Waiting(ctx)
		return err == nil && w.Changes == 0
	})
	see()
	select {
	case ref := <-got:
		if ref != r.Ref {
			t.Fatalf("handed %s, want the record's %s", ref, r.Ref)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the refusal never came")
	}
	select {
	case ref := <-got:
		t.Fatalf("handed %s again", ref)
	case <-time.After(300 * time.Millisecond):
	}
	inBillet(t, srv, st, "shots/a.png", "png")
}

// A Write made while a file and a record change wait returns only once
// billet has answered both, and holds after them.
func TestAWriteWaitsForEarlierFilesAndRecords(t *testing.T) {
	srv := storetest.NewServer(t, storetest.Delay(delay))
	st := filled(t, srv, filepath.Join(t.TempDir(), "diazo.db"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Offline(true)
	sendFile(t, st, "shots/a.png", "png")
	r := send(t, st, "step", `1`, nil)
	done := make(chan error, 1)
	var seq int64
	go func() {
		var err error
		seq, err = st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("note"), Data: json.RawMessage(`1`)}}, {Put: &wire.Item{Key: key("step"), Data: json.RawMessage(`2`)}, If: &wire.Condition{Seq: r.Seq}}}})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("Write returned %v with its earlier changes unanswered", err)
	case <-time.After(200 * time.Millisecond):
	}
	srv.Offline(false)
	if err := <-done; err != nil {
		t.Fatalf("Write: %v", err)
	}
	direct := remote(t, srv)
	if _, _, err := direct.GetFile(ctx, "shots/a.png"); err != nil {
		t.Fatalf("the file in billet once Write returned: %v", err)
	}
	note, err := direct.Get(ctx, key("note"))
	if err != nil {
		t.Fatal(err)
	}
	if step, err := direct.Get(ctx, key("step")); err != nil || string(step.Data) != "2" || step.Seq != note.Seq {
		t.Fatalf("billet's step = %+v, %v; want the Write's 2 with its note", step, err)
	}
	ptr, err := direct.Get(ctx, wire.FileKey("shots/a.png"))
	if err != nil || ptr.Seq >= note.Seq {
		t.Fatalf("billet's file pointer = %+v, %v; want it before the Write at %d", ptr, err, note.Seq)
	}
	wantShows(t, st, "step", `2`, seq)
}
