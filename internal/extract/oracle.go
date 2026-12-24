package extract

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// connectOracle connects to an Oracle source. The DuckDB type of each result
// column of a query, from what the driver reports of it, is all the metadata
// a query has. Its extract is the query as written, or as the source of a
// SELECT when its result has a LOB, a row id or a JSON column (ADR 0016).
func connectOracle(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (connected, error) {
	cfg, problems := src.Oracle.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	// The resolved source is the connection's configuration field for field.
	database, err := oracle.Connect(ctx, db, oracle.Config(cfg))
	if oracle.LoginRefused(err) {
		return nil, &failure{name: ErrLoginRefused, err: err}
	}
	if err != nil {
		return nil, err
	}
	return &cataloguedSource[source.OracleObject]{src: database, parse: source.ParseOracleObject, missing: func(err error) bool {
		var missing *oracle.ErrNoSuchObject
		return errors.As(err, &missing)
	}, note: database.NotFullyEncrypted, after: source.OracleAfter, from: source.OracleFrom, wrap: source.OracleWrap, quote: sqltext.DuckName}, nil
}
