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
