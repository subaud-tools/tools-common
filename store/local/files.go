package local

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// checkFile checks a file's path and size the same way on every backend.
func checkFile(path string, data []byte) error {
	if err := wire.CheckFilePath(path); err != nil {
		return err
	}
	if len(data) > wire.MaxFileBytes {
		return &wire.Error{Code: wire.CodeTooLarge, Message: fmt.Sprintf("a file of %d bytes, at most %d", len(data), wire.MaxFileBytes)}
	}
	return nil
}

// PutFile stores the file's bytes beside its pointer item, both in one
// transaction that takes the write's sequence, so the pointer reaches
// Changes like any item. The pointer keeps its commit while the hash is the
// same and loses it when the hash changes.
func (s *Store) PutFile(ctx context.Context, path string, data []byte) (wire.Item, error) {
	if err := checkFile(path, data); err != nil {
		return wire.Item{}, err
	}
	sum := sha256.Sum256(data)
	p := wire.FilePointer{Path: path, Hash: hex.EncodeToString(sum[:]), Size: int64(len(data))}
	k := wire.FileKey(path)
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []wire.Item
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		seq, err := s.next(ctx, tx)
		if err != nil {
			return err
		}
		var old []byte
		err = tx.QueryRowContext(ctx, "SELECT data FROM store_items WHERE tool = ? AND pk = ? AND sk = ? AND deleted = 0", s.tool, k.PK, k.SK).Scan(&old)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			var was wire.FilePointer
			if json.Unmarshal(old, &was) == nil && was.Hash == p.Hash {
				p.Commit = was.Commit
			}
		}
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if changed, err = s.apply(ctx, tx, seq, []wire.Op{{Put: &wire.Item{Key: k, Data: b}}}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO store_files(tool, path, data) VALUES (?, ?, ?)
			ON CONFLICT(tool, path) DO UPDATE SET data = excluded.data`, s.tool, path, data); err != nil {
			return err
		}
		return s.purge(ctx, tx)
	})
	if err != nil {
		return wire.Item{}, err
	}
	s.publish(changed)
	return changed[0], nil
}

// GetFile reads the file's bytes and its pointer item in one read;
// store.ErrNotFound when either is missing (the pointer deleted, or never
// put).
func (s *Store) GetFile(ctx context.Context, path string) ([]byte, wire.Item, error) {
	if err := wire.CheckFilePath(path); err != nil {
		return nil, wire.Item{}, err
	}
	k := wire.FileKey(path)
	row := s.db.QueryRowContext(ctx, `SELECT i.pk, i.sk, i.i1pk, i.i1sk, i.i2pk, i.i2sk, i.data, i.seq, i.deleted, f.data FROM store_items i
		JOIN store_files f ON f.tool = i.tool AND f.path = i.sk
		WHERE i.tool = ? AND i.pk = ? AND i.sk = ? AND i.deleted = 0`, s.tool, k.PK, k.SK)
	var data []byte
	it, err := scanItem(scanPlus{row, &data})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, wire.Item{}, store.ErrNotFound
	}
	if err != nil {
		return nil, wire.Item{}, err
	}
	if data == nil {
		data = []byte{}
	}
	return data, it, nil
}

// scanPlus scans an item's columns and then one more.
type scanPlus struct {
	sc   interface{ Scan(...any) error }
	more any
}

func (p scanPlus) Scan(dest ...any) error { return p.sc.Scan(append(dest, p.more)...) }
