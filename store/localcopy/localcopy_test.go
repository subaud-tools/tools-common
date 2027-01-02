package localcopy_test

import (
	"context"
	"encoding/json"

	"net/http"

	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/localcopy"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// delay is billet's round trip over the internet, as the copy's tests see
// it.
const delay = 50 * time.Millisecond

func unsigned(context.Context, *http.Request, string) error { return nil }

// fast retries quickly, so a test that cuts billet off doesn't wait a
// second for each try.
var fast = billet.StoreOptions{MinBackoff: 20 * time.Millisecond, MaxBackoff: 200 * time.Millisecond, PongTimeout: time.Second}

// remote is the tool's store in workspace ws on srv, opened directly.
func remote(t *testing.T, srv *storetest.Server) *billet.Store {
	t.Helper()
	return remoteThrough(t, srv, nil)
}

// remoteThrough is remote with its calls through client.
func remoteThrough(t *testing.T, srv *storetest.Server, client *http.Client) *billet.Store {
	t.Helper()
	st, err := billet.Open(billet.Machine(srv.URL, unsigned, client), "ws", wire.Diazo, fast)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// reopen opens the copy at path, following ws on srv, without waiting for
// it to fill.
func reopen(t *testing.T, srv *storetest.Server, path string) *localcopy.Store {
	t.Helper()
	return reopenThrough(t, srv, path, nil)
}

// reopenThrough is reopen with the copy's calls through client.
func reopenThrough(t *testing.T, srv *storetest.Server, path string, client *http.Client) *localcopy.Store {
	t.Helper()
	st, err := localcopy.Open(context.Background(), path, wire.Diazo, remoteThrough(t, srv, client),
		local.Follow{Address: srv.URL, Workspace: "ws"},
		localcopy.Options{Local: local.Options{Now: storetest.Clock(t).Now}, MinRetry: 20 * time.Millisecond, MaxRetry: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// filled opens a copy at path and waits for it to hold billet's snapshot.
func filled(t *testing.T, srv *storetest.Server, path string) *localcopy.Store {
	t.Helper()
	st := reopen(t, srv, path)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := st.Fill(ctx, nil); err != nil {
		t.Fatalf("Fill: %v", err)
	}
	return st
}

func key(sk string) wire.Key { return wire.Key{PK: "p", SK: sk} }

// listed is the put of sk with data, in the list every item here belongs in.
func listed(sk, data string) *wire.Item {
	return &wire.Item{Key: key(sk), Index1: &wire.Key{PK: "list", SK: sk}, Data: json.RawMessage(data)}
}

// wantListed checks that the list shows sk with data: a tool draws its page
// from such lists, so an item missing there is gone to the person.
func wantListed(t *testing.T, st store.Store, sk, data string) {
	t.Helper()
	r, err := st.Query(context.Background(), wire.QueryRequest{Index: wire.Index1, PK: "list"})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range r.Items {
		if it.SK == sk && string(it.Data) == data {
			return
		}
	}
	t.Fatalf("%s with %s isn't in the list it belongs in: %+v", sk, data, r.Items)
}

func put(t *testing.T, st store.Store, sk, data string) int64 {
	t.Helper()
	seq, err := st.Write(context.Background(), wire.WriteRequest{Ops: []wire.Op{{Put: listed(sk, data)}}})
	if err != nil {
		t.Fatalf("write %s: %v", sk, err)
	}
	return seq
}

// wait polls cond until it holds, or fails after five seconds.
func wait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("still waiting for %s", what)
		}
	}
}
