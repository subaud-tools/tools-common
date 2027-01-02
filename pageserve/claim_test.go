package pageserve

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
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
// those that ask once it is gone. A newer version's entry is left as it is.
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

// TestClaimIsExclusiveUnderRace is the whole point: many channels scanning one
// unowned advert at once must produce EXACTLY ONE owner, so the editor's wakes
// reach one session and not every session under whose root it falls.
func TestClaimIsExclusiveUnderRace(t *testing.T) {
	l, _ := tempLive(t)
	e := Entry{URL: "http://127.0.0.1:9/", Room: "content-race", Page: "/tmp/x.md", PID: os.Getpid()}
	if err := l.Write(e); err != nil {
		t.Fatal(err)
	}

	const n = 8
	var wins int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("racer-%d", i)
		if err := l.AnnounceSession(id); err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if ok, err := l.Claim(e.Room, id); err == nil && ok {
				atomic.AddInt32(&wins, 1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if wins != 1 {
		t.Fatalf("exactly one channel must claim an unowned advert; got %d winners", wins)
	}
}
