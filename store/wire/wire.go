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
var Tools = []Tool{Diazo, Muster}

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
	// items per transaction, less the scope's counter item.
	MaxWriteItems = 99
	// MaxItemData is the most bytes one item's data may hold, under
	// DynamoDB's 400 KB item cap with room for the keys and attributes.
	MaxItemData = 350_000
	// MaxWriteData is the most bytes of data one write may carry in all its
	// ops together, under DynamoDB's 4 MB transaction cap.
	MaxWriteData = 3_000_000
	// TombstoneTTL is how long a delete's tombstone is kept. A changes
	// request whose cursor is older than the oldest change still kept gets
	// the reload answer.
	TombstoneTTL = 30 * 24 * time.Hour
	// PushInlineMax is the largest item a pushed change carries whole; a
	// change for a bigger item carries only its key and sequence (KeyOnly),
	// and the client reads the item.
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
// condition. A put's Seq is ignored: the write gives it.
type Op struct {
	Put    *Item      `json:"put,omitempty"`
	Delete *Key       `json:"delete,omitempty"`
	If     *Condition `json:"if,omitempty"`
}

// WriteRequest is one write: at most MaxWriteItems ops on distinct keys,
// applied all or nothing.
type WriteRequest struct {
	Ops []Op `json:"ops"`
}

// WriteResponse holds the sequence every item of the write was given.
type WriteResponse struct {
	Seq int64 `json:"seq"`
}

// ChangesRequest asks for every change after the cursor After, a sequence
// (0 for every change kept).
type ChangesRequest struct {
	After int64 `json:"after"`
}

// Change is one item a write wrote, or its tombstone. KeyOnly marks a pushed
// change for an item over PushInlineMax: it carries only the item's key and
// sequence, and the client reads the item.
type Change struct {
	Item    Item `json:"item"`
	KeyOnly bool `json:"key_only,omitempty"`
}

// ChangesResponse is the changes after the cursor in sequence order. More
// says there are more after the last one: ask again from its sequence.
type ChangesResponse struct {
	Changes []Change `json:"changes"`
	More    bool     `json:"more,omitempty"`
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

// FilePutRequest stores a file's bytes at path within the tool's scope.
type FilePutRequest struct {
	Path string `json:"path"`
	Data []byte `json:"data"`
}

// FilePutResponse is the pointer item billet wrote for the file.
type FilePutResponse struct {
	Item Item `json:"item"`
}

// FileGetRequest reads a file by its path.
type FileGetRequest struct {
	Path string `json:"path"`
}

// FileGetResponse is the file's bytes and its pointer item.
type FileGetResponse struct {
	Data []byte `json:"data"`
	Item Item   `json:"item"`
}

// The error codes a call answers with.
const (
	CodeBadRequest      = "bad_request"
	CodeTooLarge        = "too_large"
	CodeConditionFailed = "condition_failed"
	CodeNotFound        = "not_found"
	CodeReload          = "reload"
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
}

func (e *Error) Error() string {
	s := e.Code
	if e.Op != nil {
		s += fmt.Sprintf(" (op %d)", *e.Op)
	}
	if e.Message != "" {
		s += ": " + e.Message
	}
	return s
}

// Is matches any Error with the same Code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}
