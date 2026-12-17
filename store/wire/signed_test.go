package wire

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

var signedNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

const (
	keeper   = "https://billet.example.com"
	approved = "https://work.example.com"
)

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func signedCall(t *testing.T, priv ed25519.PrivateKey) SignedCall {
	t.Helper()
	c := SignedCall{
		Login: "alice", Subject: "sub-alice", Workspace: "work", Tool: Kempt, Op: OpWrite, Handoff: 3,
		Body: []byte(`{"ops":[{"put":{"pk":"layer","sk":"a","data":{"v":"x & y < z"}}}],"handoff":3}`),
		Time: signedNow, From: approved, To: keeper,
	}
	c.Sign(priv)
	return c
}

var alicesPlace = Place{To: keeper, Login: "alice", Tool: Kempt, Subject: "sub-alice"}

// A call signed by the key, for the place, within the window is taken, and
// still is after a trip through JSON: the body travels as its bytes.
func TestASignedCallChecksAfterAJSONTrip(t *testing.T) {
	pub, priv := newKey(t)
	c := signedCall(t, priv)
	if err := c.Check(pub, signedNow, alicesPlace); err != nil {
		t.Fatalf("Check = %v", err)
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var back SignedCall
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if err := back.Check(pub, signedNow, alicesPlace); err != nil {
		t.Fatalf("Check after JSON (%s) = %v", b, err)
	}
	if string(back.Body) != string(c.Body) {
		t.Fatalf("body after JSON = %s", back.Body)
	}
}

func refusedForbidden(t *testing.T, name string, err error) {
	t.Helper()
	if !errors.Is(err, &Error{Code: CodeForbidden}) {
		t.Errorf("%s: Check = %v, want forbidden", name, err)
	}
}

// Any change to a signed field, the signature itself or the key fails.
func TestAChangedSignedCallFailsTheCheck(t *testing.T) {
	pub, priv := newKey(t)
	other, _ := newKey(t)
	for name, change := range map[string]func(c *SignedCall){
		"a body byte":    func(c *SignedCall) { c.Body[10] ^= 1 },
		"the handoff":    func(c *SignedCall) { c.Handoff++ },
		"the workspace":  func(c *SignedCall) { c.Workspace = "home" },
		"the op":         func(c *SignedCall) { c.Op = OpQuery },
		"the time":       func(c *SignedCall) { c.Time = c.Time.Add(time.Second) },
		"the signer":     func(c *SignedCall) { c.From = "https://other.example.com" },
		"the signature":  func(c *SignedCall) { c.Signature[0] ^= 1 },
		"no signature":   func(c *SignedCall) { c.Signature = nil },
		"login and sign": func(c *SignedCall) { c.Login = "alicebob" },
		"the subject":    func(c *SignedCall) { c.Subject = "sub-alicebob" },
	} {
		c := signedCall(t, priv)
		change(&c)
		place := alicesPlace
		place.Login = c.Login
		refusedForbidden(t, name, c.Check(pub, signedNow, place))
	}
	c := signedCall(t, priv)
	refusedForbidden(t, "another key", c.Check(other, signedNow, alicesPlace))
	refusedForbidden(t, "a short key", c.Check(pub[:16], signedNow, alicesPlace))
}

// The check's clock must be within five minutes of the call's time, either
// way.
func TestASignedCallIsGoodForFiveMinutes(t *testing.T) {
	pub, priv := newKey(t)
	c := signedCall(t, priv)
	for _, d := range []time.Duration{-SignedWindow, SignedWindow} {
		if err := c.Check(pub, signedNow.Add(d), alicesPlace); err != nil {
			t.Errorf("checked %v from its time: %v", d, err)
		}
	}
	for _, d := range []time.Duration{-SignedWindow - time.Second, SignedWindow + time.Second, -time.Hour} {
		refusedForbidden(t, "checked "+d.String()+" from its time", c.Check(pub, signedNow.Add(d), alicesPlace))
	}
}

// A call is for one person's place on one billet: another login, another
// receiving billet or another tool fails, signature good or not.
func TestASignedCallIsForOnePlace(t *testing.T) {
	pub, priv := newKey(t)
	c := signedCall(t, priv)
	for name, p := range map[string]Place{
		"another login":  {To: keeper, Login: "bob", Tool: Kempt, Subject: "sub-alice"},
		"another billet": {To: "https://elsewhere.example.com", Login: "alice", Tool: Kempt, Subject: "sub-alice"},
		"another tool":   {To: keeper, Login: "alice", Tool: Diazo, Subject: "sub-alice"},
		"another person": {To: keeper, Login: "alice", Tool: Kempt, Subject: "sub-other-alice"},
		"no subject":     {To: keeper, Login: "alice", Tool: Kempt},
		"no place":       {},
	} {
		refusedForbidden(t, name, c.Check(pub, signedNow, p))
	}
	// A call naming no subject is refused, even for a place naming none:
	// it says nothing of who on the approved billet made it.
	none := c
	none.Subject = ""
	none.Sign(priv)
	refusedForbidden(t, "a call naming no subject", none.Check(pub, signedNow, Place{To: keeper, Login: "alice", Tool: Kempt}))
}

// Only the state ops a workspace machine makes are forwarded: a validly
// signed call to change approvals, a pointer or a collection's header is
// refused.
func TestOnlyStateOpsAreForwarded(t *testing.T) {
	pub, priv := newKey(t)
	for _, op := range []StateOp{OpGet, OpQuery, OpWrite, OpChanges, OpFilePut, OpFileCommit, OpFileGet, OpTicket} {
		c := signedCall(t, priv)
		c.Op = op
		c.Sign(priv)
		if err := c.Check(pub, signedNow, alicesPlace); err != nil {
			t.Errorf("%s: %v", op, err)
		}
	}
	for _, op := range []StateOp{OpApprovalsAdd, OpApprovalsRemove, OpApprovalsList, OpPointerSet, OpCollectionBegin, OpCollectionTake, "nonsense"} {
		c := signedCall(t, priv)
		c.Op = op
		c.Sign(priv)
		refusedForbidden(t, string(op), c.Check(pub, signedNow, alicesPlace))
	}
}

// The key document and an approval carry the key as base64 and read back
// whole.
func TestTheKeyDocumentReadsBack(t *testing.T) {
	pub, _ := newKey(t)
	b, err := json.Marshal(KeyDocument{Address: keeper, Key: pub})
	if err != nil {
		t.Fatal(err)
	}
	var back KeyDocument
	if err := json.Unmarshal(b, &back); err != nil || back.Address != keeper || !back.Key.Equal(pub) {
		t.Fatalf("%s read back as %+v, %v", b, back, err)
	}
	if err := CheckApproval(back.Address, back.Key); err != nil {
		t.Errorf("CheckApproval of a good key: %v", err)
	}
	for name, err := range map[string]error{
		"no address":  CheckApproval("", pub),
		"a short key": CheckApproval(keeper, pub[:31]),
	} {
		if !errors.Is(err, &Error{Code: CodeBadRequest}) {
			t.Errorf("%s: %v, want bad_request", name, err)
		}
	}
}

// Approvals and pointers live under "~" partitions, which only their own
// ops write: an ordinary write naming one is refused, naming the op.
func TestAnOrdinaryWriteLeavesReservedPartitionsAlone(t *testing.T) {
	if k := ApprovalKey(approved); k.PK != ApprovalPartition || k.SK != "work.example.com" || !Reserved(k.PK) {
		t.Fatalf("ApprovalKey = %+v", k)
	}
	if Reserved("layer") || Reserved(FilePartition) {
		t.Fatal("a tool's partition is reserved")
	}
	ok := Op{Put: &Item{Key: Key{PK: "layer", SK: "a"}}}
	for name, op := range map[string]Op{
		"a put":    {Put: &Item{Key: ApprovalKey(approved)}},
		"a delete": {Delete: &Key{PK: ApprovalPartition, SK: approved}},
		"index1":   {Put: &Item{Key: Key{PK: "layer", SK: "b"}, Index1: &Key{PK: "~x", SK: "b"}}},
	} {
		err := CheckUnreserved(WriteRequest{Ops: []Op{ok, op}})
		var we *Error
		if !errors.As(err, &we) || we.Code != CodeBadRequest || we.Op == nil || *we.Op != 1 {
			t.Errorf("%s: %v, want bad_request on op 1", name, err)
		}
	}
	if err := CheckUnreserved(WriteRequest{Ops: []Op{ok}}); err != nil {
		t.Errorf("an ordinary write: %v", err)
	}
}

// identity is the encoding of the identity point (y = 1, x = 0): every
// signature with R the identity and S = 0 verifies under it.
var identity = ed25519.PublicKey(append([]byte{1}, make([]byte, 31)...))

// A small-order key (the identity point, all-zero, the order-2 and order-8
// points) is no key: an approval of one is refused, and so is a call
// checked with one, even one that verifies under it.
func TestASmallOrderKeyIsRefused(t *testing.T) {
	pMinus1 := make([]byte, 32)
	for i := range pMinus1 {
		pMinus1[i] = 0xff
	}
	pMinus1[0], pMinus1[31] = 0xec, 0x7f
	order8, _ := hex.DecodeString("26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05")
	weak := map[string]ed25519.PublicKey{
		"the identity": identity, "all zero": make([]byte, 32), "order 2": pMinus1, "order 8": order8,
		"the identity, sign bit set": append(append([]byte{1}, make([]byte, 30)...), 0x80),
	}
	for name, k := range weak {
		if !WeakKey(k) {
			t.Errorf("%s is not weak", name)
		}
		if !errors.Is(CheckApproval(keeper, k), &Error{Code: CodeBadRequest}) {
			t.Errorf("approving %s was not refused", name)
		}
	}
	for range 20 {
		if pub, _ := newKey(t); WeakKey(pub) {
			t.Fatalf("a generated key %x is weak", pub)
		}
	}
	_, priv := newKey(t)
	c := signedCall(t, priv)
	// R the identity and S = 0: a signature anyone can make for the identity.
	c.Signature = append(append([]byte{1}, make([]byte, 31)...), make([]byte, 32)...)
	refusedForbidden(t, "a call checked with the identity", c.Check(identity, signedNow, alicesPlace))
}

// Addresses compare in one form: no https:// scheme, host lower case, no
// trailing slash or default port; plain http keeps its scheme.
func TestAddressesCompareInCanonicalForm(t *testing.T) {
	for in, want := range map[string]string{
		"billet.example.com":              "billet.example.com",
		"https://Billet.Example.com/":     "billet.example.com",
		"https://billet.example.com:443":  "billet.example.com",
		"https://billet.example.com:8443": "billet.example.com:8443",
		"http://127.0.0.1:5000":           "http://127.0.0.1:5000",
	} {
		if got, err := CanonicalAddress(in); err != nil || got != want {
			t.Errorf("CanonicalAddress(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://x", "https://x/api", "https://u@x", "https://x?a=1"} {
		if got, err := CanonicalAddress(bad); err == nil {
			t.Errorf("CanonicalAddress(%q) = %q", bad, got)
		}
	}
}
