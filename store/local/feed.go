package local

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// feed is one Changes subscription. Writers append to its queue and never
// wait on the reader; its pump hands the queue on to C in order.
type feed struct {
	s    *Store
	out  chan wire.Batch
	wake chan struct{}
	done chan struct{}

	mu    sync.Mutex
	queue []wire.Batch
	err   error
	ended bool
}

var _ store.Feed = (*feed)(nil)

func (f *feed) C() <-chan wire.Batch { return f.out }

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

func (f *feed) push(cs []wire.Batch) {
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
		var next []wire.Batch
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

// byKey is the order of the changes within a batch, on both the backlog and
// the live path: partition key, then sort key (the backlog's ORDER BY).
func byKey(a, b wire.Item) int {
	if c := strings.Compare(a.PK, b.PK); c != 0 {
		return c
	}
	return strings.Compare(a.SK, b.SK)
}

// publish hands a committed write's items to every feed as one batch. The caller holds
// s.mu, so feeds get writes in commit order.
func (s *Store) publish(items []wire.Item) {
	if len(items) == 0 {
		return
	}
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, byKey)
	b := wire.Batch{Seq: sorted[0].Seq, Changes: make([]wire.Change, len(sorted))}
	for i, it := range sorted {
		b.Changes[i] = wire.Change{Item: it}
	}
	for f := range s.subs {
		f.push([]wire.Batch{b})
	}
}

// Changes feeds every write after the cursor after as one batch, then each
// write as it commits. The backlog is read and the feed joins the subscribers
// under s.mu, which every write holds from its commit through its hand-off,
// so no write falls between the two and none comes twice. Cursor 0 is the
// snapshot, in one batch marked Snapshot with Seq the head (its From), and
// never reloads; the reload cases are wire.ChangesRequest's.
func (s *Store) Changes(ctx context.Context, after int64) (store.Feed, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var head, purged int64
	if err := s.db.QueryRowContext(ctx, "SELECT seq, purged FROM store_counter WHERE tool = ?", s.tool).Scan(&head, &purged); err != nil {
		return nil, err
	}
	switch {
	case after > head:
		return nil, &wire.Error{Code: wire.CodeReload, From: head,
			Message: fmt.Sprintf("cursor %d is past the newest sequence %d: read everything, then follow changes after %d", after, head, head)}
	case after > 0 && after < purged:
		return nil, &wire.Error{Code: wire.CodeReload, From: purged,
			Message: fmt.Sprintf("changes up to %d are no longer kept: read everything, then follow changes after %d", purged, purged)}
	}
	q := "SELECT " + itemCols + " FROM store_items WHERE tool = ? AND seq > ? ORDER BY seq, pk, sk"
	if after == 0 {
		q = "SELECT " + itemCols + " FROM store_items WHERE tool = ? AND seq > ? AND deleted = 0 ORDER BY pk, sk"
	}
	rows, err := s.db.QueryContext(ctx, q, s.tool, after)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	f := &feed{s: s, out: make(chan wire.Batch), wake: make(chan struct{}, 1), done: make(chan struct{})}
	if after == 0 {
		f.queue = []wire.Batch{{Seq: head, Snapshot: true, Changes: []wire.Change{}}}
	}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		if after == 0 {
			f.queue[0].Changes = append(f.queue[0].Changes, wire.Change{Item: it})
		} else if n := len(f.queue); n > 0 && f.queue[n-1].Seq == it.Seq {
			f.queue[n-1].Changes = append(f.queue[n-1].Changes, wire.Change{Item: it})
		} else {
			f.queue = append(f.queue, wire.Batch{Seq: it.Seq, Changes: []wire.Change{{Item: it}}})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.subs[f] = struct{}{}
	go f.pump(ctx)
	return f, nil
}
