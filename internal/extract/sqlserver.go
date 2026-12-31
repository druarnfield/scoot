package extract

import (
	"context"
	"errors"
	"fmt"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqlserver"
)

// connectSQLServer connects to a SQL Server source. The extract of a query
// is the query exactly as written, or as the source of a SELECT when it was
// opened to be told where to start (ADR 0016).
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
	}, note: func(ctx context.Context) (string, error) { return sqlServerNote(ctx, server, sqlserver.Config(cfg)) }}, nil
}

// sqlServerNote is what Check says of a SQL Server source that answered:
// under Windows authentication the account it logged in as, which is the
// server's word for it, and which setting is in force where the connection
// is not sure to be encrypted.
func sqlServerNote(ctx context.Context, server *sqlserver.Source, cfg sqlserver.Config) (string, error) {
	note := cfg.NotFullyEncrypted()
	if !cfg.WindowsAuthentication() {
		return note, nil
	}
	account, err := server.Login(ctx)
	if err != nil {
		return "", fmt.Errorf("connected with Windows authentication, and the account it logged in as could not be read: %w", err)
	}
	as := "Windows authentication as " + account
	if note == "" {
		return as, nil
	}
	return as + "; " + note, nil
}
