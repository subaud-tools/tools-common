package billet

import (
	"context"
	"errors"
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
	if o, err := c.FollowLayer(ctx, ref); err != nil || o.State != wire.LayerFollowing {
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
