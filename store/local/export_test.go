package local

import "context"

// FileCount is how many files' bytes the store holds, for a test to see
// that none is left behind.
func (s *Store) FileCount(ctx context.Context) int {
	var n int
	_ = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM store_files WHERE tool = ?", s.tool).Scan(&n)
	return n
}

// AfterHeaderRead sets a func Collection runs after it reads the header,
// before it reads the staged copy, so a test can land a take between them.
func (s *Store) AfterHeaderRead(fn func()) { s.afterHeaderRead = fn }
