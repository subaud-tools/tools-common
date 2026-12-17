// Package handoff moves a collection's authority (wire.Collection) from one
// place to another, through the collection ops every place answers: the
// local backend (store/local's OpenCollection) and billet's person scope
// (store/billet's OpenCollection). It runs on the person's own device,
// which can reach both.
//
// A handoff begins on the source, which then refuses writes as busy (a
// queued change waits and is sent again), copies the source's records and
// files into the destination with their sequences, and compares the two
// digests. Only when they match does the source record the move, at the
// next handoff number, and the destination take over. A mismatch or a
// place that can't be reached aborts the handoff before the source records
// anything, so nothing changes: the source takes writes again. A handoff
// stopped after the source recorded the move is completed by running it
// again, which takes over on the destination.
package handoff

import (
	"context"
	"errors"
	"fmt"
	"time"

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
	Digest(ctx context.Context) (wire.Digest, error)
	Finish(ctx context.Context, r wire.CollectionFinishRequest) (wire.Collection, error)
	Take(ctx context.Context, r wire.CollectionTakeRequest) (wire.Collection, error)
	Abort(ctx context.Context, r wire.CollectionAbortRequest) (wire.Collection, error)
	// Each calls fn with every live record.
	Each(ctx context.Context, fn func(wire.Item) error) error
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
// *Mismatch; it and an unreachable place abort the handoff, and the source
// takes writes again. When the source has already recorded the move to
// to, Run takes over on to and does nothing else.
func Run(ctx context.Context, from, to Place) (wire.Collection, error) {
	src, err := from.Collection(ctx)
	if err != nil {
		return wire.Collection{}, fmt.Errorf("read the collection at %s: %w", from.Name(), err)
	}
	if src.Authority == to.Name() {
		return take(ctx, from, to, src.Handoff)
	}
	if src.Authority != from.Name() {
		return wire.Collection{}, &wire.Error{Code: wire.CodeMoved, Where: src.Authority, Message: fmt.Sprintf("%s is not the collection's authority", from.Name())}
	}
	n := src.Handoff
	begun, err := from.Begin(ctx, wire.CollectionBeginRequest{Handoff: n, To: to.Name()})
	if err != nil {
		return wire.Collection{}, fmt.Errorf("begin the handoff at %s: %w", from.Name(), err)
	}
	if err := check(ctx, from, to, begun); err != nil {
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
		defer cancel()
		if _, aerr := from.Abort(actx, wire.CollectionAbortRequest{Handoff: n}); aerr != nil {
			return wire.Collection{}, errors.Join(err, fmt.Errorf("abort the handoff at %s (run it again to end it): %w", from.Name(), aerr))
		}
		return wire.Collection{}, err
	}
	if _, err := from.Finish(ctx, wire.CollectionFinishRequest{Handoff: n, To: to.Name()}); err != nil {
		return wire.Collection{}, fmt.Errorf("finish the handoff at %s (run it again to end it): %w", from.Name(), err)
	}
	return take(ctx, from, to, n+1)
}

// take makes to the authority at handoff.
func take(ctx context.Context, from, to Place, handoff int64) (wire.Collection, error) {
	c, err := to.Take(ctx, wire.CollectionTakeRequest{Handoff: handoff, From: from.Name()})
	if err != nil {
		return wire.Collection{}, fmt.Errorf("take over at %s (run the handoff again to end it): %w", to.Name(), err)
	}
	return c, nil
}

// check copies the begun collection into to and compares the digests.
func check(ctx context.Context, from, to Place, begun wire.Collection) error {
	want, err := from.Digest(ctx)
	if err != nil {
		return fmt.Errorf("read the digest at %s: %w", from.Name(), err)
	}
	if err := copyInto(ctx, from, to, begun, want.Seq); err != nil {
		return err
	}
	got, err := to.Digest(ctx)
	if err != nil {
		return fmt.Errorf("read the digest at %s: %w", to.Name(), err)
	}
	if got != want {
		return &Mismatch{From: want, To: got}
	}
	return nil
}

// copyInto imports every record of from's, with its file's bytes, into to
// in pages; the first page replaces what to held, even when from has none.
func copyInto(ctx context.Context, from, to Place, begun wire.Collection, head int64) error {
	page := wire.CollectionImportRequest{Collection: begun, Head: head, First: true, Items: []wire.Item{}}
	files := map[string][]byte{}
	size := 0
	send := func() error {
		if err := to.Import(ctx, page, files); err != nil {
			return fmt.Errorf("copy into %s: %w", to.Name(), err)
		}
		page.First, page.Items, files, size = false, []wire.Item{}, map[string][]byte{}, 0
		return nil
	}
	err := from.Each(ctx, func(it wire.Item) error {
		if len(page.Items) == PageItems || (len(page.Items) > 0 && size+len(it.Data) > wire.MaxWriteData) {
			if err := send(); err != nil {
				return err
			}
		}
		if it.PK == wire.FilePartition {
			b, _, err := from.GetFile(ctx, it.SK)
			if err != nil {
				return fmt.Errorf("read %s at %s: %w", it.SK, from.Name(), err)
			}
			files[it.SK] = b
		}
		page.Items = append(page.Items, it)
		size += len(it.Data)
		return nil
	})
	if err != nil {
		return err
	}
	if page.First || len(page.Items) > 0 {
		return send()
	}
	return nil
}
