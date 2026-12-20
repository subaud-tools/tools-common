package storetest

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/subaud-tools/tools-common/store/wire"
)

// The server answers the layer API (wire.LayerOp) as billet does, kept in
// memory: the caller is the person CallAs names (their login is their
// subject here), and who shares a workspace with whom is what
// ShareWorkspace set, per pair of people. A layer's blobs move over links
// as a file's do.

// layer is one published layer: its versions in order and its followers
// by subject.
type layer struct {
	owner, name string
	versions    []wire.LayerVersion
	followers   map[string]*wire.LayerFollower
	moved       *wire.LayerMoved
}

type layerID struct{ owner, name string }

// blobRef is where a layer's blob is kept among the uploads.
func blobRef(id layerID, sha string) fileRef {
	return fileRef{scope: scope{workspace: "~" + id.owner + ".layer." + id.name, tool: wire.Kempt}, path: "blobs/" + sha}
}

// pair is two people, in order.
func pair(a, b string) [2]string {
	if b < a {
		a, b = b, a
	}
	return [2]string{a, b}
}

// ShareWorkspace records that a and b share the workspace ws; "" records
// that they share none.
func (s *Server) ShareWorkspace(a, b, ws string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ws == "" {
		delete(s.shared, pair(a, b))
		return
	}
	s.shared[pair(a, b)] = ws
}

func (s *Server) serveLayers(w http.ResponseWriter, r *http.Request) {
	if s.cutOff(w) {
		return
	}
	if r.Header.Get("X-Billet") != "1" {
		answer(w, http.StatusForbidden, map[string]string{"error": "missing X-Billet header"})
		return
	}
	if r.Method != http.MethodPost {
		answer(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	op := wire.LayerOp(strings.TrimPrefix(r.URL.Path, wire.LayersPrefix))
	if !slices.Contains(op.Values(), string(op)) {
		answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "no such layer op"})
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		answerError(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	me := s.as
	if me == "" {
		answer(w, http.StatusUnauthorized, map[string]string{"error": "sign in again"})
		return
	}
	resp, err := s.layerOp(me, op, body)
	if err != nil {
		answerError(w, err)
		return
	}
	answer(w, http.StatusOK, resp)
}

func decodeLayer(body []byte, v any) error {
	if err := json.Unmarshal(body, v); err != nil {
		return &wire.Error{Code: wire.CodeBadRequest, Message: err.Error()}
	}
	return nil
}

// layerOp answers one layer op for me, under s.mu.
func (s *Server) layerOp(me string, op wire.LayerOp, body []byte) (any, error) {
	switch op {
	case wire.LayerOpMine:
		out := wire.LayersMineResponse{Layers: []wire.LayerListing{}}
		for _, id := range s.layerIDs(func(id layerID) bool { return id.owner == me }) {
			l := s.layers[id]
			for p := range l.followers {
				if s.shared[pair(me, p)] == "" {
					delete(l.followers, p)
				}
			}
			people := []wire.LayerFollower{}
			for _, p := range slices.Sorted(maps.Keys(l.followers)) {
				f := *l.followers[p]
				f.Workspace = s.shared[pair(me, p)]
				people = append(people, f)
			}
			out.Layers = append(out.Layers, wire.LayerListing{Layer: l.header(), People: people})
		}
		return out, nil
	case wire.LayerOpPut:
		var req wire.LayerPutRequest
		if err := decodeLayer(body, &req); err != nil {
			return nil, err
		}
		if err := checkLayer(req.Name, req.Files); err != nil {
			return nil, err
		}
		out := wire.LayerPutResponse{Uploads: []wire.LayerUpload{}}
		done := map[string]bool{}
		for _, f := range req.Files {
			ref := blobRef(layerID{me, req.Name}, f.SHA256)
			if _, ok := s.uploaded[ref]; ok || done[f.SHA256] {
				continue
			}
			done[f.SHA256] = true
			sum, _ := hex.DecodeString(f.SHA256)
			link := s.linkLocked(fileLink{file: ref, upload: true, size: f.Size, sha: f.SHA256})
			link.Header = map[string]string{checksumHeader: base64.StdEncoding.EncodeToString(sum)}
			out.Uploads = append(out.Uploads, wire.LayerUpload{SHA256: f.SHA256, Link: link})
		}
		return out, nil
	case wire.LayerOpPublish:
		var req wire.LayerPublishRequest
		if err := decodeLayer(body, &req); err != nil {
			return nil, err
		}
		if err := checkLayer(req.Name, req.Files); err != nil {
			return nil, err
		}
		id := layerID{me, req.Name}
		for _, f := range req.Files {
			if b, ok := s.uploaded[blobRef(id, f.SHA256)]; !ok || int64(len(b.data)) != f.Size {
				return nil, &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("%s: no upload of %d bytes with SHA-256 %s", f.Path, f.Size, f.SHA256)}
			}
		}
		l := s.layers[id]
		if l == nil {
			l = &layer{owner: me, name: req.Name, followers: map[string]*wire.LayerFollower{}}
		}
		if l.moved != nil {
			return nil, wire.LayerRefusal(wire.CodeMoved)
		}
		if int64(len(l.versions)) != req.Latest {
			return nil, &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("the layer's latest version is %d, not %d", len(l.versions), req.Latest)}
		}
		v := wire.LayerVersion{Number: req.Latest + 1, Published: Clock(s.t).Now().UTC(), Files: req.Files}
		l.versions = append(l.versions, v)
		s.layers[id] = l
		return wire.LayerPublishResponse{Layer: l.header(), Version: v}, nil
	case wire.LayerOpPeople:
		out := wire.LayerPeopleResponse{People: []wire.LayerPerson{}}
		pairs := slices.SortedFunc(maps.Keys(s.shared), func(a, b [2]string) int { return strings.Compare(a[0]+"/"+a[1], b[0]+"/"+b[1]) })
		for _, p := range pairs {
			if p[0] == me || p[1] == me {
				other := p[0]
				if other == me {
					other = p[1]
				}
				out.People = append(out.People, wire.LayerPerson{Person: other, Login: other, Workspace: s.shared[p]})
			}
		}
		return out, nil
	case wire.LayerOpOffer:
		var req wire.LayerOfferRequest
		if err := decodeLayer(body, &req); err != nil {
			return nil, err
		}
		l, err := s.published(layerID{me, req.Name})
		if err != nil {
			return nil, err
		}
		if l.moved != nil {
			return nil, wire.LayerRefusal(wire.CodeMoved)
		}
		if req.Person == "" || req.Person == me {
			return nil, &wire.Error{Code: wire.CodeBadRequest, Message: "offer a layer to someone else"}
		}
		ws := s.shared[pair(me, req.Person)]
		if ws == "" {
			return nil, wire.LayerRefusal(wire.CodeNoSharedWorkspace)
		}
		f := l.followers[req.Person]
		if f == nil {
			f = &wire.LayerFollower{Person: req.Person, Login: req.Person, State: wire.LayerOffered, Version: int64(len(l.versions))}
			l.followers[req.Person] = f
		}
		out := *f
		out.Workspace = ws
		return wire.LayerFollowerResponse{Follower: out}, nil
	case wire.LayerOpStop:
		var req wire.LayerStopRequest
		if err := decodeLayer(body, &req); err != nil {
			return nil, err
		}
		if l := s.layers[layerID{me, req.Name}]; l != nil {
			delete(l.followers, req.Person)
		}
		return wire.LayerStopResponse{}, nil
	case wire.LayerOpOffers:
		out := wire.LayerOffersResponse{Offers: []wire.LayerOffer{}}
		for _, id := range s.layerIDs(func(id layerID) bool { return s.layers[id].followers[me] != nil }) {
			out.Offers = append(out.Offers, s.layers[id].offer(me))
		}
		return out, nil
	case wire.LayerOpMove:
		var req wire.LayerMoveRequest
		if err := decodeLayer(body, &req); err != nil {
			return nil, err
		}
		if req.To != nil {
			if err := wire.CheckLayerMoveTo(*req.To); err != nil {
				return nil, err
			}
		}
		l, err := s.published(layerID{me, req.Name})
		if err != nil {
			return nil, err
		}
		if int64(len(l.versions)) != req.Latest {
			return nil, &wire.Error{Code: wire.CodeConditionFailed, Message: fmt.Sprintf("the layer's latest version is %d, not %d", len(l.versions), req.Latest)}
		}
		switch {
		case req.To == nil:
			l.moved = nil
			for _, f := range l.followers {
				if f.State == wire.LayerApproved {
					f.State = wire.LayerFollowing
				}
			}
		case l.moved == nil:
			l.moved = &wire.LayerMoved{URL: req.To.URL, Commit: req.To.Commit, Version: req.Latest, At: Clock(s.t).Now().UTC()}
		case l.moved.URL != req.To.URL || l.moved.Commit != req.To.Commit:
			return nil, wire.LayerRefusal(wire.CodeMoved)
		}
		return wire.LayerMoveResponse{Layer: l.header()}, nil
	}
	var ref wire.LayerVersionRequest
	if err := decodeLayer(body, &ref); err != nil {
		return nil, err
	}
	id := layerID{ref.Owner, ref.Name}
	if op == wire.LayerOpLeave {
		if l := s.layers[id]; l != nil {
			delete(l.followers, me)
		}
		return wire.LayerLeaveResponse{}, nil
	}
	if id.owner == me && (op == wire.LayerOpLatest || op == wire.LayerOpVersion) {
		return s.ownersRead(op, id, ref.Number)
	}
	l, f, err := s.reader(me, id)
	if err != nil {
		return nil, err
	}
	switch op {
	case wire.LayerOpFollow:
		switch f.State {
		case wire.LayerCopied:
			return nil, &wire.Error{Code: wire.CodeBadRequest, Message: "you took a copy of this layer"}
		case wire.LayerApproved:
			return nil, wire.LayerRefusal(wire.CodeNotShared)
		}
		var want wire.LayerFollowRequest
		if err := decodeLayer(body, &want); err != nil {
			return nil, err
		}
		if f.State == wire.LayerOffered && want.Version != 0 && want.Version != f.Version {
			return nil, &wire.Error{Code: wire.CodeNotShared, Message: fmt.Sprintf("this layer is offered to you at version %d now, not %d: look again", f.Version, want.Version)}
		}
		f.State = wire.LayerFollowing
		return wire.LayerOfferResponse{Offer: l.offer(me)}, nil
	case wire.LayerOpApprove:
		if l.moved == nil || (f.State != wire.LayerFollowing && f.State != wire.LayerApproved) {
			return nil, wire.LayerRefusal(wire.CodeNotShared)
		}
		var want wire.LayerApproveRequest
		if err := decodeLayer(body, &want); err != nil {
			return nil, err
		}
		if want.URL != l.moved.URL || want.Commit != l.moved.Commit || want.Version != l.moved.Version {
			return nil, wire.LayerRefusal(wire.CodeMoved)
		}
		f.State = wire.LayerApproved
		return wire.LayerOfferResponse{Offer: l.offer(me)}, nil
	case wire.LayerOpCopy:
		switch f.State {
		case wire.LayerFollowing:
			return nil, &wire.Error{Code: wire.CodeBadRequest, Message: "you follow this layer"}
		case wire.LayerApproved:
			return nil, wire.LayerRefusal(wire.CodeNotShared)
		}
		f.State = wire.LayerCopied
		return wire.LayerVersionResponse{Version: s.withLinks(id, l.versions[f.Version-1])}, nil
	case wire.LayerOpLatest:
		if f.State != wire.LayerFollowing {
			return nil, wire.LayerRefusal(wire.CodeNotShared)
		}
		v := l.versions[len(l.versions)-1]
		return wire.LayerLatestResponse{Number: v.Number, Published: v.Published, Moved: l.movedCopy()}, nil
	case wire.LayerOpVersion:
		n := ref.Number
		switch {
		case f.State != wire.LayerFollowing && n != f.Version:
			return nil, wire.LayerRefusal(wire.CodeNotShared)
		case n < 1 || n > int64(len(l.versions)):
			return nil, &wire.Error{Code: wire.CodeNotFound, Message: fmt.Sprintf("no version %d", n)}
		}
		if f.State == wire.LayerFollowing {
			f.Version = max(f.Version, n)
		}
		return wire.LayerVersionResponse{Version: s.withLinks(id, l.versions[n-1])}, nil
	}
	return nil, &wire.Error{Code: wire.CodeNotFound, Message: "no such layer op"}
}

// ownersRead answers the owner's own latest or version of their layer, as
// billet does: no follower record needed.
func (s *Server) ownersRead(op wire.LayerOp, id layerID, n int64) (any, error) {
	l, err := s.published(id)
	if err != nil {
		return nil, err
	}
	if op == wire.LayerOpLatest {
		v := l.versions[len(l.versions)-1]
		return wire.LayerLatestResponse{Number: v.Number, Published: v.Published, Moved: l.movedCopy()}, nil
	}
	if n < 1 || n > int64(len(l.versions)) {
		return nil, &wire.Error{Code: wire.CodeNotFound, Message: fmt.Sprintf("no version %d", n)}
	}
	return wire.LayerVersionResponse{Version: s.withLinks(id, l.versions[n-1])}, nil
}

// reader is the layer and me's follower record on it: not_shared with no
// record, no_shared_workspace (dropping the record) when me no longer
// shares a workspace with its owner.
func (s *Server) reader(me string, id layerID) (*layer, *wire.LayerFollower, error) {
	l := s.layers[id]
	if l == nil || l.followers[me] == nil {
		return nil, nil, wire.LayerRefusal(wire.CodeNotShared)
	}
	if s.shared[pair(me, id.owner)] == "" {
		delete(l.followers, me)
		return nil, nil, wire.LayerRefusal(wire.CodeNoSharedWorkspace)
	}
	return l, l.followers[me], nil
}

// published is the caller's layer, refused when it has no version yet.
func (s *Server) published(id layerID) (*layer, error) {
	if err := wire.CheckLayerName(id.name); err != nil {
		return nil, err
	}
	l := s.layers[id]
	if l == nil || len(l.versions) == 0 {
		return nil, &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("%s isn't published yet: publish it first", id.name)}
	}
	return l, nil
}

func checkLayer(name string, files []wire.LayerFile) error {
	if err := wire.CheckLayerName(name); err != nil {
		return err
	}
	return wire.CheckLayerFiles(files)
}

// withLinks is v with a download link on each file.
func (s *Server) withLinks(id layerID, v wire.LayerVersion) wire.LayerVersion {
	files := make([]wire.LayerFile, len(v.Files))
	for i, f := range v.Files {
		link := s.linkLocked(fileLink{file: blobRef(id, f.SHA256), blob: true})
		f.Link = &link
		files[i] = f
	}
	v.Files = files
	return v
}

func (l *layer) header() wire.PublishedLayer {
	h := wire.PublishedLayer{Owner: l.owner, OwnerLogin: l.owner, Name: l.name, Latest: int64(len(l.versions)), Followers: len(l.followers), Moved: l.movedCopy()}
	if n := len(l.versions); n > 0 {
		h.Published = l.versions[n-1].Published
	}
	return h
}

// movedCopy is a copy of where the layer moved, nil when it hasn't.
func (l *layer) movedCopy() *wire.LayerMoved {
	if l.moved == nil {
		return nil
	}
	m := *l.moved
	return &m
}

// offer is the layer on reader's side.
func (l *layer) offer(reader string) wire.LayerOffer {
	f := l.followers[reader]
	return wire.LayerOffer{Owner: l.owner, OwnerLogin: l.owner, Layer: l.name, Version: f.Version, State: f.State, Moved: l.movedCopy()}
}

// layerIDs is the layers keep picks, in order.
func (s *Server) layerIDs(keep func(layerID) bool) []layerID {
	var out []layerID
	for id := range s.layers {
		if keep(id) {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b layerID) int {
		return strings.Compare(a.owner+"/"+a.name, b.owner+"/"+b.name)
	})
	return out
}
