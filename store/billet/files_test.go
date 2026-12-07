package billet

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/wire"
)

// linkServer is a state API that answers files/put and files/get with links
// to /link on itself, served by link, and records every request.
type linkServer struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []string
	puts []wire.FilePutRequest
	link http.HandlerFunc
	item wire.Item // files/get's and files/commit's pointer
}

func newLinkServer(t *testing.T, link http.HandlerFunc) *linkServer {
	t.Helper()
	s := &linkServer{link: link}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.reqs = append(s.reqs, r.Method+" "+r.URL.Path)
		s.mu.Unlock()
		if r.URL.Path == "/link" {
			s.link(w, r)
			return
		}
		header := map[string]string{"x-amz-checksum-sha256": "c3VtCg=="}
		l := wire.FileLink{URL: s.URL + "/link", Header: header, Expires: time.Now().Add(time.Minute)}
		switch {
		case strings.HasSuffix(r.URL.Path, "/files/put"):
			var req wire.FilePutRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			s.mu.Lock()
			s.puts = append(s.puts, req)
			s.mu.Unlock()
			_ = json.NewEncoder(w).Encode(wire.FilePutResponse{Link: l})
		case strings.HasSuffix(r.URL.Path, "/files/commit"):
			_ = json.NewEncoder(w).Encode(wire.FileCommitResponse{Item: s.item})
		case strings.HasSuffix(r.URL.Path, "/files/get"):
			_ = json.NewEncoder(w).Encode(wire.FileGetResponse{Item: s.item, Link: l})
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *linkServer) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.reqs...)
}

func pointerItem(path string, b []byte) wire.Item {
	d, _ := json.Marshal(wire.FilePointer{Path: path, Hash: hexSHA(string(b)), Size: int64(len(b))})
	return wire.Item{Key: wire.FileKey(path), Data: d, Seq: 7}
}

// PutFile asks for a link with the bytes' size and hash, PUTs exactly the
// bytes to it with the link's headers, then commits, and answers the
// commit's pointer; it never sends billet the bytes.
func TestPutFileUploadsToTheLinkThenCommits(t *testing.T) {
	body := []byte("a screenshot")
	var got []byte
	var header http.Header
	var length int64
	s := newLinkServer(t, func(w http.ResponseWriter, r *http.Request) {
		header, length = r.Header.Clone(), r.ContentLength
		got, _ = io.ReadAll(r.Body)
	})
	s.item = pointerItem("shots/a.png", body)
	it, err := openOn(t, s.URL, "ws", StoreOptions{}).PutFile(context.Background(), "shots/a.png", body)
	if err != nil || it.Seq != 7 || it.Key != wire.FileKey("shots/a.png") {
		t.Fatalf("PutFile = %+v, %v; want the commit's pointer", it, err)
	}
	want := []string{"POST /api/state/ws/diazo/files/put", "PUT /link", "POST /api/state/ws/diazo/files/commit"}
	if r := s.requests(); strings.Join(r, ",") != strings.Join(want, ",") {
		t.Fatalf("requests %v, want %v", r, want)
	}
	if p := s.puts[0]; p.Path != "shots/a.png" || p.Size != int64(len(body)) || p.SHA256 != hexSHA(string(body)) {
		t.Fatalf("files/put asked %+v", p)
	}
	if string(got) != string(body) || length != int64(len(body)) || header.Get("x-amz-checksum-sha256") != "c3VtCg==" {
		t.Fatalf("the PUT carried %q (length %d, checksum %q)", got, length, header.Get("x-amz-checksum-sha256"))
	}
	if header.Get("X-Billet") != "" || header.Get("Cookie") != "" {
		t.Fatalf("the PUT to the link carried billet's own headers: %v", header)
	}
}

// An upload the link refuses is an error with the link's status and its
// answer, and nothing is committed.
func TestAnUploadTheLinkRefusesIsAnErrorAndCommitsNothing(t *testing.T) {
	s := newLinkServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "<Error><Code>SignatureDoesNotMatch</Code></Error>")
	})
	_, err := openOn(t, s.URL, "ws", StoreOptions{}).PutFile(context.Background(), "a.png", []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "SignatureDoesNotMatch") {
		t.Fatalf("err = %v, want the link's 403 and its answer", err)
	}
	for _, r := range s.requests() {
		if strings.HasSuffix(r, "/files/commit") {
			t.Fatalf("committed after a refused upload: %v", s.requests())
		}
	}
}

// A file over the cap is refused naming the cap, before any request.
func TestAFileOverTheCapIsRefusedBeforeItIsSent(t *testing.T) {
	s := newLinkServer(t, func(http.ResponseWriter, *http.Request) {})
	_, err := openOn(t, s.URL, "ws", StoreOptions{}).PutFile(context.Background(), "big.png", make([]byte, wire.MaxFileBytes+1))
	if !errors.Is(err, store.ErrTooLarge) || !strings.Contains(err.Error(), strconv.Itoa(wire.MaxFileBytes)) || len(s.requests()) != 0 {
		t.Fatalf("err = %v after %v, want too_large naming %d and no request", err, s.requests(), wire.MaxFileBytes)
	}
}

// GetFile reads the bytes from the link and answers them with the pointer;
// bytes that don't match the pointer's size or hash, or a refused link,
// are an error.
func TestGetFileChecksTheBytesAgainstThePointer(t *testing.T) {
	body := []byte("the bytes")
	serve := body
	status := http.StatusOK
	s := newLinkServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("x-amz-checksum-sha256") != "c3VtCg==" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write(serve)
	})
	s.item = pointerItem("a.md", body)
	st := openOn(t, s.URL, "ws", StoreOptions{})
	got, it, err := st.GetFile(context.Background(), "a.md")
	if err != nil || string(got) != string(body) || it.Seq != 7 {
		t.Fatalf("GetFile = %q, %+v, %v", got, it, err)
	}
	for name, b := range map[string][]byte{"other bytes": []byte("the bytez"), "fewer bytes": []byte("the"), "more bytes": []byte("the bytes!")} {
		serve = b
		if _, _, err := st.GetFile(context.Background(), "a.md"); err == nil {
			t.Errorf("%s: GetFile gave no error", name)
		}
	}
	serve, status = []byte("<Error><Code>NoSuchKey</Code></Error>"), http.StatusNotFound
	if _, _, err := st.GetFile(context.Background(), "a.md"); err == nil || !strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), "NoSuchKey") {
		t.Errorf("a refused download: err = %v, want the 404 and its answer", err)
	}
}
