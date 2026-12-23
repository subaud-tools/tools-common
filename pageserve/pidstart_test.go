package pageserve

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// reusePID rewrites the record this process wrote at path to name a live
// process that isn't the writer: what a restart leaves when another program
// is given the serve's old pid. Everything else stays as it was written.
func reusePID(t *testing.T, path string) {
	t.Helper()
	other := exec.Command("sleep", "60")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Process.Kill(); _ = other.Wait() })
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	rec["pid"] = other.Process.Pid
	if raw, err = json.Marshal(rec); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the stale record was kept: %v", err)
	}
}

// Seen on a restarted machine: serve.json's pid was distnoted's, and kempt
// serve refused to start with "already running".
func TestAServeWhosePIDWasReusedIsNotRunning(t *testing.T) {
	l := Live{Tool: "kempt", Dir: t.TempDir()}
	if err := l.Advertise(Entry{PID: os.Getpid(), Token: "x"}); err != nil {
		t.Fatal(err)
	}
	reusePID(t, l.ServePath())
	if _, err := l.Running(); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("another program's pid reads as a running serve: %v", err)
	}
	wantGone(t, l.ServePath())
}

func TestAPageWhosePIDWasReusedIsReaped(t *testing.T) {
	l, dir := tempLive(t)
	if err := l.Write(Entry{URL: "http://127.0.0.1:9001", Room: "a", Page: "/tmp/x.md", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "a.json")
	reusePID(t, path)
	if got, err := l.List(); err != nil || len(got) != 0 {
		t.Fatalf("another program's pid reads as a page: %+v %v", got, err)
	}
	wantGone(t, path)
}

func TestASessionWhosePIDWasReusedIsNotLive(t *testing.T) {
	l, dir := tempLive(t)
	if err := l.AnnounceSession("s"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sessions", "s.json")
	reusePID(t, path)
	if l.SessionLive("s") {
		t.Fatal("another program's pid reads as a listening session")
	}
	wantGone(t, path)
}

// A live serve is never judged stale, whatever its file's time says: a clock
// set after the write, or a copy, changes that and not the process.
func TestALiveServeIsRunningWhateverItsFilesTime(t *testing.T) {
	l := Live{Tool: "kempt", Dir: t.TempDir()}
	if err := l.Advertise(Entry{PID: os.Getpid(), Token: "x"}); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(l.ServePath(), old, old); err != nil {
		t.Fatal(err)
	}
	if e, err := l.Running(); err != nil || e.PID != os.Getpid() {
		t.Fatalf("a live serve reads as %+v %v", e, err)
	}
}
