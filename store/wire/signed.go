package wire

import (
	"crypto/ed25519"
	"encoding/binary"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"
)

// Signed calls between billets: a billet a person approves (say their
// work's) reads and edits that person's collection on the billet keeping it
// (their own), with the person's device off. Each billet has an Ed25519
// key and serves its public half as a KeyDocument at KeyPath. The person
// approves another billet on the one keeping their collection with
// approvals/add, naming its address and key (from its KeyDocument) and
// the Subject the person's pointer there answered (their stable id there):
// the approvals are records of the collection, in ApprovalPartition, so
// they move with it on a handoff. Two people on the approved billet may
// share a login; only the one whose Subject was approved is taken.
//
// The approved billet takes a state op from one of the person's own
// workspace machines there, for the person's place, and forwards it as a
// SignedCall to the address its pointer (OpPointerGet) names. The keeping
// billet takes it only when Check passes with the key of an approval it
// holds for the call's From (at ApprovalKey(From)), for its own address,
// the person's place and the approval's Subject,
// and when the call names the collection's handoff number (else moved,
// naming where the collection is now, as for any write). Withdrawing the
// approval (approvals/remove) refuses that billet's next call.
//
// The approval and pointer ops are the owner's alone, made over their own
// sign-in, never forwarded: Check refuses any op but the state ops a
// workspace machine makes (Forwardable), and an ordinary write may not
// touch a reserved partition (CheckUnreserved), so an approved billet can
// change neither who is approved nor the approvals themselves.

// KeyPath is where a billet serves its KeyDocument, to a GET.
const KeyPath = "/api/billet/key"

// KeyDocument is a billet's public signing key: its address (the name it
// gives itself as a collection's authority, and puts in a SignedCall's
// From) and its Ed25519 public key, base64 in JSON.
type KeyDocument struct {
	Address string            `json:"address"`
	Key     ed25519.PublicKey `json:"key"`
}

// SignedWindow is how far a SignedCall's Time may be from the checking
// billet's clock, either way.
const SignedWindow = 5 * time.Minute

// SignedCall is one state op a billet forwards for a person: Login's
// collection of Tool's records on the billet at To, called from Login's
// Workspace on the billet at From, where the person is Subject (their
// stable id there, which no other person on that billet shares however
// their logins collide), naming the collection's Handoff number,
// Op with its request Body (the JSON bytes as sent, base64 in the call),
// signed at Time by From's key. Signature is Ed25519 over Message.
type SignedCall struct {
	Login     string    `json:"login"`
	Subject   string    `json:"subject"`
	Workspace string    `json:"workspace"`
	Tool      Tool      `json:"tool"`
	Op        StateOp   `json:"op"`
	Body      []byte    `json:"body"`
	Handoff   int64     `json:"handoff"`
	Time      time.Time `json:"time"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Signature []byte    `json:"signature"`
}

// signedTag starts every signed message, so a signature over anything else
// is never one over a call.
const signedTag = "billet signed call v2"

// Message is the canonical encoding Signature is over: signedTag, then
// From, To, Login, Subject, Workspace, Tool, Op, Handoff (8 bytes, big-endian),
// Time as Unix nanoseconds (8 bytes, big-endian) and Body, each string and
// the body length-prefixed (uvarint).
func (c *SignedCall) Message() []byte {
	var b []byte
	part := func(s []byte) {
		b = binary.AppendUvarint(b, uint64(len(s)))
		b = append(b, s...)
	}
	part([]byte(signedTag))
	for _, s := range []string{c.From, c.To, c.Login, c.Subject, c.Workspace, string(c.Tool), string(c.Op)} {
		part([]byte(s))
	}
	b = binary.BigEndian.AppendUint64(b, uint64(c.Handoff))
	b = binary.BigEndian.AppendUint64(b, uint64(c.Time.UnixNano()))
	part(c.Body)
	return b
}

// Sign sets Signature with key over the call as it stands.
func (c *SignedCall) Sign(key ed25519.PrivateKey) {
	c.Signature = ed25519.Sign(key, c.Message())
}

// Place is what a receiving billet checks a SignedCall is for: its own
// address (To), the person's collection of Tool's records the call is
// sent to, and the Subject the approval of the signing billet names: the
// person on that billet the collection's owner approved, and no other.
type Place struct {
	To      string
	Login   string
	Tool    Tool
	Subject string
}

// Forwardable reports whether op is one a billet forwards for a workspace
// machine: the state ops get, query, write, changes, files/put,
// files/commit, files/get and ticket. The approval, pointer and collection
// ops are not.
func (op StateOp) Forwardable() bool {
	switch op {
	case OpGet, OpQuery, OpWrite, OpChanges, OpFilePut, OpFileCommit, OpFileGet, OpTicket:
		return true
	}
	return false
}

// Check takes the call only when it is for place (To compared in
// CanonicalAddress form, and the place's Subject, never ""), names its
// workspace, is a Forwardable op, was
// signed within SignedWindow of now, either way, and its Signature is
// key's over Message, key being no WeakKey. Every refusal is a *Error with
// CodeForbidden. The handoff number is the receiving billet's to compare
// with its collection.
func (c *SignedCall) Check(key ed25519.PublicKey, now time.Time, place Place) error {
	no := func(format string, args ...any) error {
		return &Error{Code: CodeForbidden, Message: "signed call: " + fmt.Sprintf(format, args...)}
	}
	switch {
	case place.To == "" || place.Login == "" || place.Tool == "" || place.Subject == "":
		return no("no place to check it against")
	case !sameAddress(c.To, place.To):
		return no("for %s, not this billet (%s)", c.To, place.To)
	case c.Login != place.Login || c.Tool != place.Tool:
		return no("for %s's %s, not %s's %s", c.Login, c.Tool, place.Login, place.Tool)
	case c.Subject != place.Subject:
		return no("from another person on %s than the one approved", c.From)
	case c.From == "" || c.Workspace == "":
		return no("names no signer or workspace")
	case !c.Op.Forwardable():
		return no("%s is never forwarded", c.Op)
	}
	if d := now.Sub(c.Time); d > SignedWindow || d < -SignedWindow {
		return no("signed at %s, more than %s from %s", c.Time.UTC().Format(time.RFC3339), SignedWindow, now.UTC().Format(time.RFC3339))
	}
	if WeakKey(key) || !ed25519.Verify(key, c.Message(), c.Signature) {
		return no("not signed by %s's approved key", c.From)
	}
	return nil
}

// Approvals: the billets a person approved to send signed calls for their
// collection, one record each in the collection under ApprovalPartition,
// keyed by the billet's address, with an Approval as its data.
//
// The ops, on the person scope like the collection ops, only from its
// owner: approvals/list (ApprovalsListRequest) answers the approvals the
// place holds, moved (naming the authority) on a place that isn't the
// collection's authority; approvals/add (ApprovalAddRequest) approves a
// billet, replacing an approval for the same address; approvals/remove
// (ApprovalRemoveRequest) withdraws one, and withdrawing one there isn't
// is no error. add and remove are writes to the collection: they name its
// handoff number and are refused as any write is. Each answers
// ApprovalsResponse, the approvals as they stand after it.
const (
	OpApprovalsList   StateOp = "approvals/list"
	OpApprovalsAdd    StateOp = "approvals/add"
	OpApprovalsRemove StateOp = "approvals/remove"
)

// ApprovalPartition is the partition approvals are kept in.
const ApprovalPartition = "~approval"

// ApprovalKey is the key of the approval of the billet at address, in its
// CanonicalAddress form (address as it is when it has none).
func ApprovalKey(address string) Key {
	if a, err := CanonicalAddress(address); err == nil {
		address = a
	}
	return Key{PK: ApprovalPartition, SK: address}
}

// Approval is one approved billet: its address (CanonicalAddress form, the
// one the person picked), its public key (base64), the person's Subject
// there (the pointer they set there answered it), the one its signed calls
// must name, and when it was approved (the keeping billet's clock).
type Approval struct {
	Billet  string            `json:"billet"`
	Key     ed25519.PublicKey `json:"key"`
	Subject string            `json:"subject"`
	When    time.Time         `json:"when"`
}

// ApprovalsListRequest reads the approvals.
type ApprovalsListRequest struct{}

// ApprovalAddRequest approves the billet at Billet with Key, for the
// person there whose id is Subject, at the collection's Handoff number.
type ApprovalAddRequest struct {
	Handoff int64             `json:"handoff"`
	Billet  string            `json:"billet"`
	Key     ed25519.PublicKey `json:"key"`
	Subject string            `json:"subject"`
}

// ApprovalRemoveRequest withdraws the approval of the billet at Billet, at
// the collection's Handoff number.
type ApprovalRemoveRequest struct {
	Handoff int64  `json:"handoff"`
	Billet  string `json:"billet"`
}

// ApprovalsResponse is the approvals the place holds, in address order.
type ApprovalsResponse struct {
	Approvals []Approval `json:"approvals"`
}

// CheckApproval checks an approval's address and key: bad_request for an
// address CanonicalAddress refuses, or a key that is not an Ed25519 public
// key or is a WeakKey. An approval names its Subject too (CheckSubject).
func CheckApproval(address string, key ed25519.PublicKey) error {
	if _, err := CanonicalAddress(address); err != nil {
		return err
	}
	switch {
	case len(key) != ed25519.PublicKeySize:
		return &Error{Code: CodeBadRequest, Message: fmt.Sprintf("an approval's key is %d bytes, not an Ed25519 public key's %d", len(key), ed25519.PublicKeySize)}
	case WeakKey(key):
		return &Error{Code: CodeBadRequest, Message: "an approval's key is a weak Ed25519 key (a small-order or non-canonical point)"}
	}
	return nil
}

// CanonicalAddress is a billet's address in the one form addresses are
// compared and kept in: the host in lower case, with no https:// scheme,
// default port or trailing slash ("billet.example.com"); a plain http
// address (a test server on this computer) keeps its scheme
// ("http://127.0.0.1:5000"). An address with no scheme is https. One that
// is empty, of another scheme, or has a path, query, fragment or user is
// refused with bad_request.
func CanonicalAddress(address string) (string, error) {
	bad := func() (string, error) {
		return "", &Error{Code: CodeBadRequest, Message: fmt.Sprintf("%q is not a billet's address", address)}
	}
	s := strings.TrimSpace(address)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return bad()
	}
	host := strings.ToLower(u.Host)
	switch u.Scheme {
	case "https":
		return strings.TrimSuffix(host, ":443"), nil
	case "http":
		return "http://" + strings.TrimSuffix(host, ":80"), nil
	}
	return bad()
}

func sameAddress(a, b string) bool {
	ca, err1 := CanonicalAddress(a)
	cb, err2 := CanonicalAddress(b)
	return err1 == nil && err2 == nil && ca == cb
}

// The curve edwards25519: p = 2^255 - 19 and d = -121665/121666 mod p.
var (
	curveP = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))
	curveD = func() *big.Int {
		d := new(big.Int).ModInverse(big.NewInt(121666), curveP)
		d.Mul(d, big.NewInt(-121665))
		return d.Mod(d, curveP)
	}()
)

// WeakKey reports whether key is no key to check a signature with: not 32
// bytes, not the canonical encoding of a point on the curve, or a point of
// small order (the identity, all-zero and the other torsion points), under
// which a signature can be made without any private key.
func WeakKey(key ed25519.PublicKey) bool {
	if len(key) != ed25519.PublicKeySize {
		return true
	}
	le := make([]byte, 32)
	for i, b := range key {
		le[31-i] = b
	}
	sign := uint(le[0] >> 7)
	le[0] &= 0x7f
	p := curveP
	y := new(big.Int).SetBytes(le)
	if y.Cmp(p) >= 0 {
		return true // a non-canonical encoding
	}
	mod := func(z *big.Int) *big.Int { return z.Mod(z, p) }
	inv := func(z *big.Int) *big.Int { return new(big.Int).ModInverse(z, p) }
	y2 := mod(new(big.Int).Mul(y, y))
	u := mod(new(big.Int).Sub(y2, big.NewInt(1)))
	v := mod(new(big.Int).Add(new(big.Int).Mul(curveD, y2), big.NewInt(1)))
	x := new(big.Int).ModSqrt(mod(new(big.Int).Mul(u, inv(v))), p)
	if x == nil || (x.Sign() == 0 && sign == 1) {
		return true // not a point, or a non-canonical encoding of one
	}
	if x.Bit(0) != sign {
		x.Sub(p, x)
	}
	// [8]P by three doublings, (x, y) -> (2xy / (1 + d x²y²), (y² + x²) / (1 - d x²y²)):
	// small order is [8]P the identity.
	for range 3 {
		xx, yy := mod(new(big.Int).Mul(x, x)), mod(new(big.Int).Mul(y, y))
		dxy := mod(new(big.Int).Mul(curveD, mod(new(big.Int).Mul(xx, yy))))
		nx := mod(new(big.Int).Mul(mod(new(big.Int).Mul(big.NewInt(2), mod(new(big.Int).Mul(x, y)))), inv(mod(new(big.Int).Add(big.NewInt(1), dxy)))))
		ny := mod(new(big.Int).Mul(mod(new(big.Int).Add(yy, xx)), inv(mod(new(big.Int).Sub(big.NewInt(1), dxy)))))
		x, y = nx, ny
	}
	return x.Sign() == 0 && y.Cmp(big.NewInt(1)) == 0
}

// The pointer: on an approved billet, the record in the person's place
// naming where their collection of the tool's records is kept, which
// signed calls are sent to. pointer/get (PointerGetRequest) answers it,
// not_found when there is none; pointer/set (PointerSetRequest) replaces
// it, and a Where of "" removes it. Only the place's own person calls
// them, and neither is forwarded. Each answers PointerResponse.
const (
	OpPointerGet StateOp = "pointer/get"
	OpPointerSet StateOp = "pointer/set"
)

// Pointer names the billet keeping the collection (Where, its address),
// when it was set (the approved billet's clock), and Subject: the person's
// stable id on the approved billet, which its signed calls for them name
// and the approval on the keeping billet must name too.
type Pointer struct {
	Where   string    `json:"where"`
	When    time.Time `json:"when"`
	Subject string    `json:"subject,omitempty"`
}

// PointerGetRequest reads the pointer.
type PointerGetRequest struct{}

// PointerSetRequest sets the pointer to Where; "" removes it.
type PointerSetRequest struct {
	Where string `json:"where"`
}

// PointerResponse is the pointer as it stands; zero once removed.
type PointerResponse struct {
	Pointer Pointer `json:"pointer"`
}

// Reserved reports whether pk is a reserved partition: one starting "~",
// which a tool's own records never use and only their own ops write.
func Reserved(pk string) bool { return strings.HasPrefix(pk, "~") }

// CheckUnreserved refuses, with bad_request naming the op, a write with an
// op on a reserved partition: a put's key or either index key, or a
// delete's key. A state API takes an ordinary write only after it.
func CheckUnreserved(w WriteRequest) error {
	for i, op := range w.Ops {
		var keys []*Key
		if op.Put != nil {
			keys = append(keys, &op.Put.Key, op.Put.Index1, op.Put.Index2)
		}
		keys = append(keys, op.Delete)
		for _, k := range keys {
			if k != nil && Reserved(k.PK) {
				return opError(CodeBadRequest, i, "partition %q is reserved: only its own ops write it", k.PK)
			}
		}
	}
	return nil
}

// CheckSubject refuses, with bad_request, an approval naming no person on
// the approved billet.
func CheckSubject(subject string) error {
	if subject == "" {
		return &Error{Code: CodeBadRequest, Message: "an approval names the person's subject on the approved billet (its pointer's)"}
	}
	return nil
}
