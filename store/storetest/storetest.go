// Package storetest is the conformance suite every store backend runs, so a
// tool that passes on one backend can't break on the other:
//
//	func TestConformance(t *testing.T) {
//		storetest.Run(t, func(t *testing.T) store.Store {
//			st, err := local.Open(ctx, path, wire.Diazo, local.Options{Now: storetest.Clock(t).Now})
//			...
//		})
//	}
//
// open is called once per test with that test's t, and returns a new, empty
// store. A backend that keeps time (tombstones expire) takes its clock from
// Clock(t), which the suite moves forward.
package storetest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// FakeClock is a test's clock: it stands still until Add moves it.
type FakeClock struct {
	mu  sync.Mutex
	now time.Time
}

// Now is the clock's time.
func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Add moves the clock forward by d.
func (c *FakeClock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

var clocks sync.Map // *testing.T -> *FakeClock

// Clock is t's clock, the same on every call with t: a backend's opener
// gives the store its Now, and the suite moves it.
func Clock(t *testing.T) *FakeClock {
	c, loaded := clocks.LoadOrStore(t, &FakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if !loaded {
		t.Cleanup(func() { clocks.Delete(t) })
	}
	return c.(*FakeClock)
}

// Run runs the conformance suite, one subtest per behaviour, each on a new
// store from open.
func Run(t *testing.T, open func(t *testing.T) store.Store) {
	tests := []struct {
		name string
		fn   func(t *testing.T, st store.Store)
	}{
		{"PutIfAbsentRefusedWhenPresent", putIfAbsentRefusedWhenPresent},
		{"PutIfSeqRefusedWhenChanged", putIfSeqRefusedWhenChanged},
		{"WriteOverItemCountRefused", writeOverItemCountRefused},
		{"ItemOverDataLimitRefused", itemOverDataLimitRefused},
		{"WriteOverDataLimitRefused", writeOverDataLimitRefused},
		{"KeysOverLimitRefused", keysOverLimitRefused},
		{"KeyNotUTF8Refused", keyNotUTF8Refused},
		{"PutSettingSeqOrDeletedRefused", putSettingSeqOrDeletedRefused},
		{"FailedConditionWritesNothing", failedConditionWritesNothing},
		{"FailedWriteTakesNoSequence", failedWriteTakesNoSequence},
		{"OneSequencePerWrite", oneSequencePerWrite},
		{"QueryBetween", queryBetween},
		{"QueryPrefix", queryPrefix},
		{"QueryDescending", queryDescending},
		{"QueryPages", queryPages},
		{"QueryIndex1Pages", func(t *testing.T, st store.Store) { queryIndexPages(t, st, wire.Index1) }},
		{"QueryIndex2Pages", func(t *testing.T, st store.Store) { queryIndexPages(t, st, wire.Index2) }},
		{"TombstoneHiddenFromGet", tombstoneHiddenFromGet},
		{"TombstoneHiddenFromQuery", tombstoneHiddenFromQuery},
		{"TombstoneInChanges", tombstoneInChanges},
		{"DeleteAbsentLeavesTombstone", deleteAbsentLeavesTombstone},
		{"ChangesFromCursorThenLive", changesFromCursorThenLive},
		{"ChangesStraightAfterWriteIncludeIt", changesStraightAfterWriteIncludeIt},
		{"WriteAtItemCountAccepted", writeAtItemCountAccepted},
		{"ChangesNoGapNoDuplicateWhileWriting", changesNoGapNoDuplicateWhileWriting},
		{"ChangesEndWithContext", changesEndWithContext},
		{"ReloadForCursorOlderThanOldestKept", reloadForCursorOlderThanOldestKept},
		{"ChangesFromZeroAfterPurgeIsSnapshot", changesFromZeroAfterPurgeIsSnapshot},
		{"CursorAtNewestPurgedNotReload", cursorAtNewestPurgedNotReload},
		{"YoungTombstoneSurvivesPurge", youngTombstoneSurvivesPurge},
		{"CursorAheadOfHeadReload", cursorAheadOfHeadReload},
		{"SnapshotThenReplayMatchesStore", snapshotThenReplayMatchesStore},
		{"SnapshotHoldsEachLiveItemOnceNoTombstones", snapshotHoldsEachLiveItemOnceNoTombstones},
		{"WritesDuringSnapshotArriveAfterIt", writesDuringSnapshotArriveAfterIt},
		{"FilePutThenGet", filePutThenGet},
		{"FileGetMissingNotFound", fileGetMissingNotFound},
		{"FilePointerInChanges", filePointerInChanges},
		{"FilePathRefused", filePathRefused},
		{"FileOverLimitRefused", fileOverLimitRefused},
		{"FileLargeRoundTrip", fileLargeRoundTrip},
		{"FileReplacedChangesHashClearsCommit", fileReplacedChangesHashClearsCommit},
		{"FileCommitSetByConditionalWrite", fileCommitSetByConditionalWrite},
		{"SendThenRead", sendThenRead},
		{"SendFileThenGet", sendFileThenGet},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.fn(t, open(t))
		})
	}
}

func key(pk, sk string) wire.Key { return wire.Key{PK: pk, SK: sk} }

func data(s string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"v": s})
	return b
}

// sized is JSON data exactly n bytes long.
func sized(n int) json.RawMessage {
	return json.RawMessage(`"` + strings.Repeat("x", n-2) + `"`)
}

func put(k wire.Key) wire.Op { return wire.Op{Put: &wire.Item{Key: k, Data: data(k.SK)}} }

func write(t *testing.T, st store.Store, ops ...wire.Op) int64 {
	t.Helper()
	seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: ops})
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	return seq
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

// wireErr is err's *wire.Error, nil when it has none.
func wireErr(err error) *wire.Error {
	var we *wire.Error
	errors.As(err, &we)
	return we
}

func wantAbsent(t *testing.T, st store.Store, k wire.Key) {
	t.Helper()
	if it, err := st.Get(context.Background(), k); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get %v = %+v, %v; want ErrNotFound", k, it, err)
	}
}

func putIfAbsentRefusedWhenPresent(t *testing.T, st store.Store) {
	write(t, st, put(key("p", "a")))
	op := put(key("p", "a"))
	op.If = &wire.Condition{Absent: true}
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{put(key("p", "b")), op}})
	wantErr(t, err, store.ErrConditionFailed)
	if we := wireErr(err); we == nil || we.Op == nil || *we.Op != 1 {
		t.Fatalf("error %v does not name op 1", err)
	}
}

func putIfSeqRefusedWhenChanged(t *testing.T, st store.Store) {
	read := write(t, st, put(key("p", "a")))
	write(t, st, wire.Op{Put: &wire.Item{Key: key("p", "a"), Data: data("other")}})
	op := put(key("p", "a"))
	op.If = &wire.Condition{Seq: read}
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{op}})
	wantErr(t, err, store.ErrConditionFailed)
	it, err := st.Get(context.Background(), key("p", "a"))
	if err != nil || string(it.Data) != string(data("other")) {
		t.Fatalf("Get = %s, %v; want the other session's data kept", it.Data, err)
	}
}

func writeOverItemCountRefused(t *testing.T, st store.Store) {
	ops := make([]wire.Op, wire.MaxWriteItems+1)
	for i := range ops {
		ops[i] = put(key("p", fmt.Sprintf("k%03d", i)))
	}
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: ops})
	wantErr(t, err, store.ErrTooLarge)
	wantAbsent(t, st, key("p", "k000"))
}

func itemOverDataLimitRefused(t *testing.T, st store.Store) {
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{
		{Put: &wire.Item{Key: key("p", "big"), Data: sized(wire.MaxItemData + 1)}},
	}})
	wantErr(t, err, store.ErrTooLarge)
	wantAbsent(t, st, key("p", "big"))
}

func writeOverDataLimitRefused(t *testing.T, st store.Store) {
	// Each item is under MaxItemData; together they are over MaxWriteData.
	n := wire.MaxWriteData/wire.MaxItemData + 1
	ops := make([]wire.Op, n)
	for i := range ops {
		ops[i] = wire.Op{Put: &wire.Item{Key: key("p", fmt.Sprintf("k%d", i)), Data: sized(wire.MaxItemData)}}
	}
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: ops})
	wantErr(t, err, store.ErrTooLarge)
	wantAbsent(t, st, key("p", "k0"))
}

// keysOverLimitRefused writes a key one byte over its limit in each place a
// key goes: the table's, each index's, and a delete's.
func keysOverLimitRefused(t *testing.T, st store.Store) {
	long := func(n int) string { return strings.Repeat("k", n+1) }
	pk, sk := long(wire.MaxPartitionKeyBytes), long(wire.MaxSortKeyBytes)
	for name, op := range map[string]wire.Op{
		"table pk":  put(key(pk, "a")),
		"table sk":  put(key("p", sk)),
		"index1 pk": {Put: &wire.Item{Key: key("p", "a"), Index1: &wire.Key{PK: pk, SK: "a"}}},
		"index1 sk": {Put: &wire.Item{Key: key("p", "a"), Index1: &wire.Key{PK: "i", SK: sk}}},
		"index2 pk": {Put: &wire.Item{Key: key("p", "a"), Index2: &wire.Key{PK: pk, SK: "a"}}},
		"index2 sk": {Put: &wire.Item{Key: key("p", "a"), Index2: &wire.Key{PK: "i", SK: sk}}},
		"delete pk": {Delete: &wire.Key{PK: pk, SK: "a"}},
		"delete sk": {Delete: &wire.Key{PK: "p", SK: sk}},
	} {
		_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{op}})
		if !errors.Is(err, store.ErrTooLarge) {
			t.Errorf("%s one byte over: err = %v, want too_large", name, err)
		}
	}
	// At the limit is fine.
	write(t, st, put(key(strings.Repeat("k", wire.MaxPartitionKeyBytes), strings.Repeat("k", wire.MaxSortKeyBytes))))
}

func keyNotUTF8Refused(t *testing.T, st store.Store) {
	bad := "a\xff"
	for name, op := range map[string]wire.Op{
		"table pk":  put(key(bad, "a")),
		"table sk":  put(key("p", bad)),
		"index1 pk": {Put: &wire.Item{Key: key("p", "a"), Index1: &wire.Key{PK: bad, SK: "a"}}},
		"index2 sk": {Put: &wire.Item{Key: key("p", "a"), Index2: &wire.Key{PK: "i", SK: bad}}},
		"delete sk": {Delete: &wire.Key{PK: "p", SK: bad}},
	} {
		_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{op}})
		if !errors.Is(err, store.ErrBadRequest) {
			t.Errorf("%s not UTF-8: err = %v, want bad_request", name, err)
		}
	}
}

func failedConditionWritesNothing(t *testing.T, st store.Store) {
	write(t, st, put(key("p", "a")))
	op := put(key("p", "a"))
	op.If = &wire.Condition{Absent: true}
	_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{put(key("p", "b")), op}})
	wantErr(t, err, store.ErrConditionFailed)
	wantAbsent(t, st, key("p", "b"))
}

func failedWriteTakesNoSequence(t *testing.T, st store.Store) {
	first := write(t, st, put(key("p", "a")))
	op := put(key("p", "a"))
	op.If = &wire.Condition{Absent: true}
	if _, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{op}}); !errors.Is(err, store.ErrConditionFailed) {
		t.Fatalf("err = %v, want ErrConditionFailed", err)
	}
	if next := write(t, st, put(key("p", "c"))); next != first+1 {
		t.Fatalf("next write's seq = %d, want %d", next, first+1)
	}
}

func oneSequencePerWrite(t *testing.T, st store.Store) {
	before := write(t, st, put(key("p", "x")))
	seq := write(t, st, put(key("p", "a")), put(key("q", "b")), wire.Op{Delete: &wire.Key{PK: "p", SK: "x"}})
	if seq != before+1 {
		t.Fatalf("seq = %d, want %d", seq, before+1)
	}
	for _, k := range []wire.Key{key("p", "a"), key("q", "b")} {
		it, err := st.Get(context.Background(), k)
		if err != nil || it.Seq != seq {
			t.Fatalf("Get %v = seq %d, %v; want %d", k, it.Seq, err, seq)
		}
	}
	b := drain(t, st, before, 1)[0]
	if b.Seq != seq || len(b.Changes) != 3 {
		t.Fatalf("batch = seq %d with %d changes, want seq %d with 3", b.Seq, len(b.Changes), seq)
	}
	for _, c := range b.Changes {
		if c.Item.Seq != seq {
			t.Fatalf("change %v has seq %d, want %d", c.Item.Key, c.Item.Seq, seq)
		}
	}
}

// partition writes p's items a1 a2 b1 b2 c1, and q's a1.
func partition(t *testing.T, st store.Store) {
	var ops []wire.Op
	for _, sk := range []string{"b1", "a2", "c1", "a1", "b2"} {
		ops = append(ops, put(key("p", sk)))
	}
	write(t, st, append(ops, put(key("q", "a1")))...)
}

func sks(items []wire.Item) string {
	var out []string
	for _, it := range items {
		out = append(out, it.SK)
	}
	return strings.Join(out, " ")
}

func query(t *testing.T, st store.Store, q wire.QueryRequest) wire.QueryResponse {
	t.Helper()
	r, err := st.Query(context.Background(), q)
	if err != nil {
		t.Fatalf("Query %+v: %v", q, err)
	}
	return r
}

func queryBetween(t *testing.T, st store.Store) {
	partition(t, st)
	if got := sks(query(t, st, wire.QueryRequest{PK: "p", From: "a2", To: "b2"}).Items); got != "a2 b1 b2" {
		t.Fatalf("between a2 and b2 = %q", got)
	}
}

func queryPrefix(t *testing.T, st store.Store) {
	partition(t, st)
	if got := sks(query(t, st, wire.QueryRequest{PK: "p", Prefix: "a"}).Items); got != "a1 a2" {
		t.Fatalf("prefix a = %q", got)
	}
}

func queryDescending(t *testing.T, st store.Store) {
	partition(t, st)
	if got := sks(query(t, st, wire.QueryRequest{PK: "p", Desc: true}).Items); got != "c1 b2 b1 a2 a1" {
		t.Fatalf("descending = %q", got)
	}
}

func queryPages(t *testing.T, st store.Store) {
	partition(t, st)
	var pages []string
	q := wire.QueryRequest{PK: "p", Limit: 2}
	for {
		r := query(t, st, q)
		pages = append(pages, sks(r.Items))
		if r.Next == "" {
			break
		}
		q.Page = r.Next
		if len(pages) > 5 {
			t.Fatalf("pages never end: %q", pages)
		}
	}
	if got := strings.Join(pages, " | "); got != "a1 a2 | b1 b2 | c1" {
		t.Fatalf("pages = %q", got)
	}
}

func queryIndexPages(t *testing.T, st store.Store, idx wire.Index) {
	// Four items in the index partition "owner/ann", two sharing a sort key,
	// one in another index partition and one not in the index at all.
	in := func(sk, isk, ipk string) wire.Op {
		it := &wire.Item{Key: key("plan", sk), Data: data(sk)}
		ik := &wire.Key{PK: ipk, SK: isk}
		if idx == wire.Index1 {
			it.Index1 = ik
		} else {
			it.Index2 = ik
		}
		return wire.Op{Put: it}
	}
	write(t, st,
		in("p1", "2026-03", "owner/ann"),
		in("p2", "2026-01", "owner/ann"),
		in("p3", "2026-02", "owner/ann"),
		in("p4", "2026-02", "owner/ann"),
		in("p5", "2026-01", "owner/bob"),
		put(key("plan", "p6")),
	)
	var got []string
	q := wire.QueryRequest{Index: idx, PK: "owner/ann", Limit: 1}
	for i := 0; ; i++ {
		r := query(t, st, q)
		got = append(got, sks(r.Items))
		if r.Next == "" || i > 6 {
			break
		}
		q.Page = r.Next
	}
	// p3 and p4 share a sort key: their order between them is unspecified.
	if s := strings.TrimSpace(strings.Join(got, " ")); s != "p2 p3 p4 p1" && s != "p2 p4 p3 p1" {
		t.Fatalf("%s owner/ann in pages of one = %q, want p2, then p3 and p4 in either order, then p1", idx, s)
	}
	if s := sks(query(t, st, wire.QueryRequest{Index: idx, PK: "owner/ann", From: "2026-02", To: "2026-02"}).Items); s != "p3 p4" && s != "p4 p3" {
		t.Fatalf("%s owner/ann between 2026-02 and 2026-02 = %q, want p3 and p4", idx, s)
	}
}

func tombstoneHiddenFromGet(t *testing.T, st store.Store) {
	write(t, st, put(key("p", "a")))
	write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "a"}})
	wantAbsent(t, st, key("p", "a"))
}

func tombstoneHiddenFromQuery(t *testing.T, st store.Store) {
	partition(t, st)
	write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "a2"}})
	if got := sks(query(t, st, wire.QueryRequest{PK: "p", Prefix: "a"}).Items); got != "a1" {
		t.Fatalf("prefix a after deleting a2 = %q", got)
	}
}

func tombstoneInChanges(t *testing.T, st store.Store) {
	put1 := write(t, st, put(key("p", "a")))
	del := write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "a"}})
	c := drain(t, st, put1, 1)[0].Changes[0]
	if c.Item.Key != key("p", "a") || !c.Item.Deleted || c.Item.Seq != del {
		t.Fatalf("change = %+v, want p/a deleted at %d", c.Item, del)
	}
}

// drain reads n batches after the cursor and closes the feed.
// changesStraightAfterWriteIncludeIt: a catch-up read straight after a write
// returns always includes it. billet's catch-up reads its change log
// consistently, so a server reading an eventually consistent index fails here.
func changesStraightAfterWriteIncludeIt(t *testing.T, st store.Store) {
	write(t, st, put(key("p", "first"))) // so no cursor below is 0, the snapshot
	for i := 0; i < 20; i++ {
		k := key("p", fmt.Sprintf("k%02d", i))
		seq := write(t, st, put(k))
		bs := drain(t, st, seq-1, 1)
		if len(bs) != 1 || bs[0].Seq != seq || len(bs[0].Changes) != 1 || bs[0].Changes[0].Item.Key != k {
			t.Fatalf("write %d (seq %d): changes after %d gave %+v", i, seq, seq-1, bs)
		}
	}
}

// writeAtItemCountAccepted: a write of exactly MaxWriteItems ops lands.
func writeAtItemCountAccepted(t *testing.T, st store.Store) {
	ops := make([]wire.Op, wire.MaxWriteItems)
	for i := range ops {
		ops[i] = put(key("n", fmt.Sprintf("%03d", i)))
	}
	write(t, st, ops...)
}

func drain(t *testing.T, st store.Store, after int64, n int) []wire.Batch {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, after)
	if err != nil {
		t.Fatalf("Changes(%d): %v", after, err)
	}
	defer func() { _ = f.Close() }()
	return take(t, f, n)
}

func take(t *testing.T, f store.Feed, n int) []wire.Batch {
	t.Helper()
	var out []wire.Batch
	for len(out) < n {
		select {
		case b, ok := <-f.C():
			if !ok {
				t.Fatalf("feed closed after %d of %d batches: %v", len(out), n, f.Err())
			}
			out = append(out, b)
		case <-time.After(10 * time.Second):
			t.Fatalf("no batch after %d of %d", len(out), n)
		}
	}
	return out
}

func changesFromCursorThenLive(t *testing.T, st store.Store) {
	s1 := write(t, st, put(key("p", "a")))
	s2 := write(t, st, put(key("p", "b")))
	s3 := write(t, st, put(key("p", "c")))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, s1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	backlog := take(t, f, 2)
	s4 := write(t, st, put(key("p", "d")))
	live := take(t, f, 1)
	var parts []string
	for _, b := range append(backlog, live...) {
		parts = append(parts, fmt.Sprint(b.Seq, ":", b.Changes[0].Item.SK))
	}
	if want := fmt.Sprint(s2, ":b ", s3, ":c ", s4, ":d"); strings.Join(parts, " ") != want {
		t.Fatalf("batches = %s, want %s", strings.Join(parts, " "), want)
	}
}

// changesNoGapNoDuplicateWhileWriting subscribes while writes of three items
// each land, some before and some during the backlog read: every write comes
// once, in order, as one whole batch, whichever side of the switch it fell on.
func changesNoGapNoDuplicateWhileWriting(t *testing.T, st store.Store) {
	const n, per = 200, 3
	first := write(t, st, put(key("w", "start")))
	done := make(chan int64, 1)
	errs := make(chan error, 1)
	go func() {
		var last int64
		for i := range n {
			ops := make([]wire.Op, per)
			for j := range ops {
				ops[j] = put(key("w", fmt.Sprintf("k%03d-%d", i, j)))
			}
			seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: ops})
			if err != nil {
				errs <- err
				return
			}
			last = seq
		}
		done <- last
	}()
	time.Sleep(2 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var last int64
	select {
	case last = <-done:
	case err := <-errs:
		t.Fatal(err)
	case <-time.After(20 * time.Second):
		t.Fatal("the writes did not finish in 20s")
	}
	if last != first+n {
		t.Fatalf("last write's seq = %d, want %d", last, first+n)
	}
	for i, b := range take(t, f, n) {
		want := first + 1 + int64(i)
		if b.Seq != want {
			t.Fatalf("batch %d has seq %d, want %d (a gap or a duplicate)", i, b.Seq, want)
		}
		if len(b.Changes) != per {
			t.Fatalf("batch %d (seq %d) has %d changes, want the whole write's %d", i, b.Seq, len(b.Changes), per)
		}
		for _, c := range b.Changes {
			if c.Item.Seq != b.Seq {
				t.Fatalf("batch %d holds %v at seq %d", b.Seq, c.Item.Key, c.Item.Seq)
			}
		}
	}
	select {
	case b := <-f.C():
		t.Fatalf("an extra batch after the last write: seq %d", b.Seq)
	case <-time.After(50 * time.Millisecond):
	}
}

func changesEndWithContext(t *testing.T, st store.Store) {
	ctx, cancel := context.WithCancel(context.Background())
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cancel()
	for done := false; !done; {
		select {
		case b, ok := <-f.C():
			if !ok {
				done = true
			} else if !b.Snapshot || len(b.Changes) > 0 {
				t.Fatalf("a batch on an empty store other than its empty snapshot: %+v", b)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("feed still open after its context ended")
		}
	}
	if !errors.Is(f.Err(), context.Canceled) {
		t.Fatalf("Err = %v, want context.Canceled", f.Err())
	}
}

func reloadForCursorOlderThanOldestKept(t *testing.T, st store.Store) {
	s1 := write(t, st, put(key("p", "a")))
	write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "a"}})
	Clock(t).Add(wire.TombstoneTTL + time.Hour)
	write(t, st, put(key("p", "b"))) // purges the expired tombstone
	_, err := st.Changes(context.Background(), s1)
	wantErr(t, err, store.ErrReload)
	we := wireErr(err)
	if we == nil {
		t.Fatalf("reload answer %v is not a *wire.Error with From", err)
	}
	// Going on from the answer's From after reading everything works.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f, err := st.Changes(ctx, we.From)
	if err != nil {
		t.Fatalf("Changes(From %d): %v", we.From, err)
	}
	_ = f.Close()
}

// keys lists the batches' changes as "pk/sk" (with " deleted" for a
// tombstone), in the order they came.
func keys(bs []wire.Batch) string {
	var out []string
	for _, b := range bs {
		for _, c := range b.Changes {
			s := c.Item.PK + "/" + c.Item.SK
			if c.Item.Deleted {
				s += " deleted"
			}
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

func changesFromZeroAfterPurgeIsSnapshot(t *testing.T, st store.Store) {
	write(t, st, put(key("p", "a")))
	write(t, st, put(key("p", "b")))
	write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "a"}})
	Clock(t).Add(wire.TombstoneTTL + time.Hour)
	write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "b"}}) // purges a's tombstone; b's is kept
	write(t, st, put(key("p", "c")))
	b := drain(t, st, 0, 1)[0]
	if got := keys([]wire.Batch{b}); !b.Snapshot || got != "p/c" {
		t.Fatalf("Changes(0) after a purge = %q (snapshot %v), want the snapshot p/c", got, b.Snapshot)
	}
}

func cursorAtNewestPurgedNotReload(t *testing.T, st store.Store) {
	write(t, st, put(key("p", "a")))
	del := write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "a"}})
	Clock(t).Add(wire.TombstoneTTL + time.Hour)
	write(t, st, put(key("p", "b"))) // purges the tombstone at del
	if got := keys(drain(t, st, del, 1)); got != "p/b" {
		t.Fatalf("Changes(%d), the purged tombstone's own sequence = %q, want p/b", del, got)
	}
}

func youngTombstoneSurvivesPurge(t *testing.T, st store.Store) {
	s1 := write(t, st, put(key("p", "a")))
	write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "a"}})
	Clock(t).Add(wire.TombstoneTTL - time.Hour)
	write(t, st, put(key("p", "b"))) // a purge that must keep the tombstone
	if got := keys(drain(t, st, s1, 2)); got != "p/a deleted, p/b" {
		t.Fatalf("Changes(%d) = %q, want p/a deleted, p/b", s1, got)
	}
}

func cursorAheadOfHeadReload(t *testing.T, st store.Store) {
	head := write(t, st, put(key("p", "a")))
	_, err := st.Changes(context.Background(), head+1)
	wantErr(t, err, store.ErrReload)
}

// deleteAbsentLeavesTombstone: a delete always writes its tombstone, item or
// none, as DynamoDB can't skip a write inside a transaction.
func deleteAbsentLeavesTombstone(t *testing.T, st store.Store) {
	before := write(t, st, put(key("p", "x")))
	del := write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "never"}})
	b := drain(t, st, before, 1)[0]
	if got := keys([]wire.Batch{b}); b.Seq != del || got != "p/never deleted" {
		t.Fatalf("batch %d = %q, want %d: p/never deleted", b.Seq, got, del)
	}
}

// putSettingSeqOrDeletedRefused: a put's sequence and tombstone flag are the
// store's to set, never the caller's.
func putSettingSeqOrDeletedRefused(t *testing.T, st store.Store) {
	for name, it := range map[string]wire.Item{
		"seq":     {Key: key("p", "a"), Data: data("a"), Seq: 5},
		"deleted": {Key: key("p", "a"), Data: data("a"), Deleted: true},
	} {
		_, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &it}}})
		if !errors.Is(err, store.ErrBadRequest) {
			t.Errorf("a put setting %s: err = %v, want bad_request", name, err)
		}
	}
	wantAbsent(t, st, key("p", "a"))
}

// pointer is the file pointer an item's data holds.
func pointer(t *testing.T, it wire.Item) wire.FilePointer {
	t.Helper()
	var p wire.FilePointer
	if err := json.Unmarshal(it.Data, &p); err != nil {
		t.Fatalf("pointer %v data %s: %v", it.Key, it.Data, err)
	}
	return p
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func putFile(t *testing.T, st store.Store, path string, b []byte) wire.Item {
	t.Helper()
	it, err := st.PutFile(context.Background(), path, b)
	if err != nil {
		t.Fatalf("PutFile %s: %v", path, err)
	}
	return it
}

func filePutThenGet(t *testing.T, st store.Store) {
	body := []byte("# Plan\n\nprinted\n")
	put := putFile(t, st, "plans/1-store.md", body)
	got, it, err := st.GetFile(context.Background(), "plans/1-store.md")
	if err != nil {
		t.Fatalf("GetFile: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("GetFile = %q, want %q", got, body)
	}
	want := wire.FilePointer{Path: "plans/1-store.md", Hash: sha(body), Size: int64(len(body))}
	for name, i := range map[string]wire.Item{"PutFile": put, "GetFile": it} {
		if i.Key != wire.FileKey("plans/1-store.md") || i.Seq == 0 {
			t.Fatalf("%s pointer = %v at seq %d, want %v", name, i.Key, i.Seq, wire.FileKey("plans/1-store.md"))
		}
		if p := pointer(t, i); p != want {
			t.Fatalf("%s pointer = %+v, want %+v", name, p, want)
		}
	}
}

func fileGetMissingNotFound(t *testing.T, st store.Store) {
	_, _, err := st.GetFile(context.Background(), "plans/none.md")
	wantErr(t, err, store.ErrNotFound)
}

func filePointerInChanges(t *testing.T, st store.Store) {
	before := write(t, st, put(key("p", "a")))
	it := putFile(t, st, "spec.md", []byte("spec"))
	b := drain(t, st, before, 1)[0]
	if b.Seq != it.Seq || len(b.Changes) != 1 || b.Changes[0].Item.Key != wire.FileKey("spec.md") {
		t.Fatalf("batch = %+v, want the pointer at %d", b, it.Seq)
	}
	if p := pointer(t, b.Changes[0].Item); p.Hash != sha([]byte("spec")) || p.Size != 4 {
		t.Fatalf("pointer in changes = %+v", p)
	}
}

// fileRefusedWritesNothing checks that a refused put left no pointer and
// took no sequence.
func fileRefusedWritesNothing(t *testing.T, st store.Store, before int64, path string) {
	t.Helper()
	if path != "" {
		wantAbsent(t, st, wire.FileKey(path))
	}
	if next := write(t, st, put(key("p", "after"))); next != before+1 {
		t.Fatalf("next write's seq = %d, want %d: the refused put took one", next, before+1)
	}
}

func filePathRefused(t *testing.T, st store.Store) {
	before := write(t, st, put(key("p", "a")))
	for _, path := range []string{"", "/etc/passwd", "plans/../x.md", "a//b", `a\b`} {
		_, err := st.PutFile(context.Background(), path, []byte("x"))
		if !errors.Is(err, store.ErrBadRequest) {
			t.Errorf("PutFile %q: err = %v, want bad_request", path, err)
		}
	}
	if _, err := st.PutFile(context.Background(), strings.Repeat("a", wire.MaxFilePathBytes), []byte("x")); !errors.Is(err, store.ErrTooLarge) {
		t.Errorf("PutFile of a long path: err = %v, want too_large", err)
	}
	fileRefusedWritesNothing(t, st, before, "/etc/passwd")
}

func fileOverLimitRefused(t *testing.T, st store.Store) {
	before := write(t, st, put(key("p", "a")))
	_, err := st.PutFile(context.Background(), "big.bin", make([]byte, wire.MaxFileBytes+1))
	wantErr(t, err, store.ErrTooLarge)
	fileRefusedWritesNothing(t, st, before, "big.bin")
}

// A file of 12 MB, well past what a JSON body through billet's Lambda could
// carry, goes in and comes back whole, its pointer naming its hash and size.
func fileLargeRoundTrip(t *testing.T, st store.Store) {
	body := make([]byte, 12_000_000)
	for i := range body {
		body[i] = byte(i * 7 % 251)
	}
	put := putFile(t, st, "screenshots/big.png", body)
	got, it, err := st.GetFile(context.Background(), "screenshots/big.png")
	if err != nil {
		t.Fatalf("GetFile: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("GetFile gave %d bytes, not the %d put", len(got), len(body))
	}
	want := wire.FilePointer{Path: "screenshots/big.png", Hash: sha(body), Size: int64(len(body))}
	for name, i := range map[string]wire.Item{"PutFile": put, "GetFile": it} {
		if p := pointer(t, i); p != want {
			t.Fatalf("%s pointer = %+v, want %+v", name, p, want)
		}
	}
}

// recordCommit sets the pointer's commit the way a tool does: a
// conditional write of the pointer item at the sequence it read.
func recordCommit(st store.Store, it wire.Item, p wire.FilePointer, commit string) (int64, error) {
	p.Commit = commit
	b, _ := json.Marshal(p)
	return st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{
		Put: &wire.Item{Key: it.Key, Data: b},
		If:  &wire.Condition{Seq: it.Seq},
	}}})
}

func fileCommitSetByConditionalWrite(t *testing.T, st store.Store) {
	it := putFile(t, st, "spec.md", []byte("spec"))
	if _, err := recordCommit(st, it, pointer(t, it), "abc123"); err != nil {
		t.Fatalf("recording the commit: %v", err)
	}
	_, got, err := st.GetFile(context.Background(), "spec.md")
	if err != nil || pointer(t, got).Commit != "abc123" {
		t.Fatalf("GetFile pointer = %s, %v; want commit abc123", got.Data, err)
	}
	// A second write from the old read is refused: the pointer moved on.
	_, err = recordCommit(st, it, pointer(t, it), "def456")
	wantErr(t, err, store.ErrConditionFailed)
}

func fileReplacedChangesHashClearsCommit(t *testing.T, st store.Store) {
	it := putFile(t, st, "spec.md", []byte("v1"))
	if _, err := recordCommit(st, it, pointer(t, it), "abc123"); err != nil {
		t.Fatalf("recording the commit: %v", err)
	}
	putFile(t, st, "spec.md", []byte("v2"))
	got, ptr, err := st.GetFile(context.Background(), "spec.md")
	if err != nil || string(got) != "v2" {
		t.Fatalf("GetFile = %q, %v; want v2", got, err)
	}
	if p := pointer(t, ptr); p.Hash != sha([]byte("v2")) || p.Size != 2 || p.Commit != "" {
		t.Fatalf("pointer after replacing = %+v, want v2's hash, size 2 and no commit", p)
	}
}

// copyHeld is a tool's copy of the store, kept by the rule store.Feed gives:
// a change is applied only when its item's sequence is newer than the one
// held (a tombstone's included).
type copyHeld map[wire.Key]wire.Item

func (h copyHeld) apply(b wire.Batch) {
	for _, c := range b.Changes {
		if old, ok := h[c.Item.Key]; ok && old.Seq >= c.Item.Seq {
			continue
		}
		h[c.Item.Key] = c.Item
	}
}

// follow reads the snapshot from f and the batches after it up to head,
// applying each to a new held copy. Only the first batch is a snapshot, and
// the batches after it come in sequence order.
func follow(t *testing.T, f store.Feed, head int64) copyHeld {
	t.Helper()
	h := copyHeld{}
	snap := take(t, f, 1)[0]
	if !snap.Snapshot {
		t.Fatalf("Changes(0) began with batch %d not marked Snapshot", snap.Seq)
	}
	h.apply(snap)
	cursor := snap.Seq
	for cursor < head {
		b := take(t, f, 1)[0]
		if b.Snapshot || b.Seq <= cursor {
			t.Fatalf("batch %d (snapshot %v) after cursor %d: want ordinary changes in sequence order", b.Seq, b.Snapshot, cursor)
		}
		h.apply(b)
		cursor = b.Seq
	}
	return h
}

// wantHeldIsStore checks that the live items of h are exactly the store's
// items at ks, each at the store's sequence with its data.
func wantHeldIsStore(t *testing.T, st store.Store, h copyHeld, ks []wire.Key) {
	t.Helper()
	live := 0
	for _, it := range h {
		if !it.Deleted {
			live++
		}
	}
	want := 0
	for _, k := range ks {
		it, err := st.Get(context.Background(), k)
		got, ok := h[k]
		switch {
		case errors.Is(err, store.ErrNotFound):
			if ok && !got.Deleted {
				t.Fatalf("held %v at %d, which the store deleted", k, got.Seq)
			}
		case err != nil:
			t.Fatal(err)
		default:
			want++
			if !ok || got.Deleted || got.Seq != it.Seq || string(got.Data) != string(it.Data) {
				t.Fatalf("held %v = %+v, want the store's %+v", k, got, it)
			}
		}
	}
	if live != want {
		t.Fatalf("held %d live items, want the store's %d", live, want)
	}
}

// snapshotThenReplayMatchesStore: a tool that applies the snapshot and the
// changes after it by the newer-sequence rule ends with what the store
// holds, whatever the replay repeats.
func snapshotThenReplayMatchesStore(t *testing.T, st store.Store) {
	ks := []wire.Key{key("p", "a"), key("p", "b"), key("p", "c"), key("q", "d")}
	write(t, st, put(ks[0]), put(ks[1]))
	write(t, st, put(ks[2]))
	write(t, st, wire.Op{Put: &wire.Item{Key: ks[1], Data: data("b2")}})
	write(t, st, wire.Op{Delete: &ks[0]})
	write(t, st, put(ks[3]))
	head := write(t, st, wire.Op{Put: &wire.Item{Key: ks[2], Data: data("c2")}})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	wantHeldIsStore(t, st, follow(t, f, head), ks)
}

// snapshotHoldsEachLiveItemOnceNoTombstones: the snapshot batch holds every
// live item once, at its sequence, and no tombstone.
func snapshotHoldsEachLiveItemOnceNoTombstones(t *testing.T, st store.Store) {
	for i := range 5 {
		write(t, st, put(key("p", fmt.Sprintf("k%d", i))))
	}
	write(t, st, wire.Op{Put: &wire.Item{Key: key("p", "k1"), Data: data("again")}})
	write(t, st, wire.Op{Delete: &wire.Key{PK: "p", SK: "k3"}})
	snap := drain(t, st, 0, 1)[0]
	if !snap.Snapshot {
		t.Fatalf("Changes(0) began with batch %d not marked Snapshot", snap.Seq)
	}
	seen := map[wire.Key]int{}
	for _, c := range snap.Changes {
		if c.Item.Deleted || c.KeyOnly {
			t.Fatalf("snapshot holds %v deleted %v key-only %v", c.Item.Key, c.Item.Deleted, c.KeyOnly)
		}
		seen[c.Item.Key]++
		it, err := st.Get(context.Background(), c.Item.Key)
		if err != nil || it.Seq != c.Item.Seq || string(it.Data) != string(c.Item.Data) {
			t.Fatalf("snapshot's %v at %d, the store's %+v, %v", c.Item.Key, c.Item.Seq, it, err)
		}
	}
	for _, sk := range []string{"k0", "k1", "k2", "k4"} {
		if n := seen[key("p", sk)]; n != 1 {
			t.Fatalf("snapshot holds p/%s %d times, want once", sk, n)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("snapshot holds %d items, want the 4 live ones: %v", len(seen), seen)
	}
}

// writesDuringSnapshotArriveAfterIt: writes landing while a snapshot is read
// (page by page, on a backend that pages it) are in the snapshot or arrive
// after it, so the tool ends with what the store holds.
func writesDuringSnapshotArriveAfterIt(t *testing.T, st store.Store) {
	var ks []wire.Key
	for i := range 10 {
		k := key("p", fmt.Sprintf("pre%02d", i))
		ks = append(ks, k)
		write(t, st, put(k))
	}
	const n = 30
	done := make(chan int64, 1)
	errs := make(chan error, 1)
	for i := range n {
		ks = append(ks, key("w", fmt.Sprintf("k%02d", i)))
	}
	go func() {
		var last int64
		for i := range n {
			seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{put(key("w", fmt.Sprintf("k%02d", i)))}})
			if err != nil {
				errs <- err
				return
			}
			last = seq
		}
		done <- last
	}()
	time.Sleep(2 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var last int64
	select {
	case last = <-done:
	case err := <-errs:
		t.Fatal(err)
	case <-time.After(20 * time.Second):
		t.Fatal("the writes did not finish in 20s")
	}
	wantHeldIsStore(t, st, follow(t, f, last), ks)
}

// A change Send made reads back at the sequence it answered with, and one
// conditioned on a sequence the item no longer has is refused.
func sendThenRead(t *testing.T, st store.Store) {
	ctx := context.Background()
	p, err := st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{put(key("p", "a"))}})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	it, err := st.Get(ctx, key("p", "a"))
	if err != nil || it.Seq != p.Seq || !bytes.Equal(it.Data, data("a")) {
		t.Fatalf("Get after Send = %+v, %v; want a at %d", it, err, p.Seq)
	}
	if _, err := st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{put(key("p", "a"))}}); err != nil {
		t.Fatalf("Send again: %v", err)
	}
	stale := put(key("p", "a"))
	stale.If = &wire.Condition{Seq: p.Seq}
	_, err = st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{stale}})
	wantErr(t, err, store.ErrConditionFailed)
}

// A file SendFile made reads back with its bytes and pointer at the
// sequence it answered with, and a later send of the same bytes keeps the
// commit the pointer recorded.
func sendFileThenGet(t *testing.T, st store.Store) {
	ctx := context.Background()
	body := []byte("# shot\n")
	p, err := st.SendFile(ctx, "shots/a.png", body)
	if err != nil {
		t.Fatalf("SendFile: %v", err)
	}
	got, it, err := st.GetFile(ctx, "shots/a.png")
	if err != nil || !bytes.Equal(got, body) || it.Seq != p.Seq {
		t.Fatalf("GetFile after SendFile = %q, %+v, %v; want %q at %d", got, it, err, body, p.Seq)
	}
	want := wire.FilePointer{Path: "shots/a.png", Hash: sha(body), Size: int64(len(body))}
	if ptr := pointer(t, it); ptr != want {
		t.Fatalf("pointer = %+v, want %+v", ptr, want)
	}
	want.Commit = "abc"
	data, _ := json.Marshal(want)
	if _, err := st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: it.Key, Data: data}, If: &wire.Condition{Seq: it.Seq}}}}); err != nil {
		t.Fatalf("Send of the commit: %v", err)
	}
	if _, err := st.SendFile(ctx, "shots/a.png", body); err != nil {
		t.Fatalf("SendFile again: %v", err)
	}
	if _, it, err = st.GetFile(ctx, "shots/a.png"); err != nil || pointer(t, it).Commit != "abc" {
		t.Fatalf("pointer after the same bytes again = %+v, %v; want the commit kept", it, err)
	}
	_, err = st.SendFile(ctx, "../a.png", body)
	wantErr(t, err, store.ErrBadRequest)
}
