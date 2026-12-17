package billet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// StoreOptions configures Open. Each zero value is its default.
type StoreOptions struct {
	// Ping is how often a feed's websocket sends wire.PingFrame: 5 minutes,
	// well inside billet's 10-minute idle limit.
	Ping time.Duration
	// MinBackoff and MaxBackoff bound the wait before a feed connects again
	// after its socket closed or a connect failed: from 1 second, doubling,
	// up to 1 minute.
	MinBackoff, MaxBackoff time.Duration
	// PongTimeout is how long a feed waits for any frame after a ping
	// before it takes the socket for dead and opens another: 30 seconds.
	PongTimeout time.Duration
	// Logf, when set, gets one line for each thing a feed does that is not
	// a batch: connected, dropped and why, each reconnect and its wait, a
	// catch-up's range, a snapshot, the reload answer, a ping not answered.
	// nil writes nothing.
	Logf func(format string, args ...any)
}

// Store is one tool's store in one billet workspace, over the state API
// (wire.StateOp) through a Client, as a person or as a workspace machine.
type Store struct {
	// cp is the client calls go through: Repoint replaces it when a
	// collection's authority moved to another deployment.
	cp        atomic.Pointer[Client]
	workspace string
	tool      wire.Tool
	opts      StoreOptions
	// rp orders Repoint with the calls: each holds it shared while it is
	// sent, and Repoint alone, so none is in flight to the old address once
	// it returns. gen counts the repoints, under rp.
	rp  sync.RWMutex
	gen int64
	// A collection's (OpenCollection): its owner, and the handoff number its
	// writes carry, 0 until it is read.
	login   string
	handoff atomic.Int64
	logf    atomic.Pointer[func(string, ...any)] // nil writes nothing
	stepf   atomic.Pointer[func(string, int64)]  // nil reports nothing

	// When a feed of the store's last connected, last read a frame of any
	// type, and last got a push of changes, in Unix nanoseconds (FeedHeard).
	connected, heard, pushed atomic.Int64

	mu    sync.Mutex
	feeds map[*feed]struct{}
}

var _ store.Store = (*Store)(nil)

// Open is the tool's store in workspace, called through c. It makes no call:
// a missing grant shows on the first one.
func Open(c *Client, workspace string, tool wire.Tool, opts StoreOptions) (*Store, error) {
	if !tool.Known() {
		return nil, &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("%q is not a shared-state tool", tool)}
	}
	if workspace == "" {
		return nil, &wire.Error{Code: wire.CodeBadRequest, Message: "no workspace"}
	}
	if opts.Ping <= 0 {
		opts.Ping = 5 * time.Minute
	}
	if opts.PongTimeout <= 0 {
		opts.PongTimeout = 30 * time.Second
	}
	if opts.MinBackoff <= 0 {
		opts.MinBackoff = time.Second
	}
	if opts.MaxBackoff <= 0 {
		opts.MaxBackoff = time.Minute
	}
	if opts.MaxBackoff < opts.MinBackoff {
		opts.MaxBackoff = opts.MinBackoff
	}
	s := &Store{workspace: workspace, tool: tool, opts: opts, feeds: map[*feed]struct{}{}}
	s.cp.Store(c)
	s.SetLogf(opts.Logf)
	return s, nil
}

// SetLogf sets where the store's feeds write their lines (StoreOptions.Logf),
// from the next line on; nil writes nothing. store/localcopy hands its own
// Logf on to the billet Store it follows with it.
func (s *Store) SetLogf(fn func(format string, args ...any)) {
	if fn == nil {
		s.logf.Store(nil)
		return
	}
	s.logf.Store(&fn)
}

// SetStep sets where the store's feeds report the step they are in and the
// cursor they are at, from the next step on: before each connect, page call,
// get of a key-only change and hand-off of a batch, and "" while a feed waits
// for billet's pushes or to reconnect, which is never stuck. nil reports
// nothing. store/localcopy's watcher names a step that runs too long with it.
func (s *Store) SetStep(fn func(step string, cursor int64)) {
	if fn == nil {
		s.stepf.Store(nil)
		return
	}
	s.stepf.Store(&fn)
}

// FeedHeard says when a feed of the store last connected (or reconnected),
// last read a frame of any type (a pong among them) and last got a push of
// changes from billet; the zero time for never. store/localcopy's watcher
// writes them when billet has answered a change its copy never got.
func (s *Store) FeedHeard() (connected, lastFrame, lastPush time.Time) {
	at := func(n int64) time.Time {
		if n == 0 {
			return time.Time{}
		}
		return time.Unix(0, n)
	}
	return at(s.connected.Load()), at(s.heard.Load()), at(s.pushed.Load())
}

// step reports the step a feed is in, at cursor, when the store has a
// SetStep: format and args make its name, "" for none.
func (s *Store) step(cursor int64, format string, args ...any) {
	fn := s.stepf.Load()
	if fn == nil {
		return
	}
	name := format
	if len(args) > 0 {
		name = fmt.Sprintf(format, args...)
	}
	(*fn)(name, cursor)
}

// log writes one line through the store's Logf, when it has one.
func (s *Store) log(format string, args ...any) {
	if fn := s.logf.Load(); fn != nil {
		(*fn)(format, args...)
	}
}

// call POSTs req to op and decodes the answer into resp. A refusal whose
// body is a wire.Error is that error (errors.As finds the *wire.Error); a
// bare 503 is busy; any other refusal (billet's guard's 401 and 403, a
// proxy's 502) stays the Client's error.
//
// A call made under a context fenced to an address (fenced) fails as
// unavailable, with nothing sent, once Repoint moved the store on.
func (s *Store) call(ctx context.Context, op wire.StateOp, req, resp any) error {
	s.rp.RLock()
	defer s.rp.RUnlock()
	if err := s.stale(ctx); err != nil {
		return err
	}
	answer, err := s.c().Call(ctx, http.MethodPost, wire.StatePath(s.workspace, s.tool, op), req)
	if err != nil {
		return refusal(err)
	}
	if err := json.Unmarshal(answer, resp); err != nil {
		return fmt.Errorf("%s: the answer is not JSON: %w", op, err)
	}
	return nil
}

// stateError is a state refusal: its *wire.Error and the status it came
// with, which says whether a feed tries again.
type stateError struct {
	status int
	err    *wire.Error
}

func (e *stateError) Error() string { return e.err.Error() }
func (e *stateError) Unwrap() error { return e.err }

func refusal(err error) error {
	var r *Refusal
	if !errors.As(err, &r) {
		return err
	}
	var we wire.Error
	if json.Unmarshal(r.body, &we) == nil && we.Code != "" {
		return &stateError{status: r.Status, err: &we}
	}
	if code := wire.CodeOf(r.Status); code != "" {
		return &stateError{status: r.Status, err: &wire.Error{Code: code, Message: r.Error()}}
	}
	return err
}

// Get reads one item; ErrNotFound when there is none.
func (s *Store) Get(ctx context.Context, k wire.Key) (wire.Item, error) {
	var resp wire.GetResponse
	if err := s.call(ctx, wire.OpGet, wire.GetRequest{Key: k}, &resp); err != nil {
		return wire.Item{}, err
	}
	if resp.Item == nil {
		return wire.Item{}, &wire.Error{Code: wire.CodeNotFound, Message: "no item " + k.String()}
	}
	return *resp.Item, nil
}

// Query reads one page of a partition of the table or an index.
func (s *Store) Query(ctx context.Context, q wire.QueryRequest) (wire.QueryResponse, error) {
	var resp wire.QueryResponse
	err := s.call(ctx, wire.OpQuery, q, &resp)
	return resp, err
}

// Each calls fn with every live item, in the order of the writes that last
// wrote them, read through the changes route from the start: what joining
// and ejecting copy. It stops at fn's first error.
func (s *Store) Each(ctx context.Context, fn func(wire.Item) error) error {
	var after int64
	for {
		var page wire.ChangesResponse
		if err := s.call(ctx, wire.OpChanges, wire.ChangesRequest{After: after}, &page); err != nil {
			return err
		}
		for _, b := range page.Batches {
			for _, c := range b.Changes {
				if c.Item.Deleted {
					continue
				}
				if err := fn(c.Item); err != nil {
					return err
				}
			}
			after = b.Seq
		}
		if !page.More || len(page.Batches) == 0 {
			return nil
		}
	}
}

// ChangesAfter reads one page of the changes after the cursor after, which
// must be past 0 (cursor 0 is a snapshot), as wire.ChangesResponse says:
// ask again from the last batch's Seq while More. The cases that answer
// store.ErrReload are wire.ChangesRequest's.
func (s *Store) ChangesAfter(ctx context.Context, after int64) (wire.ChangesResponse, error) {
	if after <= 0 {
		return wire.ChangesResponse{}, &wire.Error{Code: wire.CodeBadRequest, Message: "changes after cursor 0 are a snapshot: read them with Changes"}
	}
	var resp wire.ChangesResponse
	err := s.call(ctx, wire.OpChanges, wire.ChangesRequest{After: after}, &resp)
	return resp, err
}

// Write checks w against wire's limits, then sends it; billet applies it all
// or nothing.
func (s *Store) Write(ctx context.Context, w wire.WriteRequest) (int64, error) {
	if err := wire.CheckWrite(w); err != nil {
		return 0, err
	}
	var resp wire.WriteResponse
	err := s.stamped(ctx, w.Handoff, func(handoff int64) error {
		w.Handoff = handoff
		return s.call(ctx, wire.OpWrite, w, &resp)
	})
	if err != nil {
		return 0, err
	}
	return resp.Seq, nil
}

// Send is Write: a change made on billet is billet's at once. Its Pending
// names no change.
func (s *Store) Send(ctx context.Context, w wire.WriteRequest) (store.Pending, error) {
	seq, err := s.Write(ctx, w)
	if err != nil {
		return store.Pending{}, err
	}
	return store.Pending{Seq: seq}, nil
}

// SendFile is PutFile: a file put on billet is billet's at once. Its
// Pending names no change.
func (s *Store) SendFile(ctx context.Context, path string, data []byte) (store.Pending, error) {
	it, err := s.PutFile(ctx, path, data)
	if err != nil {
		return store.Pending{}, err
	}
	return store.Pending{Seq: it.Seq}, nil
}

// Waiting is how many changes wait for billet: none, on billet.
func (s *Store) Waiting(context.Context) (store.Waiting, error) { return store.Waiting{}, nil }

// OnRefused keeps nothing: a refused Send is refused at once, on billet.
func (s *Store) OnRefused(func(context.Context, store.Refusal) error) {}

// Close ends every feed the store opened.
func (s *Store) Close() error {
	s.mu.Lock()
	feeds := make([]*feed, 0, len(s.feeds))
	for f := range s.feeds {
		feeds = append(feeds, f)
	}
	s.mu.Unlock()
	for _, f := range feeds {
		_ = f.Close()
	}
	return nil
}
