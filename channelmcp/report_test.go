package channelmcp

import (
	"testing"
)

// pingAfter sends a ping and waits for its answer: Run handles lines in
// order, so every report sent before it has been handled by then.
func pingAfter(t *testing.T, h Handler, lines ...string) {
	t.Helper()
	w, sc := drive(t, h)
	for _, l := range lines {
		send(t, w, l)
	}
	send(t, w, `{"jsonrpc":"2.0","id":99,"method":"ping"}`)
	if m := read(t, sc); m["id"] != float64(99) {
		t.Fatalf("a report was answered, or the ping was not: %v", m)
	}
}

// A provider error that echoes a key reaches the tool redacted.
func TestWaitingMessageIsRedacted(t *testing.T) {
	var token string
	h := Handler{Name: "m", Version: "1", OnReport: func(_ ReportEvent, tok string) { token = tok }}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"provider-error","message":"Incorrect API key provided: sk-proj-abcdefghijklmnopqrstuvwxyz0123","at":"2026-12-13T23:00:00Z"}}}`)
	w, err := ParseWaiting(token)
	if err != nil {
		t.Fatal(err)
	}
	if w.Message != "Incorrect API key provided: [redacted]" {
		t.Errorf("message %q", w.Message)
	}
}
