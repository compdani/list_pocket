package core

// PendingWrite is a prepared single-statement write (e.g. an open-tracking
// insert) that a caller may commit together with others.
type PendingWrite struct {
	Query string
	Args  []any
}

// ExecPendingWrites commits writes in one transaction. If that transaction
// fails, each write is retried on its own so one bad row can't drop the rest;
// the first individual error is returned.
func (c *Core) ExecPendingWrites(writes []PendingWrite) error {
	if len(writes) == 0 {
		return nil
	}
	if len(writes) == 1 {
		_, err := c.db.Exec(writes[0].Query, writes[0].Args...)
		return err
	}
	if err := c.execPendingWritesTx(writes); err == nil {
		return nil
	}
	var first error
	for _, w := range writes {
		if _, err := c.db.Exec(w.Query, w.Args...); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (c *Core) execPendingWritesTx(writes []PendingWrite) error {
	tx, err := c.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, w := range writes {
		if _, err := tx.Exec(w.Query, w.Args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
