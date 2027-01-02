package billet

import (
	"context"

	"testing"
	"time"
)

// twoSignIns stores a sign-in to a.example (default) and one to
// b.example whose sign-in has ended.
func twoSignIns(t *testing.T) (aEnds, bEnds time.Time) {
	t.Helper()
	aEnds = time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	bEnds = time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	if err := saveSessions(sessionFile{Default: "a.example", Sessions: map[string]Session{
		"b.example": {Email: "b@subaud.io", Region: "eu-west-1", ClientID: "client-b", Access: "access-b", Refresh: "refresh-b",
			Expires: time.Now().Add(-2 * time.Hour), Ends: bEnds},
		"a.example": {Email: "a@subaud.io", Region: "us-east-1", ClientID: "client-a", Access: "access-a", Refresh: "refresh-a",
			Expires: time.Now().Add(-time.Minute), Ends: aEnds},
	}}); err != nil {
		t.Fatal(err)
	}
	return aEnds, bEnds
}

// A default set while a refresh waits on Cognito waits for the refresh to
// store its tokens, then is set: both are kept.
func TestSetDefaultDuringARefreshKeepsBoth(t *testing.T) {
	a, f := withFake(t)
	twoSignIns(t)
	f.refreshOut = Tokens{Access: "access-a2", Refresh: "refresh-a2", ExpiresIn: 3600}
	setErr := make(chan error, 1)
	f.during = func() { go func() { setErr <- a.SetDefault("b.example") }() }
	if _, _, err := a.fresh(context.Background(), "a.example"); err != nil {
		t.Fatal(err)
	}
	if err := <-setErr; err != nil {
		t.Fatal(err)
	}
	s := readSessions(t)
	if s.Default != "b.example" || s.Sessions["a.example"].Refresh != "refresh-a2" {
		t.Fatalf("default %q, a.example %+v", s.Default, s.Sessions["a.example"])
	}
}
