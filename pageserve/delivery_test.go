package pageserve

import (
	"context"

	"slices"

	"sync"
	"testing"
	"time"
)

// claimFixture is a Delivery over a fake claim: queued Sends per scope, handed
// out one per claim, and a count of Covered calls per root.
type claimFixture struct {
	d       *Delivery
	mu      sync.Mutex
	queued  map[string][]string // scope -> Send texts
	covers  map[string]int      // root -> Covered calls
	present [][]string          // the present list each claim got
}

func newClaimFixture(ttl time.Duration) *claimFixture {
	f := &claimFixture{queued: map[string][]string{}, covers: map[string]int{}}
	f.d = &Delivery{Events: NewEvents(), TTL: ttl,
		Covered: func(_ context.Context, root string) ([]string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.covers[root]++
			return []string{root}, nil
		},
		Claim: func(_ context.Context, session string, covered, present []string) (any, bool, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.present = append(f.present, present)
			for _, sc := range covered {
				if q := f.queued[sc]; len(q) > 0 {
					f.queued[sc] = q[1:]
					return map[string]string{"session": session, "text": q[0]}, true, nil
				}
			}
			return nil, false, nil
		}}
	return f
}

// delivers counts the deliver events on f's log.
func (f *claimFixture) delivers() int {
	evs, _, _ := f.d.Events.after(0)
	n := 0
	for _, e := range evs {
		if e.Type == DeliverEvent {
			n++
		}
	}
	return n
}

// A session whose presence lapses causes one deliver event at the lapse, so a
// gone owner's project can be taken over; nothing ticks before or after it.
// A lapse emits deliver at once and again one TTL later: the store may still
// hold a gone owner's project at the lapse (it touched a delivery after its
// last check-in), and nothing else would try the takeover again. While a
// session is there, a claim by another tells the store so.
func TestALapsedSessionCausesADeliverEventAndOneMoreATTLLater(t *testing.T) {
	f := newClaimFixture(100 * time.Millisecond)
	f.d.Touch("s-1")
	if !f.d.Present("s-1") {
		t.Fatal("a session just touched is not present")
	}
	time.Sleep(50 * time.Millisecond)
	if n := f.delivers(); n != 0 {
		t.Fatalf("%d deliver events before the lapse", n)
	}
	time.Sleep(100 * time.Millisecond) // past the lapse at 100 ms
	if n := f.delivers(); n != 1 {
		t.Fatalf("%d deliver events just after the lapse, want 1", n)
	}
	time.Sleep(150 * time.Millisecond) // past lapse + TTL at 200 ms
	if n := f.delivers(); n != 2 {
		t.Fatalf("%d deliver events a TTL after the lapse, want 2", n)
	}
	time.Sleep(250 * time.Millisecond)
	if n := f.delivers(); n != 2 {
		t.Fatalf("%d deliver events long after the lapse, want 2", n)
	}
	if f.d.Present("s-1") || len(f.d.Sessions()) != 0 {
		t.Fatalf("s-1 still present after its lapse: %v", f.d.Sessions())
	}
	f.d.Touch("s-1")
	if _, _, err := f.d.Take(context.Background(), "s-2", "/p"); err != nil {
		t.Fatal(err)
	}
	if there := f.present[0]; !slices.Contains(there, "s-1") || !slices.Contains(there, "s-2") {
		t.Fatalf("s-2's claim told the store that %v are there, not s-1: s-2 would take its messages", there)
	}
}
