package storetest_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	req, _ := http.NewRequest(http.MethodPost, srv.URL+wire.StatePath("ws", wire.Diazo, op), strings.NewReader(body))
	req.Header.Set("X-Billet", "1")
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s answered %d", op, resp.StatusCode)
	}
	return time.Since(start)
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
	call(t, srv, wire.OpFilePut, `{"path":"a.md","data":"eA=="}`)
	call(t, srv, wire.OpFileGet, `{"path":"a.md"}`)
	want := map[wire.StateOp]int{wire.OpWrite: 1, wire.OpGet: 1, wire.OpQuery: 1, wire.OpChanges: 1, wire.OpFilePut: 1, wire.OpFileGet: 1}
	if got := srv.Calls(); !maps.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
}
