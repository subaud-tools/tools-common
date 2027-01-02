package threadstore

import (
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/msgstate"
)

// The one delivery rule (DCSN5), one test per thing the review found.

// One owner per scope: threads in it can't send a batch to two sessions.
func TestABatchIsNeverSplit(t *testing.T) {
	s, c := newStore(t)
	a := thread(t, s, "round:1", "a.md", "a")
	b := thread(t, s, "round:1", "b.md", "b") // the scope's owner is now b
	// A draft thought better of goes alone: numbered as thread a is, it leaves
	// a's own.
	no := draft(t, s, b, "never mind")
	d1, d2 := draft(t, s, a, "one"), draft(t, s, b, "two")
	if no.ID != a.ID {
		t.Fatalf("the draft is %d and the thread %d: want one number for both", no.ID, a.ID)
	}
	if err := s.RemoveDraft(ctx, no.ID); err != nil {
		t.Fatal(err)
	}
	batch, _, _ := s.DraftBatch(ctx, "round:1")
	if _, err := s.SendBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	// Once sent it is no draft: nothing takes it back or changes its words.
	if err := s.RemoveDraft(ctx, d1.ID); err == nil {
		t.Error("a sent message was removed as a draft")
	}
	if err := s.EditDraft(ctx, d2.ID, "changed"); err == nil {
		t.Error("a sent message was edited as a draft")
	}
	if d := claim(t, s, "a", "a", "b"); d != nil {
		t.Fatalf("a took part of it: %+v", d)
	}
	// c looked at who is present before b became the owner.
	if d := claim(t, s, "c", "c"); d != nil {
		t.Fatalf("c took it from an owner just named: %+v", d)
	}
	d := claim(t, s, "b", "a", "b")
	if d == nil || !sameIDs(ids(d.Messages), []int64{d1.ID, d2.ID}) || d.Messages[1].Body != "two" {
		t.Fatalf("delivery %+v", d)
	}
	// Taken over, it is still whole.
	c.add(DefaultPresenceTTL + time.Second)
	back := claim(t, s, "c", "c")
	if back == nil || back.BatchID != d.BatchID || !sameIDs(ids(back.Messages), []int64{d1.ID, d2.ID}) {
		t.Fatalf("taken over %+v", back)
	}
}

// Everything unanswered moves, in its place in line; what was answered stays.
// An owner that has just become one, or has just claimed, isn't taken for gone
// by a session that looked at who is present before.
func TestClaimTakesOverEveryUnansweredMessage(t *testing.T) {
	s, c := newStore(t)
	scope := "project:p"
	th := thread(t, s, scope, "t", "a")
	done := post(t, s, th, "answered")
	claim(t, s, "a", "a")
	if _, err := s.Reply(ctx, "a", []int64{done.ID}, msgstate.Answered, "yes", nil); err != nil {
		t.Fatal(err)
	}
	noReply := post(t, s, th, "no reply")
	dNo := claim(t, s, "a", "a")
	if _, err := s.Landed(ctx, "a", dNo.Token); err != nil {
		t.Fatal(err)
	}
	onItsWay := post(t, s, th, "on its way")
	dWay := claim(t, s, "a", "a")
	if _, err := s.TurnEnded(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if d := claim(t, s, "a", "a"); d != nil {
		t.Fatalf("a message on its way as the turn ended went out again: %+v", d)
	}
	if _, err := s.Landed(ctx, "a", dWay.Token); err != nil {
		t.Fatal(err)
	}
	landed := post(t, s, th, "landed")
	dLanded := claim(t, s, "a", "a")
	if _, err := s.Landed(ctx, "a", dLanded.Token); err != nil {
		t.Fatal(err)
	}
	working := post(t, s, th, "working on it")
	claim(t, s, "a", "a")
	if _, err := s.Reply(ctx, "a", []int64{working.ID}, msgstate.Working, "reading", nil); err != nil {
		t.Fatal(err)
	}
	waiting := post(t, s, th, "queued")
	tooSoon := func(what string) {
		t.Helper()
		if d := claim(t, s, "b", "b"); d != nil {
			t.Fatalf("b took from %s: %+v", what, d)
		}
	}
	tooSoon("an owner just named")
	c.add(DefaultPresenceTTL + time.Second)
	if d := claim(t, s, "a", "a"); d == nil || !sameIDs(ids(d.Messages), []int64{waiting.ID}) {
		t.Fatalf("the owner got %+v", d)
	}
	tooSoon("an owner that just claimed")
	c.add(DefaultPresenceTTL + time.Second)
	if d := claimIn(t, s, "b", []string{"project:other"}, "b"); d != nil {
		t.Fatalf("a session of another project took %+v", d)
	}
	if owner := thread(t, s, scope, "t", "").Owner; owner != "a" {
		t.Fatalf("a claim in another project made %s the owner", owner)
	}
	if d := claim(t, s, "b", "a", "b"); d != nil {
		t.Fatalf("b took from an owner that is there: %+v", d)
	}
	var got []int64
	for {
		d := claim(t, s, "b", "b")
		if d == nil {
			break
		}
		got = append(got, ids(d.Messages)...)
	}
	if want := []int64{noReply.ID, onItsWay.ID, landed.ID, working.ID, waiting.ID}; !sameIDs(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if st := stateOf(t, s, done.ID); st != msgstate.Answered {
		t.Fatalf("answered became %s", st)
	}
}
