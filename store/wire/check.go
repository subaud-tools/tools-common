package wire

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

func opError(code string, i int, format string, args ...any) *Error {
	return &Error{Code: code, Op: &i, Message: fmt.Sprintf(format, args...)}
}

// checkKey checks one key of op i: both parts non-empty valid UTF-8, the
// partition key at most MaxPartitionKeyBytes and the sort key at most
// MaxSortKeyBytes.
func checkKey(i int, k Key) error {
	switch {
	case k.PK == "" || k.SK == "":
		return opError(CodeBadRequest, i, "a key with an empty part")
	case !utf8.ValidString(k.PK) || !utf8.ValidString(k.SK):
		return opError(CodeBadRequest, i, "a key that is not UTF-8")
	case len(k.PK) > MaxPartitionKeyBytes:
		return opError(CodeTooLarge, i, "a %d-byte partition key, at most %d", len(k.PK), MaxPartitionKeyBytes)
	case len(k.SK) > MaxSortKeyBytes:
		return opError(CodeTooLarge, i, "a %d-byte sort key, at most %d", len(k.SK), MaxSortKeyBytes)
	}
	return nil
}

// CheckWrite checks a write against the limits and its shape, the same way
// on every backend, before anything is written. CodeTooLarge: over
// MaxWriteItems ops, MaxItemData bytes in one item, MaxWriteData bytes in
// all, or a key over MaxPartitionKeyBytes or MaxSortKeyBytes. CodeBadRequest:
// no ops, an op that is not exactly one put or delete, a put that sets Seq or
// Deleted, data that is not JSON, a key (table, index or delete) with an empty
// part or not valid UTF-8, a condition that is not exactly one of absent or a
// sequence, or two ops on one key. It returns nil or a *Error.
func CheckWrite(w WriteRequest) error {
	if len(w.Ops) == 0 {
		return &Error{Code: CodeBadRequest, Message: "a write with no ops"}
	}
	if len(w.Ops) > MaxWriteItems {
		return &Error{Code: CodeTooLarge, Message: fmt.Sprintf("%d ops, at most %d", len(w.Ops), MaxWriteItems)}
	}
	total := 0
	seen := make(map[Key]bool, len(w.Ops))
	for i, op := range w.Ops {
		var k Key
		switch {
		case op.Put != nil && op.Delete == nil:
			k = op.Put.Key
			if op.Put.Seq != 0 || op.Put.Deleted {
				return opError(CodeBadRequest, i, "a put sets neither seq nor deleted: the store does")
			}
			if n := len(op.Put.Data); n > MaxItemData {
				return opError(CodeTooLarge, i, "%d bytes of data, at most %d", n, MaxItemData)
			}
			if len(op.Put.Data) > 0 && !json.Valid(op.Put.Data) {
				return opError(CodeBadRequest, i, "data that is not JSON")
			}
			total += len(op.Put.Data)
			for _, ik := range []*Key{op.Put.Index1, op.Put.Index2} {
				if ik != nil {
					if err := checkKey(i, *ik); err != nil {
						return err
					}
				}
			}
		case op.Delete != nil && op.Put == nil:
			k = *op.Delete
		default:
			return opError(CodeBadRequest, i, "an op is one put or one delete")
		}
		if err := checkKey(i, k); err != nil {
			return err
		}
		if seen[k] {
			return opError(CodeBadRequest, i, "a second op on %s", k)
		}
		seen[k] = true
		if c := op.If; c != nil && c.Absent == (c.Seq > 0) {
			return opError(CodeBadRequest, i, "a condition is absent or a sequence")
		}
	}
	if total > MaxWriteData {
		return &Error{Code: CodeTooLarge, Message: fmt.Sprintf("%d bytes of data in the write, at most %d", total, MaxWriteData)}
	}
	return nil
}
