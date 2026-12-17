// Package local is the store's backend over a local SQLite database, opened
// with sqlitedb. It mirrors billet's model so a tool can't pass locally and
// break on billet: one sequence per write in commit order, the same two
// indexes, wire's limits, and deletes kept as tombstones for
// wire.TombstoneTTL, with the reload answers wire.ChangesRequest gives.
//
// One process owns a tool's store (diazo serve, muster's daemon), so a
// committed write is handed to that process's Changes subscribers after it
// commits. Nothing polls and nothing watches the file: a second process
// writing the same database is not seen by the first one's feeds.
package local

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/subaud-tools/tools-common/sqlitedb"
	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Migrations are the store's schema steps, append-only.
var Migrations = []sqlitedb.Step{
	sqlitedb.SQL(`
CREATE TABLE store_items (
  tool       TEXT NOT NULL,
  pk         TEXT NOT NULL,
  sk         TEXT NOT NULL,
  i1pk       TEXT,
  i1sk       TEXT,
  i2pk       TEXT,
  i2sk       TEXT,
  data       BLOB,
  seq        INTEGER NOT NULL,
  deleted    INTEGER NOT NULL DEFAULT 0,
  deleted_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (tool, pk, sk)
);
CREATE INDEX store_items_index1 ON store_items(tool, i1pk, i1sk, pk, sk) WHERE i1pk IS NOT NULL;
CREATE INDEX store_items_index2 ON store_items(tool, i2pk, i2sk, pk, sk) WHERE i2pk IS NOT NULL;
CREATE INDEX store_items_seq ON store_items(tool, seq);
CREATE INDEX store_items_tombstones ON store_items(tool, deleted_at) WHERE deleted = 1;
CREATE TABLE store_counter (
  tool   TEXT PRIMARY KEY,
  seq    INTEGER NOT NULL DEFAULT 0,
  purged INTEGER NOT NULL DEFAULT 0
);
`),
	// A printed file's bytes, beside its pointer item (wire.FileKey(path)).
	sqlitedb.SQL(`
CREATE TABLE store_files (
  tool TEXT NOT NULL,
  path TEXT NOT NULL,
  data BLOB NOT NULL,
  PRIMARY KEY (tool, path)
);
`),
	// The billet workspace a copy follows (Follow): one row, or none for a
	// plain local database.
	sqlitedb.SQL(`
CREATE TABLE store_follow (
  tool      TEXT PRIMARY KEY,
  address   TEXT NOT NULL,
  workspace TEXT NOT NULL,
  filled    INTEGER NOT NULL DEFAULT 0
);
`),
	// A copy's own sequence, with billet's beside it (bseq), the follow
	// cursor in billet's numbers, and the changes Send made that wait for
	// billet: the waiting list, billet's version of each key a waiting
	// change overlays (store_shadow), and the changes billet refused, kept
	// until the tool takes them. An existing copy keeps every number it has.
	sqlitedb.SQL(`
ALTER TABLE store_items ADD COLUMN bseq INTEGER;
ALTER TABLE store_items ADD COLUMN waiting INTEGER;
UPDATE store_items SET bseq = seq WHERE tool IN (SELECT tool FROM store_follow);
ALTER TABLE store_follow ADD COLUMN cursor INTEGER NOT NULL DEFAULT 0;
UPDATE store_follow SET cursor = COALESCE((SELECT seq FROM store_counter c WHERE c.tool = store_follow.tool), 0);
CREATE TABLE store_waiting (
  id    INTEGER PRIMARY KEY AUTOINCREMENT,
  tool  TEXT NOT NULL,
  seq   INTEGER NOT NULL,
  made  INTEGER NOT NULL,
  write BLOB NOT NULL,
  rests BLOB NOT NULL,
  tries INTEGER NOT NULL DEFAULT 0,
  bseq  INTEGER
);
CREATE TABLE store_shadow (
  tool TEXT NOT NULL, pk TEXT NOT NULL, sk TEXT NOT NULL,
  i1pk TEXT, i1sk TEXT, i2pk TEXT, i2sk TEXT, data BLOB,
  seq INTEGER NOT NULL, bseq INTEGER NOT NULL, deleted INTEGER NOT NULL,
  PRIMARY KEY (tool, pk, sk)
);
CREATE TABLE store_refused (
  id INTEGER PRIMARY KEY,
  tool TEXT NOT NULL, made INTEGER NOT NULL, write BLOB NOT NULL,
  code TEXT NOT NULL, message TEXT NOT NULL,
  rested_on INTEGER,
  pk TEXT, sk TEXT, past INTEGER, live INTEGER, target INTEGER,
  ready INTEGER NOT NULL DEFAULT 0
);
`),
	// A waiting change SendFile made: the file's path and bytes, and
	// billet's sequence of its pointer when it was made (after), which
	// tells a pointer billet put for it from one it held before.
	sqlitedb.SQL(`
ALTER TABLE store_waiting ADD COLUMN path TEXT;
ALTER TABLE store_waiting ADD COLUMN bytes BLOB;
ALTER TABLE store_waiting ADD COLUMN after INTEGER NOT NULL DEFAULT 0;
`),
	// A collection's header (wire.Collection), by its scope: one row for a
	// collection this database holds, its records under the same scope.
	sqlitedb.SQL(`
CREATE TABLE store_collections (
  scope     TEXT PRIMARY KEY,
  tool      TEXT NOT NULL,
  owner     TEXT NOT NULL,
  authority TEXT NOT NULL,
  handoff   INTEGER NOT NULL,
  moving    TEXT NOT NULL DEFAULT ''
);
`),
	// A collection's handoff attempts: the attempt that moves, moved or
	// took it (store_collections.attempt), and the copy a destination
	// stages for one (store_staging), its records under the scope
	// "<scope>#stage" beside the collection's own.
	sqlitedb.SQL(`
ALTER TABLE store_collections ADD COLUMN attempt TEXT NOT NULL DEFAULT '';
CREATE TABLE store_staging (
  scope     TEXT PRIMARY KEY,
  attempt   TEXT NOT NULL,
  tool      TEXT NOT NULL,
  owner     TEXT NOT NULL,
  authority TEXT NOT NULL,
  handoff   INTEGER NOT NULL,
  moving    TEXT NOT NULL,
  hattempt  TEXT NOT NULL,
  done      INTEGER NOT NULL DEFAULT 0
);
`),
	// A staged attempt sealed by the digest that verified it: no import
	// touches it until it is taken or aborted.
	sqlitedb.SQL(`ALTER TABLE store_staging ADD COLUMN sealed INTEGER NOT NULL DEFAULT 0;`),
}

// Options configures Open.
type Options struct {
	// Now is the clock tombstones expire by; nil is time.Now.
	Now func() time.Time
}

// Store is one tool's store in a local database, or one collection's
// (OpenCollection).
type Store struct {
	db *sqlitedb.DB
	// tool is the scope every row is kept under: the tool's name, or a
	// collection's scope (collectionScope).
	tool string
	now  func() time.Time
	coll *collection // nil for a tool's store

	// mu orders writes with their hand-off to subscribers, and a new
	// subscriber's backlog read with both, so a feed sees every change once.
	mu   sync.Mutex
	subs map[*feed]struct{}

	// afterHeaderRead, set only by tests, runs inside Collection between
	// its reads.
	afterHeaderRead func()
}

var _ store.Store = (*Store)(nil)

// Open opens the tool's store in the database at path, creating and
// migrating it as needed, and purges expired tombstones.
func Open(ctx context.Context, path string, tool wire.Tool, opts Options) (*Store, error) {
	return open(ctx, path, string(tool), nil, opts)
}

func open(ctx context.Context, path, scope string, coll *collection, opts Options) (*Store, error) {
	db, err := sqlitedb.Open(ctx, path, sqlitedb.Options{Migrations: Migrations})
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, tool: scope, coll: coll, now: opts.Now, subs: map[*feed]struct{}{}}
	if s.now == nil {
		s.now = time.Now
	}
	// The transaction starts with a write, as every one here does: one that
	// reads first fails at once if another process wrote in between.
	if err := db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO store_counter(tool) VALUES (?) ON CONFLICT(tool) DO NOTHING", s.tool); err != nil {
			return err
		}
		return s.purge(ctx, tx)
	}); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close ends every feed and closes the database.
func (s *Store) Close() error {
	s.mu.Lock()
	for f := range s.subs {
		f.end(nil)
	}
	s.subs = map[*feed]struct{}{}
	s.mu.Unlock()
	return s.db.Close()
}

const itemCols = "pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, deleted"

func scanItem(sc interface{ Scan(...any) error }) (wire.Item, error) {
	var it wire.Item
	var i1pk, i1sk, i2pk, i2sk sql.NullString
	var data []byte
	err := sc.Scan(&it.PK, &it.SK, &i1pk, &i1sk, &i2pk, &i2sk, &data, &it.Seq, &it.Deleted)
	if i1pk.Valid {
		it.Index1 = &wire.Key{PK: i1pk.String, SK: i1sk.String}
	}
	if i2pk.Valid {
		it.Index2 = &wire.Key{PK: i2pk.String, SK: i2sk.String}
	}
	if len(data) > 0 {
		it.Data = data
	}
	return it, err
}

// Get reads one item; store.ErrNotFound for none or a tombstone.
func (s *Store) Get(ctx context.Context, k wire.Key) (wire.Item, error) {
	it, err := scanItem(s.db.QueryRowContext(ctx, "SELECT "+itemCols+" FROM store_items WHERE tool = ? AND pk = ? AND sk = ? AND deleted = 0", s.tool, k.PK, k.SK))
	if errors.Is(err, sql.ErrNoRows) {
		return wire.Item{}, store.ErrNotFound
	}
	return it, err
}

// Each calls fn with every live item, in the order of the writes that last
// wrote them: what joining and ejecting copy. It stops at fn's first error.
func (s *Store) Each(ctx context.Context, fn func(wire.Item) error) error {
	rows, err := s.db.QueryContext(ctx, "SELECT "+itemCols+" FROM store_items WHERE tool = ? AND deleted = 0 ORDER BY seq, pk, sk", s.tool)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var items []wire.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_ = rows.Close()
	for _, it := range items {
		if err := fn(it); err != nil {
			return err
		}
	}
	return nil
}

func indexCols(k *wire.Key) (any, any) {
	if k == nil {
		return nil, nil
	}
	return k.PK, k.SK
}

// Write applies w in one SQLite transaction that starts by taking the
// write's sequence, so a failed write takes none. On a collection it is
// the owner's write, at w.Handoff or, when that is 0, at the number the
// collection holds (WriteAs says what is refused).
func (s *Store) Write(ctx context.Context, w wire.WriteRequest) (int64, error) {
	return s.write(ctx, "", w)
}

// write is Write, as login on a collection ("" is its owner, at the number
// it holds when w names none).
func (s *Store) write(ctx context.Context, login string, w wire.WriteRequest) (int64, error) {
	if err := wire.CheckWrite(w); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var seq int64
	var changed []wire.Item
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		if seq, err = s.next(ctx, tx); err != nil {
			return err
		}
		if err := s.guard(ctx, tx, login, w.Handoff); err != nil {
			return err
		}
		if changed, err = s.apply(ctx, tx, seq, w.Ops); err != nil {
			return err
		}
		return s.purge(ctx, tx)
	})
	if err != nil {
		return 0, err
	}
	s.publish(changed)
	return seq, nil
}

// Send is Write: a local store's writes are already this machine's. Its
// Pending names no change.
func (s *Store) Send(ctx context.Context, w wire.WriteRequest) (store.Pending, error) {
	seq, err := s.Write(ctx, w)
	if err != nil {
		return store.Pending{}, err
	}
	return store.Pending{Seq: seq}, nil
}

// SendFile is PutFile: a local store's writes are already this
// machine's. Its Pending names no change.
func (s *Store) SendFile(ctx context.Context, path string, data []byte) (store.Pending, error) {
	it, err := s.PutFile(ctx, path, data)
	if err != nil {
		return store.Pending{}, err
	}
	return store.Pending{Seq: it.Seq}, nil
}

// OnRefused keeps nothing: billet refuses nothing a local store wrote.
func (s *Store) OnRefused(func(context.Context, store.Refusal) error) {}

// next takes the next sequence, the first statement of every write's
// transaction.
func (s *Store) next(ctx context.Context, tx *sql.Tx) (int64, error) {
	var seq int64
	err := tx.QueryRowContext(ctx, "UPDATE store_counter SET seq = seq + 1 WHERE tool = ? RETURNING seq", s.tool).Scan(&seq)
	return seq, err
}

// apply checks and writes ops at seq inside tx and returns the items they
// wrote, for publish once tx commits.
func (s *Store) apply(ctx context.Context, tx *sql.Tx, seq int64, ops []wire.Op) ([]wire.Item, error) {
	var changed []wire.Item
	now := s.now().UnixMilli()
	for i, op := range ops {
		k := opKey(op)
		if err := s.check(ctx, tx, i, k, op.If); err != nil {
			return nil, err
		}
		if op.Put != nil {
			i1pk, i1sk := indexCols(op.Put.Index1)
			i2pk, i2sk := indexCols(op.Put.Index2)
			if _, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, deleted, deleted_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0)
				ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = excluded.i1pk, i1sk = excluded.i1sk, i2pk = excluded.i2pk,
				  i2sk = excluded.i2sk, data = excluded.data, seq = excluded.seq, deleted = 0, deleted_at = 0`,
				s.tool, k.PK, k.SK, i1pk, i1sk, i2pk, i2sk, []byte(op.Put.Data), seq); err != nil {
				return nil, err
			}
			it := *op.Put
			it.Seq, it.Deleted = seq, false
			changed = append(changed, it)
			continue
		}
		// A delete always leaves a tombstone with the write's sequence,
		// whether or not the item was there, as billet's does.
		if _, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, seq, deleted, deleted_at) VALUES (?, ?, ?, ?, 1, ?)
			ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = NULL, i1sk = NULL, i2pk = NULL, i2sk = NULL, data = NULL,
			  seq = excluded.seq, deleted = 1, deleted_at = excluded.deleted_at`, s.tool, k.PK, k.SK, seq, now); err != nil {
			return nil, err
		}
		changed = append(changed, wire.Item{Key: k, Seq: seq, Deleted: true})
	}
	return changed, nil
}

// check refuses op i when its condition does not hold, inside the write's
// transaction. A tombstone counts as absent.
func (s *Store) check(ctx context.Context, tx *sql.Tx, i int, k wire.Key, c *wire.Condition) error {
	if c == nil {
		return nil
	}
	var seq int64
	err := tx.QueryRowContext(ctx, "SELECT seq FROM store_items WHERE tool = ? AND pk = ? AND sk = ? AND deleted = 0", s.tool, k.PK, k.SK).Scan(&seq)
	present := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	switch {
	case c.Absent && present:
		return &wire.Error{Code: wire.CodeConditionFailed, Op: &i, Message: fmt.Sprintf("%s is present", k)}
	case !c.Absent && !present:
		return &wire.Error{Code: wire.CodeConditionFailed, Op: &i, Message: fmt.Sprintf("%s is absent, not at seq %d", k, c.Seq)}
	case !c.Absent && seq != c.Seq:
		return &wire.Error{Code: wire.CodeConditionFailed, Op: &i, Message: fmt.Sprintf("%s is at seq %d, not %d", k, seq, c.Seq)}
	}
	return nil
}

func opKey(op wire.Op) wire.Key {
	if op.Put != nil {
		return op.Put.Key
	}
	return *op.Delete
}

// purge removes tombstones older than wire.TombstoneTTL, but for a waiting
// change's, and remembers the
// newest sequence it removed: a cursor before it has missed a delete.
func (s *Store) purge(ctx context.Context, tx *sql.Tx) error {
	cutoff := s.now().Add(-wire.TombstoneTTL).UnixMilli()
	var newest sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT MAX(seq) FROM store_items WHERE tool = ? AND deleted = 1 AND deleted_at < ? AND waiting IS NULL", s.tool, cutoff).Scan(&newest); err != nil {
		return err
	}
	if !newest.Valid {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM store_items WHERE tool = ? AND deleted = 1 AND deleted_at < ? AND waiting IS NULL", s.tool, cutoff); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE store_counter SET purged = MAX(purged, ?) WHERE tool = ?", newest.Int64, s.tool)
	return err
}
