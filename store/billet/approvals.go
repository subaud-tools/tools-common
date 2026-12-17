package billet

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/subaud-tools/tools-common/store/wire"
)

// Key reads the deployment's key document (wire.KeyPath): its address and
// the public key it signs calls between billets with. It is read from the
// client's own origin only, over https (plain http only on this computer),
// following no redirect. A document naming another address than the
// client's (compared in wire.CanonicalAddress form), or holding no usable
// Ed25519 public key, is an error.
func (c *Client) Key(ctx context.Context) (wire.KeyDocument, error) {
	answer, err := c.call(ctx, http.MethodGet, wire.KeyPath, nil, true)
	if err != nil {
		return wire.KeyDocument{}, err
	}
	var doc wire.KeyDocument
	if err := json.Unmarshal(answer, &doc); err != nil {
		return wire.KeyDocument{}, fmt.Errorf("%s's key: the answer is not JSON: %w", c.Address(), err)
	}
	if err := wire.CheckApproval(doc.Address, doc.Key); err != nil {
		return wire.KeyDocument{}, fmt.Errorf("%s's key: %w", c.Address(), err)
	}
	if err := sameBillet(c.Address(), doc); err != nil {
		return wire.KeyDocument{}, err
	}
	return doc, nil
}

// sameBillet refuses a key document naming another billet than address.
func sameBillet(address string, doc wire.KeyDocument) error {
	want, err := wire.CanonicalAddress(address)
	if err != nil {
		return err
	}
	if got, err := wire.CanonicalAddress(doc.Address); err != nil || got != want {
		return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("the key document names %q, not %s, the billet it is for", doc.Address, want)}
	}
	return nil
}

// person refuses an approval or pointer op on a store that is no
// collection.
func (s *Store) person(op wire.StateOp) error {
	if s.login == "" {
		return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("%s: %s in %s is not a collection", op, s.tool, s.workspace)}
	}
	return nil
}

func (s *Store) approvals(ctx context.Context, op wire.StateOp, req any) ([]wire.Approval, error) {
	if err := s.person(op); err != nil {
		return nil, err
	}
	var resp wire.ApprovalsResponse
	err := s.call(ctx, op, req, &resp)
	return resp.Approvals, err
}

// Approvals reads the billets the collection's owner approved to send
// signed calls for it (approvals/list); moved, naming the authority, on a
// place that isn't the collection's.
func (s *Store) Approvals(ctx context.Context) ([]wire.Approval, error) {
	return s.approvals(ctx, wire.OpApprovalsList, wire.ApprovalsListRequest{})
}

// Approve approves the billet at address, the one the person picked, with
// the key its document doc names, for the person there whose id is subject
// (the Subject SetPointer there answered) (approvals/add), at the collection's
// handoff number as a write carries it, and answers the approvals as they
// stand. A doc naming another address (compared in wire.CanonicalAddress
// form) is refused with bad_request: a billet can't claim another's
// approval.
func (s *Store) Approve(ctx context.Context, address, subject string, doc wire.KeyDocument) ([]wire.Approval, error) {
	if err := sameBillet(address, doc); err != nil {
		return nil, err
	}
	if err := wire.CheckSubject(subject); err != nil {
		return nil, err
	}
	if err := wire.CheckApproval(address, doc.Key); err != nil {
		return nil, err
	}
	address, _ = wire.CanonicalAddress(address)
	var list []wire.Approval
	err := s.stamped(ctx, 0, func(handoff int64) error {
		var err error
		list, err = s.approvals(ctx, wire.OpApprovalsAdd, wire.ApprovalAddRequest{Handoff: handoff, Billet: address, Key: doc.Key, Subject: subject})
		return err
	})
	return list, err
}

// Withdraw withdraws the approval of the billet at address
// (approvals/remove), at the collection's handoff number, and answers the
// approvals as they stand.
func (s *Store) Withdraw(ctx context.Context, address string) ([]wire.Approval, error) {
	var list []wire.Approval
	err := s.stamped(ctx, 0, func(handoff int64) error {
		var err error
		list, err = s.approvals(ctx, wire.OpApprovalsRemove, wire.ApprovalRemoveRequest{Handoff: handoff, Billet: address})
		return err
	})
	return list, err
}

func (s *Store) pointer(ctx context.Context, op wire.StateOp, req any) (wire.Pointer, error) {
	if err := s.person(op); err != nil {
		return wire.Pointer{}, err
	}
	var resp wire.PointerResponse
	err := s.call(ctx, op, req, &resp)
	return resp.Pointer, err
}

// Pointer reads the pointer in the person's place on this deployment, an
// approved billet: where their collection of the tool's records is kept
// (pointer/get); not_found when there is none.
func (s *Store) Pointer(ctx context.Context) (wire.Pointer, error) {
	return s.pointer(ctx, wire.OpPointerGet, wire.PointerGetRequest{})
}

// SetPointer points the person's place on this deployment at the billet at
// where (pointer/set); "" removes the pointer. The answer's Subject is the
// person's id on this deployment, for Approve on the billet at where.
func (s *Store) SetPointer(ctx context.Context, where string) (wire.Pointer, error) {
	return s.pointer(ctx, wire.OpPointerSet, wire.PointerSetRequest{Where: where})
}
