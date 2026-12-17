package local

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// A copy's waiting changes: what Send made that billet hasn't answered.
// Each is a row of store_waiting, in order, and the items it wrote are in
// store_items (marked with its id in waiting), where every read sees them.
// billet's version of a key a waiting change overlays waits in
// store_shadow until the change is done or refused.

// rest is what one op's condition named when the change was made: the
// waiting change that wrote the item (Wait), billet's sequence of the
// version held (Bseq), or no item (Absent). An op with no condition rests
// on nothing.
type rest struct {
	Wait   int64 `json:"wait,omitempty"`
	Bseq   int64 `json:"bseq,omitempty"`
	Absent bool  `json:"absent,omitempty"`
}

// Stage makes w a waiting change of the copy's: it checks w's conditions
// against the copy (waiting changes included), then in one transaction
// writes its items over the copy at one new sequence, keeps billet's
// version of each key it overlays, and records the change, made at made.
// A delete is a tombstone over the copy, whether the change also puts or
// only deletes. A put of a printed file's pointer whose hash isn't the one
// held is store.ErrBadRequest (a file's bytes go with PutFile).
func (s *Store) Stage(ctx context.Context, w wire.WriteRequest, made time.Time) (store.Pending, error) {
	if err := wire.CheckWrite(w); err != nil {
		return store.Pending{}, err
	}
	write, err := json.Marshal(w)
	if err != nil {
		return store.Pending{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var id, seq int64
	var changed []wire.Item
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		changed = nil
		if seq, err = s.next(ctx, tx); err != nil {
			return err
		}
		if err := s.guard(ctx, tx, "", w.Handoff); err != nil {
			return err
		}
		rests := make([]rest, len(w.Ops))
		for i, op := range w.Ops {
			k := opKey(op)
			if err := s.check(ctx, tx, i, k, op.If); err != nil {
				return err
			}
			if op.Put != nil && k.PK == wire.FilePartition {
				if err := s.sameFile(ctx, tx, i, *op.Put); err != nil {
					return err
				}
			}
			switch {
			case op.If == nil:
			case op.If.Absent:
				rests[i].Absent = true
			default:
				var waiting, bseq sql.NullInt64
				if err := tx.QueryRowContext(ctx, "SELECT waiting, bseq FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, k.PK, k.SK).Scan(&waiting, &bseq); err != nil {
					return err
				}
				if waiting.Valid {
					rests[i].Wait = waiting.Int64
				} else {
					rests[i].Bseq = bseq.Int64
				}
			}
		}
		rb, err := json.Marshal(rests)
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "INSERT INTO store_waiting(tool, seq, made, write, rests) VALUES (?, ?, ?, ?, ?) RETURNING id",
			s.tool, seq, made.UnixMilli(), write, rb).Scan(&id); err != nil {
			return err
		}
		now := s.now().UnixMilli()
		for _, op := range w.Ops {
			k := opKey(op)
			if err := s.keepShadow(ctx, tx, k); err != nil {
				return err
			}
			it := wire.Item{Key: k, Deleted: op.Put == nil}
			if op.Put != nil {
				it = *op.Put
				it.Deleted = false
			}
			it.Seq = seq
			if err := s.setItem(ctx, tx, it, sql.NullInt64{}, sql.NullInt64{Int64: id, Valid: true}, now); err != nil {
				return err
			}
			changed = append(changed, it)
		}
		return s.purge(ctx, tx)
	})
	if err != nil {
		return store.Pending{}, err
	}
	s.publish(changed)
	return store.Pending{Ref: strconv.FormatInt(id, 10), Seq: seq}, nil
}

// StageFile makes a file's bytes and pointer a waiting change of the
// copy's, made at made: in one transaction it writes the pointer over the
// copy at one new sequence (its commit kept while the hash is the one the
// copy shows, as PutFile keeps it), keeps billet's version of the pointer
// beside it, and records the change with the path and bytes, which every
// GetFile of the copy reads until billet has them. The path and size are
// checked as PutFile checks them.
func (s *Store) StageFile(ctx context.Context, path string, data []byte, made time.Time) (store.Pending, error) {
	if err := checkFile(path, data); err != nil {
		return store.Pending{}, err
	}
	if data == nil {
		data = []byte{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var id, seq int64
	var ptr wire.Item
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		if seq, err = s.next(ctx, tx); err != nil {
			return err
		}
		if err := s.guard(ctx, tx, "", 0); err != nil {
			return err
		}
		if ptr, err = s.filePointer(ctx, tx, path, data); err != nil {
			return err
		}
		// billet's sequence of the pointer now: a pointer billet holds past
		// it with this hash is the one this change put.
		var after int64
		var waiting, bseq sql.NullInt64
		err = tx.QueryRowContext(ctx, "SELECT waiting, bseq FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, ptr.PK, ptr.SK).Scan(&waiting, &bseq)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case waiting.Valid:
			if _, after, _, err = s.shadow(ctx, tx, ptr.Key); err != nil {
				return err
			}
		default:
			after = bseq.Int64
		}
		write, err := json.Marshal(wire.WriteRequest{Ops: []wire.Op{{Put: &ptr}}})
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "INSERT INTO store_waiting(tool, seq, made, write, rests, path, bytes, after) VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id",
			s.tool, seq, made.UnixMilli(), write, []byte(`[{}]`), path, data, after).Scan(&id); err != nil {
			return err
		}
		if err := s.keepShadow(ctx, tx, ptr.Key); err != nil {
			return err
		}
		ptr.Seq = seq
		if err := s.setItem(ctx, tx, ptr, sql.NullInt64{}, sql.NullInt64{Int64: id, Valid: true}, s.now().UnixMilli()); err != nil {
			return err
		}
		return s.purge(ctx, tx)
	})
	if err != nil {
		return store.Pending{}, err
	}
	s.publish([]wire.Item{ptr})
	return store.Pending{Ref: strconv.FormatInt(id, 10), Seq: seq}, nil
}

// sameFile refuses op i, a put of a printed file's pointer, unless the
// copy holds that file with the same hash.
func (s *Store) sameFile(ctx context.Context, tx *sql.Tx, i int, it wire.Item) error {
	var want, have wire.FilePointer
	_ = json.Unmarshal(it.Data, &want)
	var held []byte
	err := tx.QueryRowContext(ctx, "SELECT data FROM store_items WHERE tool = ? AND pk = ? AND sk = ? AND deleted = 0", s.tool, it.PK, it.SK).Scan(&held)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && json.Unmarshal(held, &have) == nil && want.Hash != "" && have.Hash == want.Hash {
		return nil
	}
	return &wire.Error{Code: wire.CodeBadRequest, Op: &i, Message: fmt.Sprintf("%s: a file's bytes go to billet with PutFile", it.Key)}
}

// keepShadow keeps billet's version of k in store_shadow before a waiting
// change first overlays it: the item the copy holds, or for none, a
// tombstone at billet's sequence 0.
func (s *Store) keepShadow(ctx context.Context, tx *sql.Tx, k wire.Key) error {
	var waiting sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT waiting FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, k.PK, k.SK).Scan(&waiting)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.ExecContext(ctx, `INSERT INTO store_shadow(tool, pk, sk, seq, bseq, deleted) VALUES (?, ?, ?, 0, 0, 1)
			ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = NULL, i1sk = NULL, i2pk = NULL, i2sk = NULL, data = NULL, seq = 0, bseq = 0, deleted = 1`,
			s.tool, k.PK, k.SK)
		return err
	case err != nil:
		return err
	case waiting.Valid:
		return nil // overlaid already: the shadow holds billet's version
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO store_shadow(tool, pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, bseq, deleted)
		SELECT tool, pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, COALESCE(bseq, 0), deleted FROM store_items WHERE tool = ? AND pk = ? AND sk = ?
		ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = excluded.i1pk, i1sk = excluded.i1sk, i2pk = excluded.i2pk, i2sk = excluded.i2sk,
		  data = excluded.data, seq = excluded.seq, bseq = excluded.bseq, deleted = excluded.deleted`, s.tool, k.PK, k.SK)
	return err
}

// setItem writes it into store_items at it.Seq, with billet's sequence
// bseq and the waiting change that wrote it (both NULL when not known or
// none). A tombstone is stamped now, for the purge.
func (s *Store) setItem(ctx context.Context, tx *sql.Tx, it wire.Item, bseq, waiting sql.NullInt64, now int64) error {
	if it.Deleted {
		_, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, seq, bseq, waiting, deleted, deleted_at) VALUES (?, ?, ?, ?, ?, ?, 1, ?)
			ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = NULL, i1sk = NULL, i2pk = NULL, i2sk = NULL, data = NULL,
			  seq = excluded.seq, bseq = excluded.bseq, waiting = excluded.waiting, deleted = 1, deleted_at = excluded.deleted_at`,
			s.tool, it.PK, it.SK, it.Seq, bseq, waiting, now)
		return err
	}
	i1pk, i1sk := indexCols(it.Index1)
	i2pk, i2sk := indexCols(it.Index2)
	_, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, bseq, waiting, deleted, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0)
		ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = excluded.i1pk, i1sk = excluded.i1sk, i2pk = excluded.i2pk,
		  i2sk = excluded.i2sk, data = excluded.data, seq = excluded.seq, bseq = excluded.bseq, waiting = excluded.waiting, deleted = 0, deleted_at = 0`,
		s.tool, it.PK, it.SK, i1pk, i1sk, i2pk, i2sk, []byte(it.Data), it.Seq, bseq, waiting)
	return err
}

// setShadow writes it as billet's version of its key at billet's bseq.
func (s *Store) setShadow(ctx context.Context, tx *sql.Tx, it wire.Item, bseq int64) error {
	var i1pk, i1sk, i2pk, i2sk any
	var data []byte
	if !it.Deleted {
		i1pk, i1sk = indexCols(it.Index1)
		i2pk, i2sk = indexCols(it.Index2)
		data = it.Data
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO store_shadow(tool, pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, bseq, deleted) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = excluded.i1pk, i1sk = excluded.i1sk, i2pk = excluded.i2pk, i2sk = excluded.i2sk,
		  data = excluded.data, seq = excluded.seq, bseq = excluded.bseq, deleted = excluded.deleted`,
		s.tool, it.PK, it.SK, i1pk, i1sk, i2pk, i2sk, data, it.Seq, bseq, it.Deleted)
	return err
}

// shadow reads billet's version of k kept beside a waiting change's: the
// item at its copy sequence, and billet's sequence (0 for none).
func (s *Store) shadow(ctx context.Context, tx *sql.Tx, k wire.Key) (wire.Item, int64, bool, error) {
	var bseq int64
	it, err := scanItem(scanPlus{tx.QueryRowContext(ctx, "SELECT "+itemCols+", bseq FROM store_shadow WHERE tool = ? AND pk = ? AND sk = ?", s.tool, k.PK, k.SK), &bseq})
	if errors.Is(err, sql.ErrNoRows) {
		return wire.Item{}, 0, false, nil
	}
	return it, bseq, err == nil, err
}

// Waiting is how many changes wait for billet's answer, and when the
// oldest was made.
func (s *Store) Waiting(ctx context.Context) (store.Waiting, error) {
	var n int
	var oldest sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*), MIN(made) FROM store_waiting WHERE tool = ? AND bseq IS NULL", s.tool).Scan(&n, &oldest); err != nil {
		return store.Waiting{}, err
	}
	w := store.Waiting{Changes: n}
	if oldest.Valid {
		w.Oldest = time.UnixMilli(oldest.Int64)
	}
	return w, nil
}

// Carry moves the waiting state of from, the copy this fresh one replaces,
// into s, which holds billet's snapshot: the waiting changes, the refused
// ones not yet handed on (each now ready), and the items waiting changes
// wrote, at their sequences (s numbers on past from's head), each over
// the snapshot's version of its key, which becomes billet's version beside
// it when it is newer than the one from kept. A key from kept that the
// snapshot no longer holds was deleted on billet since: its version is a
// tombstone at the snapshot's cursor.
func (s *Store) Carry(ctx context.Context, from *Store) error {
	from.mu.Lock()
	defer from.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	type waitingRow struct {
		id, seq, made, tries, after int64
		write, rests, bytes         []byte
		bseq                        sql.NullInt64
		path                        sql.NullString
	}
	var waits []waitingRow
	if err := eachRow(ctx, from.db, "SELECT id, seq, made, write, rests, tries, bseq, path, bytes, after FROM store_waiting WHERE tool = ? ORDER BY id", []any{from.tool}, func(r *sql.Rows) error {
		var w waitingRow
		if err := r.Scan(&w.id, &w.seq, &w.made, &w.write, &w.rests, &w.tries, &w.bseq, &w.path, &w.bytes, &w.after); err != nil {
			return err
		}
		waits = append(waits, w)
		return nil
	}); err != nil {
		return err
	}
	var head int64
	if err := from.db.QueryRowContext(ctx, "SELECT seq FROM store_counter WHERE tool = ?", from.tool).Scan(&head); err != nil {
		return err
	}
	// The highest change id from gave out, to a waiting change or one now
	// refused: s numbers its changes past it, so a change it stages never
	// takes a carried refusal's id.
	var lastID int64
	if err := from.db.QueryRowContext(ctx, `SELECT MAX(COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'store_waiting'), 0),
		COALESCE((SELECT MAX(id) FROM store_refused), 0))`).Scan(&lastID); err != nil {
		return err
	}
	type refusedRow struct {
		vals []any
	}
	var refused []refusedRow
	if err := eachRow(ctx, from.db, "SELECT id, made, write, code, message, rested_on, pk, sk, past, live, target FROM store_refused WHERE tool = ? ORDER BY id", []any{from.tool}, func(r *sql.Rows) error {
		vals := make([]any, 11)
		ptrs := make([]any, 11)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := r.Scan(ptrs...); err != nil {
			return err
		}
		refused = append(refused, refusedRow{vals: vals})
		return nil
	}); err != nil {
		return err
	}
	type overlaid struct {
		it      wire.Item
		waiting int64
	}
	var over []overlaid
	if err := eachRow(ctx, from.db, "SELECT "+itemCols+", waiting FROM store_items WHERE tool = ? AND waiting IS NOT NULL", []any{from.tool}, func(r *sql.Rows) error {
		var o overlaid
		it, err := scanItem(scanPlus{r, &o.waiting})
		o.it = it
		over = append(over, o)
		return err
	}); err != nil {
		return err
	}
	type kept struct {
		it   wire.Item
		bseq int64
	}
	shadows := map[wire.Key]kept{}
	if err := eachRow(ctx, from.db, "SELECT "+itemCols+", bseq FROM store_shadow WHERE tool = ?", []any{from.tool}, func(r *sql.Rows) error {
		var k kept
		it, err := scanItem(scanPlus{r, &k.bseq})
		k.it = it
		shadows[it.Key] = k
		return err
	}); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		// The carried items keep their sequences, which may be past the
		// head s took before the snapshot: s numbers on from from's head.
		if _, err := tx.ExecContext(ctx, "UPDATE store_counter SET seq = MAX(seq, ?) WHERE tool = ?", head, s.tool); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sqlite_sequence(name, seq) SELECT 'store_waiting', 0
			WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'store_waiting')`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE sqlite_sequence SET seq = MAX(seq, ?) WHERE name = 'store_waiting'", lastID); err != nil {
			return err
		}
		var cursor int64
		if err := tx.QueryRowContext(ctx, "SELECT cursor FROM store_follow WHERE tool = ?", s.tool).Scan(&cursor); err != nil {
			return err
		}
		for _, w := range waits {
			if w.path.Valid && w.bytes == nil {
				w.bytes = []byte{}
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO store_waiting(id, tool, seq, made, write, rests, tries, bseq, path, bytes, after) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
				w.id, s.tool, w.seq, w.made, w.write, w.rests, w.tries, w.bseq, w.path, w.bytes, w.after); err != nil {
				return err
			}
		}
		for _, r := range refused {
			args := append([]any{r.vals[0], s.tool}, r.vals[1:]...)
			// The snapshot is billet's state after the refusal was seen:
			// every carried refusal is ready to hand on.
			if _, err := tx.ExecContext(ctx, "INSERT INTO store_refused(id, tool, made, write, code, message, rested_on, pk, sk, past, live, target, ready) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)", args...); err != nil {
				return err
			}
		}
		now := s.now().UnixMilli()
		for _, o := range over {
			k := o.it.Key
			old, had := shadows[k]
			theirs := old
			var bseq sql.NullInt64
			snap, err := scanItem(scanPlus{tx.QueryRowContext(ctx, "SELECT "+itemCols+", bseq FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, k.PK, k.SK), &bseq})
			switch {
			case err == nil:
				if !had || bseq.Int64 > old.bseq {
					theirs = kept{it: snap, bseq: bseq.Int64}
				}
			case !errors.Is(err, sql.ErrNoRows):
				return err
			case !had || (!old.it.Deleted && cursor > old.bseq):
				theirs = kept{it: wire.Item{Key: k, Deleted: true}, bseq: cursor}
			}
			if err := s.setShadow(ctx, tx, theirs.it, theirs.bseq); err != nil {
				return err
			}
			if err := s.setItem(ctx, tx, o.it, sql.NullInt64{}, sql.NullInt64{Int64: o.waiting, Valid: true}, now); err != nil {
				return err
			}
		}
		// What the snapshot already holds is done.
		var seq int64
		if _, err := s.finish(ctx, tx, func() (int64, error) {
			var err error
			if seq == 0 {
				seq, err = s.next(ctx, tx)
			}
			return seq, err
		}); err != nil {
			return err
		}
		return s.ready(ctx, tx)
	})
}

// eachRow runs q on db and calls fn with each row.
func eachRow(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, q string, args []any, fn func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Forward is a waiting change billet hasn't answered, as it goes to
// billet: each condition names billet's sequence.
type Forward struct {
	ID    int64
	Write wire.WriteRequest
	// Tries is how many times it was sent before: one sent with no answer
	// may be in billet already.
	Tries int
	// File is set for a change SendFile made: it goes to billet with
	// PutFile, and Write holds the pointer the copy shows.
	File *File
}

// File is a waiting file's path and bytes, and billet's sequence of its
// pointer when the change was made: a pointer billet holds past After
// with the file's hash is the one the change put.
type File struct {
	Path  string
	Data  []byte
	After int64
}

// Next is the waiting change billet hasn't answered to send now,
// rewritten for billet: a condition on a waiting change's item names
// billet's answer to that change, one on billet's version names its
// sequence. false when none waits. Record changes go ahead of files: the
// first unanswered record change goes when it is independent of every
// earlier unanswered file, else the first unanswered file goes. Each
// keeps its own order, record changes among themselves and files among
// theirs.
func (s *Store) Next(ctx context.Context) (Forward, bool, error) {
	id, ok, err := s.nextID(ctx)
	if err != nil || !ok {
		return Forward{}, false, err
	}
	f := Forward{ID: id}
	var write, rb, bytes []byte
	var path sql.NullString
	var after int64
	if err := s.db.QueryRowContext(ctx, "SELECT write, rests, tries, path, bytes, after FROM store_waiting WHERE tool = ? AND id = ?", s.tool, id).Scan(&write, &rb, &f.Tries, &path, &bytes, &after); err != nil {
		return Forward{}, false, err
	}
	var rests []rest
	if err := json.Unmarshal(write, &f.Write); err != nil {
		return Forward{}, false, err
	}
	if err := json.Unmarshal(rb, &rests); err != nil {
		return Forward{}, false, err
	}
	if path.Valid {
		if bytes == nil {
			bytes = []byte{}
		}
		f.File = &File{Path: path.String, Data: bytes, After: after}
	}
	for i := range f.Write.Ops {
		r := rest{}
		if i < len(rests) {
			r = rests[i]
		}
		switch {
		case r.Absent:
			f.Write.Ops[i].If = &wire.Condition{Absent: true}
		case r.Bseq > 0:
			f.Write.Ops[i].If = &wire.Condition{Seq: r.Bseq}
		case r.Wait > 0:
			var bseq sql.NullInt64
			if err := s.db.QueryRowContext(ctx, "SELECT bseq FROM store_waiting WHERE tool = ? AND id = ?", s.tool, r.Wait).Scan(&bseq); err != nil {
				return Forward{}, false, fmt.Errorf("change %d rests on change %d: %w", f.ID, r.Wait, err)
			}
			if !bseq.Valid {
				return Forward{}, false, fmt.Errorf("change %d rests on change %d, which billet hasn't answered", f.ID, r.Wait)
			}
			f.Write.Ops[i].If = &wire.Condition{Seq: bseq.Int64}
		default:
			f.Write.Ops[i].If = nil
		}
	}
	return f, true, nil
}

// nextID picks the waiting change Next sends: the first unanswered
// record change, unless it depends on an earlier unanswered file (one of
// its ops rests on the file's change, or writes the file's pointer key, a
// delete or a pointer change), when the first unanswered file goes
// instead. Every later record change waits behind a record change that
// waits, so record changes keep their order.
func (s *Store) nextID(ctx context.Context) (int64, bool, error) {
	type earlier struct {
		id  int64
		key wire.Key
	}
	var files []earlier
	var pick int64
	err := eachRow(ctx, s.db, "SELECT id, path, write, rests FROM store_waiting WHERE tool = ? AND bseq IS NULL ORDER BY id", []any{s.tool}, func(r *sql.Rows) error {
		if pick != 0 {
			return nil
		}
		var id int64
		var path sql.NullString
		var write, rb []byte
		if err := r.Scan(&id, &path, &write, &rb); err != nil {
			return err
		}
		if path.Valid {
			files = append(files, earlier{id: id, key: wire.FileKey(path.String)})
			return nil
		}
		var w wire.WriteRequest
		var rests []rest
		if err := json.Unmarshal(write, &w); err != nil {
			return err
		}
		if err := json.Unmarshal(rb, &rests); err != nil {
			return err
		}
		for _, f := range files {
			for _, r := range rests {
				if r.Wait == f.id {
					pick = files[0].id
					return nil
				}
			}
			for _, op := range w.Ops {
				if opKey(op) == f.key {
					pick = files[0].id
					return nil
				}
			}
		}
		pick = id
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	if pick == 0 && len(files) > 0 {
		pick = files[0].id
	}
	return pick, pick != 0, nil
}

// Tried counts one more try of change id, before it is sent.
func (s *Store) Tried(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE store_waiting SET tries = tries + 1 WHERE tool = ? AND id = ?", s.tool, id)
	return err
}

// Answered records billet's answer to change id, its sequence bseq, and
// finishes it when its echo is in the copy already.
func (s *Store) Answered(ctx context.Context, id, bseq int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []wire.Item
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE store_waiting SET bseq = ? WHERE tool = ? AND id = ?", bseq, s.tool, id); err != nil {
			return err
		}
		var seq int64
		var err error
		changed, err = s.finish(ctx, tx, func() (int64, error) {
			var err error
			if seq == 0 {
				seq, err = s.next(ctx, tx)
			}
			return seq, err
		})
		return err
	})
	if err != nil {
		return err
	}
	s.publish(changed)
	return nil
}

// Unanswered is how many changes up to id wait for billet's answer.
func (s *Store) Unanswered(ctx context.Context, id int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM store_waiting WHERE tool = ? AND id <= ? AND bseq IS NULL", s.tool, id).Scan(&n)
	return n, err
}

// Newest is the newest waiting change's id, 0 for none.
func (s *Store) Newest(ctx context.Context) (int64, error) {
	var id sql.NullInt64
	err := s.db.QueryRowContext(ctx, "SELECT MAX(id) FROM store_waiting WHERE tool = ?", s.tool).Scan(&id)
	return id.Int64, err
}

// finish ends each waiting change that is done, in order: billet answered
// it at n and the copy's cursor is at n or past it, so its echo is in.
// Each key it wrote that still shows its item becomes billet's at n,
// keeping its sequence, or, when billet has a later version beside it,
// takes that one at the copy's next sequence (seq), which is returned to
// publish. A key a later waiting change shows over keeps the change's item
// as billet's version beside it. Later changes that rested on it now rest
// on billet's n.
func (s *Store) finish(ctx context.Context, tx *sql.Tx, seq func() (int64, error)) ([]wire.Item, error) {
	type done struct {
		id, seq, bseq int64
		write, bytes  []byte
		path          sql.NullString
	}
	var dones []done
	if err := eachRow(ctx, tx, `SELECT w.id, w.seq, w.bseq, w.write, w.path, w.bytes FROM store_waiting w JOIN store_follow f ON f.tool = w.tool
		WHERE w.tool = ? AND w.bseq IS NOT NULL AND w.bseq <= f.cursor ORDER BY w.id`, []any{s.tool}, func(r *sql.Rows) error {
		var d done
		if err := r.Scan(&d.id, &d.seq, &d.bseq, &d.write, &d.path, &d.bytes); err != nil {
			return err
		}
		dones = append(dones, d)
		return nil
	}); err != nil {
		return nil, err
	}
	var changed []wire.Item
	now := s.now().UnixMilli()
	for _, d := range dones {
		var w wire.WriteRequest
		if err := json.Unmarshal(d.write, &w); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM store_waiting WHERE tool = ? AND id = ?", s.tool, d.id); err != nil {
			return nil, err
		}
		for _, op := range w.Ops {
			k := opKey(op)
			var waiting sql.NullInt64
			var deleted bool
			err := tx.QueryRowContext(ctx, "SELECT waiting, deleted FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, k.PK, k.SK).Scan(&waiting, &deleted)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			theirs, bseq, ok, err := s.shadow(ctx, tx, k)
			if err != nil {
				return nil, err
			}
			if !waiting.Valid || waiting.Int64 != d.id {
				// A later waiting change shows over it: this change's item
				// is billet's version beside it, unless billet has a later.
				if waiting.Valid && (!ok || bseq <= d.bseq) {
					mine := wire.Item{Key: k, Deleted: op.Put == nil}
					if op.Put != nil {
						mine = *op.Put
						mine.Deleted = false
					}
					mine.Seq = d.seq
					if err := s.setShadow(ctx, tx, mine, d.bseq); err != nil {
						return nil, err
					}
				}
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM store_shadow WHERE tool = ? AND pk = ? AND sk = ?", s.tool, k.PK, k.SK); err != nil {
				return nil, err
			}
			if ok && bseq > d.bseq {
				at, err := seq()
				if err != nil {
					return nil, err
				}
				theirs.Seq = at
				if err := s.setItem(ctx, tx, theirs, sql.NullInt64{Int64: bseq, Valid: true}, sql.NullInt64{}, now); err != nil {
					return nil, err
				}
				if err := s.setFile(ctx, tx, theirs, nil); err != nil {
					return nil, err
				}
				changed = append(changed, theirs)
				continue
			}
			if _, err := tx.ExecContext(ctx, "UPDATE store_items SET bseq = ?, waiting = NULL WHERE tool = ? AND pk = ? AND sk = ?", d.bseq, s.tool, k.PK, k.SK); err != nil {
				return nil, err
			}
			if deleted {
				if err := s.setFile(ctx, tx, wire.Item{Key: k, Deleted: true}, nil); err != nil {
					return nil, err
				}
			}
		}
		if d.path.Valid {
			if err := s.keepBytes(ctx, tx, d.path.String, d.bytes); err != nil {
				return nil, err
			}
		}
		if err := s.restOnBillet(ctx, tx, d.id, d.bseq); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

// keepBytes keeps a waiting file's bytes, data, in store_files as its
// change leaves store_waiting, when the pointer the copy shows for path,
// or billet's version beside it, has their hash: a later pointer of the
// same bytes (a commit recorded) needs them, and the follower fetches none
// for it while the waiting change shows them.
func (s *Store) keepBytes(ctx context.Context, tx *sql.Tx, path string, data []byte) error {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	k := wire.FileKey(path)
	var held [][]byte
	for _, q := range []string{
		"SELECT data FROM store_items WHERE tool = ? AND pk = ? AND sk = ? AND deleted = 0",
		"SELECT data FROM store_shadow WHERE tool = ? AND pk = ? AND sk = ? AND deleted = 0",
	} {
		var b []byte
		err := tx.QueryRowContext(ctx, q, s.tool, k.PK, k.SK).Scan(&b)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		held = append(held, b)
	}
	for _, b := range held {
		var p wire.FilePointer
		if b == nil || json.Unmarshal(b, &p) != nil || p.Hash != hash {
			continue
		}
		if data == nil {
			data = []byte{}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO store_files(tool, path, data) VALUES (?, ?, ?)
			ON CONFLICT(tool, path) DO UPDATE SET data = excluded.data`, s.tool, path, data)
		return err
	}
	return nil
}

// restOnBillet rewrites each later waiting change's condition on change
// id, which is done, as one on billet's bseq.
func (s *Store) restOnBillet(ctx context.Context, tx *sql.Tx, id, bseq int64) error {
	type later struct {
		id    int64
		rests []rest
	}
	var rows []later
	if err := eachRow(ctx, tx, "SELECT id, rests FROM store_waiting WHERE tool = ? AND id > ?", []any{s.tool, id}, func(r *sql.Rows) error {
		var l later
		var rb []byte
		if err := r.Scan(&l.id, &rb); err != nil {
			return err
		}
		if err := json.Unmarshal(rb, &l.rests); err != nil {
			return err
		}
		rows = append(rows, l)
		return nil
	}); err != nil {
		return err
	}
	for _, l := range rows {
		moved := false
		for i := range l.rests {
			if l.rests[i].Wait == id {
				l.rests[i] = rest{Bseq: bseq}
				moved = true
			}
		}
		if !moved {
			continue
		}
		rb, err := json.Marshal(l.rests)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE store_waiting SET rests = ? WHERE tool = ? AND id = ?", rb, s.tool, l.id); err != nil {
			return err
		}
	}
	return nil
}

// Refuse drops change id, which billet refused with err, and with it every
// later waiting change whose condition named an item a dropped change
// wrote, in order. In one transaction each key they wrote goes back to the
// newest remaining waiting change's item, or else to billet's version
// (a tombstone for a key billet never had), all at one new sequence,
// published as one batch; and each dropped change is kept as a refusal
// for the tool. A refusal of a condition is ready to hand on once the
// copy holds billet's version past the one the condition named (or a live
// one, for Absent), or once the follow cursor reaches target, billet's
// sequence of the refused key when it refused (0 for none known); any
// other is ready at once, and a change dropped with it is ready with it.
func (s *Store) Refuse(ctx context.Context, id int64, refusal *wire.Error, target int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []wire.Item
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		changed = nil
		type change struct {
			id, seq, made int64
			bseq          sql.NullInt64
			write, rb     []byte
			w             wire.WriteRequest
			rests         []rest
		}
		var all []change
		if err := eachRow(ctx, tx, "SELECT id, seq, made, bseq, write, rests FROM store_waiting WHERE tool = ? ORDER BY id", []any{s.tool}, func(r *sql.Rows) error {
			var c change
			if err := r.Scan(&c.id, &c.seq, &c.made, &c.bseq, &c.write, &c.rb); err != nil {
				return err
			}
			if err := json.Unmarshal(c.write, &c.w); err != nil {
				return err
			}
			if err := json.Unmarshal(c.rb, &c.rests); err != nil {
				return err
			}
			all = append(all, c)
			return nil
		}); err != nil {
			return err
		}
		dropped := map[int64]bool{}
		var drops []change
		var keep []change
		for _, c := range all {
			drop := c.id == id
			for _, r := range c.rests {
				drop = drop || (r.Wait != 0 && dropped[r.Wait])
			}
			if drop && c.id >= id {
				dropped[c.id] = true
				drops = append(drops, c)
			} else {
				keep = append(keep, c)
			}
		}
		if !dropped[id] {
			return nil // gone already
		}
		var seq int64
		var keys []wire.Key
		seen := map[wire.Key]bool{}
		for _, c := range drops {
			if _, err := tx.ExecContext(ctx, "DELETE FROM store_waiting WHERE tool = ? AND id = ?", s.tool, c.id); err != nil {
				return err
			}
			for _, op := range c.w.Ops {
				if k := opKey(op); !seen[k] {
					seen[k] = true
					keys = append(keys, k)
				}
			}
		}
		now := s.now().UnixMilli()
		for _, k := range keys {
			var waiting sql.NullInt64
			if err := tx.QueryRowContext(ctx, "SELECT waiting FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, k.PK, k.SK).Scan(&waiting); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if !waiting.Valid || !dropped[waiting.Int64] {
				continue // a change that stays shows over it
			}
			if seq == 0 {
				var err error
				if seq, err = s.next(ctx, tx); err != nil {
					return err
				}
			}
			back, by := wire.Item{}, int64(0)
			for i := len(keep) - 1; i >= 0 && by == 0; i-- {
				for _, op := range keep[i].w.Ops {
					if opKey(op) != k {
						continue
					}
					back, by = wire.Item{Key: k, Deleted: op.Put == nil}, keep[i].id
					if op.Put != nil {
						back = *op.Put
						back.Deleted = false
					}
				}
			}
			if by != 0 {
				back.Seq = seq
				if err := s.setItem(ctx, tx, back, sql.NullInt64{}, sql.NullInt64{Int64: by, Valid: true}, now); err != nil {
					return err
				}
				changed = append(changed, back)
				continue
			}
			theirs, bseq, _, err := s.shadow(ctx, tx, k)
			if err != nil {
				return err
			}
			theirs.Key = k
			theirs.Seq = seq
			if bseq == 0 {
				theirs.Deleted = true
			}
			if err := s.setItem(ctx, tx, theirs, sql.NullInt64{Int64: bseq, Valid: true}, sql.NullInt64{}, now); err != nil {
				return err
			}
			if theirs.Deleted {
				if err := s.setFile(ctx, tx, theirs, nil); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM store_shadow WHERE tool = ? AND pk = ? AND sk = ?", s.tool, k.PK, k.SK); err != nil {
				return err
			}
			if theirs.Deleted {
				changed = append(changed, wire.Item{Key: k, Seq: seq, Deleted: true})
			} else {
				changed = append(changed, theirs)
			}
		}
		for _, c := range drops {
			code, message := refusal.Code, refusal.Message
			var restedOn, past, live, at any
			var pk, sk any
			ready := true
			if c.id != id {
				code, message, restedOn, ready = wire.CodeConditionFailed, fmt.Sprintf("it rested on change %d, which billet refused", id), id, false
			} else if code == wire.CodeConditionFailed && refusal.Op != nil && *refusal.Op >= 0 && *refusal.Op < len(c.w.Ops) {
				op := *refusal.Op
				k := opKey(c.w.Ops[op])
				pk, sk, ready = k.PK, k.SK, false
				if target > 0 {
					at = target
				}
				var r rest
				if op < len(c.rests) {
					r = c.rests[op]
				}
				switch {
				case r.Absent:
					live = 1
				case r.Bseq != 0:
					past = r.Bseq
				case r.Wait != 0:
					var bseq sql.NullInt64
					_ = tx.QueryRowContext(ctx, "SELECT bseq FROM store_waiting WHERE tool = ? AND id = ?", s.tool, r.Wait).Scan(&bseq)
					past = bseq.Int64
				default:
					ready = true
				}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO store_refused(id, tool, made, write, code, message, rested_on, pk, sk, past, live, target, ready)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.id, s.tool, c.made, c.write, code, message, restedOn, pk, sk, past, live, at, ready); err != nil {
				return err
			}
		}
		return s.ready(ctx, tx)
	})
	if err != nil {
		return err
	}
	s.publish(changed)
	return nil
}

// ready marks each refusal ready whose copy now holds what refused it:
// billet's version of its key (the one beside a waiting change's, or the
// copy's own) past the sequence its condition named, or live for Absent;
// or once the follow cursor has reached its target, billet's sequence of
// the key when billet refused it. A change dropped with a refusal is
// ready with it.
func (s *Store) ready(ctx context.Context, tx *sql.Tx) error {
	type waitingFor struct {
		id     int64
		pk, sk string
		past   sql.NullInt64
		live   bool
	}
	var rows []waitingFor
	if err := eachRow(ctx, tx, "SELECT id, pk, sk, past, COALESCE(live, 0) FROM store_refused WHERE tool = ? AND ready = 0 AND rested_on IS NULL AND pk IS NOT NULL", []any{s.tool}, func(r *sql.Rows) error {
		var w waitingFor
		if err := r.Scan(&w.id, &w.pk, &w.sk, &w.past, &w.live); err != nil {
			return err
		}
		rows = append(rows, w)
		return nil
	}); err != nil {
		return err
	}
	for _, w := range rows {
		k := wire.Key{PK: w.pk, SK: w.sk}
		theirs, bseq, ok, err := s.shadow(ctx, tx, k)
		if err != nil {
			return err
		}
		if !ok {
			var b sql.NullInt64
			var deleted bool
			err := tx.QueryRowContext(ctx, "SELECT bseq, deleted FROM store_items WHERE tool = ? AND pk = ? AND sk = ? AND waiting IS NULL", s.tool, k.PK, k.SK).Scan(&b, &deleted)
			switch {
			case errors.Is(err, sql.ErrNoRows):
				deleted = true
			case err != nil:
				return err
			}
			theirs.Deleted, bseq = deleted, b.Int64
		}
		if (w.live && !theirs.Deleted) || (!w.live && bseq > w.past.Int64) {
			if _, err := tx.ExecContext(ctx, "UPDATE store_refused SET ready = 1 WHERE tool = ? AND id = ?", s.tool, w.id); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE store_refused SET ready = 1 WHERE tool = ?1 AND ready = 0 AND rested_on IS NULL
		AND target <= (SELECT cursor FROM store_follow WHERE tool = ?1)`, s.tool); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE store_refused SET ready = 1 WHERE tool = ?1 AND ready = 0 AND rested_on IN
		(SELECT id FROM store_refused WHERE tool = ?1 AND ready = 1)`, s.tool)
	return err
}

// Ready is the refusals ready to hand to the tool, in order, with their
// ids: the first ones, up to one that isn't ready yet or one made after a
// change billet hasn't answered yet (a record change goes ahead of
// earlier files, and the file may yet be refused).
func (s *Store) Ready(ctx context.Context) ([]store.Refusal, []int64, error) {
	var out []store.Refusal
	var ids []int64
	var first sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT MIN(id) FROM store_waiting WHERE tool = ? AND bseq IS NULL", s.tool).Scan(&first); err != nil {
		return nil, nil, err
	}
	stop := false
	err := eachRow(ctx, s.db, "SELECT id, made, write, code, message, rested_on, pk, sk, ready FROM store_refused WHERE tool = ? ORDER BY id", []any{s.tool}, func(r *sql.Rows) error {
		var id, made int64
		var write []byte
		var code, message string
		var restedOn sql.NullInt64
		var pk, sk sql.NullString
		var ready bool
		if err := r.Scan(&id, &made, &write, &code, &message, &restedOn, &pk, &sk, &ready); err != nil {
			return err
		}
		if stop = stop || !ready || (first.Valid && id > first.Int64); stop {
			return nil
		}
		ref := store.Refusal{Ref: strconv.FormatInt(id, 10), Made: time.UnixMilli(made)}
		if err := json.Unmarshal(write, &ref.Write); err != nil {
			return err
		}
		we := &wire.Error{Code: code, Message: message}
		for i, op := range ref.Write.Ops {
			if k := opKey(op); pk.Valid && k.PK == pk.String && k.SK == sk.String {
				we.Op = &i
				break
			}
		}
		ref.Err = we
		if restedOn.Valid {
			ref.RestedOn = strconv.FormatInt(restedOn.Int64, 10)
		}
		out = append(out, ref)
		ids = append(ids, id)
		return nil
	})
	return out, ids, err
}

// Settle forgets refusal id, which the tool took.
func (s *Store) Settle(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM store_refused WHERE tool = ? AND id = ?", s.tool, id)
	return err
}
