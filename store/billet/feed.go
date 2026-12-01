package billet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"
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
	ws     *websocket.Conn
	frames chan wire.Push
	err    error // set before frames closes
	cancel context.CancelFunc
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
	hc := *s.c.http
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
func (s *Store) Changes(ctx context.Context, after int64) (store.Feed, error) {
	fctx, cancel := context.WithCancel(ctx)
	so, err := s.connect(fctx)
	if err != nil {
		cancel()
		return nil, err
	}
	var first wire.ChangesResponse
	if err := s.call(fctx, wire.OpChanges, wire.ChangesRequest{After: after}, &first); err != nil {
		so.close()
		cancel()
		return nil, err
	}
	f := &feed{s: s, out: make(chan wire.Batch), cancel: cancel}
	s.mu.Lock()
	s.feeds[f] = struct{}{}
	s.mu.Unlock()
	go f.run(fctx, so, &first, after)
	return f, nil
}

// endFeed is an error that ends the feed rather than reconnecting.
type endFeed struct{ err error }

func (e endFeed) Error() string { return e.err.Error() }

// retryable says whether a feed connects again after err: a network error,
// a closed socket, a 5xx, 408, 429, busy or a code it does not know; not a
// refusal of the call (bad request, too large, no grant, forbidden, ...),
// the reload answer or an error frame.
func retryable(err error) bool {
	var end endFeed
	if errors.As(err, &end) {
		return false
	}
	var we *wire.Error
	if errors.As(err, &we) {
		switch we.Code {
		case wire.CodeBadRequest, wire.CodeTooLarge, wire.CodeConditionFailed, wire.CodeNotFound,
			wire.CodeNoGrant, wire.CodeForbidden, wire.CodeReload:
			return false
		}
		return true
	}
	var r *Refusal
	if errors.As(err, &r) {
		return r.Status >= 500 || r.Status == http.StatusRequestTimeout || r.Status == http.StatusTooManyRequests
	}
	return true
}

func (f *feed) run(ctx context.Context, so *socket, first *wire.ChangesResponse, cursor int64) {
	defer close(f.out)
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
		for {
			if ctx.Err() != nil {
				f.end(ctx.Err())
				return
			}
			if !retryable(err) {
				var end endFeed
				if errors.As(err, &end) {
					err = end.err
				}
				f.end(err)
				return
			}
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				continue
			}
			backoff = min(2*backoff, opts.MaxBackoff)
			if so, err = f.s.connect(ctx); err == nil {
				break
			}
		}
	}
}

// session reads the changes after the cursor (first, then page by page),
// then hands on pushed batches past it, pinging every opts.Ping, until the
// socket closes or the feed ends. live says it got through the catch-up.
func (f *feed) session(ctx context.Context, so *socket, first *wire.ChangesResponse, cursor *int64) (live bool, err error) {
	page := first
	for {
		if page == nil {
			page = &wire.ChangesResponse{}
			if err := f.s.call(ctx, wire.OpChanges, wire.ChangesRequest{After: *cursor}, page); err != nil {
				if errors.Is(err, store.ErrReload) {
					return false, endFeed{err}
				}
				return false, err
			}
		}
		for _, b := range page.Batches {
			if err := f.deliver(ctx, b, cursor); err != nil {
				return false, err
			}
		}
		if !page.More {
			break
		}
		page = nil
	}
	ping := time.NewTicker(f.s.opts.Ping)
	defer ping.Stop()
	for {
		select {
		case p, ok := <-so.frames:
			if !ok {
				return true, so.err
			}
			switch p.Type {
			case wire.PushChanges:
				for _, b := range p.Batches {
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
		case <-ctx.Done():
			return true, ctx.Err()
		}
	}
}

// deliver hands b on when it is past the cursor, its key-only changes filled
// with a get first, and moves the cursor to it. A key-only change whose item
// is gone by the get stays key-only: a later batch carries its delete.
func (f *feed) deliver(ctx context.Context, b wire.Batch, cursor *int64) error {
	if b.Seq <= *cursor {
		return nil
	}
	b.Changes = slices.Clone(b.Changes)
	for i, c := range b.Changes {
		if !c.KeyOnly {
			continue
		}
		it, err := f.s.Get(ctx, c.Item.Key)
		switch {
		case errors.Is(err, store.ErrNotFound):
		case err != nil:
			return err
		default:
			b.Changes[i] = wire.Change{Item: it}
		}
	}
	select {
	case f.out <- b:
		*cursor = b.Seq
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
