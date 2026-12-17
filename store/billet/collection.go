package billet

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/subaud-tools/tools-common/store/wire"
)

// OpenCollection is login's collection of tool's records on the deployment
// c calls, in login's person scope (wire.PersonPath): a Store like a
// workspace's, whose writes (Write, PutFile, Send, SendFile) carry the
// collection's handoff number, read from the deployment before the first
// one; a write that names its own number goes out with it. A write refused as moved to another place comes back as the
// *wire.Error naming it (Where); one refused because the collection moved
// on at this same place reads the number again and is sent once more. It
// also answers the handoff's ops (store/handoff.Place). It makes no call.
func OpenCollection(c *Client, login string, tool wire.Tool, opts StoreOptions) (*Store, error) {
	if login == "" {
		return nil, &wire.Error{Code: wire.CodeBadRequest, Message: "a collection names its owner"}
	}
	s, err := Open(c, wire.PersonScope(login), tool, opts)
	if err != nil {
		return nil, err
	}
	s.login = login
	return s, nil
}

type genKey struct{}

// fenced is ctx fenced to the address the store calls now: a call under it
// fails once Repoint moved the store on.
func (s *Store) fenced(ctx context.Context) context.Context {
	if _, ok := ctx.Value(genKey{}).(int64); ok {
		return ctx
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return context.WithValue(ctx, genKey{}, s.gen)
}

// stale is unavailable for a call fenced to an address the store has moved
// on from; the caller holds s.rp or s.mu.
func (s *Store) stale(ctx context.Context) error {
	g, ok := ctx.Value(genKey{}).(int64)
	if !ok {
		return nil
	}
	if g != s.gen {
		return &stateError{status: http.StatusServiceUnavailable, err: &wire.Error{Code: wire.CodeUnavailable, Message: "the collection's calls moved to another address: send it again"}}
	}
	return nil
}

// c is the client calls go through.
func (s *Store) c() *Client { return s.cp.Load() }

// Name is the deployment's address: the collection's authority's name when
// it is kept here.
func (s *Store) Name() string { return s.c().Address() }

// Repoint sends the collection's calls through c from now on, to the
// deployment its authority moved to, and ends the store's feeds, so a
// follower opens them again there. The handoff number is read again
// before the next write.
//
// It waits for the calls in flight to end, and from then on every call,
// upload or feed fenced to the old address (one started before) fails as
// unavailable, to be made again at the new one: none is registered against
// or committed to the old address after Repoint returns.
func (s *Store) Repoint(c *Client) {
	s.rp.Lock()
	s.cp.Store(c)
	s.handoff.Store(0)
	s.mu.Lock() // the feeds' list: one registering now sees the new gen
	s.gen++
	s.mu.Unlock()
	s.rp.Unlock()
	s.mu.Lock()
	feeds := make([]*feed, 0, len(s.feeds))
	for f := range s.feeds {
		feeds = append(feeds, f)
	}
	s.mu.Unlock()
	for _, f := range feeds {
		_ = f.Close()
	}
}

// stamped runs send with the handoff number a collection's write carries:
// given, when the caller named one, sent as it is for the place to refuse;
// otherwise the number the store holds, read first when unknown and once
// more after a moved refusal naming this place (the collection moved on
// here). A workspace's write carries 0.
func (s *Store) stamped(ctx context.Context, given int64, send func(handoff int64) error) error {
	if s.login == "" || given != 0 {
		return send(given) // a number the caller named goes out as it is
	}
	for try := 0; ; try++ {
		n := s.handoff.Load()
		if n == 0 {
			c, err := s.Collection(ctx)
			if err != nil {
				return err
			}
			n = c.Handoff
		}
		err := send(n)
		var we *wire.Error
		if try == 0 && errors.As(err, &we) && we.Code == wire.CodeMoved && we.Where == s.Name() {
			s.handoff.Store(0)
			continue
		}
		return err
	}
}

// collectionOp calls a header op and keeps the handoff number it answers
// while this place is the authority.
func (s *Store) collectionOp(ctx context.Context, op wire.StateOp, req any) (wire.Collection, error) {
	if s.login == "" {
		return wire.Collection{}, &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("%s in %s is not a collection", s.tool, s.workspace)}
	}
	var resp wire.CollectionResponse
	if err := s.call(ctx, op, req, &resp); err != nil {
		return wire.Collection{}, err
	}
	if resp.Collection.Authority == s.Name() {
		s.handoff.Store(resp.Collection.Handoff)
	}
	return resp.Collection, nil
}

// Collection reads the collection's header (collection/get); not_found
// when the deployment holds none.
func (s *Store) Collection(ctx context.Context) (wire.Collection, error) {
	return s.collectionOp(ctx, wire.OpCollectionGet, wire.CollectionGetRequest{})
}

// Begin calls collection/begin.
func (s *Store) Begin(ctx context.Context, r wire.CollectionBeginRequest) (wire.Collection, error) {
	return s.collectionOp(ctx, wire.OpCollectionBegin, r)
}

// Finish calls collection/finish.
func (s *Store) Finish(ctx context.Context, r wire.CollectionFinishRequest) (wire.Collection, error) {
	return s.collectionOp(ctx, wire.OpCollectionFinish, r)
}

// Take calls collection/take.
func (s *Store) Take(ctx context.Context, r wire.CollectionTakeRequest) (wire.Collection, error) {
	return s.collectionOp(ctx, wire.OpCollectionTake, r)
}

// Abort calls collection/abort.
func (s *Store) Abort(ctx context.Context, r wire.CollectionAbortRequest) (wire.Collection, error) {
	return s.collectionOp(ctx, wire.OpCollectionAbort, r)
}

// Digest calls collection/digest.
func (s *Store) Digest(ctx context.Context, r wire.CollectionDigestRequest) (wire.Digest, error) {
	var resp wire.CollectionDigestResponse
	err := s.call(ctx, wire.OpCollectionDigest, r, &resp)
	return resp.Digest, err
}

// Import uploads each printed file's bytes the page's live pointers name (as
// PutFile does, with files/put), then sends the page to collection/import.
func (s *Store) Import(ctx context.Context, r wire.CollectionImportRequest, files map[string][]byte) error {
	// The uploads and the page go to one address: an import a repoint cuts
	// fails as unavailable, to be sent again.
	ctx = s.fenced(ctx)
	for _, it := range r.Items {
		if it.PK != wire.FilePartition || it.Deleted {
			continue
		}
		data, ok := files[it.SK]
		if !ok {
			return &wire.Error{Code: wire.CodeBadRequest, Message: "no bytes for " + it.SK}
		}
		if _, err := s.upload(ctx, it.SK, data); err != nil {
			return err
		}
	}
	var resp wire.CollectionImportResponse
	return s.call(ctx, wire.OpCollectionImport, r, &resp)
}
