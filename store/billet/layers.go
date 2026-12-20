package billet

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/subaud-tools/tools-common/store/wire"
)

// LayerContent is one file of a layer with its bytes: what PublishLayer
// sends, and what CopyLayer and LayerFiles answer once each file's bytes
// were fetched and checked.
type LayerContent struct {
	Path string
	Mode uint32
	Data []byte
}

// layerCall sends one layer op (wire.LayerOp) and decodes its answer; a
// refusal is a *wire.Error as a state call's is.
func (c *Client) layerCall(ctx context.Context, op wire.LayerOp, req, resp any) error {
	answer, err := c.Call(ctx, http.MethodPost, wire.LayerPath(op), req)
	if err != nil {
		return refusal(err)
	}
	if err := json.Unmarshal(answer, resp); err != nil {
		return fmt.Errorf("layers/%s: the answer is not JSON: %w", op, err)
	}
	return nil
}

// MyLayers lists the caller's published layers with who follows each or
// holds an offer of it (layers/mine).
func (c *Client) MyLayers(ctx context.Context) ([]wire.LayerListing, error) {
	var resp wire.LayersMineResponse
	err := c.layerCall(ctx, wire.LayerOpMine, wire.LayersMineRequest{}, &resp)
	return resp.Layers, err
}

// PublishLayer publishes files as the next version of the caller's layer
// name, whose latest version is latest (0 for its first): it asks for
// upload links for the bytes billet lacks (layers/put), uploads them, then
// publishes the version (layers/publish), which is refused
// condition_failed when the layer's latest is no longer latest.
func (c *Client) PublishLayer(ctx context.Context, name string, latest int64, files []LayerContent) (wire.LayerVersion, error) {
	list := make([]wire.LayerFile, len(files))
	data := map[string][]byte{}
	for i, f := range files {
		sum := sha256.Sum256(f.Data)
		list[i] = wire.LayerFile{Path: f.Path, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(f.Data)), Mode: f.Mode}
		data[list[i].SHA256] = f.Data
	}
	if err := wire.CheckLayerName(name); err != nil {
		return wire.LayerVersion{}, err
	}
	if err := wire.CheckLayerFiles(list); err != nil {
		return wire.LayerVersion{}, err
	}
	var put wire.LayerPutResponse
	if err := c.layerCall(ctx, wire.LayerOpPut, wire.LayerPutRequest{Name: name, Files: list}, &put); err != nil {
		return wire.LayerVersion{}, err
	}
	for _, u := range put.Uploads {
		body, ok := data[u.SHA256]
		if !ok {
			return wire.LayerVersion{}, fmt.Errorf("layers/put answered an upload for %s, which is none of the files", u.SHA256)
		}
		if _, err := overLink(ctx, c.http, http.MethodPut, u.Link, body, 0); err != nil {
			return wire.LayerVersion{}, fmt.Errorf("upload %s: %w", u.SHA256, err)
		}
	}
	var done wire.LayerPublishResponse
	err := c.layerCall(ctx, wire.LayerOpPublish, wire.LayerPublishRequest{Name: name, Latest: latest, Files: list}, &done)
	return done.Version, err
}

// LayerPeople lists the people who share a workspace with the caller, each
// with the workspace shared: who a layer may be offered to (layers/people).
func (c *Client) LayerPeople(ctx context.Context) ([]wire.LayerPerson, error) {
	var resp wire.LayerPeopleResponse
	err := c.layerCall(ctx, wire.LayerOpPeople, wire.LayerPeopleRequest{}, &resp)
	return resp.People, err
}

// OfferLayer offers the caller's published layer name to person, their
// subject (layers/offer): no_shared_workspace when they share no workspace,
// bad_request when the layer has no version yet.
func (c *Client) OfferLayer(ctx context.Context, name, person string) (wire.LayerFollower, error) {
	var resp wire.LayerFollowerResponse
	err := c.layerCall(ctx, wire.LayerOpOffer, wire.LayerOfferRequest{Name: name, Person: person}, &resp)
	return resp.Follower, err
}

// StopSharingLayer ends person's offer or follow of the caller's layer
// name (layers/stop).
func (c *Client) StopSharingLayer(ctx context.Context, name, person string) error {
	var resp wire.LayerStopResponse
	return c.layerCall(ctx, wire.LayerOpStop, wire.LayerStopRequest{Name: name, Person: person}, &resp)
}

// LayerOffers lists the layers offered to the caller or followed by them
// (layers/offers).
func (c *Client) LayerOffers(ctx context.Context) ([]wire.LayerOffer, error) {
	var resp wire.LayerOffersResponse
	err := c.layerCall(ctx, wire.LayerOpOffers, wire.LayerOffersRequest{}, &resp)
	return resp.Offers, err
}

// FollowLayer follows a layer offered to the caller (layers/follow) only
// while it is offered at version, the one the caller was shown: an offer
// at another version now is refused not_shared and nothing is followed.
// Version 0 follows it at whatever version it is offered.
func (c *Client) FollowLayer(ctx context.Context, ref wire.LayerRef, version int64) (wire.LayerOffer, error) {
	var resp wire.LayerOfferResponse
	err := c.layerCall(ctx, wire.LayerOpFollow, wire.LayerFollowRequest{LayerRef: ref, Version: version}, &resp)
	return resp.Offer, err
}

// CopyLayer takes a copy of the version offered to the caller
// (layers/copy) and fetches its files.
func (c *Client) CopyLayer(ctx context.Context, ref wire.LayerRef) ([]LayerContent, wire.LayerVersion, error) {
	var resp wire.LayerVersionResponse
	if err := c.layerCall(ctx, wire.LayerOpCopy, ref, &resp); err != nil {
		return nil, wire.LayerVersion{}, err
	}
	return c.fetchLayer(ctx, resp.Version)
}

// LeaveLayer drops the caller's offer, copy or follow of a layer
// (layers/leave): decline, a copy done, or unfollow.
func (c *Client) LeaveLayer(ctx context.Context, ref wire.LayerRef) error {
	var resp wire.LayerLeaveResponse
	return c.layerCall(ctx, wire.LayerOpLeave, ref, &resp)
}

// LatestLayer reads the number and time of the latest version of a layer
// the caller follows (layers/latest).
func (c *Client) LatestLayer(ctx context.Context, ref wire.LayerRef) (wire.LayerLatestResponse, error) {
	var resp wire.LayerLatestResponse
	err := c.layerCall(ctx, wire.LayerOpLatest, ref, &resp)
	return resp, err
}

// MoveLayer moves where followers get the caller's layer name, whose latest
// version is latest (layers/move): to the Git repository and commit to
// names, or, with to nil, back to billet. A move elsewhere while moved is
// refused moved; the same move again answers the layer as it is.
func (c *Client) MoveLayer(ctx context.Context, name string, latest int64, to *wire.LayerMoveTo) (wire.PublishedLayer, error) {
	if to != nil {
		if err := wire.CheckLayerMoveTo(*to); err != nil {
			return wire.PublishedLayer{}, err
		}
	}
	var resp wire.LayerMoveResponse
	err := c.layerCall(ctx, wire.LayerOpMove, wire.LayerMoveRequest{Name: name, Latest: latest, To: to}, &resp)
	return resp.Layer, err
}

// ApproveLayer takes a moved layer's new source (layers/approve), the move
// the caller was shown (shown's URL, Commit and Version): the caller's
// follow turns approved, and billet answers them nothing more of it.
// not_shared on an offer, a copy or a layer that hasn't moved; moved, with
// nothing approved, when the layer's move now is another.
func (c *Client) ApproveLayer(ctx context.Context, ref wire.LayerRef, shown wire.LayerMoved) (wire.LayerOffer, error) {
	var resp wire.LayerOfferResponse
	err := c.layerCall(ctx, wire.LayerOpApprove, wire.LayerApproveRequest{LayerRef: ref, URL: shown.URL, Commit: shown.Commit, Version: shown.Version}, &resp)
	return resp.Offer, err
}

// LayerFiles reads version number of a layer (layers/version) and fetches
// its files, each checked against the size and SHA-256 the version names.
func (c *Client) LayerFiles(ctx context.Context, ref wire.LayerRef, number int64) ([]LayerContent, wire.LayerVersion, error) {
	var resp wire.LayerVersionResponse
	if err := c.layerCall(ctx, wire.LayerOpVersion, wire.LayerVersionRequest{LayerRef: ref, Number: number}, &resp); err != nil {
		return nil, wire.LayerVersion{}, err
	}
	return c.fetchLayer(ctx, resp.Version)
}

// fetchLayer GETs each file of v over its link and checks its bytes; the
// version it answers carries no links.
func (c *Client) fetchLayer(ctx context.Context, v wire.LayerVersion) ([]LayerContent, wire.LayerVersion, error) {
	out := make([]LayerContent, len(v.Files))
	for i, f := range v.Files {
		if f.Link == nil {
			return nil, wire.LayerVersion{}, fmt.Errorf("%s: billet answered no link", f.Path)
		}
		data, err := overLink(ctx, c.http, http.MethodGet, *f.Link, nil, min(f.Size, wire.MaxFileBytes))
		if err != nil {
			return nil, wire.LayerVersion{}, fmt.Errorf("download %s: %w", f.Path, err)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); int64(len(data)) != f.Size || got != f.SHA256 {
			return nil, wire.LayerVersion{}, fmt.Errorf("download %s: got %d bytes with SHA-256 %s, but the version names %d bytes with %s", f.Path, len(data), got, f.Size, f.SHA256)
		}
		out[i] = LayerContent{Path: f.Path, Mode: f.Mode, Data: data}
		v.Files[i].Link = nil
	}
	return out, v, nil
}
