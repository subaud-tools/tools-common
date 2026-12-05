package billet

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store/storetest"
)

// logged keeps what a store wrote through its Logf.
type logged struct {
	mu    sync.Mutex
	lines []string
}

func (l *logged) Logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

// after is the index of the first line from index from on that holds s, or -1.
func (l *logged) after(from int, s string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := max(from, 0); i < len(l.lines); i++ {
		if strings.Contains(l.lines[i], s) {
			return i
		}
	}
	return -1
}

func (l *logged) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

// A feed whose socket drops writes the drop, then the reconnect.
func TestAFeedLogsItsDropAndReconnect(t *testing.T) {
	srv := storetest.NewServer(t)
	var log logged
	opts := fast
	opts.Logf = log.Logf
	st := openOn(t, srv.URL, "ws", opts)
	putN(t, st, 0, 2)
	f := openFeed(t, st, 0)
	go func() {
		for range f.C() {
		}
	}()
	for end := time.Now().Add(5 * time.Second); srv.Sockets() == 0 || log.after(0, "caught up") < 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the feed never caught up:\n%s", &log)
		}
	}
	srv.DropSockets()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if d := log.after(0, "dropped"); d >= 0 && log.after(d, "reconnected") > d {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("no drop then reconnect in the log:\n%s", &log)
		}
	}
}
