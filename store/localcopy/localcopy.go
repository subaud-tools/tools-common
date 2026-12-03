// Package localcopy is a joined tool's store: a local copy of the
// workspace's state, kept in a local database (store/local) that follows
// billet's store (store/billet). Reads and Changes are answered from the
// copy and make no call to billet. Writes go to billet, the one place a
// write is made, and come back into the copy the way every other change
// does, through billet's feed: a write returns once the copy holds it.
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
}

// Store is a tool's local copy of one billet workspace's state.
type Store struct {
	path   string
	tool   wire.Tool
	follow local.Follow
	remote *billet.Store
	opts   Options

	// mu guards cur: every read holds it shared, and the swap after a
	// refill holds it alone.
	mu  sync.RWMutex
	cur *local.Store

	// state guards what the follower reports: the copy's cursor, whether it
	// holds billet's snapshot, how many items the first fill applied, and
	// the feeds the tool opened. moved is closed and replaced at each change.
	state   sync.Mutex
	cursor  int64
	filled  bool
	applied int
	failed  error // why the follower's last try ended, while the copy is not filled
	moved   chan struct{}
	feeds   map[*feed]struct{}
	closed  bool

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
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
	if opts.MinRetry <= 0 {
		opts.MinRetry = time.Second
	}
	if opts.MaxRetry <= 0 {
		opts.MaxRetry = time.Minute
	}
	if opts.MaxRetry < opts.MinRetry {
		opts.MaxRetry = opts.MinRetry
	}
	cur, err := local.Open(ctx, path, tool, opts.Local)
	if err != nil {
		return nil, err
	}
	held, ok, err := cur.Follow(ctx)
	var head int64
	if err == nil {
		head, err = cur.Head(ctx)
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
	s := &Store{path: path, tool: tool, follow: local.Follow{Address: f.Address, Workspace: f.Workspace}, remote: remote, opts: opts,
		cur: cur, cursor: head, filled: held.Filled, moved: make(chan struct{}), feeds: map[*feed]struct{}{}, done: make(chan struct{})}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	// A copy whose first fill was cut off holds part of a snapshot: it is
	// filled again beside, so nothing billet deleted meanwhile stays.
	go s.run(!held.Filled && head > 0)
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

// reach waits until the copy's cursor is at seq or past it.
func (s *Store) reach(ctx context.Context, seq int64) error {
	for {
		s.state.Lock()
		cursor, moved := s.cursor, s.moved
		s.state.Unlock()
		if cursor >= seq {
			return nil
		}
		select {
		case <-moved:
		case <-ctx.Done():
			return &wire.Error{Code: wire.CodeUnavailable, Message: fmt.Sprintf("billet wrote it at %d, but it hasn't reached this machine's copy yet (%v): read before sending it again", seq, ctx.Err())}
		case <-s.done:
			return &wire.Error{Code: wire.CodeUnavailable, Message: fmt.Sprintf("billet wrote it at %d, but the store closed before it reached this machine's copy", seq)}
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
// sequence billet gave it. When ctx ends before the copy has it, it
// returns that sequence with ErrUnavailable: the write was applied.
func (s *Store) Write(ctx context.Context, w wire.WriteRequest) (int64, error) {
	seq, err := s.remote.Write(ctx, w)
	if err != nil {
		return 0, unreachable(err)
	}
	return seq, s.reach(ctx, seq)
}

// Send is Write for now: it sends to billet and returns once the copy
// holds the change.
func (s *Store) Send(ctx context.Context, w wire.WriteRequest) (store.Pending, error) {
	seq, err := s.Write(ctx, w)
	if err != nil {
		return store.Pending{}, err
	}
	return store.Pending{Seq: seq}, nil
}

// Waiting is how many changes wait for billet: none yet.
func (s *Store) Waiting(context.Context) (store.Waiting, error) { return store.Waiting{}, nil }

// OnRefused keeps nothing yet.
func (s *Store) OnRefused(func(context.Context, store.Refusal) error) {}

// PutFile sends the file to billet and returns its pointer item once the
// copy holds it with its bytes.
func (s *Store) PutFile(ctx context.Context, path string, data []byte) (wire.Item, error) {
	it, err := s.remote.PutFile(ctx, path, data)
	if err != nil {
		return wire.Item{}, unreachable(err)
	}
	return it, s.reach(ctx, it.Seq)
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
