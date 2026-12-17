package billet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// maxFrame is the largest push frame a feed reads: a batch of
// wire.MaxWriteItems changes of up to wire.PushInlineMax bytes each, with
// room for keys.
const maxFrame = 32 << 20

// feed is one Changes subscription over the state API's websocket.
type feed struct {
	s      *Store
	out    chan wire.Batch
	cancel context.CancelFunc

	mu     sync.Mutex
	err    error
	closed bool

	snapped bool // a snapshot was handed on
}

var _ store.Feed = (*feed)(nil)

func (f *feed) C() <-chan wire.Batch { return f.out }

// Err says why C closed: nil after Close, ctx's error when ctx ended,
// ErrReload (a *wire.Error with From) on a reload answer, or the refusal or
// error frame that ended it.
func (f *feed) Err() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

// Close ends the feed.
func (f *feed) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	f.cancel()
	return nil
}

func (f *feed) end(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		err = nil
	}
	f.err = err
}

// socket is one open websocket and its reader, which hands each push frame
// on through frames and closes it, with err set, when the socket closes.
type socket struct {
	ws       *websocket.Conn
	frames   chan wire.Push
	err      error // set before frames closes
	cancel   context.CancelFunc
	lastRead atomic.Int64 // when the last frame of any type came, in Unix nanoseconds
}

// close closes the socket and ends its reader.
func (so *socket) close() {
	so.cancel()
	_ = so.ws.CloseNow()
}

// connect asks the state API for a ticket and opens the websocket at the
// address it names with it.
func (s *Store) connect(ctx context.Context) (*socket, error) {
	var t wire.TicketResponse
	if err := s.call(ctx, wire.OpTicket, wire.TicketRequest{}, &t); err != nil {
		return nil, err
	}
	u, err := url.Parse(t.URL)
	if err != nil {
		return nil, fmt.Errorf("the ticket's address %q: %w", t.URL, err)
	}
	q := u.Query()
	q.Set(wire.TicketParam, t.Ticket)
	u.RawQuery = q.Encode()
	hc := *s.c().http
	hc.Timeout = 0 // websocket takes its deadline from the context
	dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(dctx, u.String(), &websocket.DialOptions{HTTPClient: &hc})
	if err != nil {
		return nil, fmt.Errorf("open the state websocket: %w", err)
	}
	ws.SetReadLimit(maxFrame)
	ctx, stop := context.WithCancel(ctx)
	so := &socket{ws: ws, frames: make(chan wire.Push, 64), cancel: stop}
	go func() {
		defer close(so.frames)
		for {
			_, b, err := ws.Read(ctx)
			if err != nil {
				so.err = fmt.Errorf("the state websocket closed: %w", err)
				return
			}
			now := time.Now().UnixNano()
			so.lastRead.Store(now)
			s.heard.Store(now)
			var p wire.Push
			if json.Unmarshal(b, &p) != nil {
				continue
			}
			switch p.Type {
			case wire.PushChanges, wire.PushReload, wire.PushError:
			default:
				continue // a pong, or a frame this client does not know
			}
			select {
			case so.frames <- p:
			case <-ctx.Done():
				return
			}
		}
	}()
	return so, nil
}

// Changes feeds every write after the cursor after, then each write as it
// commits. It opens the websocket first and then reads the changes after
// the cursor, page by page, so a write lands in the read or is pushed, and
// hands on pushed batches only past the cursor. A socket that closes is
// opened again (a new ticket each time) after a backoff, and the changes
// after the cursor read again. The first connect and the first page are
// read before Changes returns, so a refusal or the reload answer is its
// error.
//
// From cursor 0 the changes route answers a snapshot, page by page
// (wire.ChangesRequest): the feed gathers its pages and hands it on as one
// batch marked Snapshot, Seq its From, then moves the cursor to From and goes
// on as from any cursor. A snapshot whose page fails or whose connection
// drops is begun again from the first page, as a page token is good only
// within one snapshot.
func (s *Store) Changes(ctx context.Context, after int64) (store.Feed, error) {
	// Every call the feed makes goes to the address it opened at: Repoint
	// closes it, and one not yet registered is refused below.
	fctx, cancel := context.WithCancel(s.fenced(ctx))
	s.step(after, "feed: connecting to the state websocket")
	so, err := s.connect(fctx)
	if err != nil {
		s.step(after, "")
		cancel()
		return nil, err
	}
	s.step(after, "feed: catching up: reading the first page of changes after cursor %d", after)
	var first wire.ChangesResponse
	err = s.call(fctx, wire.OpChanges, wire.ChangesRequest{After: after}, &first)
	s.step(after, "")
	if err != nil {
		so.close()
		cancel()
		return nil, err
	}
	s.connected.Store(time.Now().UnixNano())
	s.log("feed connected at cursor %d", after)
	f := &feed{s: s, out: make(chan wire.Batch), cancel: cancel}
	s.mu.Lock()
	if err := s.stale(fctx); err != nil {
		s.mu.Unlock()
		so.close()
		cancel()
		return nil, err
	}
	s.feeds[f] = struct{}{}
	s.mu.Unlock()
	go f.run(fctx, so, &first, after)
	return f, nil
}

// endFeed is an error that ends the feed rather than reconnecting.
type endFeed struct{ err error }

func (e endFeed) Error() string { return e.err.Error() }

// retryable says whether a feed connects again after err: a network error,
// a closed or silent socket, a stale get, or a refusal with a 5xx (busy and
// unavailable among them), 408 or 429; not ErrSignIn, any other refusal
// (not found, forbidden, ...), the reload answer or an error frame.
func retryable(err error) bool {
	var end endFeed
	if errors.As(err, &end) || errors.Is(err, ErrSignIn) {
		return false
	}
	status := 0
	var se *stateError
	var r *Refusal
	var we *wire.Error
	switch {
	case errors.As(err, &se):
		status = se.status
	case errors.As(err, &r):
		status = r.Status
	case errors.As(err, &we):
		return we.Code == wire.CodeBusy
	default:
		return true
	}
	return status >= 500 || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests
}

func (f *feed) run(ctx context.Context, so *socket, first *wire.ChangesResponse, cursor int64) {
	defer close(f.out)
	defer func() { f.s.step(cursor, "") }()
	defer func() {
		f.s.mu.Lock()
		delete(f.s.feeds, f)
		f.s.mu.Unlock()
	}()
	opts := f.s.opts
	backoff := opts.MinBackoff
	for {
		live, err := f.session(ctx, so, first, &cursor)
		so.close()
		first = nil
		if live {
			backoff = opts.MinBackoff
		}
		for dropped := true; ; dropped = false {
			if ctx.Err() != nil {
				f.end(ctx.Err())
				return
			}
			if !retryable(err) {
				var end endFeed
				if errors.As(err, &end) {
					err = end.err
				}
				if errors.Is(err, store.ErrReload) {
					f.s.log("feed ended at cursor %d: billet's reload answer: %v", cursor, err)
				} else {
					f.s.log("feed ended at cursor %d: %v", cursor, err)
				}
				f.end(err)
				return
			}
			f.s.step(cursor, "") // waiting to reconnect is not stuck
			if dropped {
				f.s.log("feed dropped at cursor %d: %v; reconnecting in %s", cursor, err, backoff)
			} else {
				f.s.log("feed reconnect at cursor %d failed: %v; next try in %s", cursor, err, backoff)
			}
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				continue
			}
			backoff = min(2*backoff, opts.MaxBackoff)
			f.s.step(cursor, "feed: connecting to the state websocket")
			if so, err = f.s.connect(ctx); err == nil {
				f.s.connected.Store(time.Now().UnixNano())
				f.s.log("feed reconnected at cursor %d", cursor)
				break
			}
		}
	}
}

// errStale: a get filled a key-only change with an older version than the
// change's; the session starts over from the cursor.
var errStale = errors.New("a get answered an older item than its change: reading the changes again")

// catchUp reads the changes after the cursor (first, when given, then page
// by page) and hands them on. At cursor 0 that is the snapshot, then the
// changes after its From.
func (f *feed) catchUp(ctx context.Context, first *wire.ChangesResponse, cursor *int64) (err error) {
	from := *cursor
	defer func() {
		if err == nil && *cursor != from {
			f.s.log("feed caught up from cursor %d to %d", from, *cursor)
		}
	}()
	if *cursor == 0 {
		if err := f.snapshot(ctx, first, cursor); err != nil {
			return err
		}
		if *cursor == 0 {
			return nil // a scope with no write: there is nothing after
		}
		first = nil
	}
	page := first
	for {
		if page == nil {
			page = &wire.ChangesResponse{}
			f.s.step(*cursor, "feed: catching up: reading the changes after cursor %d", *cursor)
			if err := f.s.call(ctx, wire.OpChanges, wire.ChangesRequest{After: *cursor}, page); err != nil {
				if errors.Is(err, store.ErrReload) {
					return endFeed{err}
				}
				return err
			}
		}
		for _, b := range page.Batches {
			if err := f.deliver(ctx, b, cursor); err != nil {
				return err
			}
		}
		if !page.More {
			return nil
		}
		page = nil
	}
}

// snapshot reads a snapshot's pages (first, when given, then by Page) and
// hands the snapshot on as one batch marked Snapshot with Seq its From,
// moving the cursor to From. Only the feed's first snapshot is handed on
// when it is empty; a later one comes only at cursor 0, after the first
// found the scope with no write.
func (f *feed) snapshot(ctx context.Context, first *wire.ChangesResponse, cursor *int64) error {
	snap := wire.Batch{Snapshot: true, Changes: []wire.Change{}}
	page, token := first, ""
	for n := 1; ; n++ {
		if page == nil {
			page = &wire.ChangesResponse{}
			f.s.step(*cursor, "feed: catching up: reading the snapshot's page %d", n)
			if err := f.s.call(ctx, wire.OpChanges, wire.ChangesRequest{Page: token}, page); err != nil {
				if errors.Is(err, store.ErrReload) {
					return endFeed{err}
				}
				return err
			}
		}
		for _, b := range page.Batches {
			snap.Changes = append(snap.Changes, b.Changes...)
		}
		if !page.More {
			snap.Seq = page.From
			break
		}
		if page.Page == "" {
			return endFeed{errors.New("the state API answered a snapshot page with more to come and no page token")}
		}
		page, token = nil, page.Page
	}
	f.s.log("feed read a snapshot of %d items at cursor %d", len(snap.Changes), snap.Seq)
	if f.snapped && len(snap.Changes) == 0 {
		*cursor = snap.Seq
		return nil
	}
	f.s.step(*cursor, "feed: handing the snapshot of %d items at %d to the copy", len(snap.Changes), snap.Seq)
	select {
	case f.out <- snap:
		f.snapped = true
		*cursor = snap.Seq
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// session catches up from the cursor, then hands on pushed batches past
// it, until the socket closes or the feed ends. Sequences have no gaps, so
// a push past cursor+1 means one was missed or is late: the changes after
// the cursor are read first. It pings every opts.Ping, and a socket that
// sends no frame within opts.PongTimeout of a ping is taken for dead. live
// says it got through the catch-up.
func (f *feed) session(ctx context.Context, so *socket, first *wire.ChangesResponse, cursor *int64) (live bool, err error) {
	if err := f.catchUp(ctx, first, cursor); err != nil {
		return false, err
	}
	opts := f.s.opts
	ping := time.NewTicker(opts.Ping)
	defer ping.Stop()
	var pongDue <-chan time.Time
	var pinged int64
	for {
		f.s.step(*cursor, "") // waiting for billet's pushes is not stuck
		select {
		case p, ok := <-so.frames:
			if !ok {
				return true, so.err
			}
			switch p.Type {
			case wire.PushChanges:
				f.s.pushed.Store(time.Now().UnixNano())
				for _, b := range p.Batches {
					if b.Seq > *cursor+1 {
						if err := f.catchUp(ctx, nil, cursor); err != nil {
							return true, err
						}
					}
					if err := f.deliver(ctx, b, cursor); err != nil {
						return true, err
					}
				}
			case wire.PushReload:
				we := p.Error
				if we == nil || we.Code != wire.CodeReload {
					we = &wire.Error{Code: wire.CodeReload, Message: "the server can no longer catch the feed up"}
				}
				return true, endFeed{we}
			case wire.PushError:
				var err error = errors.New("the state websocket ended the feed")
				if p.Error != nil {
					err = p.Error
				}
				return true, endFeed{err}
			}
		case <-ping.C:
			wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err := so.ws.Write(wctx, websocket.MessageText, []byte(wire.PingFrame))
			cancel()
			if err != nil {
				return true, fmt.Errorf("ping the state websocket: %w", err)
			}
			if pongDue == nil {
				pinged = time.Now().UnixNano()
				pongDue = time.After(opts.PongTimeout)
			}
		case <-pongDue:
			if so.lastRead.Load() < pinged {
				return true, fmt.Errorf("the state websocket answered no ping in %s", opts.PongTimeout)
			}
			pongDue = nil
		case <-ctx.Done():
			return true, ctx.Err()
		}
	}
}

// deliver hands b on when it is past the cursor, its key-only changes filled
// with a get first, and moves the cursor to it. A key-only change whose item
// the get no longer finds is dropped (a later batch carries its delete), and
// a batch left with no change moves the cursor without being handed on. A
// get older than its change is errStale. No key-only change reaches the
// tool.
func (f *feed) deliver(ctx context.Context, b wire.Batch, cursor *int64) error {
	if b.Seq <= *cursor {
		return nil
	}
	changes := make([]wire.Change, 0, len(b.Changes))
	for _, c := range b.Changes {
		if !c.KeyOnly {
			changes = append(changes, c)
			continue
		}
		f.s.step(*cursor, "feed: reading key-only change %s of batch %d", c.Item.Key, b.Seq)
		it, err := f.s.Get(ctx, c.Item.Key)
		switch {
		case errors.Is(err, store.ErrNotFound):
		case err != nil:
			return err
		case it.Seq < c.Item.Seq:
			return errStale
		default:
			changes = append(changes, wire.Change{Item: it})
		}
	}
	if len(changes) == 0 {
		*cursor = b.Seq
		return nil
	}
	b.Changes = changes
	f.s.step(*cursor, "feed: handing batch %d to the copy", b.Seq)
	select {
	case f.out <- b:
		*cursor = b.Seq
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
