package billet

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/store/wire"
)

// linkTimeout bounds one transfer over a file link: a 20 MB file on a slow
// uplink takes longer than a state call's 30 seconds.
const linkTimeout = 5 * time.Minute

// PutFile checks the path and the size, asks the state API's files/put for
// an upload link with the bytes' size and SHA-256, PUTs the bytes to it
// (billet's records bucket), then calls files/commit, which checks what
// arrived and writes the pointer item; that reaches clients through the
// feed. The bytes never travel through the state API.
func (s *Store) PutFile(ctx context.Context, path string, data []byte) (wire.Item, error) {
	if err := wire.CheckFilePath(path); err != nil {
		return wire.Item{}, err
	}
	if len(data) > wire.MaxFileBytes {
		return wire.Item{}, &wire.Error{Code: wire.CodeTooLarge, Message: fmt.Sprintf("a file of %d bytes, at most %d", len(data), wire.MaxFileBytes)}
	}
	// The upload and its commit go to one address: one cut by a repoint
	// fails as unavailable, to be sent again.
	ctx = s.fenced(ctx)
	hash, err := s.upload(ctx, path, data)
	if err != nil {
		return wire.Item{}, err
	}
	var done wire.FileCommitResponse
	if err := s.stamped(ctx, 0, func(handoff int64) error {
		return s.call(ctx, wire.OpFileCommit, wire.FileCommitRequest{Path: path, Size: int64(len(data)), SHA256: hash, Handoff: handoff}, &done)
	}); err != nil {
		return wire.Item{}, err
	}
	return done.Item, nil
}

// upload asks files/put for an upload link for the bytes at path and PUTs
// them to it, and returns their SHA-256 (hex): nothing is written until a
// call that names them (files/commit, collection/import).
func (s *Store) upload(ctx context.Context, path string, data []byte) (string, error) {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	var put wire.FilePutResponse
	if err := s.call(ctx, wire.OpFilePut, wire.FilePutRequest{Path: path, Size: int64(len(data)), SHA256: hash}, &put); err != nil {
		return "", err
	}
	if _, err := s.overLink(ctx, http.MethodPut, put.Link, data, 0); err != nil {
		return "", fmt.Errorf("upload %s: %w", path, err)
	}
	return hash, nil
}

// GetFile reads the file's pointer item and a download link through the
// state API's files/get, then GETs the bytes from the link and checks their
// size and SHA-256 against the pointer; ErrNotFound when there is no file.
func (s *Store) GetFile(ctx context.Context, path string) ([]byte, wire.Item, error) {
	if err := wire.CheckFilePath(path); err != nil {
		return nil, wire.Item{}, err
	}
	var resp wire.FileGetResponse
	if err := s.call(ctx, wire.OpFileGet, wire.FileGetRequest{Path: path}, &resp); err != nil {
		return nil, wire.Item{}, err
	}
	var p wire.FilePointer
	if err := json.Unmarshal(resp.Item.Data, &p); err != nil {
		return nil, wire.Item{}, fmt.Errorf("download %s: the pointer is not a file pointer: %w", path, err)
	}
	data, err := s.overLink(ctx, http.MethodGet, resp.Link, nil, min(p.Size, wire.MaxFileBytes))
	if err != nil {
		return nil, wire.Item{}, fmt.Errorf("download %s: %w", path, err)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); int64(len(data)) != p.Size || got != p.Hash {
		return nil, wire.Item{}, fmt.Errorf("download %s: got %d bytes with SHA-256 %s, but its pointer names %d bytes with %s", path, len(data), got, p.Size, p.Hash)
	}
	return data, resp.Item, nil
}

// overLink sends one request to a file link with its headers, as the
// package's overLink does, over the store's client while no repoint cuts
// it.
func (s *Store) overLink(ctx context.Context, method string, l wire.FileLink, body []byte, want int64) ([]byte, error) {
	s.rp.RLock()
	defer s.rp.RUnlock()
	if err := s.stale(ctx); err != nil {
		return nil, err
	}
	return overLink(ctx, s.c().http, method, l, body, want)
}

// overLink sends one request to a file link with its headers, over hc's
// transport: a PUT of body, or a GET whose answer is read up to want+1
// bytes. A status other than 2xx is an error with the status and the
// start of the answer.
func overLink(ctx context.Context, hc *http.Client, method string, l wire.FileLink, body []byte, want int64) ([]byte, error) {
	if l.URL == "" {
		return nil, fmt.Errorf("billet answered no link")
	}
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	var rd io.Reader
	if method == http.MethodPut {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, l.URL, rd)
	if err != nil {
		return nil, err
	}
	for k, v := range l.Header {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{Transport: hc.Transport}).Do(req)
	if err != nil {
		return nil, tools.Exitf(1, "could not reach the file link: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		excerpt, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("%s of the file link answered HTTP %d: %s", method, resp.StatusCode, strings.TrimSpace(string(excerpt)))
	}
	if method != http.MethodGet {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, nil
	}
	return io.ReadAll(io.LimitReader(resp.Body, want+1))
}
