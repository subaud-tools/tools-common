package join

import (
	"os"
	"path/filepath"
	"testing"
)

// The final move of a database never replaces a file that is already at
// its target, even one that appeared after the checks.
func TestTheMoveNeverReplacesAFile(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "new.db"), filepath.Join(dir, "diazo.db")
	for _, f := range []struct{ path, data string }{{from, "new"}, {from + "-wal", "new wal"}, {to + "-wal", "theirs"}} {
		if err := os.WriteFile(f.path, []byte(f.data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := moveDB(from, to); err == nil {
		t.Fatal("moveDB replaced a file")
	}
	if b, _ := os.ReadFile(to + "-wal"); string(b) != "theirs" {
		t.Fatalf("%s-wal = %q, want theirs untouched", to, b)
	}
	if _, err := os.Stat(to); !os.IsNotExist(err) {
		t.Fatalf("%s was left half moved: %v", to, err)
	}
	if b, _ := os.ReadFile(from); string(b) != "new" {
		t.Fatalf("the source went: %q", b)
	}
}
