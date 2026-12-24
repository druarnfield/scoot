package extract

import (
	"context"
	"errors"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqlserver"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// connectSQLServer connects to a SQL Server source. The extract of a query
// is the query exactly as written.
func connectSQLServer(ctx context.Context, db *duck.DB, src *project.Source, lookup project.Lookup) (connected, error) {
	cfg, problems := src.SQLServer.ResolveAt(src.Path, lookup)
	if err := unresolved(problems); err != nil {
		return nil, err
	}
	// The resolved source is the connection's configuration field for field.
	server, err := sqlserver.Connect(ctx, db, sqlserver.Config(cfg))
	switch {
	case sqlserver.LoginRefused(err):
		return nil, &failure{name: ErrLoginRefused, err: err}
	case err != nil:
		return nil, err
	}
	return &cataloguedSource[source.SQLServerObject]{src: server, parse: source.ParseSQLServerObject, missing: func(err error) bool {
		var missing *sqlserver.ErrNoSuchObject
		return errors.As(err, &missing)
	}, note: sqlserver.Config(cfg).NotFullyEncrypted, after: source.SQLServerAfter, from: source.SQLServerFrom, wrap: source.SQLServerWrap, quote: sqltext.Bracket}, nil
}
