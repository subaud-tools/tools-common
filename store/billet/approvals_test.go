package billet

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"testing"

	"net/http"
	"net/http/httptest"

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

// The person picks the billet to approve; a key document naming another
// address (a billet claiming another's identity) is refused, and the
// approval keeps the address the person picked, in canonical form.
func TestApproveKeepsTheAddressThePersonPicked(t *testing.T) {
	ctx := context.Background()
	srv := storetest.NewServer(t)
	srv.NewCollection(storetest.CollectionOwner, wire.Kempt)
	st := openCollectionOn(t, srv.URL)
	impostor := otherBillet(t, "https://home.example.com")
	if _, err := st.Approve(ctx, "https://work.example.com", "sub-alice", impostor); !errors.Is(err, &wire.Error{Code: wire.CodeBadRequest}) {
		t.Fatalf("a key document naming another billet: %v, want bad_request", err)
	}
	if list, err := st.Approvals(ctx); err != nil || len(list) != 0 {
		t.Fatalf("Approvals after the impostor = %+v, %v", list, err)
	}
	work := otherBillet(t, "https://work.example.com")
	list, err := st.Approve(ctx, "Work.Example.com/", "sub-alice", work)
	if err != nil || len(list) != 1 || list[0].Billet != "work.example.com" {
		t.Fatalf("Approve with the picked address in another form = %+v, %v", list, err)
	}
	if list, err := st.Withdraw(ctx, "https://work.example.com"); err != nil || len(list) != 0 {
		t.Fatalf("Withdraw in another form = %+v, %v", list, err)
	}
}

// The key is read from the billet picked and nowhere else: a redirect,
// even to a place serving a good document, is refused, and so are an
// origin that is plain http and not this computer, and a document that names
// another billet.
func TestKeyFollowsNoRedirect(t *testing.T) {
	var hop *httptest.Server
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(otherBillet(t, hop.URL)) // a key of its own, in the picked billet's name
	}))
	defer elsewhere.Close()
	hop = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+wire.KeyPath, http.StatusFound)
	}))
	defer hop.Close()
	if got, err := Machine(hop.URL, unsigned, nil).Key(context.Background()); err == nil {
		t.Fatalf("Key = %+v through a redirect", got)
	}
	if got, err := Machine("http://billet.example.com", unsigned, nil).Key(context.Background()); err == nil {
		t.Fatalf("Key = %+v over plain http", got)
	}
	liar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(otherBillet(t, "https://home.example.com"))
	}))
	defer liar.Close()
	if got, err := Machine(liar.URL, unsigned, nil).Key(context.Background()); err == nil {
		t.Fatalf("Key = %+v from a billet naming another", got)
	}
}
