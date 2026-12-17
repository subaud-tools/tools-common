package billet

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/subaud-tools/tools-common/store/wire"
)

// Key reads the deployment's key document (wire.KeyPath): its address and
// the public key it signs calls between billets with. A document naming no
// address or holding no Ed25519 public key is an error.
func (c *Client) Key(ctx context.Context) (wire.KeyDocument, error) {
	answer, err := c.Call(ctx, http.MethodGet, wire.KeyPath, nil)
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
	return doc, nil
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

// Approve approves the billet doc names, with its key (approvals/add), at
// the collection's handoff number as a write carries it, and answers the
// approvals as they stand.
func (s *Store) Approve(ctx context.Context, doc wire.KeyDocument) ([]wire.Approval, error) {
	if err := wire.CheckApproval(doc.Address, doc.Key); err != nil {
		return nil, err
	}
	var list []wire.Approval
	err := s.stamped(ctx, 0, func(handoff int64) error {
		var err error
		list, err = s.approvals(ctx, wire.OpApprovalsAdd, wire.ApprovalAddRequest{Handoff: handoff, Billet: doc.Address, Key: doc.Key})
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
// where (pointer/set); "" removes the pointer.
func (s *Store) SetPointer(ctx context.Context, where string) (wire.Pointer, error) {
	return s.pointer(ctx, wire.OpPointerSet, wire.PointerSetRequest{Where: where})
}
