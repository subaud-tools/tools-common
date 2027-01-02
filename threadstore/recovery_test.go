package threadstore

import (
	"slices"
	"testing"

	"github.com/subaud-tools/tools-common/msgstate"
)

// A restart sends again what was on its way and not answered, in its old order.
// What the user then moves to another agent goes there, and what they end and
// send again goes out once more.
func TestInterruptSendsInFlightMessagesAgainInTheirOldOrder(t *testing.T) {
	s, _ := newStore(t)
	th := thread(t, s, "group:x", "triage", "s1")
	m0, m1, m2 := draft(t, s, th, "answered"), draft(t, s, th, "one"), draft(t, s, th, "two")
	batch, _, _ := s.DraftBatch(ctx, "group:x")
	if _, err := s.SendBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	d := claim(t, s, "s1", "s1")
	// However far it got: nobody knows whether the agent saw it.
	if _, err := s.Landed(ctx, "s1", d.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reply(ctx, "s1", []int64{m0.ID}, msgstate.Answered, "yes", nil); err != nil {
		t.Fatal(err)
	}
	m3 := post(t, s, th, "three, queued behind")
	got, err := s.Interrupt(ctx)
	if err != nil || len(got) != 1 || got[0].Delivery != d.ID || got[0].Session != "s1" || !sameIDs(got[0].Messages, []int64{m1.ID, m2.ID}) {
		t.Fatalf("interrupted %+v %v", got, err)
	}
	if again, _ := s.Interrupt(ctx); len(again) != 0 {
		t.Fatalf("interrupted again %+v", again)
	}
	if got, _ := s.Delivery(ctx, d.ID); got.State != Stopped {
		t.Fatalf("delivery %s", got.State)
	}
	d2 := claim(t, s, "s1", "s1")
	if d2 == nil || d2.ID == d.ID || !sameIDs(ids(d2.Messages), []int64{m1.ID, m2.ID}) {
		t.Fatalf("delivery %+v", d2)
	}
	if d3 := claim(t, s, "s1", "s1"); d3 == nil || !sameIDs(ids(d3.Messages), []int64{m3.ID}) {
		t.Fatalf("delivery %+v", d3)
	}

	if err := s.MoveDelivery(ctx, d2.ID, "s2"); err != nil {
		t.Fatal(err)
	}
	moved := claim(t, s, "s2", "s1", "s2")
	if moved == nil || !sameIDs(ids(moved.Messages), []int64{m1.ID, m2.ID}) {
		t.Fatalf("moved to s2, which got %+v", moved)
	}
	if err := s.Release(ctx, moved.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resend(ctx, []int64{m1.ID}); err != nil {
		t.Fatal(err)
	}
	var again []int64
	for d := claim(t, s, "s2", "s2"); d != nil; d = claim(t, s, "s2", "s2") {
		again = append(again, ids(d.Messages)...)
	}
	slices.Sort(again)
	if !sameIDs(again, []int64{m1.ID, m3.ID}) {
		t.Fatalf("s2 then got %v, want m1, sent again, and m3, which moved with them", again)
	}
}
