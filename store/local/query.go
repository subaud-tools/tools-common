package local

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/subaud-tools/tools-common/store/wire"
)

// cursor is a page token: where the page before ended, in the order the
// query reads (the index's sort key, then the item's key, which breaks ties
// between items with one index sort key).
type cursor struct {
	ISK string `json:"i,omitempty"`
	PK  string `json:"p"`
	SK  string `json:"s"`
}

func badRequest(msg string) error { return &wire.Error{Code: wire.CodeBadRequest, Message: msg} }

// Query reads one page of a partition of the table or an index.
func (s *Store) Query(ctx context.Context, q wire.QueryRequest) (wire.QueryResponse, error) {
	if q.PK == "" {
		return wire.QueryResponse{}, badRequest("a query names its partition")
	}
	if q.Prefix != "" && (q.From != "" || q.To != "") {
		return wire.QueryResponse{}, badRequest("a query reads a prefix or a range, not both")
	}
	limit := q.Limit
	switch {
	case limit == 0:
		limit = wire.DefaultQueryLimit
	case limit < 0 || limit > wire.MaxQueryLimit:
		return wire.QueryResponse{}, badRequest("a query's limit is 1 to 1000")
	}
	var pkCol, skCol string
	switch q.Index {
	case wire.Table:
		pkCol, skCol = "pk", "sk"
	case wire.Index1:
		pkCol, skCol = "i1pk", "i1sk"
	case wire.Index2:
		pkCol, skCol = "i2pk", "i2sk"
	default:
		return wire.QueryResponse{}, badRequest("no index " + string(q.Index))
	}
	// order is the full order the query reads in; on the table the sort key
	// alone is unique within a partition.
	order := "(" + skCol + ", pk, sk)"
	if q.Index == wire.Table {
		order = "(sk)"
	}

	where := []string{"tool = ?", pkCol + " = ?", "deleted = 0"}
	args := []any{s.tool, q.PK}
	if q.Prefix != "" {
		where = append(where, skCol+" >= ?")
		args = append(args, q.Prefix)
		if end, ok := prefixEnd(q.Prefix); ok {
			where = append(where, skCol+" < ?")
			args = append(args, end)
		}
	}
	if q.From != "" {
		where = append(where, skCol+" >= ?")
		args = append(args, q.From)
	}
	if q.To != "" {
		where = append(where, skCol+" <= ?")
		args = append(args, q.To)
	}
	if q.Page != "" {
		c, err := decodePage(q.Page)
		if err != nil {
			return wire.QueryResponse{}, err
		}
		cmp := " > "
		if q.Desc {
			cmp = " < "
		}
		if q.Index == wire.Table {
			where = append(where, order+cmp+"(?)")
			args = append(args, c.SK)
		} else {
			where = append(where, order+cmp+"(?, ?, ?)")
			args = append(args, c.ISK, c.PK, c.SK)
		}
	}
	dir := " ASC"
	if q.Desc {
		dir = " DESC"
	}
	cols := strings.Split(strings.Trim(order, "()"), ", ")
	for i := range cols {
		cols[i] += dir
	}
	// One row past the page says whether there is a page after.
	rows, err := s.db.QueryContext(ctx, "SELECT "+itemCols+" FROM store_items WHERE "+strings.Join(where, " AND ")+
		" ORDER BY "+strings.Join(cols, ", ")+" LIMIT ?", append(args, limit+1)...)
	if err != nil {
		return wire.QueryResponse{}, err
	}
	defer func() { _ = rows.Close() }()
	out := wire.QueryResponse{Items: []wire.Item{}}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return wire.QueryResponse{}, err
		}
		out.Items = append(out.Items, it)
	}
	if err := rows.Err(); err != nil {
		return wire.QueryResponse{}, err
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[limit-1]
		c := cursor{PK: last.PK, SK: last.SK}
		switch q.Index {
		case wire.Index1:
			c.ISK = last.Index1.SK
		case wire.Index2:
			c.ISK = last.Index2.SK
		}
		b, err := json.Marshal(c)
		if err != nil {
			return wire.QueryResponse{}, err
		}
		out.Next = base64.RawURLEncoding.EncodeToString(b)
	}
	return out, nil
}

func decodePage(p string) (cursor, error) {
	var c cursor
	b, err := base64.RawURLEncoding.DecodeString(p)
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	if err != nil {
		return c, badRequest("a page token this store did not give")
	}
	return c, nil
}

// prefixEnd is the least string above every string starting with p, byte
// for byte as SQLite compares text; false when there is none (p is all 0xff).
func prefixEnd(p string) (string, bool) {
	b := []byte(p)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < 0xff {
			b[i]++
			return string(b[:i+1]), true
		}
	}
	return "", false
}
