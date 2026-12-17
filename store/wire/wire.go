// Package wire holds the shared store's wire types: the JSON bodies of the
// state API's requests and responses (get, query, write, changes, ticket and
// files), the limits every backend checks the same way, and the fixed list of
// shared-state tools. billet's state service imports this package rather than
// a copy, so a field means one thing on both sides.
//
// The model: every item belongs to one workspace and one tool (its scope),
// and a store is opened for one scope. An item has a partition key and a sort
// key, two optional generic index key pairs the item fills itself, data (JSON
// the tool owns), a sequence and a tombstone flag. A write is one request of
// puts and deletes applied all or nothing; every item it writes gets the same
// sequence, the next one for the scope, so sequence order is commit order and
// a reader sees a write whole or not at all.
//
// The scope (workspace and tool) is not in these bodies: it travels in the
// call's address, which the backend names.
package wire

import (
	"encoding/json"
	"fmt"
	"time"
)

// Tool is a shared-state tool's name: one table on billet, one scope.
type Tool string

// The shared-state tools. billet picks a tool's table from this list and
// tests its template against it.
const (
	Diazo  Tool = "diazo"
	Muster Tool = "muster"
)

// Tools is every shared-state tool, in a fixed order.
var Tools = []Tool{Diazo, Muster, Kempt}

// FolderTools is the tools that keep a folder's state and so join a billet
// workspace's folder: billet's join, eject and attach copy exactly these.
// kempt keeps a person's collection, never a folder's.
var FolderTools = []Tool{Diazo, Muster}

// Values lists the tools' names (wiregen declares Tool as their union).
func (Tool) Values() []string {
	out := make([]string, len(Tools))
	for i, t := range Tools {
		out[i] = string(t)
	}
	return out
}

// Known reports whether t is on the list of shared-state tools.
func (t Tool) Known() bool {
	for _, k := range Tools {
		if k == t {
			return true
		}
	}
	return false
}

// The limits, checked the same way by every backend.
const (
	// MaxWriteItems is the most ops one write may carry: DynamoDB's 100
	// items per transaction, less the scope's counter item and billet's
	// change-log item (the sequence and the keys a write changed, which its
	// catch-up and pushes read).
	MaxWriteItems = 98
	// MaxItemData is the most bytes one item's data may hold, under
	// DynamoDB's 400 KB item cap with room for the keys and attributes.
	MaxItemData = 350_000
	// MaxWriteData is the most bytes of data one write may carry in all its
	// ops together, under DynamoDB's 4 MB transaction cap.
	MaxWriteData = 3_000_000
	// MaxPartitionKeyBytes is the longest partition key, in the table or
	// either index, in bytes. billet stores every partition key as
	// "<scope>#<pk>" (the scope up to 41 bytes with the #) and also uses that
	// stored key as the sort key of its snapshot index, where DynamoDB allows
	// 1024 bytes: 1024 - 41, rounded down. One number for all three keys.
	MaxPartitionKeyBytes = 960
	// MaxSortKeyBytes is the longest sort key, in the table or either index,
	// in bytes: DynamoDB's own limit. Every key is valid UTF-8.
	MaxSortKeyBytes = 1024
	// TombstoneTTL is how long a delete's tombstone is kept; a purge removes
	// only tombstones older than this. ChangesRequest says which cursors then
	// get the reload answer.
	TombstoneTTL = 30 * 24 * time.Hour
	// PushInlineMax is the largest item a pushed change carries whole; a
	// change for a bigger item carries only its key and sequence (KeyOnly),
	// and the client reads the item. A server may also send any smaller
	// change key-only, to fit a frame.
	PushInlineMax = 100_000
	// TicketTTL is how long a websocket ticket stays usable (once).
	TicketTTL = 60 * time.Second
	// DefaultQueryLimit is a query's page size when its Limit is 0, and
	// MaxQueryLimit the largest Limit a query may ask for.
	DefaultQueryLimit = 100
	MaxQueryLimit     = 1000
)

// Key names an item: its partition key and its sort key, both non-empty.
type Key struct {
	PK string `json:"pk"`
	SK string `json:"sk"`
}

func (k Key) String() string { return k.PK + "/" + k.SK }

// Item is one stored item. Index1 and Index2 are the item's own keys in the
// two generic indexes, nil when it is not in that index. Seq is the sequence
// of the write that last wrote it; Deleted marks a tombstone, which reads
// skip and changes carry.
type Item struct {
	Key
	Index1  *Key            `json:"index1,omitempty"`
	Index2  *Key            `json:"index2,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Seq     int64           `json:"seq"`
	Deleted bool            `json:"deleted,omitempty"`
}

// Index names what a query reads: the table, or one of the two indexes.
type Index string

const (
	Table  Index = ""
	Index1 Index = "index1"
	Index2 Index = "index2"
)

// Values lists the indexes' names.
func (Index) Values() []string { return []string{string(Table), string(Index1), string(Index2)} }

// GetRequest reads one item by its key.
type GetRequest struct {
	Key
}

// GetResponse holds the item, or nil when there is none (or only a
// tombstone).
type GetResponse struct {
	Item *Item `json:"item,omitempty"`
}

// QueryRequest reads one partition of the table or of an index, by sort-key
// range: Prefix, or From and To (each inclusive, either left empty for no
// bound), never both. Desc reads from the highest sort key down. Limit is the
// page size (0 is DefaultQueryLimit); Page is the Next of the page before.
//
// On an index, several items may share one index sort key: their order among
// themselves is unspecified (a backend keeps it stable across pages, so
// paging neither skips nor repeats one).
type QueryRequest struct {
	Index  Index  `json:"index,omitempty"`
	PK     string `json:"pk"`
	Prefix string `json:"prefix,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Desc   bool   `json:"desc,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Page   string `json:"page,omitempty"`
}

// QueryResponse is one page of items, never tombstones. Next is the token
// for the page after, "" on the last page.
type QueryResponse struct {
	Items []Item `json:"items"`
	Next  string `json:"next,omitempty"`
}

// Condition is what an op needs to find to go ahead: the item absent (no
// item, or a tombstone), or the item present with sequence Seq. Exactly one
// is set.
type Condition struct {
	Absent bool  `json:"absent,omitempty"`
	Seq    int64 `json:"seq,omitempty"`
}

// Op is one put or one delete (exactly one of the two), with an optional
// condition. A put leaves Seq and Deleted unset: the write gives the
// sequence, and a delete is how an item becomes a tombstone.
type Op struct {
	Put    *Item      `json:"put,omitempty"`
	Delete *Key       `json:"delete,omitempty"`
	If     *Condition `json:"if,omitempty"`
}

// WriteRequest is one write: at most MaxWriteItems ops on distinct keys,
// applied all or nothing. Handoff is the collection's handoff number the
// write expects, on a collection (see Collection); 0 elsewhere.
type WriteRequest struct {
	Ops     []Op  `json:"ops"`
	Handoff int64 `json:"handoff,omitempty"`
}

// WriteResponse holds the sequence every item of the write was given.
type WriteResponse struct {
	Seq int64 `json:"seq"`
}

// ChangesRequest asks for every change after the cursor After, a sequence.
//
// The server's rules for a snapshot, the same on every backend:
//   - A request with After 0 is a snapshot. It never answers reload.
//   - A snapshot's pages carry the scope's items in any order, each live
//     item once (whole, never key-only), with no tombstones: each page holds
//     them in batches marked Snapshot, whose Seq means nothing.
//   - A snapshot pages by Page: while a page answers More, the client asks
//     again with After 0 and that page's Page. A page token is good only
//     within its snapshot; a client that loses its place starts the
//     snapshot again from the first page (Page "").
//   - A snapshot's last page (More false) names From: the cursor to follow
//     after the snapshot. From is 0 only while the scope has had no write,
//     since a request after 0 is a snapshot again.
//   - Every write after From is then readable as ordinary changes, so the
//     changes after From cover any write the snapshot missed. They may
//     repeat items the snapshot holds, as they stand now.
//
// The server's rules for every other cursor:
//   - After at or past the newest purged tombstone's sequence, and not past
//     the scope's newest sequence, is answered with the batches after it.
//   - After greater than 0 but before the newest purged tombstone's sequence
//     (a delete it never saw is gone) answers reload, From that sequence.
//   - After past the scope's newest sequence (a cursor from another store, or
//     from before a restore) answers reload, From the newest sequence.
//
// On reload the client reads everything again (Changes from 0 does) and
// follows changes after From.
type ChangesRequest struct {
	After int64 `json:"after"`
	// Page is the Page of the snapshot page before, sent back while More
	// is true; "" asks for the first page. Meaningful only with After 0.
	Page string `json:"page,omitempty"`
}

// Change is one item a write wrote, or its tombstone. KeyOnly marks a pushed
// change sent without the item (always for one over PushInlineMax, and for
// any change a server sends key-only to fit a frame): it carries only the
// item's key and sequence, and the client reads the item. A tombstone is
// never key-only.
type Change struct {
	Item    Item `json:"item"`
	KeyOnly bool `json:"key_only,omitempty"`
}

// Batch is one write's changes: every change with sequence Seq, together.
// A cursor is a batch's Seq, so a reader that has a batch has the write as
// it stands. The order of the changes within a batch is unspecified.
//
// A batch marked Snapshot is not one write: it holds items of a snapshot
// (ChangesRequest), each at its own sequence. On a snapshot page its Seq
// means nothing; the store.Feed hands a snapshot on as one batch whose Seq
// is the snapshot's From.
//
// A batch, pushed or read through changes (the catch-up, on billet and on
// the local backend alike), holds the write's items that weren't written
// again since: a server reads items when it sends them, and an item's
// version at an older sequence no longer exists once it is rewritten. So a
// batch from an older write can carry fewer items than it wrote, or none
// (sent empty, or left out: a client that then sees a gap reads past it),
// and the rewritten items arrive in their own, newer batches. A client that
// applies a change only when its sequence is newer than the one it holds
// ends in the store's state either way.
type Batch struct {
	Seq      int64    `json:"seq"`
	Changes  []Change `json:"changes"`
	Snapshot bool     `json:"snapshot,omitempty"`
}

// ChangesResponse is the batches after the cursor in sequence order, each
// as Batch's catch-up rule says. A server never splits a batch across pages:
// a page ends after a whole sequence. More says there are more after the
// last batch: ask again from its Seq.
//
// A snapshot's page (After 0) is as ChangesRequest's snapshot rules say:
// More says there are more pages, asked for with Page, and the last page
// names From.
type ChangesResponse struct {
	Batches []Batch `json:"batches"`
	More    bool    `json:"more,omitempty"`
	// Page is the token for a snapshot's next page, set while More is true.
	Page string `json:"page,omitempty"`
	// From is set only on a snapshot's last page: the cursor to follow
	// after the snapshot.
	From int64 `json:"from,omitempty"`
}

// PushType says what a websocket push frame carries.
type PushType string

const (
	// PushChanges carries Batches, in sequence order, each whole: a batch
	// is never split across frames (a server sends changes key-only to fit
	// one).
	PushChanges PushType = "changes"
	// PushReload carries Error with CodeReload and its From: the socket can
	// no longer catch the client up.
	PushReload PushType = "reload"
	// PushError carries Error: the server ends the feed.
	PushError PushType = "error"
	// PushPong answers a client's PingFrame and carries nothing.
	PushPong PushType = "pong"
)

// Values lists the push types.
func (PushType) Values() []string {
	return []string{string(PushChanges), string(PushReload), string(PushError), string(PushPong)}
}

// Push is one websocket frame from the server: an envelope whose Type says
// which of its fields it fills, so a new kind of frame is a new Type rather
// than a breaking change. A client skips a Type it does not know.
//
// The server's rules for pushes, which a client relies on:
//   - A server MUST push every write committed after a socket's connect
//     succeeds, on that socket.
//   - A server MUST push batches in sequence order per workspace and tool,
//     across frames.
//   - A server MUST NOT split a batch across frames; it sends changes
//     key-only (Change.KeyOnly) to fit a batch in one frame. A write whose
//     keys alone don't fit one frame is not pushed: the server closes the
//     scope's sockets instead, and each client reconnects and reads it
//     through changes.
//
// Sequences have no gaps (a failed write takes none), so a client that gets
// a batch past its cursor plus one reads the changes after its cursor before
// handing it on: a late or lost push costs a read, never a write.
type Push struct {
	Type    PushType `json:"type"`
	Batches []Batch  `json:"batches,omitempty"`
	Error   *Error   `json:"error,omitempty"`
}

// TicketRequest asks for a websocket ticket for the call's scope.
type TicketRequest struct{}

// TicketResponse is a one-use ticket, good for TicketTTL, and the websocket's
// address to open with it.
type TicketResponse struct {
	Ticket  string    `json:"ticket"`
	URL     string    `json:"url"`
	Expires time.Time `json:"expires"`
}

// MaxFileBytes is the largest file the store keeps. The bytes travel on a
// short-lived link (FileLink) straight to and from billet's records bucket,
// never in a JSON body, so the cap is the store's own choice and no longer
// a Lambda's 6 MB payload.
const MaxFileBytes = 20_000_000

// FilePartition is the partition every file's pointer item lives in.
const FilePartition = "file"

// FileKey is the key of the pointer item for the file at path (within the
// tool's scope): partition FilePartition, sort key the path. billet writes
// the pointer under it and clients read it there.
func FileKey(path string) Key { return Key{PK: FilePartition, SK: path} }

// FilePointer is a file's pointer item's data. Hash is the lower-case hex
// SHA-256 of the bytes, Size their length, and Commit the git commit the tool
// recorded the file at ("" until it does).
type FilePointer struct {
	Path   string `json:"path"`
	Hash   string `json:"hash"`
	Size   int64  `json:"size"`
	Commit string `json:"commit"`
}

// FileLink is a short-lived link a file's bytes move over: the client sends
// one request to URL (a PUT of exactly the bytes it named for an upload, a
// GET for a download) with every header in Header, before Expires. Go's
// http client sets Content-Length from the body itself.
type FileLink struct {
	URL     string            `json:"url"`
	Header  map[string]string `json:"header"`
	Expires time.Time         `json:"expires"`
}

// FilePutRequest asks for an upload link for a file of Size bytes whose
// SHA-256 is SHA256 (lower-case hex) at path within the tool's scope. The
// path and the size are checked before a link is made; nothing is written
// until FileCommitRequest.
type FilePutRequest struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// FilePutResponse is the link to PUT the bytes to. It takes only bytes of
// the size and SHA-256 the request named.
type FilePutResponse struct {
	Link FileLink `json:"link"`
}

// FileCommitRequest writes the pointer for the bytes uploaded to path, once
// they are there with this size and SHA-256 (lower-case hex); a commit with
// no such upload is refused with bad_request and writes nothing. Handoff
// is as WriteRequest's: the pointer is a write.
type FileCommitRequest struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	Handoff int64  `json:"handoff,omitempty"`
}

// FileCommitResponse is the pointer item billet wrote for the file.
type FileCommitResponse struct {
	Item Item `json:"item"`
}

// FileGetRequest reads a file by its path.
type FileGetRequest struct {
	Path string `json:"path"`
}

// FileGetResponse is the file's pointer item and a link to GET its bytes
// from; the client checks them against the pointer's size and hash.
type FileGetResponse struct {
	Item Item     `json:"item"`
	Link FileLink `json:"link"`
}

// The error codes a call answers with. not_found is also the answer to a
// caller with no grant to the workspace, or an unknown workspace or tool.
const (
	CodeBadRequest      = "bad_request"
	CodeTooLarge        = "too_large"
	CodeConditionFailed = "condition_failed"
	CodeNotFound        = "not_found"
	CodeReload          = "reload"
	// CodeForbidden: a machine calling about another workspace.
	CodeForbidden = "forbidden"
	// CodeBusy: the write lost the race for the scope's counter too often;
	// nothing was written and it may be sent again.
	CodeBusy = "busy"
	// CodeUnavailable: a 503 or 504 with no Error body, from the front
	// rather than the state service; a write may have been applied.
	CodeUnavailable = "unavailable"
)

// Error is a call's error answer. Op is the index of the op it is about (a
// failed condition, an op over a limit), when there is one. From is set on
// the reload answer: read everything, then ask for changes after From.
//
// errors.Is matches an Error against another by Code alone, so a bare
// &Error{Code: ...} serves as a sentinel.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
	Op      *int   `json:"op,omitempty"`
	From    int64  `json:"from,omitempty"`
	Where   string `json:"where,omitempty"`
	// Attempt is set on a busy refusal from a collection's destination
	// that holds a sealed handoff attempt: the attempt it waits on.
	Attempt string `json:"attempt,omitempty"`
}

func (e *Error) Error() string {
	s := e.Code
	if e.Op != nil {
		s += fmt.Sprintf(" (op %d)", *e.Op)
	}
	if e.Message != "" {
		s += ": " + e.Message
	}
	if e.Where != "" {
		s += " (now at " + e.Where + ")"
	}
	return s
}

// Is matches any Error with the same Code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}
