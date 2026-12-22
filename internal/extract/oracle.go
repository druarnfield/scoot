package extract

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// oracleSource is a connected Oracle source.
type oracleSource struct{ database *oracle.Database }

func connectOracle(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (connected, error) {
	cfg, problems := src.Oracle.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	// The resolved source is the connection's configuration field for field.
	database, err := oracle.Connect(ctx, db, oracle.Config(cfg))
	switch {
	case oracle.LoginRefused(err):
		return nil, &failure{name: ErrLoginRefused, err: err}
	case err != nil:
		return nil, err
	}
	return &oracleSource{database: database}, nil
}

func (s *oracleSource) open(ctx context.Context, q Query, _ Options) (opened, error) {
	if q.Object == "" {
		// The DuckDB type of each result column, from what the driver
		// reports of it, is all the metadata there is; describing the query
		// reads no row. The extract is the query as written, or as the
		// source of a SELECT when its result has a LOB, a row id or a JSON
		// column (ADR 0016).
		columns, err := s.database.QueryColumns(ctx, q.Statement)
		if err != nil {
			return nil, err
		}
		return &described{from: columns, stage: func(ctx context.Context, duckTable string) (int64, error) {
			return s.database.StageQuery(ctx, duckTable, q.Statement, columns)
		}}, nil
	}
	object, err := source.ParseOracleObject(q.Object)
	if err != nil {
		return nil, err
	}
	columns, err := s.database.TableColumns(ctx, object)
	var missing *oracle.ErrNoSuchObject
	switch {
	case errors.As(err, &missing):
		return nil, &failure{name: ErrNoSuchObject, err: err}
	case err != nil:
		return nil, err
	}
	return &described{from: columns, stage: func(ctx context.Context, duckTable string) (int64, error) {
		return s.database.Stage(ctx, duckTable, object, columns)
	}}, nil
}

// check has nothing left to ask: connecting asked a trivial query.
func (s *oracleSource) check(context.Context) (string, error) {
	return s.database.NotFullyEncrypted(), nil
}

func (s *oracleSource) close() { s.database.Close() }
