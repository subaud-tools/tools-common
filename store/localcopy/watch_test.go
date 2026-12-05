package localcopy_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/sqlitedb"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/localcopy"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// logged keeps what a copy wrote through its Logf.
type logged struct {
	mu    sync.Mutex
	lines []string
}

func (l *logged) Logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

// count is how many lines hold s.
func (l *logged) count(s string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, line := range l.lines {
		if strings.Contains(line, s) {
			n++
		}
	}
	return n
}

// watched opens a filled copy at path on srv, through rem, whose watcher
// reports a step past 300ms into log.
func watched(t *testing.T, srv *storetest.Server, rem *billet.Store, path string, log *logged) *localcopy.Store {
	t.Helper()
	st, err := localcopy.Open(context.Background(), path, wire.Diazo, rem,
		local.Follow{Address: srv.URL, Workspace: "ws"},
		localcopy.Options{MinRetry: 20 * time.Millisecond, MaxRetry: 200 * time.Millisecond,
			Logf: log.Logf, StepLimit: 300 * time.Millisecond, StepCheck: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := st.Fill(ctx, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

// A catch-up page billet's feed waits on past the limit is named as the
// feed's step, with one goroutine dump.
func TestAStuckCatchUpIsNamedWithOneDump(t *testing.T) {
	srv := storetest.NewServer(t)
	var once sync.Once
	release := make(chan struct{})
	unhang := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unhang) // before the server closes: cleanups run last first
	var log logged
	st := watched(t, srv, remote(t, srv), filepath.Join(t.TempDir(), "diazo.db"), &log)
	srv.OnChanges(func(int64) error { <-release; return nil })
	srv.DropSockets() // the reconnect's catch-up hangs on its page
	wait(t, "the stuck catch-up's line", func() bool { return log.count("catching up") > 0 && log.count("goroutine dump") > 0 })
	time.Sleep(time.Second) // stuck for several more checks
	srv.OnChanges(nil)
	unhang()
	ctx := context.Background()
	if _, err := remote(t, srv).Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("a"), Data: json.RawMessage(`1`)}}}}); err != nil {
		t.Fatal(err)
	}
	wait(t, "the copy to catch up", func() bool { _, err := st.Get(ctx, key("a")); return err == nil })
	time.Sleep(200 * time.Millisecond)
	if n := log.count("goroutine dump"); n != 1 {
		t.Fatalf("%d goroutine dumps, want 1", n)
	}
}

// An apply held past the limit writes the step it is stuck in and one
// goroutine dump, however long it stays stuck.
func TestAStuckApplyIsNamedWithOneDump(t *testing.T) {
	srv := storetest.NewServer(t)
	path := filepath.Join(t.TempDir(), "diazo.db")
	var log logged
	st := watched(t, srv, remote(t, srv), path, &log)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Another connection holds the copy's write lock, so the next apply
	// waits on it (SQLite's busy timeout is 5 seconds).
	db, err := sqlitedb.Open(ctx, path, sqlitedb.Options{Migrations: local.Migrations})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	locked, release, held := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		held <- db.Tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, "INSERT INTO store_counter(tool) VALUES ('diazo') ON CONFLICT(tool) DO NOTHING"); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	var once sync.Once
	unlock := func() { once.Do(func() { close(release) }) }
	select {
	case <-locked:
	case err := <-held:
		t.Fatalf("hold the copy's lock: %v", err)
	}
	defer unlock() // a failing check never leaves the lock held
	if _, err := remote(t, srv).Write(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("a"), Data: json.RawMessage(`1`)}}}}); err != nil {
		t.Fatal(err)
	}
	wait(t, "the stuck step's line", func() bool { return log.count("applying batch") > 0 && log.count("goroutine dump") > 0 })
	time.Sleep(time.Second) // stuck for several more checks
	unlock()
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	wait(t, "the copy to apply the batch", func() bool { _, err := st.Get(ctx, key("a")); return err == nil })
	time.Sleep(200 * time.Millisecond)
	if n := log.count("goroutine dump"); n != 1 {
		t.Fatalf("%d goroutine dumps, want 1", n)
	}
}

// A change billet answered whose push never reaches the copy, while the
// feed stays connected and its pings are answered, is named as the copy
// behind billet, with the feed's times and one goroutine dump.
func TestACopyBehindBilletIsNamedWithOneDump(t *testing.T) {
	srv := storetest.NewServer(t)
	var once sync.Once
	release := func() { once.Do(func() { srv.ReleasePushes(false) }) }
	var log logged
	opts := fast
	opts.Ping = 100 * time.Millisecond // pinged and answered all through
	rem, err := billet.Open(billet.Machine(srv.URL, unsigned, nil), "ws", wire.Diazo, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rem.Close() })
	st := watched(t, srv, rem, filepath.Join(t.TempDir(), "diazo.db"), &log)
	ctx := context.Background()
	put(t, remote(t, srv), "first", `1`) // one push reaches the copy
	wait(t, "the first push", func() bool { _, err := st.Get(ctx, key("first")); return err == nil })
	srv.HoldPushes()
	defer release() // a failing check never leaves the pushes held
	if _, err := st.Send(ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: key("a"), Data: json.RawMessage(`1`)}}}}); err != nil {
		t.Fatal(err)
	}
	wait(t, "the copy-behind line", func() bool { return log.count("copy behind billet") > 0 && log.count("goroutine dump") > 0 })
	time.Sleep(1500 * time.Millisecond) // behind for several more checks, past the feed's pong timeout
	for _, want := range []string{"billet answered change", "copy at cursor", "feed connected 20", "last frame 20", "last push 20"} {
		if log.count(want) == 0 {
			t.Fatalf("no line holds %q: %q", want, log.lines)
		}
	}
	if n := log.count("feed dropped"); n != 0 {
		t.Fatalf("the feed dropped %d times: its pings must stay answered", n)
	}
	release()
	wait(t, "the copy to apply the held change", func() bool { _, err := st.Get(ctx, key("a")); return err == nil })
	time.Sleep(200 * time.Millisecond)
	if n := log.count("copy behind billet"); n != 1 {
		t.Fatalf("%d copy-behind lines, want 1", n)
	}
	if n := log.count("goroutine dump"); n != 1 {
		t.Fatalf("%d goroutine dumps, want 1", n)
	}
}
