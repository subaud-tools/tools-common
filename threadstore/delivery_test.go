package threadstore

import (
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/msgstate"
)

func claim(t *testing.T, s *Store, session string, present ...string) *Delivery {
	t.Helper()
	return claimIn(t, s, session, allScopes(t, s), present...)
}

// allScopes is every scope a thread has: a claim that may take from any.
func allScopes(t *testing.T, s *Store) []string {
	t.Helper()
	out, err := s.Scopes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func claimIn(t *testing.T, s *Store, session string, scopes []string, present ...string) *Delivery {
	t.Helper()
	d, err := s.Claim(ctx, session, scopes, present)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func stateOf(t *testing.T, s *Store, id int64) msgstate.State {
	t.Helper()
	m, err := s.Message(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return m.State
}

// In a scope with no owner, a session that claimed and died before the delivery
// landed does not strand it: once the claimer is gone and PresenceTTL has passed, another takes it,
// the same delivery with a new token. Only a session that may claim the scope
// gets it, and nobody does again once it landed.
func TestADeliveryWhoseClaimerIsGoneIsClaimedAgain(t *testing.T) {
	s, c := newStore(t)
	post(t, s, thread(t, s, "group:x", "triage", ""), "one")
	elsewhere := func() {
		t.Helper()
		if d := claimIn(t, s, "s0", []string{"group:y"}, "s0"); d != nil {
			t.Fatalf("a session of another scope took %+v", d)
		}
	}
	elsewhere()
	first := claim(t, s, "s1", "s1")
	if d := claim(t, s, "s2", "s1", "s2"); d != nil {
		t.Fatalf("s2 took from a present claimer: %+v", d)
	}
	// s2 looked at who is present before s1 came.
	if d := claim(t, s, "s2", "s2"); d != nil {
		t.Fatalf("s2 took a fresh claim: %+v", d)
	}
	c.add(DefaultPresenceTTL + time.Second)
	elsewhere()
	d := claim(t, s, "s2", "s2")
	if d == nil || d.ID != first.ID || d.Session != "s2" || d.Token == first.Token {
		t.Fatalf("reclaim %+v", d)
	}
	if _, err := s.Landed(ctx, "s1", first.Token); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Delivery(ctx, first.ID); got.Messages[0].State != msgstate.Sent {
		t.Fatal("the old token still moved the delivery")
	}
	if _, err := s.Landed(ctx, "s2", d.Token); err != nil {
		t.Fatal(err)
	}
	c.add(DefaultPresenceTTL + time.Second)
	if again := claim(t, s, "s3", "s3"); again != nil {
		t.Fatalf("a delivery that reached an agent went to another: %+v", again)
	}
}
