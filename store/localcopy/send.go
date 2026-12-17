package localcopy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// sender is the copy's one sender: it forwards the waiting change Next
// picks (record changes ahead of earlier files they don't depend on, each
// in its own order), records billet's answer, and goes on to the next,
// until the store closes. Out of reach or busy, it tries
// again after the follower's backoff. A change sent before with no answer
// (no answer came back, or a restart) is first looked for in billet.
func (s *Store) sender() {
	defer close(s.sent)
	backoff := s.opts.MinRetry
	for s.ctx.Err() == nil {
		s.stepAt(sender, "reading the next change to send")
		s.mu.RLock()
		f, ok, err := s.cur.Next(s.ctx)
		s.mu.RUnlock()
		s.idle(sender)
		if err != nil {
			s.retry(&backoff, "sender: read the next change to send at cursor %d: %v", s.at(), err)
			continue
		}
		if !ok {
			select {
			case <-s.wake:
			case <-s.ctx.Done():
				return
			}
			continue
		}
		s.stepAt(sender, "sending change %d to billet and waiting on its answer", f.ID)
		err = s.forward(f)
		s.idle(sender)
		if err != nil {
			if s.ctx.Err() != nil {
				return
			}
			s.retry(&backoff, "sender: change %d not sent to billet at cursor %d: %v", f.ID, s.at(), err)
			continue
		}
		backoff = s.opts.MinRetry
	}
}

// forward sends one change to billet and records billet's answer. Its
// error is one to try again after: billet out of reach or busy.
func (s *Store) forward(f local.Forward) error {
	if f.Tries > 0 {
		seq, found, err := s.lookup(f)
		if err != nil {
			return err
		}
		if found {
			return s.answered(f.ID, seq)
		}
	}
	s.mu.RLock()
	err := s.cur.Tried(s.ctx, f.ID)
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	var seq int64
	if f.File != nil {
		var it wire.Item
		if it, err = s.remote.PutFile(s.ctx, f.File.Path, f.File.Data); err == nil {
			seq = it.Seq
		}
	} else {
		seq, err = s.remote.Write(s.ctx, f.Write)
	}
	if err == nil {
		return s.answered(f.ID, seq)
	}
	err = unreachable(err)
	var mv *wire.Error
	// A change the tool sent naming a handoff number that the collection's
	// authority itself refuses as moved names a number gone by: it is
	// handed back as refused, once (one that named none was stamped with
	// the number held when sent, and is read again by billet's store).
	named := f.File == nil && f.Write.Handoff != 0
	if s.dial != nil && errors.As(err, &mv) && mv.Code == wire.CodeMoved && !(named && mv.Where == s.following().Address) {
		if s.followMove(s.ctx, err) {
			return nil // sent again, to the collection's new authority
		}
		// A move the copy can't follow yet never drops the change: it
		// waits, and is tried again after the backoff.
		return err
	}
	var we *wire.Error
	if !errors.As(err, &we) || errors.Is(err, store.ErrBusy) || errors.Is(err, store.ErrUnavailable) {
		return err
	}
	// billet refused it: it leaves the copy, with what rested on it, and
	// goes back to the tool once the copy has caught up.
	target, err := s.target(f, we)
	if err != nil {
		return err
	}
	s.mu.RLock()
	err = s.cur.Refuse(s.ctx, f.ID, we, target)
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	s.state.Lock()
	s.signal()
	s.state.Unlock()
	return nil
}

// target is billet's sequence of the key whose condition billet refused f
// on, read from billet: the copy holds what refused f once its cursor
// reaches it. 0 when the refusal names no condition or billet holds no
// item there. Out of reach, it tries again after the backoff, the change
// still next in line.
func (s *Store) target(f local.Forward, we *wire.Error) (int64, error) {
	if we.Code != wire.CodeConditionFailed || we.Op == nil || *we.Op < 0 || *we.Op >= len(f.Write.Ops) {
		return 0, nil
	}
	k := f.Write.Ops[*we.Op].Delete
	if p := f.Write.Ops[*we.Op].Put; p != nil {
		k = &p.Key
	}
	backoff := s.opts.MinRetry
	for {
		it, err := s.remote.Get(s.ctx, *k)
		if errors.Is(err, store.ErrNotFound) {
			return 0, nil
		}
		if err == nil {
			return it.Seq, nil
		}
		err = unreachable(err)
		if !errors.Is(err, store.ErrBusy) && !errors.Is(err, store.ErrUnavailable) {
			return 0, err
		}
		if s.ctx.Err() != nil {
			return 0, s.ctx.Err()
		}
		s.retry(&backoff, "sender: read %s, which refused change %d, at cursor %d: %v", k, f.ID, s.at(), err)
	}
}

// OnRefused sets fn to receive each change billet refused, in order, once
// the copy holds what refused it, refusals kept from before a restart
// included. fn returning nil forgets one; an error keeps it, to hand again
// after the follower's backoff. Setting it again replaces fn.
func (s *Store) OnRefused(fn func(context.Context, store.Refusal) error) {
	s.state.Lock()
	defer s.state.Unlock()
	s.refused = fn
	s.signal()
}

// deliver hands the refusals that are ready to the tool's function, one at
// a time, in order, until the store closes. It wakes whenever the copy
// moves.
func (s *Store) deliver() {
	defer close(s.delivered)
	backoff := s.opts.MinRetry
	for s.ctx.Err() == nil {
		s.state.Lock()
		fn, moved := s.refused, s.moved
		s.state.Unlock()
		if fn != nil {
			s.mu.RLock()
			rs, ids, err := s.cur.Ready(s.ctx)
			s.mu.RUnlock()
			failed := err != nil
			for i := 0; i < len(rs) && !failed; i++ {
				if err := fn(s.ctx, rs[i]); err != nil {
					failed = true
					break
				}
				s.mu.RLock()
				failed = s.cur.Settle(s.ctx, ids[i]) != nil
				s.mu.RUnlock()
			}
			if failed {
				s.pause(&backoff)
				continue
			}
			backoff = s.opts.MinRetry
			if len(rs) > 0 {
				continue
			}
		}
		select {
		case <-moved:
		case <-s.ctx.Done():
			return
		}
	}
}

// answered records billet's answer and wakes a Write waiting on it.
func (s *Store) answered(id, seq int64) error {
	s.mu.RLock()
	err := s.cur.Answered(s.ctx, id, seq)
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	if s.opts.Logf != nil {
		s.steps.answered(id, seq)
	}
	s.state.Lock()
	s.signal()
	s.state.Unlock()
	return nil
}

// lookup looks for a change sent before in billet: when every put of it
// holds its data at one sequence past every sequence the change was
// conditioned on, billet applied it, at that sequence. A change of deletes
// alone is looked for by its tombstones (deletes).
func (s *Store) lookup(f local.Forward) (int64, bool, error) {
	if f.File != nil {
		return s.file(f)
	}
	var at, past int64
	puts := false
	for _, op := range f.Write.Ops {
		if op.If != nil {
			past = max(past, op.If.Seq)
		}
		puts = puts || op.Put != nil
	}
	if !puts {
		return s.deletes(f, past)
	}
	for _, op := range f.Write.Ops {
		if op.Put == nil {
			continue
		}
		it, err := s.remote.Get(s.ctx, op.Put.Key)
		if errors.Is(err, store.ErrNotFound) {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, unreachable(err)
		}
		if (at != 0 && it.Seq != at) || it.Seq <= past || !sameItem(*op.Put, it) {
			return 0, false, nil
		}
		at = it.Seq
	}
	return at, at != 0, nil
}

// deletes looks for a change of deletes alone sent before in billet
// (DCSN4): billet applied it when every key it deletes is a tombstone, all
// at one sequence, in billet's changes after past, the newest sequence the
// change was conditioned on, and no later change wrote the key again. A
// key written since, a key with no tombstone there, or tombstones at
// different sequences mean it wasn't, and it is sent again. A change
// conditioned on no sequence (past 0) has no changes to read, as those
// after 0 are a snapshot with no tombstones: it is sent again, which
// deletes nothing more. billet having purged the tombstones (ErrReload)
// counts as not found too.
func (s *Store) deletes(f local.Forward, past int64) (int64, bool, error) {
	if past == 0 {
		return 0, false, nil
	}
	want := map[wire.Key]bool{}
	for _, op := range f.Write.Ops {
		want[*op.Delete] = true
	}
	last := map[wire.Key]wire.Change{} // each key's newest change after past
	for cursor := past; ; {
		page, err := s.remote.ChangesAfter(s.ctx, cursor)
		if errors.Is(err, store.ErrReload) {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, unreachable(err)
		}
		for _, b := range page.Batches {
			for _, c := range b.Changes {
				if want[c.Item.Key] {
					last[c.Item.Key] = c
				}
			}
			cursor = max(cursor, b.Seq)
		}
		if !page.More || len(page.Batches) == 0 {
			break
		}
	}
	var at int64
	for k := range want {
		c, ok := last[k]
		if !ok || c.KeyOnly || !c.Item.Deleted || c.Item.Seq <= past || (at != 0 && c.Item.Seq != at) {
			return 0, false, nil
		}
		at = c.Item.Seq
	}
	return at, at != 0, nil
}

// file looks for a file sent before in billet: billet applied it when
// its pointer there has the file's hash at a sequence past the one billet
// held when the change was made.
func (s *Store) file(f local.Forward) (int64, bool, error) {
	var want, have wire.FilePointer
	if err := json.Unmarshal(f.Write.Ops[0].Put.Data, &want); err != nil {
		return 0, false, err
	}
	it, err := s.remote.Get(s.ctx, wire.FileKey(f.File.Path))
	if errors.Is(err, store.ErrNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, unreachable(err)
	}
	if it.Seq <= f.File.After || json.Unmarshal(it.Data, &have) != nil || have.Hash != want.Hash {
		return 0, false, nil
	}
	return it.Seq, true, nil
}

// sameItem says billet's it holds what put put: its data, as JSON, and its
// index keys.
func sameItem(put, it wire.Item) bool {
	if !reflect.DeepEqual(put.Index1, it.Index1) || !reflect.DeepEqual(put.Index2, it.Index2) {
		return false
	}
	var a, b any
	if json.Unmarshal(put.Data, &a) != nil || json.Unmarshal(it.Data, &b) != nil {
		return string(put.Data) == string(it.Data)
	}
	return reflect.DeepEqual(a, b)
}

// poke wakes the sender.
func (s *Store) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// answers waits until billet has answered every change Send made before
// now.
func (s *Store) answers(ctx context.Context) error {
	s.mu.RLock()
	newest, err := s.cur.Newest(ctx)
	s.mu.RUnlock()
	if err != nil || newest == 0 {
		return err
	}
	for {
		s.state.Lock()
		moved := s.moved
		s.state.Unlock()
		s.mu.RLock()
		n, err := s.cur.Unanswered(ctx, newest)
		s.mu.RUnlock()
		if err != nil || n == 0 {
			return err
		}
		select {
		case <-moved:
		case <-ctx.Done():
			return &wire.Error{Code: wire.CodeUnavailable, Message: fmt.Sprintf("%d changes made before it still wait for billet (%v): nothing was written", n, ctx.Err())}
		case <-s.sent:
			return errClosed
		}
	}
}
