package billet

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

func isCode(err error, code string) bool { return errors.Is(err, &wire.Error{Code: code}) }

// The owner publishes versions 1 and 2, offers the layer to someone who
// shares a workspace with them, who follows it and reads each version's
// bytes; a stranger can't be offered it, and once the two share no
// workspace, or the owner stops sharing, the reads are refused.
func TestLayersPublishOfferFollowRead(t *testing.T) {
	ctx := context.Background()
	srv := storetest.NewServer(t)
	c := Machine(srv.URL, unsigned, nil)
	srv.ShareWorkspace("ann", "bob", "team")

	srv.CallAs("ann")
	v1, err := c.PublishLayer(ctx, "base", 0, []LayerContent{{Path: "kempt.toml", Mode: 0o644, Data: []byte("one")}})
	if err != nil || v1.Number != 1 {
		t.Fatalf("publish 1: %+v, %v", v1, err)
	}
	if _, err := c.PublishLayer(ctx, "base", 0, []LayerContent{{Path: "kempt.toml", Data: []byte("stale")}}); !isCode(err, wire.CodeConditionFailed) {
		t.Fatalf("a stale publish: %v, want condition_failed", err)
	}
	v2, err := c.PublishLayer(ctx, "base", 1, []LayerContent{{Path: "kempt.toml", Mode: 0o644, Data: []byte("two")}, {Path: "a/b", Data: []byte("one")}})
	if err != nil || v2.Number != 2 {
		t.Fatalf("publish 2: %+v, %v", v2, err)
	}
	people, err := c.LayerPeople(ctx)
	if err != nil || len(people) != 1 || people[0].Person != "bob" || people[0].Workspace != "team" {
		t.Fatalf("people: %+v, %v", people, err)
	}
	if _, err := c.OfferLayer(ctx, "base", "cy"); !isCode(err, wire.CodeNoSharedWorkspace) {
		t.Fatalf("an offer to a stranger: %v, want no_shared_workspace", err)
	}
	if _, err := c.OfferLayer(ctx, "never", "bob"); !isCode(err, wire.CodeBadRequest) {
		t.Fatalf("an offer of an unpublished layer: %v, want bad_request", err)
	}
	f, err := c.OfferLayer(ctx, "base", "bob")
	if err != nil || f.State != wire.LayerOffered || f.Version != 2 || f.Workspace != "team" {
		t.Fatalf("offer: %+v, %v", f, err)
	}

	srv.CallAs("bob")
	ref := wire.LayerRef{Owner: "ann", Name: "base"}
	offers, err := c.LayerOffers(ctx)
	if err != nil || len(offers) != 1 || offers[0].Layer != "base" || offers[0].State != wire.LayerOffered {
		t.Fatalf("offers: %+v, %v", offers, err)
	}
	if _, err := c.LatestLayer(ctx, ref); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("latest before following: %v, want not_shared", err)
	}
	if o, err := c.FollowLayer(ctx, ref, 0); err != nil || o.State != wire.LayerFollowing {
		t.Fatalf("follow: %+v, %v", o, err)
	}
	latest, err := c.LatestLayer(ctx, ref)
	if err != nil || latest.Number != 2 {
		t.Fatalf("latest: %+v, %v", latest, err)
	}
	files, v, err := c.LayerFiles(ctx, ref, 1)
	if err != nil || v.Number != 1 || len(files) != 1 || string(files[0].Data) != "one" || files[0].Mode != 0o644 {
		t.Fatalf("version 1: %+v %+v, %v", files, v, err)
	}
	files, _, err = c.LayerFiles(ctx, ref, 2)
	if err != nil || len(files) != 2 || string(files[0].Data) != "two" || string(files[1].Data) != "one" {
		t.Fatalf("version 2: %+v, %v", files, err)
	}

	srv.CallAs("ann")
	mine, err := c.MyLayers(ctx)
	if err != nil || len(mine) != 1 || len(mine[0].People) != 1 || mine[0].People[0].State != wire.LayerFollowing || mine[0].People[0].Version != 2 {
		t.Fatalf("mine: %+v, %v", mine, err)
	}
	if err := c.StopSharingLayer(ctx, "base", "bob"); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("bob")
	if _, err := c.LatestLayer(ctx, ref); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("latest after stop: %v, want not_shared", err)
	}

	srv.CallAs("ann")
	if _, err := c.OfferLayer(ctx, "base", "bob"); err != nil {
		t.Fatal(err)
	}
	srv.ShareWorkspace("ann", "bob", "")
	srv.CallAs("bob")
	if _, err := c.LatestLayer(ctx, ref); !isCode(err, wire.CodeNoSharedWorkspace) {
		t.Fatalf("latest after the workspace: %v, want no_shared_workspace", err)
	}
	srv.ShareWorkspace("ann", "bob", "team")
	if _, err := c.LatestLayer(ctx, ref); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("latest after rejoining: %v, want not_shared", err)
	}
}

// A copy reads its offered version only, then leaving drops it from the
// reader's offers.
func TestLayerCopyAndLeave(t *testing.T) {
	ctx := context.Background()
	srv := storetest.NewServer(t)
	c := Machine(srv.URL, unsigned, nil)
	srv.ShareWorkspace("ann", "bob", "team")
	srv.CallAs("ann")
	for i, body := range []string{"one", "two"} {
		if _, err := c.PublishLayer(ctx, "base", int64(i), []LayerContent{{Path: "f", Data: []byte(body)}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.OfferLayer(ctx, "base", "bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PublishLayer(ctx, "base", 2, []LayerContent{{Path: "f", Data: []byte("three")}}); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("bob")
	ref := wire.LayerRef{Owner: "ann", Name: "base"}
	files, v, err := c.CopyLayer(ctx, ref)
	if err != nil || v.Number != 2 || string(files[0].Data) != "two" {
		t.Fatalf("copy: %+v %+v, %v", files, v, err)
	}
	if _, _, err := c.LayerFiles(ctx, ref, 3); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("a copy reads version 3: %v, want not_shared", err)
	}
	if err := c.LeaveLayer(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if offers, err := c.LayerOffers(ctx); err != nil || len(offers) != 0 {
		t.Fatalf("offers after leaving: %+v, %v", offers, err)
	}
}

// moveFixture: ann publishes base at versions 1 to 4, bob follows it and
// cy holds an offer of it; all three share the workspace team.
func moveFixture(t *testing.T) (*storetest.Server, *Client) {
	t.Helper()
	ctx := context.Background()
	srv := storetest.NewServer(t)
	c := Machine(srv.URL, unsigned, nil)
	srv.ShareWorkspace("ann", "bob", "team")
	srv.ShareWorkspace("ann", "cy", "team")
	srv.CallAs("ann")
	for i := range 4 {
		if _, err := c.PublishLayer(ctx, "base", int64(i), []LayerContent{{Path: "f", Data: []byte{byte('1' + i)}}}); err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			if _, err := c.OfferLayer(ctx, "base", "bob"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := c.OfferLayer(ctx, "base", "cy"); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("bob")
	if _, err := c.FollowLayer(ctx, wire.LayerRef{Owner: "ann", Name: "base"}, 0); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("ann")
	return srv, c
}

var toGit = &wire.LayerMoveTo{URL: "https://github.com/ann/base", Commit: strings.Repeat("a", 40)}

// shown is toGit's move at version 4, as a follower's card shows it.
var shown = wire.LayerMoved{URL: toGit.URL, Commit: toGit.Commit, Version: 4}

// A move names the latest version: a stale one is refused and moves
// nothing; one at the latest records where followers get the layer now.
func TestAMoveAtTheLatestVersionRecordsWhereTheLayerWent(t *testing.T) {
	ctx := context.Background()
	_, c := moveFixture(t)
	if _, err := c.MoveLayer(ctx, "base", 3, toGit); !isCode(err, wire.CodeConditionFailed) {
		t.Fatalf("a stale move: %v, want condition_failed", err)
	}
	mine, _ := c.MyLayers(ctx)
	if mine[0].Layer.Moved != nil {
		t.Fatalf("a stale move moved it: %+v", mine[0].Layer.Moved)
	}
	l, err := c.MoveLayer(ctx, "base", 4, toGit)
	if err != nil || l.Moved == nil || l.Moved.URL != toGit.URL || l.Moved.Commit != toGit.Commit || l.Moved.Version != 4 || l.Moved.At.IsZero() {
		t.Fatalf("move: %+v, %v", l, err)
	}
	if _, err := c.MoveLayer(ctx, "base", 4, toGit); err != nil {
		t.Fatalf("the same move again: %v", err)
	}
	if _, err := c.MoveLayer(ctx, "base", 4, &wire.LayerMoveTo{URL: "https://github.com/ann/other", Commit: toGit.Commit}); !isCode(err, wire.CodeMoved) {
		t.Fatalf("a move elsewhere while moved: %v, want moved", err)
	}
	if _, err := c.MoveLayer(ctx, "base", 4, &wire.LayerMoveTo{URL: "file:///x", Commit: "nope"}); !isCode(err, wire.CodeBadRequest) {
		t.Fatalf("a move to a bad place: %v, want bad_request", err)
	}
	if mine, _ := c.MyLayers(ctx); mine[0].Layer.Moved == nil || mine[0].Layer.Moved.Version != 4 {
		t.Fatalf("mine after the move: %+v", mine[0].Layer)
	}
}

// Once moved, the layer takes no version and no offer, and a follower who
// hasn't approved still reads the moved version, learning of the move from
// latest and offers.
func TestAMovedLayerTakesNothingNewAndFollowersStillRead(t *testing.T) {
	ctx := context.Background()
	srv, c := moveFixture(t)
	if _, err := c.MoveLayer(ctx, "base", 4, toGit); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PublishLayer(ctx, "base", 4, []LayerContent{{Path: "f", Data: []byte("5")}}); !isCode(err, wire.CodeMoved) {
		t.Fatalf("publish after the move: %v, want moved", err)
	}
	srv.ShareWorkspace("ann", "dee", "team")
	if _, err := c.OfferLayer(ctx, "base", "dee"); !isCode(err, wire.CodeMoved) {
		t.Fatalf("offer after the move: %v, want moved", err)
	}
	if err := wire.LayerRefusal(wire.CodeMoved); err.Message == "" {
		t.Fatal("moved has no message")
	}
	srv.CallAs("bob")
	ref := wire.LayerRef{Owner: "ann", Name: "base"}
	latest, err := c.LatestLayer(ctx, ref)
	if err != nil || latest.Number != 4 || latest.Moved == nil || latest.Moved.URL != toGit.URL {
		t.Fatalf("latest: %+v, %v", latest, err)
	}
	files, v, err := c.LayerFiles(ctx, ref, 4)
	if err != nil || v.Number != 4 || string(files[0].Data) != "4" {
		t.Fatalf("version 4: %+v %+v, %v", files, v, err)
	}
	offers, err := c.LayerOffers(ctx)
	if err != nil || len(offers) != 1 || offers[0].Moved == nil || offers[0].Moved.Commit != toGit.Commit {
		t.Fatalf("offers: %+v, %v", offers, err)
	}
}

// Approve turns a following record into approved, listed so on the
// owner's side; it is refused on an offer, a copy and an unmoved layer.
// An approved follower reads nothing more, and a move back clears the move
// and makes them following again.
func TestApproveAndAMoveBack(t *testing.T) {
	ctx := context.Background()
	srv, c := moveFixture(t)
	ref := wire.LayerRef{Owner: "ann", Name: "base"}
	srv.CallAs("bob")
	if _, err := c.ApproveLayer(ctx, ref, shown); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("approve an unmoved layer: %v, want not_shared", err)
	}
	srv.CallAs("ann")
	if _, err := c.MoveLayer(ctx, "base", 4, toGit); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("cy")
	if _, err := c.ApproveLayer(ctx, ref, shown); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("approve an offer: %v, want not_shared", err)
	}
	srv.CallAs("bob")
	o, err := c.ApproveLayer(ctx, ref, shown)
	if err != nil || o.State != wire.LayerApproved || o.Moved == nil {
		t.Fatalf("approve: %+v, %v", o, err)
	}
	if _, err := c.LatestLayer(ctx, ref); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("latest once approved: %v, want not_shared", err)
	}
	srv.CallAs("ann")
	mine, _ := c.MyLayers(ctx)
	states := map[string]string{}
	for _, p := range mine[0].People {
		states[p.Login] = p.State
	}
	if states["bob"] != wire.LayerApproved || states["cy"] != wire.LayerOffered {
		t.Fatalf("mine's people: %+v", mine[0].People)
	}
	l, err := c.MoveLayer(ctx, "base", 4, nil)
	if err != nil || l.Moved != nil {
		t.Fatalf("move back: %+v, %v", l, err)
	}
	mine, _ = c.MyLayers(ctx)
	if mine[0].Layer.Moved != nil {
		t.Fatalf("still moved: %+v", mine[0].Layer)
	}
	for _, p := range mine[0].People {
		if p.Login == "bob" && p.State != wire.LayerFollowing {
			t.Fatalf("bob after the move back: %+v", p)
		}
	}
	if _, err := c.PublishLayer(ctx, "base", 4, []LayerContent{{Path: "f", Data: []byte("5")}}); err != nil {
		t.Fatalf("publish after the move back: %v", err)
	}
	srv.CallAs("bob")
	if latest, err := c.LatestLayer(ctx, ref); err != nil || latest.Number != 5 || latest.Moved != nil {
		t.Fatalf("latest after the move back: %+v, %v", latest, err)
	}
}

// A copy can't approve a moved layer.
func TestACopyCantApprove(t *testing.T) {
	ctx := context.Background()
	srv, c := moveFixture(t)
	ref := wire.LayerRef{Owner: "ann", Name: "base"}
	srv.CallAs("cy")
	if _, _, err := c.CopyLayer(ctx, ref); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("ann")
	if _, err := c.MoveLayer(ctx, "base", 4, toGit); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("cy")
	if _, err := c.ApproveLayer(ctx, ref, shown); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("approve a copy: %v, want not_shared", err)
	}
}

// swapping is a network that answers each file with other bytes, as many.
type swapping struct{}

func (swapping) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil || r.Method != http.MethodGet {
		return resp, err
	}
	b, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(strings.NewReader(strings.Repeat("x", len(b))))
	return resp, err
}

// Approve names the move the follower was shown: one billet doesn't hold
// now (another place, commit or version, or moved back and elsewhere) is
// refused moved, and nothing is approved. To follow names the version shown
// too, and files that aren't that version's own are refused: what a person
// takes into their setup is what they looked at.
func TestApproveTakesOnlyTheMoveShown(t *testing.T) {
	ctx := context.Background()
	srv, c := moveFixture(t)
	ref := wire.LayerRef{Owner: "ann", Name: "base"}
	srv.CallAs("cy") // offered it at version 4
	if _, err := c.FollowLayer(ctx, ref, 3); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("follow at a version it isn't offered at now: %v, want not shared", err)
	}
	if o, err := c.FollowLayer(ctx, ref, 4); err != nil || o.State != wire.LayerFollowing {
		t.Fatalf("follow at the version shown: %+v, %v", o, err)
	}
	if files, _, err := c.LayerFiles(ctx, ref, 4); err != nil || string(files[0].Data) != "4" {
		t.Fatalf("version 4's files: %+v, %v", files, err)
	}
	if files, _, err := Machine(srv.URL, unsigned, &http.Client{Transport: swapping{}}).LayerFiles(ctx, ref, 4); err == nil {
		t.Fatalf("took %+v, which isn't what version 4 names", files)
	}
	srv.CallAs("ann")
	if _, err := c.MoveLayer(ctx, "base", 4, toGit); err != nil {
		t.Fatal(err)
	}
	srv.CallAs("bob")
	for _, other := range []wire.LayerMoved{
		{URL: "https://github.com/ann/other", Commit: shown.Commit, Version: 4},
		{URL: shown.URL, Commit: strings.Repeat("b", 40), Version: 4},
		{URL: shown.URL, Commit: shown.Commit, Version: 3},
		{},
	} {
		if _, err := c.ApproveLayer(ctx, ref, other); !isCode(err, wire.CodeMoved) {
			t.Fatalf("approve %+v: %v, want moved", other, err)
		}
	}
	srv.CallAs("ann")
	mine, _ := c.MyLayers(ctx)
	for _, p := range mine[0].People {
		if p.Login == "bob" && p.State != wire.LayerFollowing {
			t.Fatalf("bob after approving moves not shown: %+v", p)
		}
	}
	srv.CallAs("bob")
	if o, err := c.ApproveLayer(ctx, ref, shown); err != nil || o.State != wire.LayerApproved {
		t.Fatalf("approve the move shown: %+v, %v", o, err)
	}
}

// The owner reads their own layer's latest and any version, as billet
// lets them: a move writes the version read back from there.
func TestTheOwnerReadsTheirOwnLayer(t *testing.T) {
	ctx := context.Background()
	_, c := moveFixture(t)
	ref := wire.LayerRef{Owner: "ann", Name: "base"}
	if latest, err := c.LatestLayer(ctx, ref); err != nil || latest.Number != 4 {
		t.Fatalf("the owner's latest: %+v, %v", latest, err)
	}
	files, v, err := c.LayerFiles(ctx, ref, 2)
	if err != nil || v.Number != 2 || string(files[0].Data) != "2" {
		t.Fatalf("the owner's version 2: %+v %+v, %v", files, v, err)
	}
	if _, _, err := c.LayerFiles(ctx, ref, 9); !isCode(err, wire.CodeNotFound) {
		t.Fatalf("a version that isn't there: %v, want not_found", err)
	}
}

// A follow at the version the reader was shown is refused not_shared, with
// nothing written, when the offer is at another version now (the owner
// published and offered a later one); version 0 checks nothing.
func TestFollowAtTheVersionShown(t *testing.T) {
	ctx := context.Background()
	srv := storetest.NewServer(t)
	c := Machine(srv.URL, unsigned, nil)
	srv.ShareWorkspace("ann", "bob", "team")
	srv.CallAs("ann")
	for n := int64(0); n < 2; n++ {
		if _, err := c.PublishLayer(ctx, "base", n, []LayerContent{{Path: "kempt.toml", Data: []byte{byte('a' + n)}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.OfferLayer(ctx, "base", "bob"); err != nil {
		t.Fatal(err)
	}
	ref := wire.LayerRef{Owner: "ann", Name: "base"}
	srv.CallAs("bob")
	if _, err := c.FollowLayer(ctx, ref, 1); !isCode(err, wire.CodeNotShared) {
		t.Fatalf("follow at version 1 of an offer of 2: %v, want not_shared", err)
	}
	offers, err := c.LayerOffers(ctx)
	if err != nil || len(offers) != 1 || offers[0].State != wire.LayerOffered {
		t.Fatalf("offers after the refused follow: %+v, %v", offers, err)
	}
	if o, err := c.FollowLayer(ctx, ref, 2); err != nil || o.State != wire.LayerFollowing {
		t.Fatalf("follow at the version shown: %+v, %v", o, err)
	}
}
