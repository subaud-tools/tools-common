package localweb

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// startWith starts a server over assets and api.
func startWith(t *testing.T, assets fstest.MapFS, api http.Handler) *Server {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LWTEST_HOME", "")
	ctx, cancel := context.WithCancel(context.Background())
	s, err := Start(ctx, Config{Tool: "lwtest", Assets: assets, API: api})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = s.Wait() })
	return s
}

// accepting asks as a client that takes encodings. Set by hand, it also keeps
// Go's client from unpacking the answer itself.
func accepting(encodings string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Accept-Encoding", encodings) }
}

// A page's program files are megabytes of text: a browser gets them
// compressed, and a picture, or a client that takes no gzip, as they are.
func TestCompress(t *testing.T) {
	program := strings.Repeat("export const words = 'the same again';\n", 500)
	picture := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 2000)
	s := startWith(t, fstest.MapFS{"app.js": {Data: []byte(program)}, "logo.png": {Data: []byte(picture)}}, nil)

	r := do(t, s, "GET", "/app.js", accepting("gzip, deflate, br"))
	if r.Status != 200 || r.Header.Get("Content-Encoding") != "gzip" || r.Header.Get("Vary") != "Accept-Encoding" {
		t.Fatalf("with gzip: %d, headers %v", r.Status, r.Header)
	}
	if len(r.Body) >= len(program) {
		t.Errorf("with gzip: %d bytes sent for a file of %d", len(r.Body), len(program))
	}
	zr, err := gzip.NewReader(strings.NewReader(r.Body))
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(zr); err != nil || string(b) != program {
		t.Errorf("unpacked, the file differs (%d bytes of %d, %v)", len(b), len(program), err)
	}

	if r := do(t, s, "GET", "/app.js", accepting("identity")); r.Header.Get("Content-Encoding") != "" || r.Body != program {
		t.Errorf("without gzip: the file changed, headers %v", r.Header)
	}
	if r := do(t, s, "GET", "/logo.png", accepting("gzip")); r.Header.Get("Content-Encoding") != "" || r.Body != picture {
		t.Errorf("a PNG changed, headers %v", r.Header)
	}
}

// The API holds event streams, which a compressor would hold back.
func TestTheAPIIsNotCompressed(t *testing.T) {
	s := startWith(t, nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: now\n\n")
	}))
	r := do(t, s, "GET", "/api/events", func(q *http.Request) {
		accepting("gzip")(q)
		q.Header.Set(TokenHeader, s.Token)
	})
	if r.Status != 200 || r.Header.Get("Content-Encoding") != "" || r.Body != "data: now\n\n" {
		t.Fatalf("%d %q, headers %v", r.Status, r.Body, r.Header)
	}
}
