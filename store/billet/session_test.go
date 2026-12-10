package billet

import (
	"context"
	"os"
	"reflect"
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

func TestSignInsListsEverySignInByAddressWithoutRefreshing(t *testing.T) {
	a, f := withFake(t)
	if got, err := a.SignIns(); err != nil || len(got) != 0 {
		t.Fatalf("with no session.json: %+v %v", got, err)
	}
	aEnds, bEnds := twoSignIns(t)
	before, err := os.ReadFile(sessionsPath())
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.SignIns()
	if err != nil {
		t.Fatal(err)
	}
	want := []SignIn{
		{Address: "a.example", Email: "a@subaud.io", Ends: aEnds, Default: true},
		{Address: "b.example", Email: "b@subaud.io", Ends: bEnds},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sign-ins\n%+v\nwant\n%+v", got, want)
	}
	if len(f.calls) != 0 {
		t.Fatalf("called Cognito: %q", f.calls)
	}
	if after, _ := os.ReadFile(sessionsPath()); string(after) != string(before) {
		t.Fatalf("session.json changed:\n%s", after)
	}
}

func TestSetDefaultChangesOnlyTheDefault(t *testing.T) {
	a, _ := withFake(t)
	twoSignIns(t)
	before := readSessions(t)
	if err := a.SetDefault("https://b.example/"); err != nil {
		t.Fatal(err)
	}
	after := readSessions(t)
	if after.Default != "b.example" || !reflect.DeepEqual(after.Sessions, before.Sessions) {
		t.Fatalf("after SetDefault %+v", after)
	}
}

func TestSetDefaultRefusesAnAddressWithNoSignIn(t *testing.T) {
	a, _ := withFake(t)
	if err := a.SetDefault("a.example"); err == nil || err.Error() != "not signed in to a.example" {
		t.Fatalf("with no session.json: err %v", err)
	}
	if _, err := os.Stat(sessionsPath()); !os.IsNotExist(err) {
		t.Fatalf("session.json written: %v", err)
	}
	twoSignIns(t)
	if err := a.SetDefault("c.example"); err == nil || err.Error() != "not signed in to c.example" {
		t.Fatalf("err %v", err)
	}
	if s := readSessions(t); s.Default != "a.example" {
		t.Fatalf("default now %q", s.Default)
	}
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
