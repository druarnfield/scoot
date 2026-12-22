// Package sqlserver reads a SQL Server source: it connects through package
// mssql, whose errors it gives, and says what is read and how. The instance a
// run writes to is no source, and no business of this package.
package sqlserver

import (
	"context"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
)

// Config is how to reach a SQL Server source, and ErrNoSuchObject the error
// for a source object that is not there or that the login cannot see.
type (
	Config          = mssql.Config
	ErrNoSuchObject = mssql.ErrNoSuchObject
)

// Source is one connected SQL Server source.
type Source struct {
	server *mssql.Server
}

// Connect connects to the source under a name no other connection of the
// DuckDB has, and proves it answers a trivial query. The name is scoot's own:
// lower-case letters, digits and underscores.
func Connect(ctx context.Context, db *duck.DB, name string, cfg Config) (*Source, error) {
	server, err := mssql.Connect(ctx, db, name, cfg)
	if err != nil {
		return nil, err
	}
	return &Source{server: server}, nil
}

// Close releases the source.
func (s *Source) Close() { s.server.Close() }

// TableColumns reads a table's or view's columns, in column order. An object
// that is not there gives a *ErrNoSuchObject.
func (s *Source) TableColumns(ctx context.Context, object source.SQLServerObject) ([]source.Column, error) {
	return s.server.TableColumns(ctx, object)
}

// QueryColumns describes a query its author wrote (the function QueryColumns).
func (s *Source) QueryColumns(ctx context.Context, tsql string) ([]source.Column, error) {
	return QueryColumns(ctx, s.server, tsql)
}

// Stage reads a table's rows into a new DuckDB table through the generated
// SELECT, and returns how many it read. The rows so far are counted into the
// context's counter (duck.CountRows).
func (s *Source) Stage(ctx context.Context, duckTable string, object source.SQLServerObject, columns []source.Column) (int64, error) {
	return s.server.Stage(ctx, duckTable, source.SQLServerSelect(object, columns))
}

// StageQuery is Stage for a query its author wrote, which is sent as written.
func (s *Source) StageQuery(ctx context.Context, duckTable, tsql string) (int64, error) {
	return s.server.Stage(ctx, duckTable, tsql)
}
