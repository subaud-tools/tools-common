package localcopy

import (
	"bytes"
	"fmt"
	"runtime/pprof"
	"sync"
	"time"
)

// Who holds a step: the follower or the sender.
const (
	follower = iota
	sender
	workers
)

var workerName = [workers]string{"follower", "sender"}

// step is what one worker is doing: since when, at which cursor. An empty
// name is waiting on nothing of its own (the feed's next batch, the next
// change to send), which never counts as stuck. gen moves at every set.
type step struct {
	name   string
	start  time.Time
	cursor int64
	gen    uint64
}

// tracker holds each worker's step under its own lock, never the store's
// mu or state, so a stall holding those can't stop the watcher reading it.
type tracker struct {
	mu    sync.Mutex
	steps [workers]step
}

// set records that worker began name at cursor now; "" is idle.
func (t *tracker) set(worker int, name string, cursor int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := &t.steps[worker]
	*st = step{name: name, start: time.Now(), cursor: cursor, gen: st.gen + 1}
}

func (t *tracker) get(worker int) step {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.steps[worker]
}

// step records that worker began name at cursor.
func (s *Store) step(worker int, name string, cursor int64) { s.steps.set(worker, name, cursor) }

// idle records that worker is waiting on nothing of its own.
func (s *Store) idle(worker int) { s.steps.set(worker, "", 0) }

// watch checks each worker's step every opts.StepCheck until the store
// closes. A step that has run past opts.StepLimit is logged with its start
// and cursor, followed by the whole process's goroutine dump: once per
// stall, so again only after that worker's step has moved and stuck once
// more. It neither cancels nor restarts anything.
func (s *Store) watch() {
	defer close(s.watched)
	tick := time.NewTicker(s.opts.StepCheck)
	defer tick.Stop()
	var told [workers]uint64 // the gen of each worker's step last reported
	for {
		select {
		case <-tick.C:
		case <-s.ctx.Done():
			return
		}
		for w := range workers {
			st := s.steps.get(w)
			if st.name == "" || st.gen == told[w] || time.Since(st.start) < s.opts.StepLimit {
				continue
			}
			told[w] = st.gen
			s.logf("%s stuck for %s: %s, since %s, at cursor %d", workerName[w], time.Since(st.start).Round(time.Millisecond),
				st.name, st.start.Format(time.RFC3339), st.cursor)
			var dump bytes.Buffer
			_ = pprof.Lookup("goroutine").WriteTo(&dump, 2)
			s.logf("goroutine dump for the stuck %s:\n%s", workerName[w], dump.String())
		}
	}
}

// logf writes one line through opts.Logf, when it has one.
func (s *Store) logf(format string, args ...any) {
	if s.opts.Logf != nil {
		s.opts.Logf(format, args...)
	}
}

// retry logs why a worker tries again and waits out the backoff (pause).
func (s *Store) retry(backoff *time.Duration, format string, args ...any) {
	if s.opts.Logf != nil && s.ctx.Err() == nil {
		s.opts.Logf("%s; next try in %s", fmt.Sprintf(format, args...), *backoff)
	}
	s.pause(backoff)
}
