package core

import "fmt"

// deleteChunkSize bounds how many rows one autocommit DELETE removes, so
// retention and cleanup jobs never hold SQLite's single writer lock for long.
const deleteChunkSize = 5000

// deleteInChunks runs `DELETE FROM table WHERE <where>` in rowid-bounded
// chunks, each its own short write transaction, and returns the total rows
// removed. table and where are trusted SQL fragments.
func (c *Core) deleteInChunks(table, where string, args ...any) (int64, error) {
	q := fmt.Sprintf(`DELETE FROM %s WHERE rowid IN (SELECT rowid FROM %s WHERE %s LIMIT %d)`,
		table, table, where, deleteChunkSize)
	var total int64
	for {
		res, err := c.db.Exec(q, args...)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
		if n < deleteChunkSize {
			return total, nil
		}
	}
}
