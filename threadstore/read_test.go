package threadstore

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"

	"github.com/subaud-tools/tools-common/sqlitedb"
)

// sqlitedb numbers a database's steps by their place in the tool's list. A tool
// takes the store's steps by position and adds a later one after its own, so a
// database at any earlier version moves forward with nothing renumbered. A step
// that is out has run on people's databases and is never changed: one edited in
// place would leave theirs without what the new version expects.
func TestAToolTakesTheStoresStepsByPosition(t *testing.T) {
	if sum := sha256.Sum256([]byte(schema)); hex.EncodeToString(sum[:4]) != "48ff9a09" {
		t.Errorf("the first step, which is out, was changed: its sum is %x; put the change in a step of its own", sum[:4])
	}
	path := filepath.Join(t.TempDir(), "tool.db")
	own1 := sqlitedb.SQL("CREATE TABLE decisions (id INTEGER PRIMARY KEY)")
	own2 := sqlitedb.SQL("CREATE TABLE rounds (id INTEGER PRIMARY KEY)")
	laterStore := sqlitedb.SQL("CREATE TABLE thread_later (id INTEGER PRIMARY KEY)")
	open := func(steps ...sqlitedb.Step) *sqlitedb.DB {
		t.Helper()
		d, err := sqlitedb.Open(ctx, path, sqlitedb.Options{Migrations: steps})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}

	d := open(own1, Migrations[0])
	s := New(d)
	th, err := s.Thread(ctx, "round:1", "a.md")
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.Post(ctx, th.ID, NewMessage{Author: "court", Body: "kept"})
	if err != nil {
		t.Fatal(err)
	}
	_ = d.Close()

	// The tool's next step goes after what it took, then the store's next.
	d = open(own1, Migrations[0], own2, laterStore)
	defer func() { _ = d.Close() }()
	if v, err := d.Version(ctx); err != nil || v != 4 {
		t.Fatalf("version %d %v", v, err)
	}
	if got, err := New(d).Message(ctx, m.ID); err != nil || got.Body != "kept" {
		t.Fatalf("message %+v %v", got, err)
	}
	for _, table := range []string{"decisions", "rounds", "thread_later", "thread_messages"} {
		var n int
		if err := d.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name = ?", table).Scan(&n); err != nil || n != 1 {
			t.Fatalf("table %s: %d %v", table, n, err)
		}
	}
}
