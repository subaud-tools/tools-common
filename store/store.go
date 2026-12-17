// Package store is the store a shared-state tool writes its logic against,
// once, and runs over local SQLite (store/local) or billet's state API. A
// Store is opened for one tool and one scope: a billet workspace, or the
// machine when local. The types it reads and writes are store/wire's.
//
// It is a separate module (its own go.mod and store/vX.Y.Z tags) so the root
// tools-common module stays stdlib-only.
package store

import (
	"context"
	"time"

	"github.com/subaud-tools/tools-common/store/wire"
)

// The errors a Store returns, each matched with errors.Is. A backend returns
// a *wire.Error with the same code, which may name the op (Op) and, for
// ErrReload, the cursor to go on from (From).
var (
	// ErrNotFound: Get found no item (or only a tombstone).
	ErrNotFound error = &wire.Error{Code: wire.CodeNotFound}
	// ErrConditionFailed: an op's condition did not hold; nothing was
	// written.
	ErrConditionFailed error = &wire.Error{Code: wire.CodeConditionFailed}
	// ErrTooLarge: a write is over one of wire's limits; nothing was
	// written.
	ErrTooLarge error = &wire.Error{Code: wire.CodeTooLarge}
	// ErrBadRequest: a request that can't be served as asked.
	ErrBadRequest error = &wire.Error{Code: wire.CodeBadRequest}
	// ErrReload: the cursor is before a purged tombstone, or past the newest
	// sequence (wire.ChangesRequest). Read everything again (Changes from 0),
	// then follow changes after the error's From.
	ErrReload error = &wire.Error{Code: wire.CodeReload}
	// ErrBusy: billet lost the race for the scope's counter too often;
	// nothing was written, and the write may be sent again.
	ErrBusy error = &wire.Error{Code: wire.CodeBusy}
	// ErrUnavailable: the call didn't reach billet's state service, or no
	// answer came back from it (a 503 or 504 from the front). A write may
	// have been applied: read before sending it again.
	ErrUnavailable error = &wire.Error{Code: wire.CodeUnavailable}
)

// LateEcho is a write billet took at sequence Billet whose echo hadn't
// reached this machine's copy when the call ended (its ctx ended, or the
// store closed). It is ErrUnavailable and a *wire.Error with Message, so
// errors.Is and errors.As see it as before; errors.As to a *LateEcho tells
// a write billet took from one that never reached it. The write returns
// sequence 0 with it: Billet is billet's sequence, not the copy's.
type LateEcho struct {
	Billet  int64
	Message string
}

func (e *LateEcho) Error() string { return e.Unwrap().Error() }

// Unwrap is the ErrUnavailable *wire.Error with Message.
func (e *LateEcho) Unwrap() error {
	return &wire.Error{Code: wire.CodeUnavailable, Message: e.Message}
}

// Store is one tool's store in one scope.
type Store interface {
	// Get reads one item; ErrNotFound when there is none.
	Get(ctx context.Context, key wire.Key) (wire.Item, error)
	// Query reads one page of a partition of the table or an index.
	Query(ctx context.Context, q wire.QueryRequest) (wire.QueryResponse, error)
	// Write applies w all or nothing and returns the sequence every item it
	// wrote was given.
	Write(ctx context.Context, w wire.WriteRequest) (int64, error)
	// Changes feeds every write after the cursor after as one batch each, in
	// sequence order, then each new write as it commits, until ctx ends or the
	// feed is closed. Cursor 0 is the snapshot (Feed says how it comes); the
	// cases that answer ErrReload are wire.ChangesRequest's.
	Changes(ctx context.Context, after int64) (Feed, error)
	// PutFile stores a printed file's bytes at path within the scope and
	// writes its pointer item at wire.FileKey(path), whose data is a
	// wire.FilePointer, in one write that takes one sequence: the pointer
	// reaches Changes like any item. The path is checked with
	// wire.CheckFilePath and the size against wire.MaxFileBytes before
	// anything is written (ErrBadRequest, ErrTooLarge). Putting a path again
	// replaces its bytes; the pointer's Commit is kept when the hash is the
	// same and cleared when it changed. It returns the pointer item.
	//
	// A tool records the commit it saved the file at with an ordinary
	// conditional Write of the pointer item: read it (GetFile, Get or a
	// change), set Commit in its data, and put it with If{Seq: its Seq}, so
	// a newer put in between refuses the write with ErrConditionFailed.
	PutFile(ctx context.Context, path string, data []byte) (wire.Item, error)
	// GetFile reads the file at path: its bytes and its pointer item;
	// ErrNotFound when there is none.
	GetFile(ctx context.Context, path string) ([]byte, wire.Item, error)
	// Send makes w this store's change at once. Joined, it checks w's
	// conditions against the copy (waiting changes included), keeps w on
	// disk as a waiting change and forwards it to billet behind; not
	// joined, it is Write. w may put, delete or both: a change of deletes
	// alone reads as absent at once, as a put reads as its item.
	Send(ctx context.Context, w wire.WriteRequest) (Pending, error)
	// SendFile makes a file's bytes and its pointer this store's change at
	// once, as PutFile writes them. Joined, the copy keeps both on disk as a
	// waiting change, shows them to every read (GetFile, Get, Changes) at
	// the sequence it returns, and forwards them to billet with PutFile in
	// order with every other waiting file, after every earlier change Send
	// made (a later one that doesn't rest on the file or write its pointer
	// goes first); not joined, it is PutFile. The
	// path and size are checked as PutFile checks them.
	SendFile(ctx context.Context, path string, data []byte) (Pending, error)
	// Waiting is how many changes Send made that billet hasn't answered,
	// and when the oldest was made.
	Waiting(ctx context.Context) (Waiting, error)
	// OnRefused sets fn to receive each change billet refused, in order,
	// once the copy holds what refused it; refusals kept from before a
	// restart come too. fn returning nil forgets one; an error keeps it to
	// hand again later. Setting it again replaces fn.
	OnRefused(fn func(context.Context, Refusal) error)
	// Close releases the store.
	Close() error
}

// Pending is a change Send made.
type Pending struct {
	Ref string // names the change in a Refusal; "" when written at once (not joined)
	Seq int64  // the sequence its items read at in this store
}

// Waiting is what Send has made that billet hasn't answered yet.
type Waiting struct {
	Changes int
	Oldest  time.Time // zero when none waits
}

// Refusal is a change Send made that billet refused, handed back to the
// tool once the copy holds what refused it.
type Refusal struct {
	Ref   string
	Write wire.WriteRequest // as Send was given it
	Made  time.Time
	// Err is billet's *wire.Error; for one dropped with it,
	// ErrConditionFailed naming RestedOn.
	Err error
	// RestedOn is the refused change's Ref, for a change dropped because
	// its condition named that change's item.
	RestedOn string
}

// Feed is a Changes subscription. Range over C, which yields one batch per
// write, in sequence order, each holding the write's items as
// wire.Batch says; once it is closed, Err says why (nil after Close, ctx's
// error when ctx ended, ErrReload when the backend can no longer catch up,
// or the error that ended it). A tool never receives a key-only change
// (wire.Change.KeyOnly): every change carries its item.
//
// From cursor 0, the feed first hands on the snapshot as one batch marked
// Snapshot (wire.Batch.Snapshot), even when it is empty: every live item
// once, each at its own sequence, in any order, with no tombstones. Its Seq
// is the cursor it was taken at (wire.ChangesResponse.From). The batches
// after it are the changes after that cursor, which may hand on again an
// item the snapshot holds (a replay, as it stands now). So a tool applies a
// change only when its item's sequence is newer than the one it holds (a
// tombstone's included); by that rule applying a change twice is harmless.
// Outside the batches that follow a snapshot, no write comes twice. A feed
// from cursor 0 on a scope with no write yet stays at cursor 0, and its
// catch-up after a reconnect is a snapshot again: handed on, marked
// Snapshot, when it holds any item.
type Feed interface {
	C() <-chan wire.Batch
	Err() error
	Close() error
}
