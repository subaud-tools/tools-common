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
// handoff moves it. A store that is no collection is refused bad_request.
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
	switch {
	case err != nil:
		return err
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
	err := q.QueryRowContext(ctx, "SELECT tool, owner, authority, handoff, moving FROM store_collections WHERE scope = ?", s.tool).
		Scan(&tool, &c.Owner, &c.Authority, &c.Handoff, &c.Moving)
	if errors.Is(err, sql.ErrNoRows) {
		return wire.Collection{}, false, nil
	}
	c.Tool = wire.Tool(tool)
	return c, err == nil, err
}

func (s *Store) setHeader(ctx context.Context, tx *sql.Tx, c wire.Collection) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO store_collections(scope, tool, owner, authority, handoff, moving) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(scope) DO UPDATE SET tool = excluded.tool, owner = excluded.owner, authority = excluded.authority,
		  handoff = excluded.handoff, moving = excluded.moving`, s.tool, string(c.Tool), c.Owner, c.Authority, c.Handoff, c.Moving)
	return err
}

// Collection reads the collection's header; store.ErrNotFound when this
// place holds none.
func (s *Store) Collection(ctx context.Context) (wire.Collection, error) {
	if s.coll == nil {
		return wire.Collection{}, notCollection()
	}
	c, ok, err := s.header(ctx, s.db)
	if err == nil && !ok {
		return wire.Collection{}, &wire.Error{Code: wire.CodeNotFound, Message: "no collection here"}
	}
	return c, err
}

// change runs fn on the header in one transaction that starts with a
// write, and keeps the header fn returns; fn returning the header as it
// was (an op done before) writes nothing new.
func (s *Store) change(ctx context.Context, fn func(c wire.Collection, ok bool) (wire.Collection, error)) (wire.Collection, error) {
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
		if out, err = fn(c, ok); err != nil {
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

// Begin marks the authority at r.Handoff moving to r.To: its writes are
// refused busy until Finish or Abort. Begun again for the same
// destination, it answers the header as it stands.
func (s *Store) Begin(ctx context.Context, r wire.CollectionBeginRequest) (wire.Collection, error) {
	return s.change(ctx, func(c wire.Collection, ok bool) (wire.Collection, error) {
		if err := s.authority(c, ok, r.Handoff); err != nil {
			return c, err
		}
		switch {
		case r.To == "" || r.To == s.coll.place:
			return c, &wire.Error{Code: wire.CodeBadRequest, Message: "a handoff moves the collection to another place"}
		case c.Moving == r.To:
			return c, nil
		case c.Moving != "":
			return c, &wire.Error{Code: wire.CodeBusy, Message: fmt.Sprintf("the collection is moving to %s", c.Moving)}
		}
		c.Moving = r.To
		return c, nil
	})
}

// Abort ends a begun move of the authority at r.Handoff: its writes go in
// again. After Finish it is refused moved, naming the new authority.
func (s *Store) Abort(ctx context.Context, r wire.CollectionAbortRequest) (wire.Collection, error) {
	return s.change(ctx, func(c wire.Collection, ok bool) (wire.Collection, error) {
		if err := s.authority(c, ok, r.Handoff); err != nil {
			return c, err
		}
		c.Moving = ""
		return c, nil
	})
}

// Finish records the begun move of the authority at r.Handoff to r.To: the
// authority is r.To at r.Handoff+1, and this place keeps its records, read
// only, refusing writes as moved to r.To. Finished again, it answers the
// header as it stands.
func (s *Store) Finish(ctx context.Context, r wire.CollectionFinishRequest) (wire.Collection, error) {
	return s.change(ctx, func(c wire.Collection, ok bool) (wire.Collection, error) {
		if ok && c.Authority == r.To && c.Handoff == r.Handoff+1 {
			return c, nil
		}
		if err := s.authority(c, ok, r.Handoff); err != nil {
			return c, err
		}
		if c.Moving != r.To {
			return c, &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("the collection is not moving to %s: begin first", r.To)}
		}
		c.Authority, c.Handoff, c.Moving = r.To, r.Handoff+1, ""
		return c, nil
	})
}

// Take makes this place the authority at r.Handoff, once it imported the
// collection from r.From as begun at r.Handoff-1. Taken again, it answers
// the header as it stands.
func (s *Store) Take(ctx context.Context, r wire.CollectionTakeRequest) (wire.Collection, error) {
	return s.change(ctx, func(c wire.Collection, ok bool) (wire.Collection, error) {
		switch {
		case ok && c.Authority == s.coll.place && c.Handoff == r.Handoff:
			return c, nil
		case !ok || c.Authority != r.From || c.Handoff != r.Handoff-1 || c.Moving != s.coll.place:
			return c, &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("this place holds no import from %s at handoff %d", r.From, r.Handoff-1)}
		}
		c.Authority, c.Handoff, c.Moving = s.coll.place, r.Handoff, ""
		return c, nil
	})
}

// Import writes one page of the source's records into this place, each at
// its own sequence (a tombstone deletes the record and its file; a record
// the place holds newer is kept), and moves the place's last change number
// up to r.Head, with every cursor before it answered reload: the deletes
// before it aren't here. A printed file's live pointer needs its bytes in
// files, by path, with the pointer's size and hash. The first page
// (r.First) replaces every record and file the place held, and sets the
// last change number to r.Head. The header becomes the source's, as it
// stands (taking edits during the copy, begun during the catch-up): this
// place is not the authority until Take. Refused while this place is the
// authority, or for another owner's or tool's collection, or one moving
// elsewhere.
func (s *Store) Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error {
	if s.coll == nil {
		return notCollection()
	}
	h := r.Collection
	switch {
	case h.Owner != s.coll.owner || h.Tool != s.coll.tool:
		return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("an import of %s's %s into %s's %s", h.Owner, h.Tool, s.coll.owner, s.coll.tool)}
	case h.Authority == s.coll.place || (h.Moving != "" && h.Moving != s.coll.place):
		return &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("the collection is not moving here, to %s", s.coll.place)}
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
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		q := "UPDATE store_counter SET seq = MAX(seq, ?1), purged = MAX(purged, ?1) WHERE tool = ?2"
		if r.First {
			q = "UPDATE store_counter SET seq = ?1, purged = ?1 WHERE tool = ?2"
		}
		if _, err := tx.ExecContext(ctx, q, r.Head, s.tool); err != nil {
			return err
		}
		c, ok, err := s.header(ctx, tx)
		if err != nil {
			return err
		}
		if ok && c.Authority == s.coll.place {
			return &wire.Error{Code: wire.CodeConditionFailed, Message: "this place is the collection's authority: it imports nothing"}
		}
		if r.First {
			for _, q := range []string{"DELETE FROM store_items WHERE tool = ?", "DELETE FROM store_files WHERE tool = ?"} {
				if _, err := tx.ExecContext(ctx, q, s.tool); err != nil {
					return err
				}
			}
		}
		now := s.now().UnixMilli()
		for _, it := range r.Items {
			var held int64
			err := tx.QueryRowContext(ctx, "SELECT seq FROM store_items WHERE tool = ? AND pk = ? AND sk = ?", s.tool, it.PK, it.SK).Scan(&held)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if held > it.Seq {
				continue // a newer version came first
			}
			if err := s.setItem(ctx, tx, it, sql.NullInt64{}, sql.NullInt64{}, now); err != nil {
				return err
			}
			if it.PK == wire.FilePartition {
				if err := s.setFile(ctx, tx, it, files); err != nil {
					return err
				}
			}
		}
		return s.setHeader(ctx, tx, h)
	})
}

// Digest is the collection's digest here: its last change number, its live
// records, and the SHA-256 over them and their files' bytes in key order
// (wire.DigestHash).
func (s *Store) Digest(ctx context.Context) (wire.Digest, error) {
	if s.coll == nil {
		return wire.Digest{}, notCollection()
	}
	var d wire.Digest
	err := s.db.Tx(ctx, func(tx *sql.Tx) error {
		var head int64
		if err := tx.QueryRowContext(ctx, "SELECT seq FROM store_counter WHERE tool = ?", s.tool).Scan(&head); err != nil {
			return err
		}
		h := wire.NewDigestHash()
		var items []wire.Item
		var bytes [][]byte
		if err := eachRow(ctx, tx, `SELECT i.pk, i.sk, i.i1pk, i.i1sk, i.i2pk, i.i2sk, i.data, i.seq, i.deleted, f.data
			FROM store_items i LEFT JOIN store_files f ON i.pk = ? AND f.tool = i.tool AND f.path = i.sk
			WHERE i.tool = ? AND i.deleted = 0 ORDER BY i.pk, i.sk`, []any{wire.FilePartition, s.tool}, func(r *sql.Rows) error {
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
