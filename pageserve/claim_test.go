package pageserve

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	tools "github.com/subaud-tools/tools-common"
)

// ownerOf reads the advert back and returns its recorded owner.
func ownerOf(t *testing.T, l Live, room string) string {
	t.Helper()
	got, err := l.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range got {
		if e.Room == room {
			return e.Owner
		}
	}
	t.Fatalf("advert %s vanished", room)
	return ""
}

// A page has one session at a time: its own while that is there, and one of
// those that ask once it is gone, also when it was killed and could say nothing.
// A page listed twice counts once. A newer version's entry is left as it is.
func TestClaim(t *testing.T) {
	l, _ := tempLive(t)
	e := Entry{URL: "http://127.0.0.1:9/", Room: "content-claim", Page: "/tmp/x.md", PID: os.Getpid()}
	if err := l.Write(e); err != nil {
		t.Fatal(err)
	}

	// A live session claims an unowned advert.
	if err := l.AnnounceSession("sess-A"); err != nil {
		t.Fatal(err)
	}
	if ok, err := l.Claim(e.Room, "sess-A"); err != nil || !ok {
		t.Fatalf("claim of an unowned advert: ok=%v err=%v, want true", ok, err)
	}
	if got := ownerOf(t, l, e.Room); got != "sess-A" {
		t.Fatalf("owner = %q, want sess-A", got)
	}

	// A different live session cannot take it — its wakes would go to sess-A.
	if err := l.AnnounceSession("sess-B"); err != nil {
		t.Fatal(err)
	}
	if ok, err := l.Claim(e.Room, "sess-B"); err != nil || ok {
		t.Fatalf("claim over a live owner: ok=%v err=%v, want false", ok, err)
	}
	if got := ownerOf(t, l, e.Room); got != "sess-A" {
		t.Fatalf("owner moved to %q while sess-A was live", got)
	}

	// The owner re-claiming is idempotent.
	if ok, err := l.Claim(e.Room, "sess-A"); err != nil || !ok {
		t.Fatalf("owner re-claim: ok=%v err=%v, want true", ok, err)
	}

	// Once the owner's session is gone, the advert is claimable again (the
	// orphan-adoption case channel.claim already allows).
	if err := l.WithdrawSession("sess-A"); err != nil {
		t.Fatal(err)
	}
	if ok, err := l.Claim(e.Room, "sess-B"); err != nil || !ok {
		t.Fatalf("claim of an orphaned advert: ok=%v err=%v, want true", ok, err)
	}
	if got := ownerOf(t, l, e.Room); got != "sess-B" {
		t.Fatalf("owner = %q, want sess-B after adoption", got)
	}

	// An empty owner cannot claim (it would leave the advert unowned).
	if _, err := l.Claim(e.Room, ""); err == nil {
		t.Fatal("an empty owner must be refused")
	}

	// A missing advert is not claimable, and that is not an error.
	if ok, err := l.Claim("content-gone", "sess-A"); err != nil || ok {
		t.Fatalf("claim of a missing advert: ok=%v err=%v, want false, nil", ok, err)
	}

	// Its owner gone, several sessions find it at once: one gets it.
	if err := l.WithdrawSession("sess-B"); err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 8 {
		id := fmt.Sprintf("racer-%d", i)
		if err := l.AnnounceSession(id); err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			<-start
			if ok, err := l.Claim(e.Room, id); err == nil && ok {
				wins.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	if n := wins.Load(); n != 1 {
		t.Fatalf("%d sessions got the page, want 1", n)
	}

	// Killed, a session leaves its record behind: with a process that runs no
	// more, or with a number that another program has by now.
	ended := exec.Command("true")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	for what, left := range map[string]Session{
		"its process gone":                {V: Version, PID: ended.Process.Pid},
		"its number with another program": {V: Version, PID: os.Getpid(), PIDStart: "another start"},
	} {
		left.ID = "sess-killed"
		if err := l.Write(Entry{URL: e.URL, Room: e.Room, Page: e.Page, PID: e.PID, Owner: left.ID}); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(left)
		if err != nil {
			t.Fatal(err)
		}
		if err := tools.WriteFileAtomic(filepath.Join(l.Dir, "sessions", left.ID+".json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if ok, err := l.Claim(e.Room, "sess-A"); err != nil || !ok || ownerOf(t, l, e.Room) != "sess-A" {
			t.Errorf("a killed session, %s, keeps its page: no other gets its messages (%v, %v)", what, ok, err)
		}
	}

	// One server listed twice: a press on its page would reach two agents.
	twice := e
	twice.Room = "content-twice"
	if err := l.Write(twice); err != nil {
		t.Fatal(err)
	}
	if got, err := l.List(); err != nil || len(got) != 1 {
		t.Errorf("one page listed twice reads as %d, %v; want 1", len(got), err)
	}

	path := filepath.Join(l.Dir, "content-newer.json")
	newer := fmt.Sprintf(`{"v":%d,"url":"http://127.0.0.1:9/","room":"content-newer","page":"/tmp/y.md","pid":%d,"said_by_the_newer":"kept"}`, Version+1, os.Getpid())
	if err := os.WriteFile(path, []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := l.Claim("content-newer", "sess-A"); err != nil || ok {
		t.Errorf("claimed a newer version's page: %v, %v", ok, err)
	}
	if got, err := l.List(); err != nil || slices.ContainsFunc(got, func(e Entry) bool { return e.Room == "content-newer" }) {
		t.Errorf("a newer version's entry was read as this one's: %+v, %v", got, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != newer {
		t.Errorf("a newer version's entry was changed: %s, %v", b, err)
	}
}
