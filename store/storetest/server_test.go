package storetest_test

import (
	"bytes"
	"context"
	"encoding/json"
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
