package wiregen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type changeView struct {
	Text string  `json:"text"`
	Size float64 `json:"size"`
}

const header = "// generated\n"

func TestCheckCommitted(t *testing.T) {
	roots := []any{changeView{}}
	path := filepath.Join(t.TempDir(), "web", "wire.d.ts")
	opts := Options{Header: header, Regenerate: "just wire"}

	err := CheckCommitted(path, roots, opts, false)
	if err == nil || !strings.Contains(err.Error(), "missing") || !strings.Contains(err.Error(), "`just wire`") {
		t.Fatalf("missing file: got %v", err)
	}
	if err := CheckCommitted(path, roots, opts, true); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := CheckCommitted(path, roots, opts, false); err != nil {
		t.Fatalf("after update: %v", err)
	}

	// The tool may leave size out now, and the page still counts on it.
	type changeView struct {
		Text string  `json:"text"`
		Size float64 `json:"size,omitzero"`
	}
	if err := CheckCommitted(path, []any{changeView{}}, opts, false); err == nil || !strings.Contains(err.Error(), "size?: number;") {
		t.Errorf("a field the tool may leave out: got %v, want it named", err)
	}

	committed, _ := os.ReadFile(path)
	stale := strings.Replace(string(committed), "size: number;", "bytes: number;", 1)
	if err := os.WriteFile(path, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	err = CheckCommitted(path, roots, opts, false)
	if err == nil {
		t.Fatal("drift: want an error")
	}
	for _, want := range []string{"`just wire`", "line 5", `"  bytes: number;"`, `"  size: number;"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("drift error does not name %s:\n%v", want, err)
		}
	}
	if err := CheckCommitted(path, roots, Options{}, false); err == nil || !strings.Contains(err.Error(), "`go test -update`") {
		t.Errorf("no Regenerate: want go test -update named, got %v", err)
	}
}
