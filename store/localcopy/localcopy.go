// Package localcopy is a joined tool's store: a local copy of the
// workspace's state, kept in a local database (store/local) that follows
// billet's store (store/billet). Reads and Changes are answered from the
// copy and make no call to billet. A Send is written into the copy as a
// waiting change and answers at once; one sender forwards waiting changes
// to billet in order, and a change billet refuses is taken back out and
// handed to the tool (OnRefused). A Write goes to billet, the one place a
// write is made, and comes back into the copy the way every other change
// does, through billet's feed: it returns once the copy holds it.
//
// One follower per copy runs billet's Changes from the copy's saved cursor
// and applies each batch into the copy, a printed file's bytes with its
// pointer. Offline, reads still answer, and a write fails with
// store.ErrUnavailable from its call to billet; the follower keeps trying
// and catches up once it can. When billet can no longer catch the copy up
// (store.ErrReload), a fresh copy is filled beside it from billet's
// snapshot and swapped in.
package localcopy

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Options configures Open. Each zero value is its default.
type Options struct {
	// Local configures the copy's local database.
	Local local.Options
	// MinRetry and MaxRetry bound the follower's wait before it tries again
	// after billet could not be reached or refused it, and before it fetches
	// a printed file's bytes again: from 1 second, doubling, up to 1 minute.
	MinRetry, MaxRetry time.Duration
	// Logf, when set, gets one line for each wait: the follower's feed
	// ending and reopening, a refill and its swap, an apply that failed, a
	// printed file's bytes not read, a change not sent to billet, each with
	// the error and the next wait. Open hands it on to the billet Store the
	// copy follows (billet.Store.SetLogf). With it, a watcher names a step of
	// the follower's, billet's feed's (billet.Store.SetStep) or the
	// sender's that has run past StepLimit and writes
	// the process's goroutine dump through it, once per stall. nil writes
	// nothing and runs no watcher.
	Logf func(format string, args ...any)
	// StepLimit is how long one step may run before the watcher takes it for
	// stuck: 2 minutes. StepCheck is how often it looks: 30 seconds.
	StepLimit, StepCheck time.Duration
}

// Store is a tool's local copy of one billet workspace's state.
type Store struct {
	path string
	tool wire.Tool
	// follow is where the copy follows: state guards it, as a collection's
	// copy re-points it (repoint).
	follow local.Follow
	remote *billet.Store
	dial   Dial // a collection's copy's, nil for a workspace's
	opts   Options

	// mu guards cur: every read holds it shared, and the swap after a
	// refill holds it alone.
	mu  sync.RWMutex
	cur *local.Store

	// state guards what the follower reports: the copy's cursor (billet's
	// sequence it has applied), whether it holds billet's snapshot, how many
	// items the first fill applied, and the feeds the tool opened. moved is
	// closed and replaced at each change. While a Write or PutFile waits for
	// its echo (waiters), log keeps each batch's billet and copy sequence.
	state   sync.Mutex
	cursor  int64
	waiters int
	log     []landing
	filled  bool
	applied int
	failed  error // why the follower's last try ended, while the copy is not filled
	moved   chan struct{}
	feeds   map[*feed]struct{}
	closed  bool
	refused func(context.Context, store.Refusal) error // the tool's OnRefused

	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{} // closed when the follower ends
	sent      chan struct{} // closed when the sender ends
	delivered chan struct{} // closed when the refusals' delivery ends
	wake      chan struct{} // wakes the sender
	watched   chan struct{} // closed when the watcher ends

	steps tracker // the follower's and the sender's steps, for the watcher
}

var _ store.Store = (*Store)(nil)

// Open opens the copy in the database at path, following f's workspace
// through remote, and starts its follower. It makes no call to billet: a
// copy that holds billet's snapshot answers reads at once while the
// follower catches up behind; a new one fills (Fill waits for it). A
// database with no follow record gets f's; one following another address
// or workspace, or a plain local database with items in it, is refused.
// The copy takes remote over and closes it with itself.
func Open(ctx context.Context, path string, tool wire.Tool, remote *billet.Store, f local.Follow, opts Options) (*Store, error) {
	return open(ctx, path, tool, remote, f, nil, opts)
}

func open(ctx context.Context, path string, tool wire.Tool, remote *billet.Store, f local.Follow, dial Dial, opts Options) (*Store, error) {
	if opts.MinRetry <= 0 {
		opts.MinRetry = time.Second
	}
	if opts.MaxRetry <= 0 {
		opts.MaxRetry = time.Minute
	}
	if opts.MaxRetry < opts.MinRetry {
		opts.MaxRetry = opts.MinRetry
	}
	if opts.StepLimit <= 0 {
		opts.StepLimit = 2 * time.Minute
	}
	if opts.StepCheck <= 0 {
		opts.StepCheck = 30 * time.Second
	}
	cur, err := local.Open(ctx, path, tool, opts.Local)
	if err != nil {
		return nil, err
	}
	held, ok, err := cur.Follow(ctx)
	var head, cursor int64
	if err == nil {
		head, err = cur.Head(ctx)
	}
	if err == nil {
		cursor, err = cur.Cursor(ctx)
	}
	switch {
	case err != nil:
	case ok && (held.Address != f.Address || held.Workspace != f.Workspace):
		err = fmt.Errorf("%s follows %s in %s, not %s in %s", path, held.Workspace, held.Address, f.Workspace, f.Address)
	case !ok && head > 0:
		err = fmt.Errorf("%s is a local database, not a copy of billet's state", path)
	case !ok:
		held = local.Follow{Address: f.Address, Workspace: f.Workspace}
		err = cur.SetFollow(ctx, held)
	}
	if err != nil {
		_ = cur.Close()
		return nil, err
	}
	s := &Store{path: path, tool: tool, follow: local.Follow{Address: f.Address, Workspace: f.Workspace}, remote: remote, dial: dial, opts: opts,
		cur: cur, cursor: cursor, filled: held.Filled, moved: make(chan struct{}), feeds: map[*feed]struct{}{}, done: make(chan struct{}),
		sent: make(chan struct{}), delivered: make(chan struct{}), wake: make(chan struct{}, 1), watched: make(chan struct{})}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if opts.Logf != nil {
		s.steps.moved(cursor)
		remote.SetLogf(opts.Logf)
		remote.SetStep(func(name string, cursor int64) { s.steps.set(feeder, name, cursor) })
		go s.watch()
	} else {
		close(s.watched)
	}
	// A copy whose first fill was cut off holds part of a snapshot: it is
	// filled again beside, so nothing billet deleted meanwhile stays.
	go s.run(!held.Filled && head > 0)
	go s.sender()
	go s.deliver()
	return s, nil
}

// Close ends the follower and every feed the tool opened from the copy,
// then closes the copy and billet's store.
func (s *Store) Close() error {
	s.state.Lock()
	if s.closed {
		s.state.Unlock()
		return nil
	}
	s.closed = true
	s.state.Unlock()
	s.cancel()
	<-s.done
	<-s.sent
	<-s.delivered
	<-s.watched
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.cur.Close() // ends every feed of the copy's
	if rerr := s.remote.Close(); err == nil {
		err = rerr
	}
	return err
}

// signal wakes everyone waiting on the follower. The caller holds s.state.
func (s *Store) signal() {
	close(s.moved)
	s.moved = make(chan struct{})
}

// Fill waits until the copy holds billet's snapshot, calling progress (when
// not nil) with how many items the first fill has applied as it goes. A
// copy that held it already returns at once. It returns ctx's error when
// ctx ends first, and the error that ended the follower's try (billet
// unreachable or refusing) when one ends before the copy is filled; the
// follower keeps trying.
func (s *Store) Fill(ctx context.Context, progress func(items int)) error {
	reported := -1
	for {
		s.state.Lock()
		filled, applied, moved, closed, failed := s.filled, s.applied, s.moved, s.closed, s.failed
		s.state.Unlock()
		if progress != nil && applied != reported && (applied > 0 || filled) {
			progress(applied)
			reported = applied
		}
		if filled {
			return nil
		}
		if closed {
			return errClosed
		}
		if failed != nil {
			return failed
		}
		select {
		case <-moved:
		case <-ctx.Done():
			return ctx.Err()
		case <-s.done:
		}
	}
}

var errClosed = errors.New("the store is closed")

// landing is one batch of billet's the follower applied: billet's sequence
// and the copy's it landed at.
type landing struct{ bseq, seq int64 }

// expect starts keeping the follower's landings, before a write goes to
// billet, so its echo is seen however soon it lands; the func it returns
// stops.
func (s *Store) expect() func() {
	s.state.Lock()
	s.waiters++
	s.state.Unlock()
	return func() {
		s.state.Lock()
		defer s.state.Unlock()
		if s.waiters--; s.waiters == 0 {
			s.log = nil
		}
	}
}

// reach waits until the copy's cursor is at billet's seq or past it, and
// returns the copy sequence of the first batch that landed at or past it,
// or 0 and a *store.LateEcho at seq when ctx ends or the store closes first.
// The caller has called expect before the write went to billet.
func (s *Store) reach(ctx context.Context, seq int64) (int64, error) {
	for {
		s.state.Lock()
		cursor, moved := s.cursor, s.moved
		var at int64
		if cursor >= seq {
			for _, l := range s.log {
				if l.bseq >= seq {
					at = l.seq
					break
				}
			}
		}
		s.state.Unlock()
		if cursor >= seq {
			if at == 0 {
				s.mu.RLock()
				head, err := s.cur.Head(ctx)
				s.mu.RUnlock()
				return head, err
			}
			return at, nil
		}
		select {
		case <-moved:
		case <-ctx.Done():
			return 0, &store.LateEcho{Billet: seq, Message: fmt.Sprintf("billet wrote it at %d, but it hasn't reached this machine's copy yet (%v): read before sending it again", seq, ctx.Err())}
		case <-s.done:
			return 0, &store.LateEcho{Billet: seq, Message: fmt.Sprintf("billet wrote it at %d, but the store closed before it reached this machine's copy", seq)}
		}
	}
}

// unreachable makes an error from a call to billet that never reached it
// (no network, a connection cut) ErrUnavailable; billet's own refusals, a
// sign-in to renew and a context's end stay as they are.
func unreachable(err error) error {
	var we *wire.Error
	var refused *billet.Refusal
	var busy *billet.BusyRefusal
	if err == nil || errors.As(err, &we) || errors.As(err, &refused) || errors.As(err, &busy) ||
		errors.Is(err, billet.ErrSignIn) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &wire.Error{Code: wire.CodeUnavailable, Message: err.Error()}
}

// Write sends w to billet and returns once the copy holds it, with the
// copy sequence its echo landed at. It first waits until billet has
// answered every change Send made before it. Its conditions name the copy's
// sequences: each is translated to billet's, and one the copy already
// fails is store.ErrConditionFailed with no call. When ctx ends before the
// copy has it, it returns ErrUnavailable as a *store.LateEcho carrying
// billet's sequence: the write was applied.
func (s *Store) Write(ctx context.Context, w wire.WriteRequest) (int64, error) {
	if err := wire.CheckWrite(w); err != nil {
		return 0, err
	}
	if err := s.answers(ctx); err != nil {
		return 0, err
	}
	s.mu.RLock()
	sent, err := s.cur.Translate(ctx, w)
	s.mu.RUnlock()
	if err != nil {
		return 0, err
	}
	defer s.expect()()
	seq, err := s.remote.Write(ctx, sent)
	if err != nil {
		s.followMove(ctx, err)
		return 0, unreachable(err)
	}
	return s.reach(ctx, seq)
}

// Send makes w a waiting change of the copy's and returns at once, with
// no call to billet: its conditions are checked against the copy, waiting
// changes included, and every read and feed of the copy shows it at the
// sequence it returns. It is kept on disk until billet has it.
func (s *Store) Send(ctx context.Context, w wire.WriteRequest) (store.Pending, error) {
	s.mu.RLock()
	p, err := s.cur.Stage(ctx, w, s.now())
	s.mu.RUnlock()
	if err == nil {
		s.poke()
	}
	return p, err
}

// SendFile makes the file's bytes and pointer a waiting change of the
// copy's and returns at once, with no call to billet: every read of the
// copy shows them at the sequence it returns, and the sender forwards them
// to billet with PutFile, in order with every other waiting file and
// behind every earlier record change; a later record change that doesn't
// depend on it goes first. They are kept on disk until billet has them.
func (s *Store) SendFile(ctx context.Context, path string, data []byte) (store.Pending, error) {
	s.mu.RLock()
	p, err := s.cur.StageFile(ctx, path, data, s.now())
	s.mu.RUnlock()
	if err == nil {
		s.poke()
	}
	return p, err
}

// Waiting is how many changes Send made that billet hasn't answered, and
// when the oldest was made.
func (s *Store) Waiting(ctx context.Context) (store.Waiting, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur.Waiting(ctx)
}

// now is the copy's clock.
func (s *Store) now() time.Time {
	if s.opts.Local.Now != nil {
		return s.opts.Local.Now()
	}
	return time.Now()
}

// PutFile sends the file to billet and returns its pointer item, at the
// copy's sequence, once the copy holds it with its bytes.
func (s *Store) PutFile(ctx context.Context, path string, data []byte) (wire.Item, error) {
	defer s.expect()()
	it, err := s.remote.PutFile(ctx, path, data)
	if err != nil {
		s.followMove(ctx, err)
		return wire.Item{}, unreachable(err)
	}
	seq, err := s.reach(ctx, it.Seq)
	if err != nil {
		return wire.Item{}, err
	}
	it.Seq = seq
	return it, nil
}

// Get reads one item from the copy.
func (s *Store) Get(ctx context.Context, k wire.Key) (wire.Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur.Get(ctx, k)
}

// Query reads one page from the copy.
func (s *Store) Query(ctx context.Context, q wire.QueryRequest) (wire.QueryResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur.Query(ctx, q)
}

// Each calls fn with every live item in the copy, as local.Store's does.
func (s *Store) Each(ctx context.Context, fn func(wire.Item) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur.Each(ctx, fn)
}

// GetFile reads a printed file's bytes and pointer from the copy.
func (s *Store) GetFile(ctx context.Context, path string) ([]byte, wire.Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur.GetFile(ctx, path)
}

// Changes feeds the copy's changes after the cursor, as a local store's
// feed does: billet's batches as the copy applies them. When the copy is
// filled again (billet could no longer catch it up), the feed ends with
// ErrReload: read everything again, from cursor 0.
func (s *Store) Changes(ctx context.Context, after int64) (store.Feed, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.state.Lock()
	closed := s.closed
	s.state.Unlock()
	if closed {
		return nil, errClosed
	}
	inner, err := s.cur.Changes(ctx, after)
	if err != nil {
		return nil, err
	}
	f := &feed{Feed: inner, s: s}
	s.state.Lock()
	s.feeds[f] = struct{}{}
	s.state.Unlock()
	f.stop = context.AfterFunc(ctx, f.forget)
	return f, nil
}

// feed is a feed of the copy's: the local store's, whose Err is ErrReload
// once the copy it read was swapped for a fresh one.
type feed struct {
	store.Feed
	s    *Store
	stop func() bool

	mu     sync.Mutex
	reload bool
}

func (f *feed) Err() error {
	f.mu.Lock()
	reload := f.reload
	f.mu.Unlock()
	if reload {
		return &wire.Error{Code: wire.CodeReload, Message: "this machine's copy was filled again from billet: read everything again"}
	}
	return f.Feed.Err()
}

func (f *feed) Close() error {
	f.stop()
	f.forget()
	return f.Feed.Close()
}

// forget takes the feed off the copy's list.
func (f *feed) forget() {
	f.s.state.Lock()
	delete(f.s.feeds, f)
	f.s.state.Unlock()
}
