package local

import (
	"context"
	"fmt"
	"sync"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// feed is one Changes subscription. Writers append to its queue and never
// wait on the reader; its pump hands the queue on to C in order.
type feed struct {
	s    *Store
	out  chan wire.Change
	wake chan struct{}
	done chan struct{}

	mu    sync.Mutex
	queue []wire.Change
	err   error
	ended bool
}

var _ store.Feed = (*feed)(nil)

func (f *feed) C() <-chan wire.Change { return f.out }

// Err says why C closed: nil after Close, the context's error when it ended.
func (f *feed) Err() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

// Close ends the feed.
func (f *feed) Close() error {
	f.s.unsubscribe(f)
	f.end(nil)
	return nil
}

// end stops the pump, which then closes C; the first reason wins.
func (f *feed) end(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ended {
		return
	}
	f.ended, f.err = true, err
	close(f.done)
}

func (f *feed) push(cs []wire.Change) {
	f.mu.Lock()
	f.queue = append(f.queue, cs...)
	f.mu.Unlock()
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

func (f *feed) pump(ctx context.Context) {
	defer close(f.out)
	for {
		f.mu.Lock()
		var next []wire.Change
		next, f.queue = f.queue, nil
		f.mu.Unlock()
		for _, c := range next {
			select {
			case f.out <- c:
			case <-f.done:
				return
			case <-ctx.Done():
				f.s.unsubscribe(f)
				f.end(ctx.Err())
				return
			}
		}
		if len(next) > 0 {
			continue
		}
		select {
		case <-f.wake:
		case <-f.done:
			return
		case <-ctx.Done():
			f.s.unsubscribe(f)
			f.end(ctx.Err())
			return
		}
	}
}

func (s *Store) unsubscribe(f *feed) {
	s.mu.Lock()
	delete(s.subs, f)
	s.mu.Unlock()
}

// publish hands a committed write's items to every feed. The caller holds
// s.mu, so feeds get writes in commit order.
func (s *Store) publish(items []wire.Item) {
	if len(items) == 0 {
		return
	}
	cs := make([]wire.Change, len(items))
	for i, it := range items {
		cs[i] = wire.Change{Item: it}
	}
	for f := range s.subs {
		f.push(cs)
	}
}

// Changes feeds every change after the cursor after, then each write as it
// commits. The backlog is read and the feed joins the subscribers under s.mu,
// which every write holds from its commit through its hand-off, so no write
// falls between the two and none comes twice. A cursor before the newest
// purged tombstone is the reload answer, whose From is that tombstone's
// sequence.
func (s *Store) Changes(ctx context.Context, after int64) (store.Feed, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var purged int64
	if err := s.db.QueryRowContext(ctx, "SELECT purged FROM store_counter WHERE tool = ?", s.tool).Scan(&purged); err != nil {
		return nil, err
	}
	if after < purged {
		return nil, &wire.Error{Code: wire.CodeReload, From: purged,
			Message: fmt.Sprintf("changes up to %d are no longer kept: read everything, then follow changes after %d", purged, purged)}
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+itemCols+" FROM store_items WHERE tool = ? AND seq > ? ORDER BY seq, pk, sk", s.tool, after)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	f := &feed{s: s, out: make(chan wire.Change), wake: make(chan struct{}, 1), done: make(chan struct{})}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		f.queue = append(f.queue, wire.Change{Item: it})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.subs[f] = struct{}{}
	go f.pump(ctx)
	return f, nil
}
