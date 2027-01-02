package channelmcp

import (
	"bufio"

	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// drive starts a Server over in-memory pipes and returns a writer for client
// messages and a scanner over the server's replies.
func drive(t *testing.T, h Handler) (io.WriteCloser, *bufio.Scanner) {
	t.Helper()
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe()
	s := New(h)
	go func() { _ = s.Run(clientOut, clientIn) }()
	t.Cleanup(func() { _ = serverIn.Close() })
	sc := bufio.NewScanner(serverOut)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	return serverIn, sc
}

func send(t *testing.T, w io.Writer, line string) {
	t.Helper()
	if _, err := io.WriteString(w, line+"\n"); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, sc *bufio.Scanner) map[string]any {
	t.Helper()
	done := make(chan bool, 1)
	go func() { done <- sc.Scan() }()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("server closed its output")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no reply within 2s")
	}
	var m map[string]any
	if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
		t.Fatalf("unparseable reply %q: %v", sc.Text(), err)
	}
	return m
}

// oneAtATime is a client's input that breaks off when two writes meet in it.
type oneAtATime struct {
	*io.PipeWriter
	in atomic.Int32
}

func (w *oneAtATime) Write(p []byte) (int, error) {
	defer w.in.Add(-1)
	if w.in.Add(1) > 1 {
		err := errors.New("two writes at once")
		_ = w.CloseWithError(err)
		return 0, err
	}
	time.Sleep(100 * time.Microsecond) // long enough for another to come in
	return w.PipeWriter.Write(p)
}

// Notifications from goroutines must never interleave bytes with request
// answers: every line the client reads must parse on its own.
func TestConcurrentNotifyNeverInterleaves(t *testing.T) {
	clientOut, serverIn := io.Pipe()
	serverOut, clientIn := io.Pipe()
	s := New(Handler{Name: "m", Version: "1"})
	go func() { _ = s.Run(clientOut, &oneAtATime{PipeWriter: clientIn}) }()
	defer func() { _ = serverIn.Close() }()
	sc := bufio.NewScanner(serverOut)
	sc.Buffer(make([]byte, 1<<20), 1<<24)

	const n = 50
	go func() {
		for i := 0; i < n; i++ {
			_ = s.Notify(strings.Repeat("x", 4000), map[string]string{"i": "1"})
		}
	}()
	go func() {
		for i := 0; i < n; i++ {
			_, _ = io.WriteString(serverIn, `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n")
		}
	}()
	for i := 0; i < 2*n; i++ {
		if !sc.Scan() {
			t.Fatalf("output closed after %d lines: %v", i, sc.Err())
		}
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("line %d not standalone JSON: %v", i, err)
		}
	}
}
