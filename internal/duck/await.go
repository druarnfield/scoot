package duck

import (
	"sync"
)

// hold keeps the DuckDB open until the returned function is called.
func (db *DB) hold() (release func()) {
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

// Hold keeps the DuckDB open, whatever Close is called meanwhile, until the
// returned function is called: for work that goes on after its caller has
// returned, as the closing of a cancelled pipeline run's source does.
func (db *DB) Hold() (release func()) { return db.hold() }

// Busy reports whether the DuckDB is held open.
func (db *DB) Busy() bool {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.held > 0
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
