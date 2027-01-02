package local_test

import (
	"context"

	"encoding/json"

	"path/filepath"
	"strconv"

	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// following opens a copy that follows billet at path.
func following(t *testing.T, path string) *local.Store {
	t.Helper()
	st, err := local.Open(context.Background(), path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SetFollow(context.Background(), local.Follow{Address: "https://billet", Workspace: "w"}); err != nil {
		t.Fatal(err)
	}
	return st
}

func stage(t *testing.T, st *local.Store, sk, data string, c *wire.Condition) store.Pending {
	t.Helper()
	p, err := st.Stage(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.Key{PK: "p", SK: sk}, Data: json.RawMessage(data)}, If: c}}}, time.Now())
	if err != nil {
		t.Fatalf("Stage %s: %v", sk, err)
	}
	return p
}

// refill opens a fresh copy beside cur numbering on from cur's head, as
// the follower does before the snapshot downloads.
func refill(t *testing.T, cur *local.Store) *local.Store {
	t.Helper()
	ctx := context.Background()
	head, err := cur.Head(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fresh := following(t, filepath.Join(t.TempDir(), "refill.db"))
	if err := fresh.SetHead(ctx, head); err != nil {
		t.Fatal(err)
	}
	return fresh
}

// refuseAbsent stages a put of k if absent on st and has billet refuse it
// on that condition, billet holding k at target.
func refuseAbsent(t *testing.T, st *local.Store, sk string, target int64) store.Pending {
	t.Helper()
	p := stage(t, st, sk, `1`, &wire.Condition{Absent: true})
	id, _ := strconv.ParseInt(p.Ref, 10, 64)
	op := 0
	if err := st.Refuse(context.Background(), id, &wire.Error{Code: wire.CodeConditionFailed, Op: &op, Message: sk + " is present"}, target); err != nil {
		t.Fatal(err)
	}
	if rs, _, err := st.Ready(context.Background()); err != nil || len(rs) != 0 {
		t.Fatalf("Ready right after the refusal = %+v, %v; want none yet", rs, err)
	}
	return p
}

func wantReady(t *testing.T, st *local.Store, ref string) {
	t.Helper()
	rs, _, err := st.Ready(context.Background())
	if err != nil || len(rs) != 1 || rs[0].Ref != ref {
		t.Fatalf("Ready = %+v, %v; want the refusal of %s", rs, err, ref)
	}
}

// A refusal whose key the refill's snapshot doesn't hold (billet's item
// was made and deleted elsewhere) is handed on after the swap. A change made
// after the swap comes after those made while the copy was filling, so a page
// that has seen those still hears of it.
func TestARefusalIsReadyAfterARefill(t *testing.T) {
	ctx := context.Background()
	cur := following(t, filepath.Join(t.TempDir(), "diazo.db"))
	if _, err := cur.Apply(ctx, batch(1, item("a", 1, `1`)), nil); err != nil {
		t.Fatal(err)
	}
	p := refuseAbsent(t, cur, "k", 0)
	fresh := refill(t, cur)
	stage(t, cur, "x", `1`, nil)
	during := stage(t, cur, "y", `1`, nil)
	snap := batch(5, item("a", 1, `1`))
	snap.Snapshot = true
	if _, err := fresh.Apply(ctx, snap, nil); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Carry(ctx, cur); err != nil {
		t.Fatal(err)
	}
	wantReady(t, fresh, p.Ref)
	if next := stage(t, fresh, "z", `1`, nil); next.Seq <= during.Seq {
		t.Fatalf("a change after the refill is at %d, not past %d made before it: a page that saw that one misses it", next.Seq, during.Seq)
	}
}
