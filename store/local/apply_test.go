package local_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"path/filepath"

	"testing"

	"github.com/subaud-tools/tools-common/sqlitedb"

	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

func item(sk string, seq int64, data string) wire.Item {
	return wire.Item{Key: wire.Key{PK: "p", SK: sk}, Seq: seq, Data: json.RawMessage(data)}
}

func batch(seq int64, items ...wire.Item) wire.Batch {
	b := wire.Batch{Seq: seq}
	for _, it := range items {
		b.Changes = append(b.Changes, wire.Change{Item: it})
	}
	return b
}

// schemaSum is the schema steps make in an empty database, as a short sum.
func schemaSum(t *testing.T, steps []sqlitedb.Step) string {
	t.Helper()
	ctx := context.Background()
	db, err := sqlitedb.Open(ctx, filepath.Join(t.TempDir(), "schema.db"), sqlitedb.Options{Migrations: steps})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var schema string
	if err := db.QueryRowContext(ctx, `SELECT group_concat(sql, char(10)) FROM (SELECT sql FROM sqlite_master WHERE sql IS NOT NULL ORDER BY name)`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(schema))
	return hex.EncodeToString(sum[:4])
}

// A copy made before the copy kept its own sequence keeps every number it
// has: its items read at the sequences they had, its cursor is its old
// head, and billet's next batch lands at the head plus one. A step that is
// out has run on people's databases and is never changed: one edited in place
// would leave theirs without what the new version expects. A new step goes at
// the end, and its schema's sum after these.
func TestACopyFromBeforeKeepsItsNumbers(t *testing.T) {
	ctx := context.Background()
	out := []string{"b6a793aa", "1f0c327b", "5f2b0322", "688ae539", "73a93921", "463a6296", "6e88e807", "5f786a4f"}
	for i, want := range out {
		if got := schemaSum(t, local.Migrations[:i+1]); got != want {
			t.Errorf("step %d, which is out, was changed: its schema's sum is %s, was %s", i+1, got, want)
		}
	}
	path := filepath.Join(t.TempDir(), "diazo.db")
	db, err := sqlitedb.Open(ctx, path, sqlitedb.Options{Migrations: local.Migrations[:3]})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO store_items(tool, pk, sk, data, seq) VALUES ('diazo', 'p', 'a', '1', 3), ('diazo', 'p', 'b', '2', 7)`,
		`INSERT INTO store_counter(tool, seq) VALUES ('diazo', 7)`,
		`INSERT INTO store_follow(tool, address, workspace, filled) VALUES ('diazo', 'https://billet.example', 'ws', 1)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := local.Open(ctx, path, wire.Diazo, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for sk, want := range map[string]int64{"a": 3, "b": 7} {
		if it, err := st.Get(ctx, wire.Key{PK: "p", SK: sk}); err != nil || it.Seq != want {
			t.Fatalf("%s = %+v, %v; want it at %d", sk, it, err, want)
		}
	}
	if cursor, err := st.Cursor(ctx); err != nil || cursor != 7 {
		t.Fatalf("Cursor = %d, %v; want 7", cursor, err)
	}
	// b at billet's 7 is held: billet's 7 again changes nothing.
	if seq, err := st.Apply(ctx, batch(7, item("b", 7, `2`)), nil); err != nil || seq != 0 {
		t.Fatalf("Apply of b at 7 again = %d, %v; want nothing landed", seq, err)
	}
	if seq, err := st.Apply(ctx, batch(9, item("a", 9, `3`)), nil); err != nil || seq != 8 {
		t.Fatalf("Apply at billet's 9 = %d, %v; want copy sequence 8", seq, err)
	}
	if it, err := st.Get(ctx, wire.Key{PK: "p", SK: "a"}); err != nil || it.Seq != 8 || string(it.Data) != "3" {
		t.Fatalf("a = %+v, %v; want 3 at 8", it, err)
	}
}
