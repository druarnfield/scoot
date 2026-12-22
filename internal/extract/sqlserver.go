package extract

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqlserver"
)

// sqlServerSource is a connected SQL Server source.
type sqlServerSource struct{ server *sqlserver.Source }

func connectSQLServer(ctx context.Context, db *duck.DB, name string, src *project.Source, lookup project.Lookup) (connected, error) {
	cfg, problems := src.SQLServer.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	// The resolved source is the connection's configuration field for field.
	server, err := sqlserver.Connect(ctx, db, name, sqlserver.Config(cfg))
	if err != nil {
		return nil, err
	}
	return &sqlServerSource{server: server}, nil
}

func (s *sqlServerSource) open(ctx context.Context, q Query, _ Options) (opened, error) {
	if q.Object == "" {
		// A query is described on the source, never run: no row is read.
		// The extract is the query exactly as written.
		columns, err := s.server.QueryColumns(ctx, q.Statement)
		if err != nil {
			return nil, err
		}
		return &described{from: columns, stage: func(ctx context.Context, duckTable string) (int64, error) {
			return s.server.StageQuery(ctx, duckTable, q.Statement)
		}}, nil
	}
	object, err := source.ParseSQLServerObject(q.Object)
	if err != nil {
		return nil, err
	}
	columns, err := s.server.TableColumns(ctx, object)
	var missing *sqlserver.ErrNoSuchObject
	switch {
	case errors.As(err, &missing):
		return nil, &failure{name: ErrNoSuchObject, err: err}
	case err != nil:
		return nil, err
	}
	return &described{from: columns, stage: func(ctx context.Context, duckTable string) (int64, error) {
		return s.server.Stage(ctx, duckTable, object, columns)
	}}, nil
}

// check has nothing left to ask: connecting asked a trivial query.
func (s *sqlServerSource) check(context.Context) (string, error) { return "", nil }

func (s *sqlServerSource) close() { s.server.Close() }
