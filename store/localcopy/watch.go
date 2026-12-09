package localcopy

import (
	"bytes"
	"fmt"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"time"
)

// Who holds a step: the follower, billet's feed it reads (which reports
// through billet.Store.SetStep), or the sender.
const (
	follower = iota
	feeder
	sender
	workers
)

var workerName = [workers]string{"follower", "feed", "sender"}

// step is what one worker is doing: since when, at which cursor. An empty
// name is waiting on nothing of its own (the feed's next batch, the next
// change to send), which never counts as stuck. gen moves at every set.
type step struct {
	name   string
	start  time.Time
	cursor int64
	gen    uint64
}

// answer is billet's answer to a change of the copy's: the change, billet's
// sequence it took, and when the answer came.
type answer struct {
	id, bseq int64
	at       time.Time
}

// tracker holds each worker's step, billet's answers the copy's cursor
// hasn't reached and that cursor under its own lock, never the store's mu or
// state, so a stall holding those can't stop the watcher reading them. The
// answers are bounded by the copy's own changes billet took and the copy
// hasn't applied.
type tracker struct {
	mu      sync.Mutex
	steps   [workers]step
	answers []answer // in order of billet's sequence, each past cursor
	cursor  int64
}

// answered records billet's answer to change id at bseq, unless the copy's
// cursor has already passed it.
func (t *tracker) answered(id, bseq int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if bseq <= t.cursor {
		return
	}
	i := len(t.answers)
	for i > 0 && t.answers[i-1].bseq > bseq {
		i--
	}
	t.answers = slices.Insert(t.answers, i, answer{id: id, bseq: bseq, at: time.Now()})
}

// moved records the copy's cursor and drops the answers it has reached.
func (t *tracker) moved(cursor int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cursor = cursor
	n := 0
	for n < len(t.answers) && t.answers[n].bseq <= cursor {
		n++
	}
	t.answers = slices.Delete(t.answers, 0, n)
}

// behind is billet's oldest answer the copy's cursor hasn't reached (the
// zero answer when none), the newest one's sequence (0 when none) and the
// cursor.
func (t *tracker) behind() (oldest answer, newest, cursor int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.answers) == 0 {
		return answer{}, 0, t.cursor
	}
	return t.answers[0], t.answers[len(t.answers)-1].bseq, t.cursor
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

// step records that worker began the step format and args name, at cursor.
// Without a Logf there is no watcher, and it does nothing: no name is made
// and no lock taken on the follower's or sender's way.
func (s *Store) step(worker int, cursor int64, format string, args ...any) {
	if s.opts.Logf == nil {
		return
	}
	name := format
	if len(args) > 0 {
		name = fmt.Sprintf(format, args...)
	}
	s.steps.set(worker, name, cursor)
}

// stepAt is step at the copy's cursor, read (under state) only when there
// is a watcher.
func (s *Store) stepAt(worker int, format string, args ...any) {
	if s.opts.Logf == nil {
		return
	}
	s.step(worker, s.at(), format, args...)
}

// idle records that worker is waiting on nothing of its own.
func (s *Store) idle(worker int) {
	if s.opts.Logf != nil {
		s.steps.set(worker, "", 0)
	}
}

// watch checks each worker's step every opts.StepCheck until the store
// closes. A step that has run past opts.StepLimit is logged with its start
// and cursor, once per stall: again only after that worker's step has moved
// and stuck once more. So is the oldest change billet answered at a
// sequence the copy's cursor hasn't reached, once that answer is
// opts.StepLimit old (its push never came, with every worker idle, however
// many changes the copy sends meanwhile), with when billet's feed connected,
// last read a frame and last got a push: again only once the cursor has
// reached every answer held while the stall was on (catching up is not a
// second stall) and the copy falls behind once more. The whole
// process's goroutine dump follows, once for the stall: a worker stuck behind
// one already reported and still stuck (the feed waiting to hand a batch to a
// stuck follower) gets its line and no second dump. It neither cancels nor
// restarts anything.
func (s *Store) watch() {
	defer close(s.watched)
	tick := time.NewTicker(s.opts.StepCheck)
	defer tick.Stop()
	var told [workers]uint64 // the gen of each worker's step last reported
	var toldBehind int64     // the newest answer's sequence held while the copy was reported behind, until it reaches it
	for {
		select {
		case <-tick.C:
		case <-s.ctx.Done():
			return
		}
		var steps [workers]step
		for w := range workers {
			steps[w] = s.steps.get(w)
		}
		var stuck []string
		ongoing := false // a stall reported before is still on
		for w, st := range steps {
			if st.name == "" || time.Since(st.start) < s.opts.StepLimit {
				continue
			}
			if st.gen == told[w] {
				ongoing = true
				continue
			}
			told[w] = st.gen
			stuck = append(stuck, workerName[w])
			s.logf("%s stuck for %s: %s, since %s, at cursor %d", workerName[w], time.Since(st.start).Round(time.Millisecond),
				st.name, st.start.Format(time.RFC3339), st.cursor)
		}
		if a, newest, cursor := s.steps.behind(); toldBehind > 0 && cursor >= toldBehind {
			toldBehind = 0
		} else if toldBehind > 0 {
			ongoing = true
			toldBehind = max(toldBehind, newest)
		} else if a.bseq > cursor && time.Since(a.at) >= s.opts.StepLimit {
			toldBehind = newest
			stuck = append(stuck, "copy")
			connected, frame, push := s.remote.FeedHeard()
			s.logf("copy behind billet: billet answered change %d at %d %s ago, copy at cursor %d; feed connected %s, last frame %s, last push %s",
				a.id, a.bseq, time.Since(a.at).Round(time.Millisecond), cursor, when(connected), when(frame), when(push))
		}
		if len(stuck) == 0 || ongoing {
			continue
		}
		var dump bytes.Buffer
		_ = pprof.Lookup("goroutine").WriteTo(&dump, 2)
		s.logf("goroutine dump for the stuck %s:\n%s", strings.Join(stuck, " and "), dump.String())
	}
}

// when is t for a log line, or never for the zero time.
func when(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Format(time.RFC3339)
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
