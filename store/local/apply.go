package local

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/subaud-tools/tools-common/store/wire"
)

// Follow is the billet workspace a copy of its state follows, recorded in
// the database: a database with no follow record is a plain local
// database. Filled says the copy has held billet's snapshot once.
type Follow struct {
	Address   string
	Workspace string
	Filled    bool
}

// Follow reads the follow record; false when there is none.
func (s *Store) Follow(ctx context.Context) (Follow, bool, error) {
	var f Follow
	err := s.db.QueryRowContext(ctx, "SELECT address, workspace, filled FROM store_follow WHERE tool = ?", s.tool).Scan(&f.Address, &f.Workspace, &f.Filled)
	if errors.Is(err, sql.ErrNoRows) {
		return Follow{}, false, nil
	}
	return f, err == nil, err
}

// SetFollow records f as the workspace the database follows, replacing any
// record there.
func (s *Store) SetFollow(ctx context.Context, f Follow) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO store_follow(tool, address, workspace, filled) VALUES (?, ?, ?, ?)
		ON CONFLICT(tool) DO UPDATE SET address = excluded.address, workspace = excluded.workspace, filled = excluded.filled`,
		s.tool, f.Address, f.Workspace, f.Filled)
	return err
}

// ClearFollow removes the follow record, making the database a plain local
// one, and moves its sequence up to the newest item's, so a write numbers
// on from billet's last sequence.
func (s *Store) ClearFollow(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE store_counter SET seq = MAX(seq, (SELECT COALESCE(MAX(seq), 0) FROM store_items WHERE tool = ?)) WHERE tool = ?`, s.tool, s.tool); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM store_follow WHERE tool = ?", s.tool)
		return err
	})
}

// Head is the store's sequence: its newest write's, or for a copy, the
// copy's own, which every batch of billet's it applies moves on by one.
func (s *Store) Head(ctx context.Context) (int64, error) {
	var head int64
	err := s.db.QueryRowContext(ctx, "SELECT seq FROM store_counter WHERE tool = ?", s.tool).Scan(&head)
	return head, err
}

// SetHead moves the store's sequence up to seq, so a fresh copy numbers on
// from the copy it replaces.
func (s *Store) SetHead(ctx context.Context, seq int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "UPDATE store_counter SET seq = MAX(seq, ?) WHERE tool = ?", seq, s.tool)
	return err
}

// Cursor is the last batch of billet's the copy applied, in billet's
// numbers: where its follower goes on from. 0 for a store with no follow
// record.
func (s *Store) Cursor(ctx context.Context) (int64, error) {
	var cursor int64
	err := s.db.QueryRowContext(ctx, "SELECT cursor FROM store_follow WHERE tool = ?", s.tool).Scan(&cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return cursor, err
}

// Translate rewrites w's conditions from the copy's sequences to billet's,
// for a write sent to billet: each If{Seq} names the version the copy
// holds at that sequence, by billet's sequence. A condition the copy
// already fails is store.ErrConditionFailed, naming its op, as a local
// write's would be; one on a change billet hasn't answered yet is
// store.ErrBusy.
func (s *Store) Translate(ctx context.Context, w wire.WriteRequest) (wire.WriteRequest, error) {
	out := wire.WriteRequest{Ops: make([]wire.Op, len(w.Ops))}
	for i, op := range w.Ops {
		out.Ops[i] = op
		if op.If == nil {
			continue
		}
		k := opKey(op)
		var seq int64
		var bseq sql.NullInt64
		err := s.db.QueryRowContext(ctx, `SELECT i.seq, COALESCE(i.bseq, w.bseq) FROM store_items i
			LEFT JOIN store_waiting w ON w.id = i.waiting
			WHERE i.tool = ? AND i.pk = ? AND i.sk = ? AND i.deleted = 0`, s.tool, k.PK, k.SK).Scan(&seq, &bseq)
		present := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return wire.WriteRequest{}, err
		}
		switch {
		case op.If.Absent && present:
			return wire.WriteRequest{}, &wire.Error{Code: wire.CodeConditionFailed, Op: &i, Message: fmt.Sprintf("%s is present", k)}
		case op.If.Absent:
			continue
		case !present:
			return wire.WriteRequest{}, &wire.Error{Code: wire.CodeConditionFailed, Op: &i, Message: fmt.Sprintf("%s is absent, not at seq %d", k, op.If.Seq)}
		case seq != op.If.Seq:
			return wire.WriteRequest{}, &wire.Error{Code: wire.CodeConditionFailed, Op: &i, Message: fmt.Sprintf("%s is at seq %d, not %d", k, seq, op.If.Seq)}
		case !bseq.Valid:
			return wire.WriteRequest{}, &wire.Error{Code: wire.CodeBusy, Op: &i, Message: fmt.Sprintf("%s at %d waits for billet's answer", k, seq)}
		}
		out.Ops[i].If = &wire.Condition{Seq: bseq.Int64}
	}
	return out, nil
}

// Apply writes a batch of billet's changes into the copy at one new copy
// sequence, in one transaction that also moves the follow cursor to the
// batch's sequence, so a crash never leaves the items and the cursor
// disagreeing. Each change lands only when its sequence is newer than
// billet's sequence of the version held (a tombstone's included), so a
// batch applied twice is harmless; the copy's sequence is taken only when
// one lands. A printed file's pointer lands with its bytes from files, by
// path; a pointer with none there keeps the bytes held (its commit
// changed), and a tombstone on a pointer removes them. A snapshot batch
// (wire.Batch.Snapshot) marks the follow record filled. What landed is
// handed to the store's feeds as one batch once it commits. It returns the
// copy sequence it landed at, 0 when nothing landed.
func (s *Store) Apply(ctx context.Context, b wire.Batch, files map[string][]byte) (int64, error) {
	for _, c := range b.Changes {
		if c.KeyOnly {
			return 0, &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("%s at %d is key-only: fill it before applying", c.Item.Key, c.Item.Seq)}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var landed []wire.Item
	var seq int64
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		landed, seq = nil, 0
		if _, err := tx.ExecContext(ctx, "UPDATE store_follow SET cursor = MAX(cursor, ?) WHERE tool = ?", b.Seq, s.tool); err != nil {
			return err
		}
		now := s.now().UnixMilli()
		for _, c := range b.Changes {
			it := c.Item
			var held sql.NullInt64
			err := tx.QueryRowContext(ctx, "SELECT bseq FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, it.PK, it.SK).Scan(&held)
			switch {
			case errors.Is(err, sql.ErrNoRows):
			case err != nil:
				return err
			case held.Valid && held.Int64 >= it.Seq:
				continue
			}
			if seq == 0 {
				if seq, err = s.next(ctx, tx); err != nil {
					return err
				}
			}
			if it.Deleted {
				if _, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, seq, bseq, deleted, deleted_at) VALUES (?, ?, ?, ?, ?, 1, ?)
					ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = NULL, i1sk = NULL, i2pk = NULL, i2sk = NULL, data = NULL,
					  seq = excluded.seq, bseq = excluded.bseq, waiting = NULL, deleted = 1, deleted_at = excluded.deleted_at`, s.tool, it.PK, it.SK, seq, it.Seq, now); err != nil {
					return err
				}
				if it.PK == wire.FilePartition {
					if _, err := tx.ExecContext(ctx, "DELETE FROM store_files WHERE tool = ? AND path = ?", s.tool, it.SK); err != nil {
						return err
					}
				}
				landed = append(landed, wire.Item{Key: it.Key, Seq: seq, Deleted: true})
				continue
			}
			i1pk, i1sk := indexCols(it.Index1)
			i2pk, i2sk := indexCols(it.Index2)
			if _, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, bseq, deleted, deleted_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0)
				ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = excluded.i1pk, i1sk = excluded.i1sk, i2pk = excluded.i2pk,
				  i2sk = excluded.i2sk, data = excluded.data, seq = excluded.seq, bseq = excluded.bseq, waiting = NULL, deleted = 0, deleted_at = 0`,
				s.tool, it.PK, it.SK, i1pk, i1sk, i2pk, i2sk, []byte(it.Data), seq, it.Seq); err != nil {
				return err
			}
			if data, ok := files[it.SK]; ok && it.PK == wire.FilePartition {
				if data == nil {
					data = []byte{}
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO store_files(tool, path, data) VALUES (?, ?, ?)
					ON CONFLICT(tool, path) DO UPDATE SET data = excluded.data`, s.tool, it.SK, data); err != nil {
					return err
				}
			}
			it.Seq, it.Deleted = seq, false
			landed = append(landed, it)
		}
		if b.Snapshot {
			if _, err := tx.ExecContext(ctx, "UPDATE store_follow SET filled = 1 WHERE tool = ?", s.tool); err != nil {
				return err
			}
		}
		return s.purge(ctx, tx)
	})
	if err != nil {
		return 0, err
	}
	s.publish(landed)
	return seq, nil
}
