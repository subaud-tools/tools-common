// Package handoff moves a collection's authority (wire.Collection) from one
// place to another, through the collection ops every place answers: the
// local backend (store/local's OpenCollection) and billet's person scope
// (store/billet's OpenCollection). It runs on the person's own device,
// which can reach both.
//
// Each run is one attempt, named by a fresh attempt id every op carries. A
// handoff first copies the source's snapshot, records and files with their
// sequences, into a staging area on the destination, beside the copy it
// holds and never over it, while the source takes edits. Then it begins on
// the source, which refuses writes as busy from then on (a queued change
// waits and is sent again), brings the staged copy up to the frozen source
// with the changes after the snapshot's cursor, and compares the two
// digests, which seals the staged copy: no other attempt's import replaces
// it until it is taken or aborted. Only when they match does the source record the move, at the
// next handoff number, by the attempt, and the destination take over: its
// staged copy replaces the one it held in one step, once the source's
// finished header, passed with the take, shows the finish. A mismatch or a place
// that can't be reached aborts the attempt on both places before the
// source records anything, so nothing changes: the source takes writes
// again, and the destination keeps the copy it held. A handoff stopped
// after the source recorded the move is completed by running it again,
// which takes over on the destination with the attempt the source
// recorded; a take for any other attempt is refused.
package handoff

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Place is a collection where a handoff reads or writes it: its header and
// ops, and its records and files to copy.
type Place interface {
	// Name is the place's name as an authority: wire.Local or a billet
	// address.
	Name() string
	Collection(ctx context.Context) (wire.Collection, error)
	Begin(ctx context.Context, r wire.CollectionBeginRequest) (wire.Collection, error)
	Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error
	Digest(ctx context.Context, r wire.CollectionDigestRequest) (wire.Digest, error)
	Finish(ctx context.Context, r wire.CollectionFinishRequest) (wire.Collection, error)
	Take(ctx context.Context, r wire.CollectionTakeRequest) (wire.Collection, error)
	Abort(ctx context.Context, r wire.CollectionAbortRequest) (wire.Collection, error)
	// Changes feeds the place's changes after a cursor, the snapshot from
	// cursor 0, as store.Store's does.
	Changes(ctx context.Context, after int64) (store.Feed, error)
	// GetFile reads a printed file's bytes.
	GetFile(ctx context.Context, path string) ([]byte, wire.Item, error)
}

// Mismatch is a copy that doesn't match its source: the handoff was
// aborted and nothing changed.
type Mismatch struct {
	From, To wire.Digest
}

func (m *Mismatch) Error() string {
	return fmt.Sprintf("the copy doesn't match: the source has %d records to change %d (%s), the copy %d to %d (%s); nothing changed",
		m.From.Items, m.From.Seq, m.From.SHA256, m.To.Items, m.To.Seq, m.To.SHA256)
}

// PageItems bounds one import call: at most PageItems records, and their data at
// most wire.MaxWriteData bytes.
const PageItems = 200

// abortTimeout bounds the abort that follows a failed copy, which runs even
// when the handoff's ctx has ended.
const abortTimeout = 30 * time.Second

// Run moves the collection's authority from from to to and answers the
// destination's header once it took over. A copy that doesn't match is a
// *Mismatch; it and an unreachable place abort the handoff on both places,
// and the source takes writes again. When the source has already recorded
// the move to to, Run takes over on to with the attempt that moved it and
// does nothing else. A handoff left begun by an earlier run is aborted
// first.
func Run(ctx context.Context, from, to Place) (wire.Collection, error) {
	src, err := from.Collection(ctx)
	if err != nil {
		return wire.Collection{}, fmt.Errorf("read the collection at %s: %w", from.Name(), err)
	}
	if src.Authority == to.Name() {
		return take(ctx, from, to, src)
	}
	if src.Authority != from.Name() {
		return wire.Collection{}, &wire.Error{Code: wire.CodeMoved, Where: src.Authority, Message: fmt.Sprintf("%s is not the collection's authority", from.Name())}
	}
	n := src.Handoff
	if src.Moving != "" {
		dst := to
		if src.Moving != to.Name() {
			dst = nil
		}
		if err := abort(ctx, from, dst, n, src.Attempt); err != nil {
			return wire.Collection{}, fmt.Errorf("end the handoff an earlier run left begun: %w", err)
		}
	}
	attempt, err := newAttempt(n + 1)
	if err != nil {
		return wire.Collection{}, err
	}
	fail := func(err error) (wire.Collection, error) {
		if aerr := abort(ctx, from, to, n, attempt); aerr != nil {
			err = errors.Join(err, aerr)
		}
		return wire.Collection{}, err
	}
	// The copy, while the source takes edits.
	copied := src
	copied.Moving, copied.Attempt = "", ""
	cursor, err := copySnapshot(ctx, from, to, copied, attempt, false)
	var we *wire.Error
	if errors.As(err, &we) && we.Code == wire.CodeBusy && we.Attempt != "" {
		// to holds another attempt's sealed copy. It is that attempt's to
		// finish while the source moves or moved by it; otherwise its run
		// ended without one, and it is dropped.
		cur, rerr := from.Collection(ctx)
		switch {
		case rerr != nil:
			return fail(errors.Join(err, rerr))
		case cur.Attempt == we.Attempt && (cur.Moving != "" || cur.Authority == to.Name()):
			return fail(fmt.Errorf("another handoff, %s, is moving the collection: %w", we.Attempt, err))
		}
		if _, aerr := to.Abort(ctx, wire.CollectionAbortRequest{Handoff: n, Attempt: we.Attempt}); aerr != nil {
			return fail(errors.Join(err, aerr))
		}
		cursor, err = copySnapshot(ctx, from, to, copied, attempt, false)
	}
	if err != nil {
		return fail(err)
	}
	begun, err := from.Begin(ctx, wire.CollectionBeginRequest{Handoff: n, To: to.Name(), Attempt: attempt})
	if err != nil {
		// The begin may have been applied with its answer lost: the abort
		// ends it if so, and does nothing if not.
		return fail(fmt.Errorf("begin the handoff at %s: %w", from.Name(), err))
	}
	if err := check(ctx, from, to, begun, attempt, cursor); err != nil {
		return fail(err)
	}
	finished, err := from.Finish(ctx, wire.CollectionFinishRequest{Handoff: n, To: to.Name(), Attempt: attempt})
	if err != nil {
		err = fmt.Errorf("finish the handoff at %s: %w", from.Name(), err)
		// The finish may have been applied with its answer lost: then the
		// take ends the handoff; if the source can't say, running it again
		// does.
		c, rerr := from.Collection(ctx)
		switch {
		case rerr != nil:
			return wire.Collection{}, errors.Join(err, fmt.Errorf("run the handoff again to end it: %w", rerr))
		case c.Authority == to.Name() && c.Attempt == attempt:
			finished = c
		default:
			return fail(err)
		}
	}
	return take(ctx, from, to, finished)
}

// newAttempt names a handoff attempt: the handoff number it moves the
// collection to and a random part.
func newAttempt(next int64) (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d-%s", next, hex.EncodeToString(b)), nil
}

// abort ends attempt on both places (to nil: on from alone), even when ctx
// has ended: from takes writes again if the attempt moved it, and then to
// drops what it staged for it. When from can't abort (out of reach, or it
// finished the move already), to keeps its copy: a source that finished
// needs it taken, and the next run settles the rest. Each abort is safe to
// send again.
func abort(ctx context.Context, from, to Place, handoff int64, attempt string) error {
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
	defer cancel()
	if _, err := from.Abort(actx, wire.CollectionAbortRequest{Handoff: handoff, Attempt: attempt}); err != nil {
		return fmt.Errorf("abort the handoff at %s (run it again to end it): %w", from.Name(), err)
	}
	if to != nil {
		if _, err := to.Abort(actx, wire.CollectionAbortRequest{Handoff: handoff, Attempt: attempt}); err != nil {
			return fmt.Errorf("drop the copy staged at %s: %w", to.Name(), err)
		}
	}
	return nil
}

// take makes to the authority with the copy the attempt that finished
// moving the collection there staged, given the source's finished header.
func take(ctx context.Context, from, to Place, finished wire.Collection) (wire.Collection, error) {
	c, err := to.Take(ctx, wire.CollectionTakeRequest{Handoff: finished.Handoff, From: from.Name(), Attempt: finished.Attempt, Source: finished})
	if err != nil {
		return wire.Collection{}, fmt.Errorf("take over at %s (run the handoff again to end it): %w", to.Name(), err)
	}
	return c, nil
}

// check brings to's staged copy up to the frozen source, from the copy's
// cursor, and compares the digests.
func check(ctx context.Context, from, to Place, begun wire.Collection, attempt string, cursor int64) error {
	want, err := from.Digest(ctx, wire.CollectionDigestRequest{})
	if err != nil {
		return fmt.Errorf("read the digest at %s: %w", from.Name(), err)
	}
	if err := catchUp(ctx, from, to, begun, attempt, cursor, want.Seq); err != nil {
		return err
	}
	// Sealed with its digest: no other attempt replaces the copy compared
	// here before it is taken or aborted.
	got, err := to.Digest(ctx, wire.CollectionDigestRequest{Attempt: attempt, Seal: true})
	if err != nil {
		return fmt.Errorf("read the digest at %s: %w", to.Name(), err)
	}
	if got != want {
		return &Mismatch{From: want, To: got}
	}
	return nil
}

// copySnapshot imports from's snapshot into to, replacing what to held,
// with header h, and returns the snapshot's cursor: every change after it
// reaches to in the catch-up. A printed file is copied with the bytes the
// source holds when it is read; a pointer that changed since the snapshot
// goes with them, at its own sequence.
func copySnapshot(ctx context.Context, from, to Place, h wire.Collection, attempt string, done bool) (int64, error) {
	f, err := from.Changes(ctx, 0)
	if err != nil {
		return 0, fmt.Errorf("read the collection at %s: %w", from.Name(), err)
	}
	b, ok := <-f.C()
	_ = f.Close()
	if !ok || !b.Snapshot {
		return 0, fmt.Errorf("read the collection at %s: no snapshot: %v", from.Name(), f.Err())
	}
	items := make([]wire.Item, 0, len(b.Changes))
	for _, c := range b.Changes {
		items = append(items, c.Item)
	}
	return b.Seq, importAll(ctx, from, to, h, attempt, b.Seq, true, done, items)
}

// catchUpTimeout bounds reading the frozen source's changes after the
// copy's cursor.
const catchUpTimeout = 2 * time.Minute

// catchUp imports into to every change from made after cursor, up to its
// frozen head, with the begun header, ending with to's last change number
// at head. When from can no longer feed the changes after cursor (a reload,
// or a copy taken before any write), it copies the snapshot again.
func catchUp(ctx context.Context, from, to Place, begun wire.Collection, attempt string, cursor, head int64) error {
	if cursor == head {
		return importAll(ctx, from, to, begun, attempt, head, false, true, nil)
	}
	if cursor == 0 {
		_, err := copySnapshot(ctx, from, to, begun, attempt, true)
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, catchUpTimeout)
	defer cancel()
	f, err := from.Changes(cctx, cursor)
	if errors.Is(err, &wire.Error{Code: wire.CodeReload}) {
		_, err = copySnapshot(ctx, from, to, begun, attempt, true)
		return err
	}
	if err != nil {
		return fmt.Errorf("read the changes at %s after %d: %w", from.Name(), cursor, err)
	}
	defer func() { _ = f.Close() }()
	// Each key's newest change: a printed file is read once, as it stands.
	latest := map[wire.Key]wire.Item{}
	var order []wire.Key
	for at := cursor; at < head; {
		b, ok := <-f.C()
		if !ok {
			if errors.Is(f.Err(), &wire.Error{Code: wire.CodeReload}) {
				_, err := copySnapshot(ctx, from, to, begun, attempt, true)
				return err
			}
			return fmt.Errorf("read the changes at %s after %d: %v", from.Name(), at, f.Err())
		}
		for _, c := range b.Changes {
			if _, seen := latest[c.Item.Key]; !seen {
				order = append(order, c.Item.Key)
			}
			if c.Item.Seq >= latest[c.Item.Key].Seq {
				latest[c.Item.Key] = c.Item
			}
		}
		at = max(at, b.Seq)
	}
	items := make([]wire.Item, 0, len(order))
	for _, k := range order {
		items = append(items, latest[k])
	}
	return importAll(ctx, from, to, begun, attempt, head, false, true, items)
}

// importAll imports items into to in pages with header hd, each page's
// Head at least head and its items' sequences, first marking the first page; it sends one page even
// with no items. A live printed file's pointer is sent with the bytes
// from holds now, and the pointer they go with.
func importAll(ctx context.Context, from, to Place, hd wire.Collection, attempt string, head int64, first, done bool, items []wire.Item) error {
	page := wire.CollectionImportRequest{Collection: hd, Attempt: attempt, Head: head, First: first, Items: []wire.Item{}}
	files := map[string][]byte{}
	size := 0
	send := func(last bool) error {
		page.Done = last && done
		if err := to.Import(ctx, page, files); err != nil {
			return fmt.Errorf("copy into %s: %w", to.Name(), err)
		}
		page.First, page.Items, page.Head, files, size = false, []wire.Item{}, head, map[string][]byte{}, 0
		return nil
	}
	for _, it := range items {
		if len(page.Items) == PageItems || (len(page.Items) > 0 && size+len(it.Data) > wire.MaxWriteData) {
			if err := send(false); err != nil {
				return err
			}
		}
		if it.PK == wire.FilePartition && !it.Deleted {
			b, now, err := from.GetFile(ctx, it.SK)
			if errors.Is(err, &wire.Error{Code: wire.CodeNotFound}) {
				continue // deleted since: its tombstone comes in the catch-up
			}
			if err != nil {
				return fmt.Errorf("read %s at %s: %w", it.SK, from.Name(), err)
			}
			it = now
			files[it.SK] = b
		}
		// A snapshot's items can be past its cursor (billet's is before
		// its head), and a file read now past the snapshot.
		page.Head = max(page.Head, it.Seq)
		page.Items = append(page.Items, it)
		size += len(it.Data)
	}
	return send(true)
}
