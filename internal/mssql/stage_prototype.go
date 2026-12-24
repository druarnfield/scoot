package mssql

import (
	"context"

	"github.com/druarnfield/scoot/internal/duck"
)

// StageFrom reads a query of the environment into a new DuckDB table, on a
// connection of its own. PROTOTYPE (#260).
func (s *Server) StageFrom(ctx context.Context, db *duck.DB, duckTable, tsql string) (int64, error) {
	session, err := OpenSession(ctx, db, s.cfg)
	if err != nil {
		return 0, err
	}
	defer session.Close()
	return session.Stage(ctx, duckTable, tsql, nil)
}
