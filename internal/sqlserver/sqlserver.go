// Package sqlserver reads a SQL Server source: it connects through package
// mssql, whose errors it gives, and says what is read and how. The instance a
// run writes to is no source, and no business of this package.
//
// A source is read through go-mssqldb (Go drivers spec #209, change 6): its
// metadata through the driver's ordinary rows, as the text it has always
// been, and its rows through the driver's raw row sink and scoot's own
// decoders. No DuckDB extension has a part in it.
package sqlserver

import (
	"context"
	"strings"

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

// Source is one connected SQL Server source: one connection, for one
// pipeline run.
type Source struct {
	session *mssql.Session
}

// Connect connects to the source and proves it answers a trivial query. db
// is the DuckDB its reads are staged in. LoginRefused says whether the
// server refused the login; any other error is that scoot could not connect.
func Connect(ctx context.Context, db *duck.DB, cfg Config) (*Source, error) {
	session, err := mssql.OpenSession(ctx, db, cfg)
	if err != nil {
		return nil, err
	}
	return &Source{session: session}, nil
}

// LoginRefused reports whether Connect's error is the server refusing the
// login.
func LoginRefused(err error) bool { return mssql.LoginRefused(err) }

// Login is the login the source's connection is on, as the server names it:
// under Windows authentication the account, as DOMAIN\user.
func (s *Source) Login(ctx context.Context) (string, error) { return mssql.Login(ctx, s.session) }

// Close releases the source.
func (s *Source) Close() { s.session.Close() }

// TableColumns reads a table's or view's columns, in column order. An object
// that is not there gives a *ErrNoSuchObject.
func (s *Source) TableColumns(ctx context.Context, object source.SQLServerObject) ([]source.Column, error) {
	return mssql.Columns(ctx, s.session, object)
}

// QueryColumns describes a query its author wrote (the function QueryColumns).
func (s *Source) QueryColumns(ctx context.Context, tsql string) ([]source.Column, error) {
	return QueryColumns(ctx, s.session, tsql)
}

// Stage reads a table's rows into a new DuckDB table through the generated
// SELECT, from the start when one is given, and returns how many it read. The
// rows so far are counted into the context's counter (duck.CountRows).
func (s *Source) Stage(ctx context.Context, duckTable string, object source.SQLServerObject, columns []source.Column, start *source.Start) (int64, error) {
	// The generated SELECT reads a char as an nvarchar of its own, which
	// nothing fills with spaces.
	return s.session.Stage(ctx, duckTable, source.SQLServerSelect(object, columns, start), nil)
}

// CheckQueryFrom says why SQL Server does not take a query as the source of a
// SELECT, which StageQueryFrom sends it as (the function CheckQueryFrom).
func (s *Source) CheckQueryFrom(ctx context.Context, tsql string, columns []source.Column) (problem string, err error) {
	return CheckQueryFrom(ctx, s.session, tsql, columns)
}

// StageQueryFrom is StageQuery for a query read past a watermark: it is the
// source of a SELECT of scoot's, from the start when one is given.
func (s *Source) StageQueryFrom(ctx context.Context, duckTable, tsql string, columns []source.Column, start *source.Start) (int64, error) {
	return s.StageQuery(ctx, duckTable, source.SQLServerQueryFrom(tsql, columns, start), columns)
}

// StageQuery is Stage for a query its author wrote, which is sent as written.
// columns is the query as QueryColumns described it: the read must be told
// which of them is a char, since a char in a _UTF8 collation arrives as an
// nvarchar filled with spaces, and lands without them as it always has.
func (s *Source) StageQuery(ctx context.Context, duckTable, tsql string, columns []source.Column) (int64, error) {
	char := make([]bool, len(columns))
	for i, c := range columns {
		char[i] = strings.EqualFold(c.Type, "char")
	}
	return s.session.Stage(ctx, duckTable, tsql, char)
}
