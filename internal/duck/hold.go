package duck

import (
	"sync"
)

// Hold keeps the DuckDB open, whatever Close is called meanwhile, until the
// returned function is called: for work that goes on after its caller has
// returned, as the closing of a cancelled pipeline run's source does.
func (db *DB) Hold() (release func()) {
	db.mu.Lock()
	db.held++
	db.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			db.mu.Lock()
			db.held--
			closeNow := db.held == 0 && db.closing
			db.mu.Unlock()
			if closeNow {
				db.DB.Close()
			}
		})
	}
}

// Close closes the DuckDB. While it is held open Close returns at once, and
// the DuckDB closes when the last hold is released.
func (db *DB) Close() error {
	db.mu.Lock()
	if db.held > 0 {
		db.closing = true
		db.mu.Unlock()
		return nil
	}
	db.mu.Unlock()
	return db.DB.Close()
}
