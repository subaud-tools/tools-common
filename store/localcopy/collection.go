package localcopy

import (
	"context"
	"errors"

	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Dial is a client to the billet deployment at address, for a collection's
// copy that follows its collection there: signed in to it as the
// collection's owner, or as a workspace machine of theirs.
type Dial func(ctx context.Context, address string) (*billet.Client, error)

// OpenCollection opens a copy, in the database at path, of login's
// collection of tool's records on billet, through remote (a
// billet.OpenCollection store), as Open opens a workspace's. When a write
// is refused because the collection moved to another deployment
// (wire.CodeMoved), the copy follows it there: it records the new address,
// sends its calls through dial's client for it, and its follower goes on
// from its cursor there, as the handoff kept every sequence. A waiting
// change refused that way is sent again to the new authority, in order with
// the rest. A copy that followed its collection to another address before
// opens there. A move refusal never drops a waiting change: a move to an
// address dial can't reach leaves the changes waiting, tried again after
// the backoff until it can; a move back to the device (wire.Local) leaves
// them waiting until the tool opens the collection on the device itself
// (store/local's OpenCollection) and takes them over (kempt's work, PLAN3).
func OpenCollection(ctx context.Context, path string, tool wire.Tool, login string, remote *billet.Store, dial Dial, opts Options) (*Store, error) {
	f := local.Follow{Address: remote.Name(), Workspace: wire.PersonScope(login)}
	db, err := local.Open(ctx, path, tool, opts.Local)
	if err != nil {
		return nil, err
	}
	held, ok, err := db.Follow(ctx)
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if ok && held.Workspace == f.Workspace && held.Address != f.Address {
		c, err := dial(ctx, held.Address)
		if err != nil {
			return nil, err
		}
		remote.Repoint(c)
		f.Address = held.Address
	}
	return open(ctx, path, tool, remote, f, dial, opts)
}

// following is where the copy follows now.
func (s *Store) following() local.Follow {
	s.state.Lock()
	defer s.state.Unlock()
	return s.follow
}

// followMove follows a collection's copy to where err, a moved refusal, names
// the collection is now, and says whether it did: the follow record first,
// so a copy stopped in between opens there, then the calls. A workspace's
// copy, a refusal of another kind, one naming the place the copy follows
// (billet's store reads the number again itself) or an address dial can't
// reach is left as it is.
func (s *Store) followMove(ctx context.Context, err error) bool {
	var we *wire.Error
	if s.dial == nil || !errors.As(err, &we) || we.Code != wire.CodeMoved {
		return false
	}
	f := s.following()
	if we.Where == "" || we.Where == f.Address {
		return false
	}
	c, err := s.dial(ctx, we.Where)
	if err != nil {
		s.logf("follow the collection from %s to %s: %v", f.Address, we.Where, err)
		return false
	}
	s.mu.RLock()
	held, _, err := s.cur.Follow(ctx)
	if err == nil {
		held.Address = we.Where
		err = s.cur.SetFollow(ctx, held)
	}
	s.mu.RUnlock()
	if err != nil {
		s.logf("record the collection's move from %s to %s: %v", f.Address, we.Where, err)
		return false
	}
	s.state.Lock()
	s.follow.Address = we.Where
	s.state.Unlock()
	s.remote.Repoint(c)
	s.logf("the collection moved from %s to %s: following it there", f.Address, we.Where)
	return true
}
