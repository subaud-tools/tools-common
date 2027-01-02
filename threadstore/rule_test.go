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

// Two projects with an agent each: naming one's agent, or sending its drafts,
// leaves the other's alone, and neither agent answers for the other.
func TestTwoProjectsAreKeptApart(t *testing.T) {
	s, c := newStore(t)
	const a, b = "project:web", "project:app"
	// b's draft is the older one and b's name comes first, so a lookup that forgets
	// the project finds it before a's. b has no agent yet.
	later := draft(t, s, thread(t, s, b, "t", ""), "not done with this one")
	th := thread(t, s, a, "t", "s1")
	read := post(t, s, th, "the agent has it")
	if _, err := s.Landed(ctx, "s1", claim(t, s, "s1", "s1").Token); err != nil {
		t.Fatal(err)
	}
	onItsWay := post(t, s, th, "on its way")
	way := claim(t, s, "s1", "s1")

	if moved, err := s.SetOwner(ctx, b, "s2"); err != nil || len(moved) != 0 {
		t.Errorf("naming b's agent took %v from a's, %v", moved, err)
	}
	if d := claim(t, s, "s1", "s1", "s2"); d != nil {
		t.Errorf("once b's agent was named, a's got its message a second time: %+v", d)
	}
	if st := stateOf(t, s, read.ID); st != msgstate.WithAgent {
		t.Errorf("once b's agent was named, the message a's has is %s", st)
	}

	draft(t, s, th, "ready")
	batch, ready, err := s.DraftBatch(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(ready) != 1 || ready[0].Body != "ready" {
		t.Errorf("a's drafts are %+v, want its own one", ready)
	}
	if _, err := s.SendBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if st := stateOf(t, s, later.ID); st != Draft {
		t.Errorf("Send in a took b's unfinished draft: it is %s", st)
	}

	refused := func(session string, m Message, when string) {
		t.Helper()
		was := stateOf(t, s, m.ID)
		if _, err := s.Reply(ctx, session, []int64{m.ID}, msgstate.Answered, "done", nil); err == nil || stateOf(t, s, m.ID) != was {
			t.Errorf("%s answered a message of another agent's %s: %v, now %s", session, when, err, stateOf(t, s, m.ID))
		}
	}
	refused("s2", read, "in another project")
	refused("s2", onItsWay, "in another project")
	// s1 is gone, and s2 gets what it left.
	c.add(DefaultPresenceTTL + time.Second)
	if _, err := s.Landed(ctx, "s1", way.Token); err != nil {
		t.Fatal(err)
	}
	c.add(DefaultPresenceTTL + time.Second)
	if d := claim(t, s, "s2", "s2"); d == nil || !sameIDs(ids(d.Messages), []int64{read.ID}) {
		t.Fatalf("s2 took over %+v", d)
	}
	refused("s1", read, "after it was taken over")
}
