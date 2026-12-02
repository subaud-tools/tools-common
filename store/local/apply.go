package local

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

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
// last batch of billet's it applied.
func (s *Store) Head(ctx context.Context) (int64, error) {
	var head int64
	err := s.db.QueryRowContext(ctx, "SELECT seq FROM store_counter WHERE tool = ?", s.tool).Scan(&head)
	return head, err
}

// Apply writes a batch of billet's changes at the sequences billet gave, in
// one transaction that also moves the store's sequence up to the batch's,
// so a crash never leaves the items and the sequence disagreeing. Each
// change lands only when its item's sequence is newer than the one held (a
// tombstone's included), so a batch applied twice is harmless. A printed
// file's pointer lands with its bytes from files, by path; a pointer with
// none there keeps the bytes held (its commit changed), and a tombstone on
// a pointer removes them. A snapshot batch (wire.Batch.Snapshot) marks the
// follow record filled. The changes that landed are handed to the store's
// feeds once it commits, one batch per sequence, in order.
func (s *Store) Apply(ctx context.Context, b wire.Batch, files map[string][]byte) error {
	for _, c := range b.Changes {
		if c.KeyOnly {
			return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("%s at %d is key-only: fill it before applying", c.Item.Key, c.Item.Seq)}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var landed []wire.Item
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		landed = nil
		if _, err := tx.ExecContext(ctx, "UPDATE store_counter SET seq = MAX(seq, ?) WHERE tool = ?", b.Seq, s.tool); err != nil {
			return err
		}
		now := s.now().UnixMilli()
		for _, c := range b.Changes {
			it := c.Item
			var held int64
			err := tx.QueryRowContext(ctx, "SELECT seq FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, it.PK, it.SK).Scan(&held)
			switch {
			case errors.Is(err, sql.ErrNoRows):
			case err != nil:
				return err
			case held >= it.Seq:
				continue
			}
			if it.Deleted {
				if _, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, seq, deleted, deleted_at) VALUES (?, ?, ?, ?, 1, ?)
					ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = NULL, i1sk = NULL, i2pk = NULL, i2sk = NULL, data = NULL,
					  seq = excluded.seq, deleted = 1, deleted_at = excluded.deleted_at`, s.tool, it.PK, it.SK, it.Seq, now); err != nil {
					return err
				}
				if it.PK == wire.FilePartition {
					if _, err := tx.ExecContext(ctx, "DELETE FROM store_files WHERE tool = ? AND path = ?", s.tool, it.SK); err != nil {
						return err
					}
				}
				landed = append(landed, wire.Item{Key: it.Key, Seq: it.Seq, Deleted: true})
				continue
			}
			i1pk, i1sk := indexCols(it.Index1)
			i2pk, i2sk := indexCols(it.Index2)
			if _, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, deleted, deleted_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0)
				ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = excluded.i1pk, i1sk = excluded.i1sk, i2pk = excluded.i2pk,
				  i2sk = excluded.i2sk, data = excluded.data, seq = excluded.seq, deleted = 0, deleted_at = 0`,
				s.tool, it.PK, it.SK, i1pk, i1sk, i2pk, i2sk, []byte(it.Data), it.Seq); err != nil {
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
			it.Deleted = false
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
		return err
	}
	// One batch per sequence: a live batch is one write's; a snapshot's
	// items each go at their own.
	slices.SortStableFunc(landed, func(a, b wire.Item) int {
		if c := cmp.Compare(a.Seq, b.Seq); c != 0 {
			return c
		}
		return byKey(a, b)
	})
	for i := 0; i < len(landed); {
		j := i + 1
		for j < len(landed) && landed[j].Seq == landed[i].Seq {
			j++
		}
		s.publish(landed[i:j])
		i = j
	}
	return nil
}
