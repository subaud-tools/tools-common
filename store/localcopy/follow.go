package localcopy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// snapshotChunk is how many of a snapshot's items go in one transaction,
// so the first fill reports its progress as it goes.
const snapshotChunk = 500

// run is the copy's follower: billet's Changes from the copy's cursor,
// each batch applied into the copy, until the store closes. billet's feed
// reconnects and catches up by itself; run opens it again when it ends,
// after a wait, and on ErrReload fills a fresh copy beside the old one and
// swaps it in. refill says to start with that.
func (s *Store) run(refill bool) {
	defer close(s.done)
	backoff := s.opts.MinRetry
	for s.ctx.Err() == nil {
		var target *local.Store
		var cursor int64
		if refill {
			at := s.at()
			s.logf("refill started at cursor %d: filling a fresh copy beside the copy from billet's snapshot", at)
			s.step(follower, at, "refilling: opening a fresh copy")
			fresh, err := s.fresh()
			s.idle(follower)
			if err != nil {
				s.retry(&backoff, "refill at cursor %d: open a fresh copy: %v", at, err)
				continue
			}
			target = fresh
		} else {
			s.stepAt(follower, "reading the copy's cursor")
			s.mu.RLock()
			target = s.cur
			at, err := target.Cursor(s.ctx)
			s.mu.RUnlock()
			s.idle(follower)
			if err != nil {
				s.retry(&backoff, "read the copy's cursor: %v", err)
				continue
			}
			cursor = at
		}
		applied, swapped, err := s.session(target, cursor, refill)
		s.idle(follower)
		if refill && !swapped {
			_ = target.Close()
			_ = removeDB(s.path + ".refill")
		}
		if swapped {
			refill = false
		}
		if applied {
			backoff = s.opts.MinRetry
		}
		if s.ctx.Err() != nil {
			return
		}
		s.state.Lock()
		if !s.filled && err != nil && !errors.Is(err, store.ErrReload) {
			s.failed = err
			s.signal()
		}
		s.state.Unlock()
		if errors.Is(err, store.ErrReload) && !refill {
			refill = true
			continue
		}
		if s.followMove(s.ctx, err) {
			backoff = s.opts.MinRetry
			continue // a collection's copy follows it to where it moved
		}
		s.retry(&backoff, "follower's feed ended at cursor %d: %v; reopening it", s.at(), err)
	}
}

// at is the copy's cursor: billet's sequence it has applied.
func (s *Store) at() int64 {
	s.state.Lock()
	defer s.state.Unlock()
	return s.cursor
}

// pause waits out the backoff, or until the store closes, and doubles it.
func (s *Store) pause(backoff *time.Duration) {
	select {
	case <-time.After(*backoff):
	case <-s.ctx.Done():
	}
	*backoff = min(2**backoff, s.opts.MaxRetry)
}

// session follows billet from the cursor into target until the feed ends.
// Refilling, target is the fresh copy, swapped in once it holds the
// snapshot; until then the copy the tool reads doesn't move. applied says a
// batch landed; swapped that the fresh copy was swapped in.
func (s *Store) session(target *local.Store, cursor int64, refilling bool) (applied, swapped bool, err error) {
	s.step(follower, cursor, "connecting to billet's feed and reading its first page")
	f, err := s.remote.Changes(s.ctx, cursor)
	s.idle(follower)
	if err != nil {
		return false, false, err
	}
	defer func() { _ = f.Close() }()
	for b := range f.C() {
		seq, err := s.apply(target, b, cursor)
		s.idle(follower)
		if err != nil {
			if s.ctx.Err() == nil {
				s.logf("apply batch %d at cursor %d: %v", b.Seq, cursor, err)
			}
			return applied, swapped, err
		}
		applied = true
		s.state.Lock()
		s.failed = nil
		s.state.Unlock()
		if refilling && !swapped {
			if !b.Snapshot {
				continue
			}
			s.step(follower, cursor, "swapping the fresh copy in")
			next, err := s.swap(target)
			s.idle(follower)
			if err == nil {
				s.logf("fresh copy swapped in at cursor %d", b.Seq)
			}
			var notCarried *carryError
			var stale *staleRefill
			if errors.As(err, &notCarried) || errors.As(err, &stale) {
				return applied, false, err
			}
			if err != nil {
				return applied, true, err
			}
			target = next
			swapped = true
		}
		s.advance(b, seq)
		cursor = b.Seq
	}
	return applied, swapped, f.Err()
}

// advance moves the copy's cursor to b, which landed at the copy's seq (0
// when nothing landed), and wakes the writes waiting on it.
func (s *Store) advance(b wire.Batch, seq int64) {
	s.state.Lock()
	defer s.state.Unlock()
	s.cursor = b.Seq
	if s.opts.Logf != nil {
		s.steps.moved(b.Seq)
	}
	if s.waiters > 0 && seq > 0 {
		s.log = append(s.log, landing{bseq: b.Seq, seq: seq})
	}
	if b.Snapshot {
		s.filled = true
	}
	s.signal()
}

// apply applies b into target, each changed printed file's bytes fetched
// first. A snapshot goes in chunks, counted for Fill until the copy is
// filled; only its last chunk is marked Snapshot, so a copy whose fill was
// cut off is never taken for filled. It returns the copy sequence the
// batch's last landing took, 0 when nothing landed.
// cursor is billet's sequence target holds, for the follower's step.
func (s *Store) apply(target *local.Store, b wire.Batch, cursor int64) (int64, error) {
	if !b.Snapshot {
		files, err := s.fetch(target, b.Changes, b.Seq, cursor)
		if err != nil {
			return 0, err
		}
		s.step(follower, cursor, "applying batch %d", b.Seq)
		return target.Apply(s.ctx, b, files)
	}
	var last int64
	for i := 0; ; i += snapshotChunk {
		end := min(i+snapshotChunk, len(b.Changes))
		part := wire.Batch{Seq: b.Seq, Changes: b.Changes[i:end], Snapshot: end == len(b.Changes)}
		files, err := s.fetch(target, part.Changes, b.Seq, cursor)
		if err != nil {
			return 0, err
		}
		s.step(follower, cursor, "applying batch %d: the snapshot's items %d to %d of %d", b.Seq, i+1, end, len(b.Changes))
		seq, err := target.Apply(s.ctx, part, files)
		if err != nil {
			return 0, err
		}
		if seq > 0 {
			last = seq
		}
		s.state.Lock()
		if !s.filled {
			s.applied += end - i
			s.signal()
		}
		s.state.Unlock()
		if part.Snapshot {
			return last, nil
		}
	}
}

// fetch reads from billet the bytes of each printed file whose pointer
// changes and whose bytes target doesn't hold already (the same hash): a
// failed read is tried again, holding the cursor, until it lands or the
// store closes. A file billet no longer has is left out; its tombstone
// follows. bseq is the batch's sequence and cursor billet's sequence target
// holds, for the follower's step and log.
func (s *Store) fetch(target *local.Store, changes []wire.Change, bseq, cursor int64) (map[string][]byte, error) {
	var files map[string][]byte
	for _, c := range changes {
		if c.Item.PK != wire.FilePartition || c.Item.Deleted {
			continue
		}
		path := c.Item.SK
		var want, have wire.FilePointer
		_ = json.Unmarshal(c.Item.Data, &want)
		if _, held, err := target.GetFile(s.ctx, path); err == nil && json.Unmarshal(held.Data, &have) == nil && want.Hash != "" && have.Hash == want.Hash {
			continue
		}
		backoff := s.opts.MinRetry
		s.step(follower, cursor, "fetching file %s for batch %d", path, bseq)
		for {
			data, _, err := s.remote.GetFile(s.ctx, path)
			if err == nil {
				if files == nil {
					files = map[string][]byte{}
				}
				files[path] = data
				break
			}
			if errors.Is(err, store.ErrNotFound) {
				break
			}
			if s.ctx.Err() != nil {
				return nil, s.ctx.Err()
			}
			s.retry(&backoff, "fetch %s for batch %d at cursor %d: %v", path, bseq, cursor, err)
		}
	}
	return files, nil
}

// fresh opens an empty copy beside the copy, at <path>.refill, following
// the same workspace and numbering on from the copy's sequence, so no
// sequence a tool holds goes backwards.
func (s *Store) fresh() (*local.Store, error) {
	path := s.path + ".refill"
	if err := removeDB(path); err != nil {
		return nil, err
	}
	s.mu.RLock()
	head, err := s.cur.Head(s.ctx)
	s.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	st, err := local.Open(s.ctx, path, s.tool, s.opts.Local)
	if err != nil {
		return nil, err
	}
	if err := st.SetFollow(s.ctx, s.following()); err != nil {
		_ = st.Close()
		return nil, err
	}
	if err := st.SetHead(s.ctx, head); err != nil {
		_ = st.Close()
		return nil, err
	}
	return st, nil
}

// swap puts the fresh copy, which holds billet's snapshot, in the old
// one's place, under the store's lock so no read sees neither: the
// waiting changes are carried into it, the old is
// closed, the fresh one moved to the copy's path and opened there. Every
// feed the tool opened on the old copy ends with ErrReload. It returns the
// copy now at the path.
func (s *Store) swap(fresh *local.Store) (*local.Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A refill made for the address the copy followed before its
	// collection moved is dropped: the follower fills again there.
	was, _, err := fresh.Follow(s.ctx)
	if err != nil {
		return nil, &carryError{err}
	}
	now, _, err := s.cur.Follow(s.ctx)
	if err != nil {
		return nil, &carryError{err}
	}
	if was.Address != now.Address {
		return nil, &staleRefill{was: was.Address, now: now.Address}
	}
	// The changes waiting for billet go with the copy.
	if err := fresh.Carry(s.ctx, s.cur); err != nil {
		return nil, &carryError{err}
	}
	s.state.Lock()
	for f := range s.feeds {
		f.mu.Lock()
		f.reload = true
		f.mu.Unlock()
	}
	s.feeds = map[*feed]struct{}{}
	s.state.Unlock()
	_ = s.cur.Close()
	moved := fresh.Close()
	for _, suffix := range []string{"-wal", "-shm"} {
		if moved != nil {
			break
		}
		if err := os.Remove(s.path + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			moved = err
		}
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if moved != nil {
			break
		}
		if err := os.Rename(s.path+".refill"+suffix, s.path+suffix); err != nil && (suffix == "" || !errors.Is(err, fs.ErrNotExist)) {
			moved = err
		}
	}
	// Whichever copy is at the path now, the tool reads it: the fresh one,
	// or the old one when the move failed (the follower fills again).
	cur, err := local.Open(context.Background(), s.path, s.tool, s.opts.Local)
	if err != nil {
		return nil, err
	}
	s.cur = cur
	if moved != nil {
		return nil, moved
	}
	return cur, nil
}

// removeDB removes the database at path and the files SQLite keeps beside
// it.
func removeDB(path string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// staleRefill is a swap that didn't happen: the fresh copy was filled from
// the address the copy followed before its collection moved.
type staleRefill struct{ was, now string }

func (e *staleRefill) Error() string {
	return fmt.Sprintf("the fresh copy was filled from %s, but the collection moved to %s: filling again there", e.was, e.now)
}

// carryError is a swap that didn't happen: the waiting changes could not
// be carried into the fresh copy, and the old one stays.
type carryError struct{ err error }

func (e *carryError) Error() string {
	return "carry the waiting changes into the fresh copy: " + e.err.Error()
}
func (e *carryError) Unwrap() error { return e.err }
