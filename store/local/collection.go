package local

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/subaud-tools/tools-common/store/wire"
)

// CollectionOptions configures OpenCollection.
type CollectionOptions struct {
	Options
	// Place is this place's name as an authority: wire.Local on the device,
	// the deployment's address on billet (and in storetest's server).
	Place string
	// Create makes the collection here, with Place its authority at
	// handoff 1, when the database holds none. Without it a place holds a
	// collection only once a handoff imported one.
	Create bool
}

// collection is what a collection's store knows of itself: whose it is and
// where it is.
type collection struct {
	tool  wire.Tool
	owner string
	place string
}

// collectionScope is the scope a collection's rows are kept under: its
// person scope and its tool, which no tool's own store can be named.
func collectionScope(owner string, tool wire.Tool) string {
	return wire.PersonScope(owner) + "/" + string(tool)
}

// OpenCollection opens owner's collection of tool's records in the database
// at path, beside the tool's own store (Open) and in a scope of its own, so
// a machine's own records never mix with it. It is a Store like any other,
// but every write (Write, PutFile, Send, SendFile) goes in only while this
// place is the collection's authority, not moving it, at the handoff number
// it names: WriteAs says what is refused. The handoff's ops (Begin, Import,
// Digest, Finish, Take, Abort) move its authority, and Collection reads its
// header.
func OpenCollection(ctx context.Context, path string, tool wire.Tool, owner string, opts CollectionOptions) (*Store, error) {
	if owner == "" || opts.Place == "" {
		return nil, &wire.Error{Code: wire.CodeBadRequest, Message: "a collection names its owner and this place"}
	}
	s, err := open(ctx, path, collectionScope(owner, tool), &collection{tool: tool, owner: owner, place: opts.Place}, opts.Options)
	if err != nil {
		return nil, err
	}
	if opts.Create {
		_, err = s.db.ExecContext(ctx, `INSERT INTO store_collections(scope, tool, owner, authority, handoff) VALUES (?, ?, ?, ?, 1)
			ON CONFLICT(scope) DO NOTHING`, s.tool, string(tool), owner, opts.Place)
	}
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

// Name is this place's name as an authority (CollectionOptions.Place).
func (s *Store) Name() string {
	if s.coll == nil {
		return ""
	}
	return s.coll.place
}

// WriteAs is Write by login at w.Handoff, as the state API takes one: it
// is refused with forbidden for anyone but the owner, bad_request for a
// write naming no handoff number, moved (naming the authority) when this
// place isn't the authority or holds another number, and busy while a
// handoff moves it or this place waits to take it over. A store that is no collection is refused bad_request.
func (s *Store) WriteAs(ctx context.Context, login string, w wire.WriteRequest) (int64, error) {
	if err := s.as(login, w.Handoff); err != nil {
		return 0, err
	}
	return s.write(ctx, login, w)
}

// PutFileAs is PutFile by login at handoff, refused as WriteAs is.
func (s *Store) PutFileAs(ctx context.Context, login string, handoff int64, path string, data []byte) (wire.Item, error) {
	if err := s.as(login, handoff); err != nil {
		return wire.Item{}, err
	}
	return s.putFile(ctx, login, handoff, path, data)
}

func (s *Store) as(login string, handoff int64) error {
	switch {
	case s.coll == nil:
		return notCollection()
	case login == "":
		return &wire.Error{Code: wire.CodeForbidden, Message: "a write to a collection names who makes it"}
	case handoff <= 0:
		return &wire.Error{Code: wire.CodeBadRequest, Message: "a write to a collection names the handoff number it expects"}
	}
	return nil
}

func notCollection() error {
	return &wire.Error{Code: wire.CodeBadRequest, Message: "this store is not a collection"}
}

// guard refuses a write to a collection, inside its transaction, as
// WriteAs says: login "" is the owner, and handoff 0 the number held. A
// tool's own store takes every write.
func (s *Store) guard(ctx context.Context, tx *sql.Tx, login string, handoff int64) error {
	if s.coll == nil {
		return nil
	}
	c, ok, err := s.header(ctx, tx)
	if err != nil {
		return err
	}
	if taking, err := s.takingOver(ctx, tx); err != nil || taking {
		return cmpErr(err, takingOver())
	}
	switch {
	case !ok:
		return &wire.Error{Code: wire.CodeNotFound, Message: "no collection here"}
	case login != "" && login != c.Owner:
		return &wire.Error{Code: wire.CodeForbidden, Message: fmt.Sprintf("the collection is %s's: only its owner writes to it", c.Owner)}
	case c.Authority != s.coll.place:
		return &wire.Error{Code: wire.CodeMoved, Where: c.Authority, Message: fmt.Sprintf("this copy is read only: the collection's authority is %s at handoff %d", c.Authority, c.Handoff)}
	case handoff != 0 && handoff != c.Handoff:
		return &wire.Error{Code: wire.CodeMoved, Where: c.Authority, Message: fmt.Sprintf("the write expects handoff %d; the collection is at %d", handoff, c.Handoff)}
	case c.Moving != "":
		return &wire.Error{Code: wire.CodeBusy, Message: fmt.Sprintf("the collection is moving to %s: send the write again", c.Moving)}
	}
	return nil
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// header reads the collection's header; false when the place holds none.
func (s *Store) header(ctx context.Context, q queryer) (wire.Collection, bool, error) {
	var c wire.Collection
	var tool string
	err := q.QueryRowContext(ctx, "SELECT tool, owner, authority, handoff, moving, attempt FROM store_collections WHERE scope = ?", s.tool).
		Scan(&tool, &c.Owner, &c.Authority, &c.Handoff, &c.Moving, &c.Attempt)
	if errors.Is(err, sql.ErrNoRows) {
		return wire.Collection{}, false, nil
	}
	c.Tool = wire.Tool(tool)
	return c, err == nil, err
}

func (s *Store) setHeader(ctx context.Context, tx *sql.Tx, c wire.Collection) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO store_collections(scope, tool, owner, authority, handoff, moving, attempt) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(scope) DO UPDATE SET tool = excluded.tool, owner = excluded.owner, authority = excluded.authority,
		  handoff = excluded.handoff, moving = excluded.moving, attempt = excluded.attempt`,
		s.tool, string(c.Tool), c.Owner, c.Authority, c.Handoff, c.Moving, c.Attempt)
	return err
}

// Collection reads the collection's header; store.ErrNotFound when this
// place holds none.
func (s *Store) Collection(ctx context.Context) (wire.Collection, error) {
	if s.coll == nil {
		return wire.Collection{}, notCollection()
	}
	// One transaction for both reads: a take committing between them would
	// show no header and no staged copy, and not_found makes a sender drop
	// a waiting edit.
	var c wire.Collection
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		h, ok, err := s.header(ctx, tx)
		if err != nil {
			return err
		}
		if s.afterHeaderRead != nil {
			s.afterHeaderRead()
		}
		if ok {
			c = h
			return nil
		}
		if taking, err := s.takingOver(ctx, tx); err != nil || taking {
			return cmpErr(err, takingOver())
		}
		return &wire.Error{Code: wire.CodeNotFound, Message: "no collection here"}
	})
	return c, err
}

func cmpErr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

// takingOver is the answer a place gives while it holds a sealed copy that
// waits to be taken: busy, so a change sent to it waits and is sent again.
func takingOver() error {
	return &wire.Error{Code: wire.CodeBusy, Message: "this place is taking the collection over: send it again"}
}

// TakingOver says whether this place holds a sealed handoff attempt and
// isn't the authority yet: the window between the source's finish and the
// take over, in which every write and read of the collection's changes is
// answered busy (never not_found or moved), so a change sent here waits.
func (s *Store) TakingOver(ctx context.Context) (bool, error) {
	if s.coll == nil {
		return false, nil
	}
	return s.takingOver(ctx, s.db)
}

func (s *Store) takingOver(ctx context.Context, q queryer) (bool, error) {
	st, staged, err := s.staged(ctx, q)
	if err != nil || !staged || !st.sealed {
		return false, err
	}
	c, ok, err := s.header(ctx, q)
	return !(ok && c.Authority == s.coll.place), err
}

// Moved says whether the collection here has moved to another place: its
// header names another authority. A place that holds no collection yet
// hasn't.
func (s *Store) Moved(ctx context.Context) (wire.Collection, bool, error) {
	if s.coll == nil {
		return wire.Collection{}, false, nil
	}
	c, ok, err := s.header(ctx, s.db)
	return c, ok && c.Authority != s.coll.place, err
}

// stage is the scope the copy staged for a handoff attempt is kept under,
// beside the collection's own.
func (s *Store) stage() string { return s.tool + "#stage" }

// staging is the attempt staged here, the source's header it came with,
// and whether its last page arrived; false when none is.
type staging struct {
	attempt string
	header  wire.Collection
	done    bool
	sealed  bool
}

func (s *Store) staged(ctx context.Context, q queryer) (staging, bool, error) {
	var st staging
	var tool string
	err := q.QueryRowContext(ctx, `SELECT attempt, tool, owner, authority, handoff, moving, hattempt, done, sealed FROM store_staging WHERE scope = ?`, s.tool).
		Scan(&st.attempt, &tool, &st.header.Owner, &st.header.Authority, &st.header.Handoff, &st.header.Moving, &st.header.Attempt, &st.done, &st.sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return staging{}, false, nil
	}
	st.header.Tool = wire.Tool(tool)
	return st, err == nil, err
}

// dropStage drops the staging area: its record, its records and files and
// its counter.
func (s *Store) dropStage(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{"DELETE FROM store_staging WHERE scope = ?1", "DELETE FROM store_items WHERE tool = ?2",
		"DELETE FROM store_files WHERE tool = ?2", "DELETE FROM store_counter WHERE tool = ?2"} {
		if _, err := tx.ExecContext(ctx, q, s.tool, s.stage()); err != nil {
			return err
		}
	}
	return nil
}

// change runs fn on the header in one transaction that starts with a
// write, and keeps the header fn returns; fn returning the header as it
// was (an op done before) writes nothing new. fn may change more in tx.
func (s *Store) change(ctx context.Context, fn func(tx *sql.Tx, c wire.Collection, ok bool) (wire.Collection, error)) (wire.Collection, error) {
	if s.coll == nil {
		return wire.Collection{}, notCollection()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out wire.Collection
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE store_counter SET seq = seq WHERE tool = ?", s.tool); err != nil {
			return err
		}
		c, ok, err := s.header(ctx, tx)
		if err != nil {
			return err
		}
		if out, err = fn(tx, c, ok); err != nil {
			return err
		}
		if out == c {
			return nil
		}
		return s.setHeader(ctx, tx, out)
	})
	return out, err
}

// authority checks the header for an op only the authority at handoff
// answers: moved, naming the authority, when this place isn't it or holds
// another number.
func (s *Store) authority(c wire.Collection, ok bool, handoff int64) error {
	switch {
	case !ok:
		return &wire.Error{Code: wire.CodeNotFound, Message: "no collection here"}
	case c.Authority != s.coll.place:
		return &wire.Error{Code: wire.CodeMoved, Where: c.Authority, Message: fmt.Sprintf("the collection's authority is %s at handoff %d", c.Authority, c.Handoff)}
	case c.Handoff != handoff:
		return &wire.Error{Code: wire.CodeMoved, Where: c.Authority, Message: fmt.Sprintf("the collection is at handoff %d, not %d", c.Handoff, handoff)}
	}
	return nil
}

func needAttempt(attempt string) error {
	if attempt == "" {
		return &wire.Error{Code: wire.CodeBadRequest, Message: "a handoff's op names its attempt"}
	}
	return nil
}

// Begin marks the authority at r.Handoff moving to r.To under r.Attempt:
// its writes are refused busy until Finish or Abort. Begun again for the
// same attempt, it answers the header as it stands; another attempt is
// refused busy while one moves it.
func (s *Store) Begin(ctx context.Context, r wire.CollectionBeginRequest) (wire.Collection, error) {
	if err := needAttempt(r.Attempt); err != nil {
		return wire.Collection{}, err
	}
	return s.change(ctx, func(_ *sql.Tx, c wire.Collection, ok bool) (wire.Collection, error) {
		if err := s.authority(c, ok, r.Handoff); err != nil {
			return c, err
		}
		switch {
		case r.To == "" || r.To == s.coll.place:
			return c, &wire.Error{Code: wire.CodeBadRequest, Message: "a handoff moves the collection to another place"}
		case c.Moving == r.To && c.Attempt == r.Attempt:
			return c, nil
		case c.Moving != "":
			return c, &wire.Error{Code: wire.CodeBusy, Message: fmt.Sprintf("the collection is moving to %s by another handoff", c.Moving)}
		}
		c.Moving, c.Attempt = r.To, r.Attempt
		return c, nil
	})
}

// Abort ends r.Attempt here. On the authority at r.Handoff moving under it,
// writes go in again; on a place staging it, the staged copy is dropped.
// Another attempt's state is left as it is, and an abort of an attempt
// that isn't here answers the header as it stands. After this place
// finished the attempt, it is refused moved, naming the new authority.
func (s *Store) Abort(ctx context.Context, r wire.CollectionAbortRequest) (wire.Collection, error) {
	if err := needAttempt(r.Attempt); err != nil {
		return wire.Collection{}, err
	}
	return s.change(ctx, func(tx *sql.Tx, c wire.Collection, ok bool) (wire.Collection, error) {
		switch {
		case ok && c.Authority == s.coll.place:
			if err := s.authority(c, ok, r.Handoff); err != nil {
				return c, err
			}
			if c.Moving != "" && c.Attempt == r.Attempt {
				c.Moving, c.Attempt = "", ""
			}
		case ok && c.Attempt == r.Attempt && c.Handoff == r.Handoff+1:
			return c, &wire.Error{Code: wire.CodeMoved, Where: c.Authority, Message: "the handoff finished: run it again to end it"}
		}
		st, staged, err := s.staged(ctx, tx)
		if err != nil {
			return c, err
		}
		if staged && st.attempt == r.Attempt {
			return c, s.dropStage(ctx, tx)
		}
		return c, nil
	})
}

// Finish records the begun move of the authority at r.Handoff to r.To by
// r.Attempt: the authority is r.To at r.Handoff+1, and this place keeps
// its records, read only, refusing writes as moved to r.To. Finished
// again, it answers the header as it stands.
func (s *Store) Finish(ctx context.Context, r wire.CollectionFinishRequest) (wire.Collection, error) {
	if err := needAttempt(r.Attempt); err != nil {
		return wire.Collection{}, err
	}
	return s.change(ctx, func(_ *sql.Tx, c wire.Collection, ok bool) (wire.Collection, error) {
		if ok && c.Authority == r.To && c.Handoff == r.Handoff+1 && c.Attempt == r.Attempt {
			return c, nil
		}
		if err := s.authority(c, ok, r.Handoff); err != nil {
			return c, err
		}
		if c.Moving != r.To || c.Attempt != r.Attempt {
			return c, &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("the collection is not moving to %s by this handoff: begin first", r.To)}
		}
		c.Authority, c.Handoff, c.Moving = r.To, r.Handoff+1, ""
		return c, nil
	})
}

// Take makes this place the authority at r.Handoff with the copy staged and
// sealed for r.Attempt from r.From begun at r.Handoff-1, once r.Source, the
// source's header, shows it finished the move here by that attempt:
// in one transaction the staged copy replaces the one the place held, whose
// rows go. Taken again, it answers the header as it stands; a take for an
// attempt not sealed here (aborted, replaced by another, or cut short), or
// without the source's finish, is refused.
func (s *Store) Take(ctx context.Context, r wire.CollectionTakeRequest) (wire.Collection, error) {
	if err := needAttempt(r.Attempt); err != nil {
		return wire.Collection{}, err
	}
	return s.change(ctx, func(tx *sql.Tx, c wire.Collection, ok bool) (wire.Collection, error) {
		if ok && c.Authority == s.coll.place && c.Handoff == r.Handoff && c.Attempt == r.Attempt {
			return c, nil
		}
		st, staged, err := s.staged(ctx, tx)
		if err != nil {
			return c, err
		}
		h := st.header
		if !staged || st.attempt != r.Attempt || !st.sealed || h.Authority != r.From || h.Handoff != r.Handoff-1 ||
			h.Moving != s.coll.place || h.Attempt != r.Attempt || (ok && c.Authority == s.coll.place) {
			return c, &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("this place holds no sealed copy from %s staged by handoff %s", r.From, r.Attempt)}
		}
		if src := r.Source; src.Authority != s.coll.place || src.Handoff != r.Handoff || src.Attempt != r.Attempt || src.Moving != "" ||
			src.Owner != s.coll.owner || src.Tool != s.coll.tool {
			return c, &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("the source shows no finish to %s at handoff %d by handoff %s", s.coll.place, r.Handoff, r.Attempt)}
		}
		for _, q := range []string{
			"DELETE FROM store_items WHERE tool = ?1",
			"DELETE FROM store_files WHERE tool = ?1",
			"UPDATE store_items SET tool = ?1 WHERE tool = ?2",
			"UPDATE store_files SET tool = ?1 WHERE tool = ?2",
			`UPDATE store_counter SET (seq, purged) = (SELECT seq, purged FROM store_counter WHERE tool = ?2) WHERE tool = ?1`,
			"DELETE FROM store_counter WHERE tool = ?2",
			"DELETE FROM store_staging WHERE scope = ?1",
		} {
			if _, err := tx.ExecContext(ctx, q, s.tool, s.stage()); err != nil {
				return c, err
			}
		}
		return wire.Collection{Tool: h.Tool, Owner: h.Owner, Authority: s.coll.place, Handoff: r.Handoff, Attempt: r.Attempt}, nil
	})
}

// Import writes one page of the source's records for r.Attempt into this
// place's staging area, beside the copy the place holds and never over it,
// each at its own sequence (a tombstone deletes the record and its file; a
// record staged newer is kept), and moves the staged copy's last change
// number up to r.Head, with every cursor before it answered reload once it
// is taken: the deletes before it aren't here. A printed file's live
// pointer needs its bytes in files, by path, with the pointer's size and
// hash. The first page (r.First) starts the attempt's staging area afresh,
// dropping any other attempt's, and sets its last change number to r.Head;
// a later page for an attempt not staged here is refused. r.Done marks the
// last page. Once an attempt's copy is sealed (Digest with Seal), any
// import is refused: another attempt's busy, naming the sealed one. The staged header is the source's as it stands (taking edits
// during the copy, begun by this attempt during the catch-up). Refused
// while this place is the authority, or for another owner's or tool's
// collection, or one moving elsewhere.
func (s *Store) Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error {
	if s.coll == nil {
		return notCollection()
	}
	if err := needAttempt(r.Attempt); err != nil {
		return err
	}
	h := r.Collection
	switch {
	case h.Owner != s.coll.owner || h.Tool != s.coll.tool:
		return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("an import of %s's %s into %s's %s", h.Owner, h.Tool, s.coll.owner, s.coll.tool)}
	case h.Authority == s.coll.place || (h.Moving != "" && (h.Moving != s.coll.place || h.Attempt != r.Attempt)):
		return &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("the collection is not moving here, to %s, by handoff %s", s.coll.place, r.Attempt)}
	}
	for i, it := range r.Items {
		if it.Deleted {
			if it.Seq <= 0 || it.Seq > r.Head || it.PK == "" || it.SK == "" {
				return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("item %d: a tombstone at a sequence from 1 to %d", i, r.Head)}
			}
			continue
		}
		if err := wire.CheckWrite(wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: it.Key, Index1: it.Index1, Index2: it.Index2, Data: it.Data}}}}); err != nil {
			return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("item %d: %v", i, err)}
		}
		if it.Seq <= 0 || it.Seq > r.Head {
			return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("item %d: a live record at a sequence from 1 to %d", i, r.Head)}
		}
		if it.PK == wire.FilePartition {
			var p wire.FilePointer
			data, ok := files[it.SK]
			sum := sha256.Sum256(data)
			if json.Unmarshal(it.Data, &p) != nil || !ok || p.Size != int64(len(data)) || p.Hash != hex.EncodeToString(sum[:]) {
				return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("no bytes for %s with its pointer's size and hash", it.SK)}
			}
		}
	}
	stage := s.stage()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE store_counter SET seq = seq WHERE tool = ?", s.tool); err != nil {
			return err
		}
		c, ok, err := s.header(ctx, tx)
		if err != nil {
			return err
		}
		if ok && c.Authority == s.coll.place {
			return &wire.Error{Code: wire.CodeConditionFailed, Message: "this place is the collection's authority: it imports nothing"}
		}
		if st, staged, err := s.staged(ctx, tx); err != nil {
			return err
		} else if staged && st.sealed && st.attempt != r.Attempt {
			return &wire.Error{Code: wire.CodeBusy, Attempt: st.attempt, Message: fmt.Sprintf("handoff %s's copy is sealed here: it is taken or aborted first", st.attempt)}
		} else if staged && st.sealed {
			return &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("handoff %s's copy is sealed: nothing more is imported", st.attempt)}
		}
		if r.First {
			if err := s.dropStage(ctx, tx); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO store_counter(tool, seq, purged) VALUES (?, ?, ?)", stage, r.Head, r.Head); err != nil {
				return err
			}
		} else {
			st, staged, err := s.staged(ctx, tx)
			if err != nil {
				return err
			}
			if !staged || st.attempt != r.Attempt {
				return &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("no copy staged here by handoff %s: start it again", r.Attempt)}
			}
			if _, err := tx.ExecContext(ctx, "UPDATE store_counter SET seq = MAX(seq, ?1), purged = MAX(purged, ?1) WHERE tool = ?2", r.Head, stage); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO store_staging(scope, attempt, tool, owner, authority, handoff, moving, hattempt, done)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(scope) DO UPDATE SET tool = excluded.tool, owner = excluded.owner, authority = excluded.authority,
			  handoff = excluded.handoff, moving = excluded.moving, hattempt = excluded.hattempt, done = excluded.done`,
			s.tool, r.Attempt, string(h.Tool), h.Owner, h.Authority, h.Handoff, h.Moving, h.Attempt, r.Done); err != nil {
			return err
		}
		now := s.now().UnixMilli()
		for _, it := range r.Items {
			var held int64
			err := tx.QueryRowContext(ctx, "SELECT seq FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", stage, it.PK, it.SK).Scan(&held)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if held > it.Seq {
				continue // a newer version came first
			}
			if err := stageItem(ctx, tx, stage, it, now, files); err != nil {
				return err
			}
		}
		return nil
	})
}

// stageItem writes it into scope at its own sequence, a printed file's
// bytes beside its pointer; a tombstone removes them.
func stageItem(ctx context.Context, tx *sql.Tx, scope string, it wire.Item, now int64, files map[string][]byte) error {
	if it.Deleted {
		if _, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, seq, deleted, deleted_at) VALUES (?, ?, ?, ?, 1, ?)
			ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = NULL, i1sk = NULL, i2pk = NULL, i2sk = NULL, data = NULL,
			  seq = excluded.seq, deleted = 1, deleted_at = excluded.deleted_at`, scope, it.PK, it.SK, it.Seq, now); err != nil {
			return err
		}
		if it.PK == wire.FilePartition {
			_, err := tx.ExecContext(ctx, "DELETE FROM store_files WHERE tool = ? AND path = ?", scope, it.SK)
			return err
		}
		return nil
	}
	i1pk, i1sk := indexCols(it.Index1)
	i2pk, i2sk := indexCols(it.Index2)
	if _, err := tx.ExecContext(ctx, `INSERT INTO store_items(tool, pk, sk, i1pk, i1sk, i2pk, i2sk, data, seq, deleted, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0)
		ON CONFLICT(tool, pk, sk) DO UPDATE SET i1pk = excluded.i1pk, i1sk = excluded.i1sk, i2pk = excluded.i2pk,
		  i2sk = excluded.i2sk, data = excluded.data, seq = excluded.seq, deleted = 0, deleted_at = 0`,
		scope, it.PK, it.SK, i1pk, i1sk, i2pk, i2sk, []byte(it.Data), it.Seq); err != nil {
		return err
	}
	if it.PK != wire.FilePartition {
		return nil
	}
	data := files[it.SK]
	if data == nil {
		data = []byte{}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO store_files(tool, path, data) VALUES (?, ?, ?)
		ON CONFLICT(tool, path) DO UPDATE SET data = excluded.data`, scope, it.SK, data)
	return err
}

// seal seals attempt's staged copy, once its last page arrived.
func (s *Store) seal(ctx context.Context, attempt string) error {
	if err := needAttempt(attempt); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE store_staging SET sealed = 1 WHERE scope = ? AND attempt = ? AND done = 1", s.tool, attempt)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return cmpErr(err, &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("no whole copy staged here by handoff %s to seal", attempt)})
		}
		return nil
	})
}

// Digest is the collection's digest here, or with r.Attempt the digest of
// the copy staged for it (sealed first with r.Seal): the last change number, the live records, and
// the SHA-256 over them and their files' bytes in key order
// (wire.DigestHash).
func (s *Store) Digest(ctx context.Context, r wire.CollectionDigestRequest) (wire.Digest, error) {
	if s.coll == nil {
		return wire.Digest{}, notCollection()
	}
	if r.Seal {
		if err := s.seal(ctx, r.Attempt); err != nil {
			return wire.Digest{}, err
		}
	}
	var d wire.Digest
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		scope := s.tool
		if r.Attempt != "" {
			st, staged, err := s.staged(ctx, tx)
			if err != nil {
				return err
			}
			if !staged || st.attempt != r.Attempt {
				return &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("no copy staged here by handoff %s", r.Attempt)}
			}
			scope = s.stage()
		}
		var head int64
		if err := tx.QueryRowContext(ctx, "SELECT seq FROM store_counter WHERE tool = ?", scope).Scan(&head); err != nil {
			return err
		}
		h := wire.NewDigestHash()
		var items []wire.Item
		var bytes [][]byte
		if err := eachRow(ctx, tx, `SELECT i.pk, i.sk, i.i1pk, i.i1sk, i.i2pk, i.i2sk, i.data, i.seq, i.deleted, f.data
			FROM store_items i LEFT JOIN store_files f ON i.pk = ? AND f.tool = i.tool AND f.path = i.sk
			WHERE i.tool = ? AND i.deleted = 0 ORDER BY i.pk, i.sk`, []any{wire.FilePartition, scope}, func(r *sql.Rows) error {
			var file []byte
			it, err := scanItem(scanPlus{r, &file})
			items, bytes = append(items, it), append(bytes, file)
			return err
		}); err != nil {
			return err
		}
		for i, it := range items {
			if err := h.Add(it, bytes[i]); err != nil {
				return err
			}
		}
		d = h.Digest(head)
		return nil
	})
	return d, err
}
