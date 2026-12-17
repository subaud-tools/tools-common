package wire

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestKemptIsASharedStateTool(t *testing.T) {
	if !Kempt.Known() || Tools[len(Tools)-1] != Kempt {
		t.Fatalf("Tools = %v, want kempt last on the list", Tools)
	}
}

// A person's scope is "~" and the login, so it never names a workspace (a
// workspace name has no "~"), and its path is the state API's with that
// scope in the workspace's place.
func TestAPersonScopeSitsBesideTheWorkspaces(t *testing.T) {
	if got := PersonPath("alice", Kempt, OpCollectionBegin); got != "/api/state/~alice/kempt/collection/begin" {
		t.Errorf("PersonPath = %q", got)
	}
	if login, ok := PersonOf("~alice"); !ok || login != "alice" {
		t.Errorf("PersonOf(~alice) = %q, %v", login, ok)
	}
	for _, ws := range []string{"ws-1", "~", ""} {
		if _, ok := PersonOf(ws); ok {
			t.Errorf("PersonOf(%q) names a person", ws)
		}
	}
}

// moved names where the collection is now, survives the trip through JSON,
// and is matched by code like every other refusal.
func TestMovedNamesWhereTheCollectionIsNow(t *testing.T) {
	b, err := json.Marshal(&Error{Code: CodeMoved, Where: "https://billet.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	var back Error
	if err := json.Unmarshal(b, &back); err != nil || back.Where != "https://billet.example.com" {
		t.Fatalf("%s read back as %+v, %v", b, back, err)
	}
	if !errors.Is(&back, &Error{Code: CodeMoved}) {
		t.Error("a moved refusal is not matched by its code")
	}
	if StatusOf(CodeMoved) != 409 {
		t.Errorf("StatusOf(moved) = %d, want 409", StatusOf(CodeMoved))
	}
}

// The digest is one SHA-256 over every record in key order, a printed
// file's bytes with its pointer: the same records give the same digest,
// a record out of key order is refused, data is hashed compacted (a
// JSON round trip doesn't change it), and any change to a record, a
// sequence or a file's bytes changes it.
func TestTheDigestCoversEveryRecordAndFile(t *testing.T) {
	a := Item{Key: Key{PK: "layer", SK: "a"}, Data: json.RawMessage(`{"v": 1}`), Seq: 3}
	f := Item{Key: FileKey("a.md"), Data: json.RawMessage(`{"path":"a.md"}`), Seq: 4}
	sum := func(items []Item, files map[string][]byte, seq int64) Digest {
		t.Helper()
		h := NewDigestHash()
		for _, it := range items {
			if err := h.Add(it, files[it.SK]); err != nil {
				t.Fatal(err)
			}
		}
		return h.Digest(seq)
	}
	base := sum([]Item{f, a}, map[string][]byte{"a.md": []byte("hello")}, 4)
	if base.Seq != 4 || base.Items != 2 || len(base.SHA256) != 64 {
		t.Fatalf("digest = %+v", base)
	}
	compact := a
	compact.Data = json.RawMessage(`{"v":1}`)
	if got := sum([]Item{f, compact}, map[string][]byte{"a.md": []byte("hello")}, 4); got != base {
		t.Errorf("compacted data changed the digest: %+v, want %+v", got, base)
	}
	changed := a
	changed.Seq = 5
	for name, got := range map[string]Digest{
		"data":  sum([]Item{f, {Key: a.Key, Data: json.RawMessage(`{"v":2}`), Seq: 3}}, map[string][]byte{"a.md": []byte("hello")}, 4),
		"seq":   sum([]Item{f, changed}, map[string][]byte{"a.md": []byte("hello")}, 4),
		"bytes": sum([]Item{f, a}, map[string][]byte{"a.md": []byte("hellO")}, 4),
	} {
		if got.SHA256 == base.SHA256 {
			t.Errorf("a changed %s left the digest as it was", name)
		}
	}
	h := NewDigestHash()
	_ = h.Add(a, nil)
	if err := h.Add(f, nil); err == nil {
		t.Error("a record out of key order was taken")
	}
}
