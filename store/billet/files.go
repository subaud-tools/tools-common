package billet

import (
	"context"
	"fmt"

	"github.com/subaud-tools/tools-common/store/wire"
)

// PutFile checks the path and the size, then sends the bytes to the state
// API's files/put; billet stores them in its records bucket and writes the
// pointer item, which reaches clients through the feed.
func (s *Store) PutFile(ctx context.Context, path string, data []byte) (wire.Item, error) {
	if err := wire.CheckFilePath(path); err != nil {
		return wire.Item{}, err
	}
	if len(data) > wire.MaxFileBytes {
		return wire.Item{}, &wire.Error{Code: wire.CodeTooLarge, Message: fmt.Sprintf("a file of %d bytes, at most %d", len(data), wire.MaxFileBytes)}
	}
	var resp wire.FilePutResponse
	if err := s.call(ctx, wire.OpFilePut, wire.FilePutRequest{Path: path, Data: data}, &resp); err != nil {
		return wire.Item{}, err
	}
	return resp.Item, nil
}

// GetFile reads the file's bytes and its pointer item through the state
// API's files/get; ErrNotFound when there is none.
func (s *Store) GetFile(ctx context.Context, path string) ([]byte, wire.Item, error) {
	if err := wire.CheckFilePath(path); err != nil {
		return nil, wire.Item{}, err
	}
	var resp wire.FileGetResponse
	if err := s.call(ctx, wire.OpFileGet, wire.FileGetRequest{Path: path}, &resp); err != nil {
		return nil, wire.Item{}, err
	}
	if resp.Data == nil {
		resp.Data = []byte{}
	}
	return resp.Data, resp.Item, nil
}
