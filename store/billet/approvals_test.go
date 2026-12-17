package billet

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"testing"

	"github.com/subaud-tools/tools-common/store/handoff"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

func otherBillet(t *testing.T, address string) wire.KeyDocument {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return wire.KeyDocument{Address: address, Key: pub}
}

// A billet's key document is its address and the public half of the key
// it signs with.
func TestABilletServesItsKey(t *testing.T) {
	srv := storetest.NewServer(t)
	doc, err := Machine(srv.URL, unsigned, nil).Key(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Address != srv.URL || !doc.Key.Equal(srv.Key().Public()) {
		t.Fatalf("Key = %+v, want %s and the server's key", doc, srv.URL)
	}
}

// The owner approves a billet, approves it again with a new key (replacing
// the first), and withdraws it; withdrawing again is no error.
func TestApprovalsRoundTrip(t *testing.T) {
	ctx := context.Background()
	srv := storetest.NewServer(t)
	srv.NewCollection(storetest.CollectionOwner, wire.Kempt)
	st := openCollectionOn(t, srv.URL)
	if list, err := st.Approvals(ctx); err != nil || len(list) != 0 {
		t.Fatalf("Approvals before any = %+v, %v", list, err)
	}
	work := otherBillet(t, "https://work.example.com")
	list, err := st.Approve(ctx, work)
	if err != nil || len(list) != 1 || list[0].Billet != work.Address || !list[0].Key.Equal(work.Key) ||
		!list[0].When.Equal(storetest.Clock(t).Now()) {
		t.Fatalf("Approve = %+v, %v", list, err)
	}
	again := otherBillet(t, work.Address)
	if list, err = st.Approve(ctx, again); err != nil || len(list) != 1 || !list[0].Key.Equal(again.Key) {
		t.Fatalf("Approve again = %+v, %v", list, err)
	}
	if list, err = st.Approvals(ctx); err != nil || len(list) != 1 || !list[0].Key.Equal(again.Key) {
		t.Fatalf("Approvals = %+v, %v", list, err)
	}
	for range 2 {
		if list, err = st.Withdraw(ctx, work.Address); err != nil || len(list) != 0 {
			t.Fatalf("Withdraw = %+v, %v", list, err)
		}
	}
	if _, err := st.Approve(ctx, wire.KeyDocument{Address: work.Address, Key: work.Key[:8]}); !errors.Is(err, &wire.Error{Code: wire.CodeBadRequest}) {
		t.Fatalf("approving a short key: %v, want bad_request", err)
	}
}

// Approvals are records of the collection: a handoff takes them along, and
// the place left behind answers moved, naming the new one.
func TestApprovalsMoveWithTheCollection(t *testing.T) {
	ctx := context.Background()
	home, work := storetest.NewServer(t), storetest.NewServer(t)
	home.NewCollection(storetest.CollectionOwner, wire.Kempt)
	from, to := openCollectionOn(t, home.URL), openCollectionOn(t, work.URL)
	approval := otherBillet(t, "https://other.example.com")
	if _, err := from.Approve(ctx, approval); err != nil {
		t.Fatal(err)
	}
	if c, err := handoff.Run(ctx, from, to); err != nil || c.Authority != work.URL {
		t.Fatalf("handoff = %+v, %v", c, err)
	}
	if list, err := to.Approvals(ctx); err != nil || len(list) != 1 || !list[0].Key.Equal(approval.Key) {
		t.Fatalf("Approvals after the move = %+v, %v", list, err)
	}
	var we *wire.Error
	if _, err := from.Approvals(ctx); !errors.As(err, &we) || we.Code != wire.CodeMoved || we.Where != work.URL {
		t.Fatalf("Approvals at the old place: %v, want moved to %s", err, work.URL)
	}
	if _, err := from.Withdraw(ctx, approval.Address); !errors.As(err, &we) || we.Code != wire.CodeMoved || we.Where != work.URL {
		t.Fatalf("Withdraw at the old place: %v, want moved to %s", err, work.URL)
	}
	if list, err := to.Withdraw(ctx, approval.Address); err != nil || len(list) != 0 {
		t.Fatalf("Withdraw at the new place = %+v, %v", list, err)
	}
}

// Nobody but the owner lists or changes their approvals or pointer.
func TestAStrangerCantSeeOrChangeApprovals(t *testing.T) {
	ctx := context.Background()
	srv := storetest.NewServer(t)
	srv.NewCollection(storetest.CollectionOwner, wire.Kempt)
	st := openCollectionOn(t, srv.URL)
	work := otherBillet(t, "https://work.example.com")
	if _, err := st.Approve(ctx, work); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetPointer(ctx, "https://home.example.com"); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("bob")
	for name, err := range map[string]error{
		"list":     func() error { _, err := st.Approvals(ctx); return err }(),
		"add":      func() error { _, err := st.Approve(ctx, otherBillet(t, "https://bob.example.com")); return err }(),
		"remove":   func() error { _, err := st.Withdraw(ctx, work.Address); return err }(),
		"pointer":  func() error { _, err := st.Pointer(ctx); return err }(),
		"repoint":  func() error { _, err := st.SetPointer(ctx, "https://bob.example.com"); return err }(),
		"write it": func() error { _, err := st.Write(ctx, approvalWrite(work)); return err }(),
	} {
		if !errors.Is(err, &wire.Error{Code: wire.CodeForbidden}) {
			t.Errorf("bob's %s: %v, want forbidden", name, err)
		}
	}
	srv.CallAs("")
	if list, err := st.Approvals(ctx); err != nil || len(list) != 1 || list[0].Billet != work.Address {
		t.Fatalf("Approvals after bob = %+v, %v", list, err)
	}
	if p, err := st.Pointer(ctx); err != nil || p.Where != "https://home.example.com" {
		t.Fatalf("Pointer after bob = %+v, %v", p, err)
	}
}

func approvalWrite(doc wire.KeyDocument) wire.WriteRequest {
	data, _ := json.Marshal(wire.Approval{Billet: doc.Address, Key: doc.Key})
	return wire.WriteRequest{Ops: []wire.Op{{Put: &wire.Item{Key: wire.ApprovalKey(doc.Address), Data: data}}}}
}

// Even the owner's ordinary write can't add an approval: only
// approvals/add does.
func TestAnOrdinaryWriteCantApprove(t *testing.T) {
	srv := storetest.NewServer(t)
	srv.NewCollection(storetest.CollectionOwner, wire.Kempt)
	st := openCollectionOn(t, srv.URL)
	if _, err := st.Write(context.Background(), approvalWrite(otherBillet(t, "https://work.example.com"))); !errors.Is(err, &wire.Error{Code: wire.CodeBadRequest}) {
		t.Fatalf("a write to the approvals: %v, want bad_request", err)
	}
}

// An approved billet keeps a pointer in the person's place there, holding
// no collection, naming where it is kept; "" removes it.
func TestThePointerNamesWhereTheCollectionIs(t *testing.T) {
	ctx := context.Background()
	work := storetest.NewServer(t)
	st := openCollectionOn(t, work.URL)
	if _, err := st.Pointer(ctx); !errors.Is(err, &wire.Error{Code: wire.CodeNotFound}) {
		t.Fatalf("Pointer before any: %v, want not_found", err)
	}
	p, err := st.SetPointer(ctx, "https://home.example.com")
	if err != nil || p.Where != "https://home.example.com" || !p.When.Equal(storetest.Clock(t).Now()) {
		t.Fatalf("SetPointer = %+v, %v", p, err)
	}
	if got, err := st.Pointer(ctx); err != nil || got != p {
		t.Fatalf("Pointer = %+v, %v; want %+v", got, err, p)
	}
	if _, err := st.SetPointer(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pointer(ctx); !errors.Is(err, &wire.Error{Code: wire.CodeNotFound}) {
		t.Fatalf("Pointer once removed: %v, want not_found", err)
	}
}
