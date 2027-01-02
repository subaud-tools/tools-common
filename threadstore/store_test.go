package threadstore

import (
	"context"

	"path/filepath"

	"testing"
	"time"

	"github.com/subaud-tools/tools-common/sqlitedb"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }

// toolStep is a tool's own schema, with the names the store must not collide with.
var toolStep = sqlitedb.SQL(`CREATE TABLE threads (id INTEGER PRIMARY KEY);
CREATE TABLE messages (id INTEGER PRIMARY KEY);
CREATE TABLE sends (id INTEGER PRIMARY KEY);`)

func openDB(t *testing.T) *sqlitedb.DB {
	t.Helper()
	d, err := sqlitedb.Open(ctx, filepath.Join(t.TempDir(), "tool.db"), sqlitedb.Options{
		Migrations: append([]sqlitedb.Step{toolStep}, Migrations[:1]...),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func newStore(t *testing.T) (*Store, *clock) {
	t.Helper()
	c := &clock{t: time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC)}
	s := New(openDB(t))
	s.Now = c.now
	return s, c
}

func thread(t *testing.T, s *Store, scope, name, owner string) Thread {
	t.Helper()
	if owner != "" {
		if _, err := s.SetOwner(ctx, scope, owner); err != nil {
			t.Fatal(err)
		}
	}
	th, err := s.Thread(ctx, scope, name)
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func post(t *testing.T, s *Store, th Thread, body string) Message {
	t.Helper()
	m, err := s.Post(ctx, th.ID, NewMessage{Author: "court", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	return m
}
