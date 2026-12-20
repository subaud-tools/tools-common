package storetest_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

// dial opens a websocket on srv with a fresh ticket.
func dial(t *testing.T, srv *storetest.Server) *websocket.Conn {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+wire.StatePath("ws", wire.Diazo, wire.OpTicket), bytes.NewReader([]byte(`{}`)))
	req.Header.Set("X-Billet", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var tk wire.TicketResponse
	if err := json.NewDecoder(resp.Body).Decode(&tk); err != nil {
		t.Fatal(err)
	}
	c, _, err := websocket.Dial(context.Background(), tk.URL+"?"+wire.TicketParam+"="+tk.Ticket, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A socket whose client goes away while the server is writing to it leaves
// the server's list: DropSockets never counts a dead socket.
func TestADeadSocketLeavesTheServer(t *testing.T) {
	srv := storetest.NewServer(t)
	big := wire.Push{Type: wire.PushError, Error: &wire.Error{Code: "x", Message: strings.Repeat("x", 64<<10)}}
	for range 20 {
		c := dial(t, srv)
		stop := make(chan struct{})
		go func() {
			for {
				select {
				case <-stop:
					return
				default:
					srv.Push(big)
					time.Sleep(50 * time.Microsecond)
				}
			}
		}()
		time.Sleep(5 * time.Millisecond)
		_ = c.CloseNow()
		time.Sleep(50 * time.Millisecond)
		close(stop)
		time.Sleep(50 * time.Millisecond)
		if n := srv.DropSockets(); n != 0 {
			t.Fatalf("DropSockets counted %d dead sockets", n)
		}
	}
}

// call posts body to op in workspace ws on srv and returns how long the
// answer took.
func call(t *testing.T, srv *storetest.Server, op wire.StateOp, body string) time.Duration {
	t.Helper()
	start := time.Now()
	callStatus(t, srv, op, body, http.StatusOK)
	return time.Since(start)
}

// callStatus posts body to op in workspace ws on srv, wants status, and
// returns the answer.
func callStatus(t *testing.T, srv *storetest.Server, op wire.StateOp, body string, status int) []byte {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+wire.StatePath("ws", wire.Diazo, op), strings.NewReader(body))
	req.Header.Set("X-Billet", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != status {
		t.Fatalf("%s answered %d %s, want %d", op, resp.StatusCode, b, status)
	}
	return b
}

func hexSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// uploadLink asks srv for path's upload link for b.
func uploadLink(t *testing.T, srv *storetest.Server, path string, b []byte) wire.FileLink {
	t.Helper()
	body, _ := json.Marshal(wire.FilePutRequest{Path: path, Size: int64(len(b)), SHA256: hexSHA(b)})
	var resp wire.FilePutResponse
	if err := json.Unmarshal(callStatus(t, srv, wire.OpFilePut, string(body), http.StatusOK), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Link.URL == "" || time.Until(resp.Link.Expires) <= 0 {
		t.Fatalf("files/put answered %+v, want a link that hasn't expired", resp.Link)
	}
	return resp.Link
}

// putTo PUTs b to the link with its headers and returns the status.
func putTo(t *testing.T, l wire.FileLink, b []byte) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, l.URL, bytes.NewReader(b))
	for k, v := range l.Header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// commit posts files/commit for path with b's size and hash and wants status.
func commit(t *testing.T, srv *storetest.Server, path string, b []byte, status int) []byte {
	t.Helper()
	body, _ := json.Marshal(wire.FileCommitRequest{Path: path, Size: int64(len(b)), SHA256: hexSHA(b)})
	return callStatus(t, srv, wire.OpFileCommit, string(body), status)
}

// An upload link takes only the bytes it was made for, and a commit writes
// the pointer only for bytes that arrived with the size and hash it names:
// every other commit is refused and writes nothing.
func TestTheServerTakesOnlyTheBytesItSigned(t *testing.T) {
	srv := storetest.NewServer(t)
	good, other := []byte("the real bytes"), []byte("other bytes!!!")
	// No upload yet: the commit is refused and there is no file.
	commit(t, srv, "a.png", good, http.StatusBadRequest)
	l := uploadLink(t, srv, "a.png", good)
	if st := putTo(t, l, other); st != http.StatusBadRequest {
		t.Fatalf("PUT of other bytes of the same size answered %d, want 400", st)
	}
	if st := putTo(t, l, append(good, '!')); st/100 != 4 {
		t.Fatalf("PUT of one byte more answered %d, want a refusal", st)
	}
	unsigned := l
	unsigned.Header = nil
	if st := putTo(t, unsigned, good); st/100 != 4 {
		t.Fatalf("PUT without the checksum header answered %d, want a refusal", st)
	}
	commit(t, srv, "a.png", good, http.StatusBadRequest)
	callStatus(t, srv, wire.OpFileGet, `{"path":"a.png"}`, http.StatusNotFound)

	if st := putTo(t, l, good); st != http.StatusOK {
		t.Fatalf("PUT of the bytes signed answered %d", st)
	}
	// A commit naming another hash, or another path, is still refused.
	commit(t, srv, "a.png", other, http.StatusBadRequest)
	commit(t, srv, "b.png", good, http.StatusBadRequest)
	callStatus(t, srv, wire.OpFileGet, `{"path":"a.png"}`, http.StatusNotFound)

	var c wire.FileCommitResponse
	if err := json.Unmarshal(commit(t, srv, "a.png", good, http.StatusOK), &c); err != nil || c.Item.Key != wire.FileKey("a.png") || c.Item.Seq != 1 {
		t.Fatalf("commit = %+v, %v; want the pointer at seq 1", c, err)
	}
	var g wire.FileGetResponse
	if err := json.Unmarshal(callStatus(t, srv, wire.OpFileGet, `{"path":"a.png"}`, http.StatusOK), &g); err != nil || g.Item.Seq != 1 {
		t.Fatalf("files/get = %+v, %v", g, err)
	}
	resp, err := http.Get(g.Link.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if b, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusOK || !bytes.Equal(b, good) {
		t.Fatalf("GET of the download link = %d %q, want the bytes", resp.StatusCode, b)
	}
}

// files/put checks the path, the size and the hash before it answers a
// link, as billet does.
func TestTheServerChecksAnUploadBeforeItLinks(t *testing.T) {
	srv := storetest.NewServer(t)
	x := hexSHA([]byte("x"))
	for body, status := range map[string]int{
		`{"path":"a.md","size":20000001,"sha256":"` + x + `"}`:           http.StatusRequestEntityTooLarge,
		`{"path":"../a.md","size":1,"sha256":"` + x + `"}`:               http.StatusBadRequest,
		`{"path":"a.md","size":1,"sha256":"abc"}`:                        http.StatusBadRequest,
		`{"path":"a.md","size":-1,"sha256":"` + x + `"}`:                 http.StatusBadRequest,
		`{"path":"a.md","size":1,"sha256":"` + strings.ToUpper(x) + `"}`: http.StatusBadRequest,
	} {
		callStatus(t, srv, wire.OpFilePut, body, status)
	}
}

// A slow server answers every state call and sends every push no sooner
// than its delay, and counts each call by its kind as it arrives.
func TestADelayedServerIsSlowAndCountsItsCalls(t *testing.T) {
	const delay = 50 * time.Millisecond
	srv := storetest.NewServer(t, storetest.Delay(delay))
	c := dial(t, srv)
	defer func() { _ = c.CloseNow() }()
	if got := srv.Calls(); got[wire.OpTicket] != 1 {
		t.Fatalf("calls %v, want the ticket counted", got)
	}
	srv.ResetCalls()
	if n := len(srv.Calls()); n != 0 {
		t.Fatalf("calls after a reset: %v", srv.Calls())
	}
	start := time.Now()
	if d := call(t, srv, wire.OpWrite, `{"ops":[{"put":{"pk":"p","sk":"a","data":1}}]}`); d < delay {
		t.Errorf("a write answered in %s, want at least %s", d, delay)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := c.Read(ctx); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < delay {
		t.Errorf("the push came after %s, want at least %s", d, delay)
	}
	call(t, srv, wire.OpGet, `{"pk":"p","sk":"a"}`)
	call(t, srv, wire.OpQuery, `{"pk":"p"}`)
	call(t, srv, wire.OpChanges, `{"after":1}`)
	x := hexSHA([]byte("x"))
	call(t, srv, wire.OpFilePut, `{"path":"a.md","size":1,"sha256":"`+x+`"}`)
	callStatus(t, srv, wire.OpFileGet, `{"path":"a.md"}`, http.StatusNotFound)
	want := map[wire.StateOp]int{wire.OpWrite: 1, wire.OpGet: 1, wire.OpQuery: 1, wire.OpChanges: 1, wire.OpFilePut: 1, wire.OpFileGet: 1}
	if got := srv.Calls(); !maps.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
}

// layerPost sends one layer op to srv and decodes its answer into out,
// returning the status.
func layerPost(t *testing.T, srv *storetest.Server, op wire.LayerOp, body, out any) int {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+wire.LayerPath(op), bytes.NewReader(b))
	req.Header.Set("X-Billet", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

// The layer ops need a caller, and the owner's list drops a follower who
// no longer shares a workspace with them, so rejoining one brings nothing
// back.
func TestLayersMineDropsWhoLeftTheWorkspace(t *testing.T) {
	srv := storetest.NewServer(t)
	if got := layerPost(t, srv, wire.LayerOpMine, wire.LayersMineRequest{}, nil); got != http.StatusUnauthorized {
		t.Fatalf("no caller: %d, want 401", got)
	}
	srv.CallAs("ann")
	srv.ShareWorkspace("ann", "bob", "team")
	sum := sha256.Sum256([]byte("x"))
	f := []wire.LayerFile{{Path: "f", SHA256: hex.EncodeToString(sum[:]), Size: 1}}
	var put wire.LayerPutResponse
	layerPost(t, srv, wire.LayerOpPut, wire.LayerPutRequest{Name: "base", Files: f}, &put)
	up, _ := http.NewRequest(http.MethodPut, put.Uploads[0].Link.URL, strings.NewReader("x"))
	for k, v := range put.Uploads[0].Link.Header {
		up.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(up)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload: %d", resp.StatusCode)
	}
	if got := layerPost(t, srv, wire.LayerOpPublish, wire.LayerPublishRequest{Name: "base", Files: f}, nil); got != http.StatusOK {
		t.Fatalf("publish: %d", got)
	}
	if got := layerPost(t, srv, wire.LayerOpOffer, wire.LayerOfferRequest{Name: "base", Person: "bob"}, nil); got != http.StatusOK {
		t.Fatalf("offer: %d", got)
	}
	srv.ShareWorkspace("ann", "bob", "")
	srv.ShareWorkspace("ann", "bob", "other")
	var mine wire.LayersMineResponse
	layerPost(t, srv, wire.LayerOpMine, wire.LayersMineRequest{}, &mine)
	if len(mine.Layers) != 1 || len(mine.Layers[0].People) != 1 {
		t.Fatalf("mine while sharing: %+v", mine)
	}
	srv.ShareWorkspace("ann", "bob", "")
	layerPost(t, srv, wire.LayerOpMine, wire.LayersMineRequest{}, &mine)
	srv.ShareWorkspace("ann", "bob", "team")
	layerPost(t, srv, wire.LayerOpMine, wire.LayersMineRequest{}, &mine)
	if len(mine.Layers) != 1 || len(mine.Layers[0].People) != 0 {
		t.Fatalf("mine after leaving and rejoining: %+v", mine)
	}
}

// A move is the owner's alone: another person moving a layer of that name
// moves only their own, which they haven't published.
func TestOnlyTheOwnerMovesTheirLayer(t *testing.T) {
	srv := storetest.NewServer(t)
	srv.CallAs("ann")
	srv.ShareWorkspace("ann", "bob", "team")
	sum := sha256.Sum256([]byte("x"))
	f := []wire.LayerFile{{Path: "f", SHA256: hex.EncodeToString(sum[:]), Size: 1}}
	var put wire.LayerPutResponse
	layerPost(t, srv, wire.LayerOpPut, wire.LayerPutRequest{Name: "base", Files: f}, &put)
	up, _ := http.NewRequest(http.MethodPut, put.Uploads[0].Link.URL, strings.NewReader("x"))
	for k, v := range put.Uploads[0].Link.Header {
		up.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(up)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got := layerPost(t, srv, wire.LayerOpPublish, wire.LayerPublishRequest{Name: "base", Files: f}, nil); got != http.StatusOK {
		t.Fatalf("publish: %d", got)
	}
	to := &wire.LayerMoveTo{URL: "https://github.com/ann/base", Commit: strings.Repeat("b", 40)}
	srv.CallAs("bob")
	if got := layerPost(t, srv, wire.LayerOpMove, wire.LayerMoveRequest{Name: "base", Latest: 1, To: to}, nil); got != http.StatusBadRequest {
		t.Fatalf("bob moves ann's layer: %d, want 400", got)
	}
	srv.CallAs("ann")
	var mine wire.LayersMineResponse
	layerPost(t, srv, wire.LayerOpMine, wire.LayersMineRequest{}, &mine)
	if mine.Layers[0].Layer.Moved != nil {
		t.Fatalf("moved by bob: %+v", mine.Layers[0].Layer)
	}
}
