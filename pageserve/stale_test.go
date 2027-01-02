package pageserve

import (
	"os"
	"path/filepath"

	"testing"
	"time"
)

// fakeBinary is a file standing in for serve's binary, and how Run finds it.
func fakeBinary(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "cull")
	if err := os.WriteFile(exe, []byte("old build"), 0o700); err != nil {
		t.Fatal(err)
	}
	return exe
}

// install replaces exe the way an install does: a new file renamed over it.
func install(t *testing.T, exe string) {
	t.Helper()
	if err := os.WriteFile(exe+".new", []byte("the new build"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(exe+".new", exe); err != nil {
		t.Fatal(err)
	}
}

func staleEvents(l *Events) int {
	evs, _, _ := l.after(0)
	n := 0
	for _, e := range evs {
		if e.Type == "stale" {
			n++
		}
	}
	return n
}

func TestAReplacedBinaryMarksTheEntryAndEmitsOnce(t *testing.T) {
	exe := fakeBinary(t)
	was, every := executable, staleEvery
	executable, staleEvery = func() string { return exe }, 5*time.Millisecond
	t.Cleanup(func() { executable, staleEvery = was, every })
	at := time.Date(2026, 10, 27, 1, 2, 3, 0, time.UTC)
	evs := NewEvents()
	startRun(t, Options{Events: evs, Entry: func(e *Entry) { e.StartedAt = at }})
	live := LiveFor("cull")
	time.Sleep(30 * time.Millisecond)
	if e, err := live.Running(); err != nil || e.Stale {
		t.Fatalf("stale before any install: %+v %v", e, err)
	}
	install(t, exe)
	if !waitFor(5*time.Second, func() bool { e, err := live.Running(); return err == nil && e.Stale }) {
		t.Fatal("the entry was never marked stale")
	}
	if !waitFor(5*time.Second, func() bool { return staleEvents(evs) == 1 }) {
		t.Fatalf("%d stale events", staleEvents(evs))
	}
	time.Sleep(30 * time.Millisecond)
	if n := staleEvents(evs); n != 1 {
		t.Fatalf("%d stale events, want one", n)
	}
	if e, _ := live.Running(); !e.StartedAt.Equal(at) || e.PID != os.Getpid() {
		t.Fatalf("marking lost the entry's fields: %+v", e)
	}
}
