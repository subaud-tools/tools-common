package local

import "context"

// FileCount is how many files' bytes the store holds, for a test to see
// that none is left behind.
func (s *Store) FileCount(ctx context.Context) int {
	var n int
	_ = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM store_files WHERE tool = ?", s.tool).Scan(&n)
	return n
}
