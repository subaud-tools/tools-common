package threadstore

import (
	"testing"
)

func draft(t *testing.T, s *Store, th Thread, body string) Message {
	t.Helper()
	m, err := s.Draft(ctx, th.ID, NewMessage{Author: "court", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func ids(ms []Message) []int64 {
	var out []int64
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
