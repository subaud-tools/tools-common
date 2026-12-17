package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"strings"
)

// Collections: a collection is one tool's set of records kept for one
// person, with an owner (a login), one authority and a handoff number
// beside it (Collection). The authority is the one place that takes its
// writes: the local device (Local) or one billet deployment, by address.
// The handoff number starts at 1 and goes up by one at every transfer of
// authority, so a copy that missed a transfer never takes a write as if it
// were the authority.
//
// On billet a collection lives in its owner's person scope, beside the
// workspaces: the state API with PersonScope(login) in the workspace's
// place (PersonPath), one collection per person and tool. Its records are
// ordinary items, read and followed with the ops every scope has; only
// its owner may call them. Every write to it (write, files/commit) names
// the handoff number it expects in Handoff: a place that is not the
// authority, or holds another number, refuses it with CodeMoved and Where,
// the authority it knows of; one moving its authority away refuses it
// with CodeBusy, so a queued change waits and is sent again.
//
// Machine-specific records never go in a collection: they stay in the
// device's own store.
//
// The handoff (store/handoff) moves authority between two places with the
// collection ops. Each handoff is one attempt, named by an Attempt id (the
// next handoff number and a random part) that every op after the first copy
// carries, so a stale or second handoff never finishes another's work:
//   - collection/get answers the place's Collection (not_found for none).
//   - collection/import, on the destination, takes the source's records in
//     pages, each with its sequence, into a staging area kept for the
//     attempt beside the copy the place holds, never over it: first the
//     snapshot, while the source still takes edits (its first page starts
//     the attempt's staging area afresh, dropping any other attempt's),
//     then, once begun, the changes after the snapshot's cursor, tombstones
//     among them, the last page marked Done. A printed file's bytes are
//     uploaded first with files/put, as for files/commit.
//   - collection/begin, on the authority, marks it moving To the
//     destination under the attempt: its writes are refused busy from then
//     on.
//   - collection/digest answers the place's Digest, or with an attempt the
//     staged copy's; with Seal it also seals that copy, once whole, so no
//     other attempt's import replaces it (busy, naming the sealed attempt)
//     until it is taken or aborted by its own id. The handoff seals with the
//     digest it compares, before the source finishes.
//   - collection/finish, on the source, records the move: the authority is
//     To, at the next handoff number, by the attempt. The source keeps its
//     records, read only.
//   - collection/take, on the destination, makes it the authority at that
//     number, only for the attempt it sealed and only with the source's
//     header showing that attempt finished the move there: the staged copy
//     replaces the one it held, in one step. Between the source's finish
//     and the take, the destination answers writes, collection/get, changes
//     and ticket busy, so a change sent there waits and is sent again.
//   - collection/abort ends an attempt on either place: the source takes
//     writes again (after finish it is refused with CodeMoved), the
//     destination drops the attempt's staging area. Another attempt's
//     state is left as it is.
//
// Each op that changes the header answers the place's Collection, and each
// is safe to send again: one already done answers as it stands. Once a
// collection has moved, its old place answers changes (and its feed's
// ticket) with CodeMoved, so a copy following it there learns where it went;
// get, query and files/get still read the copy it kept.

// Local is the authority's name for the local device.
const Local = "local"

// Kempt is the first tool kept as a collection: a person's setup.
const Kempt Tool = "kempt"

// PersonScope is the scope of login's collections on billet: "~" and the
// login, in the workspace's place on the state API (no workspace name has a
// "~").
func PersonScope(login string) string { return "~" + login }

// PersonOf reads the login from a person scope; false for a workspace.
func PersonOf(scope string) (string, bool) {
	login, ok := strings.CutPrefix(scope, "~")
	return login, ok && login != ""
}

// PersonPath is op's path for login's collection of tool's records:
// /api/state/~{login}/{tool}/{op}.
func PersonPath(login string, tool Tool, op StateOp) string {
	return StatePath(PersonScope(login), tool, op)
}

// The collection ops (see Collections above).
const (
	OpCollectionGet    StateOp = "collection/get"
	OpCollectionBegin  StateOp = "collection/begin"
	OpCollectionImport StateOp = "collection/import"
	OpCollectionDigest StateOp = "collection/digest"
	OpCollectionFinish StateOp = "collection/finish"
	OpCollectionTake   StateOp = "collection/take"
	OpCollectionAbort  StateOp = "collection/abort"
)

// CodeMoved: the place is not the collection's authority at the handoff
// number the write named. Error.Where names the authority the place knows
// of: it may be the place itself, at a newer number. Nothing was written.
const CodeMoved = "moved"

// Collection is a collection's header: whose it is, where its authority
// is, and its handoff number. Moving is the destination while a begun
// handoff moves it, "" otherwise. Attempt is the handoff attempt that is
// moving it, moved it away, or made this place its authority.
type Collection struct {
	Tool      Tool   `json:"tool"`
	Owner     string `json:"owner"`
	Authority string `json:"authority"`
	Handoff   int64  `json:"handoff"`
	Moving    string `json:"moving,omitempty"`
	Attempt   string `json:"attempt,omitempty"`
}

// CollectionResponse answers collection/get, begin, finish, take and
// abort: the place's header as it stands after the op.
type CollectionResponse struct {
	Collection Collection `json:"collection"`
}

// CollectionGetRequest reads the place's header.
type CollectionGetRequest struct{}

// CollectionBeginRequest marks the authority at Handoff moving To the
// destination under Attempt.
type CollectionBeginRequest struct {
	Handoff int64  `json:"handoff"`
	To      string `json:"to"`
	Attempt string `json:"attempt"`
}

// CollectionImportRequest is one page of the source's records for the
// destination: Collection is the source's header as it stands (not yet
// moving during the first copy, moving here during the catch-up), Head the
// source's last change number at least, and First marks the page that
// starts Attempt's staging area afresh. Each item keeps its sequence, and a
// tombstone deletes; a printed file's live pointer comes with its bytes,
// uploaded before with files/put. Done marks the attempt's last page: its
// staged copy is whole.
type CollectionImportRequest struct {
	Collection Collection `json:"collection"`
	Attempt    string     `json:"attempt"`
	Head       int64      `json:"head"`
	First      bool       `json:"first,omitempty"`
	Done       bool       `json:"done,omitempty"`
	Items      []Item     `json:"items"`
}

// CollectionImportResponse answers an import page.
type CollectionImportResponse struct{}

// CollectionDigestRequest asks for the place's Digest, or with Attempt the
// digest of the copy staged for it. Seal, with Attempt, also seals the
// staged copy, whole: from then on no import changes it or replaces it with
// another attempt's (refused busy, naming the sealed attempt in
// Error.Attempt) until it is taken or aborted by its own id.
type CollectionDigestRequest struct {
	Attempt string `json:"attempt,omitempty"`
	Seal    bool   `json:"seal,omitempty"`
}

// CollectionDigestResponse is the place's Digest.
type CollectionDigestResponse struct {
	Digest Digest `json:"digest"`
}

// CollectionFinishRequest records the move of the authority at Handoff To
// the destination, at Handoff+1, by Attempt.
type CollectionFinishRequest struct {
	Handoff int64  `json:"handoff"`
	To      string `json:"to"`
	Attempt string `json:"attempt"`
}

// CollectionTakeRequest makes the destination the authority at Handoff,
// the number the source finished at, From the source, with the copy staged
// for Attempt.
//
// Source is the source's header as finished: its authority this place, at
// Handoff, by Attempt. A take whose Source doesn't show that finish, or
// whose attempt isn't the one sealed here, is refused.
type CollectionTakeRequest struct {
	Handoff int64      `json:"handoff"`
	From    string     `json:"from"`
	Attempt string     `json:"attempt"`
	Source  Collection `json:"source"`
}

// CollectionAbortRequest ends Attempt, begun on the authority at Handoff:
// on the source it takes writes again, on the destination it drops the
// attempt's staging area.
type CollectionAbortRequest struct {
	Handoff int64  `json:"handoff"`
	Attempt string `json:"attempt"`
}

// Digest is what two places compare before authority moves: the last
// change number (Seq), how many live records there are (Items), and one
// SHA-256 over every record and every printed file's bytes, in key order
// (DigestHash).
type Digest struct {
	Seq    int64  `json:"seq"`
	Items  int    `json:"items"`
	SHA256 string `json:"sha256"`
}

// DigestHash computes a Digest the same way on every backend: Add each
// live record in key order (partition key, then sort key, compared as
// bytes), with a printed file's bytes beside its pointer.
type DigestHash struct {
	h    hash.Hash
	n    int
	last *Key
}

// NewDigestHash starts a digest.
func NewDigestHash() *DigestHash { return &DigestHash{h: sha256.New()} }

// Add hashes one record: its key, its index keys, its data in canonical
// form (so a JSON round trip, escaping included, doesn't change it), its sequence and file's bytes (nil
// for none), each part length-prefixed. A record not after the last one
// in key order is an error.
func (d *DigestHash) Add(it Item, file []byte) error {
	if d.last != nil && (it.PK < d.last.PK || (it.PK == d.last.PK && it.SK <= d.last.SK)) {
		return fmt.Errorf("digest: %s after %s is out of key order", it.Key, *d.last)
	}
	k := it.Key
	d.last = &k
	data, err := canonical(it.Data)
	if err != nil {
		return fmt.Errorf("digest: %s's data is not JSON: %w", it.Key, err)
	}
	part := func(b []byte) {
		_, _ = d.h.Write(binary.AppendUvarint(nil, uint64(len(b))))
		_, _ = d.h.Write(b)
	}
	index := func(k *Key) {
		if k == nil {
			part(nil)
			part(nil)
			return
		}
		part([]byte(k.PK))
		part([]byte(k.SK))
	}
	part([]byte(it.PK))
	part([]byte(it.SK))
	index(it.Index1)
	index(it.Index2)
	part(data)
	_, _ = d.h.Write(binary.BigEndian.AppendUint64(nil, uint64(it.Seq)))
	part(file)
	d.n++
	return nil
}

// canonical is data in one form whatever way it was written: decoded and
// encoded again with object keys sorted, numbers as written, and no HTML
// escaping, so a JSON round trip (which escapes & < > and may reorder or
// space it) doesn't change a digest. No data is nil.
func canonical(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// Digest is the digest of the records added, at last change number seq.
func (d *DigestHash) Digest(seq int64) Digest {
	return Digest{Seq: seq, Items: d.n, SHA256: hex.EncodeToString(d.h.Sum(nil))}
}
