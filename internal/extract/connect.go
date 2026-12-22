package extract

import (
	"context"
	"errors"
	"fmt"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// ConnectOptions say how a source is connected to.
type ConnectOptions struct {
	// Retry says a first connection that fails is tried again where the
	// kind retries its reads, as a run does. Without it the source is tried
	// once.
	Retry bool
	// Progress is told of each failed attempt that is tried again.
	Progress Progress
	// Warn, when set, is given a warning the connection makes.
	Warn func(format string, args ...any)
}

// Connect connects to a declared source: the one place a declaration becomes
// a source of its kind. The name is one no other connection of the DuckDB
// has: lower-case letters, digits and underscores. lookup resolves the
// source's connection values.
//
// The error is ErrLoginRefused or, but for a cancel, ErrUnreachable. A SQL
// Server source is read through an extension, which gives a refused login
// as text only, so its error is always ErrUnreachable.
func Connect(ctx context.Context, db *duck.DB, name string, src *project.Source, lookup project.Lookup, o ConnectOptions) (*Connection, error) {
	var (
		to  connected
		err error
	)
	switch {
	case src.Oracle != nil:
		to, err = connectOracle(ctx, db, src, lookup)
	case src.SQLServer != nil:
		to, err = connectSQLServer(ctx, db, name, src, lookup)
	case src.SSAS != nil:
		to, err = connectSSAS(ctx, db, src, lookup, o)
	default:
		err = fmt.Errorf("the source %s has no type", src.Name)
	}
	switch {
	case err == nil:
		return &Connection{source: to}, nil
	case ctx.Err() != nil || errors.Is(err, ErrLoginRefused):
		return nil, err
	}
	return nil, &failure{name: ErrUnreachable, err: err}
}

// Check tries a source once. The error is why it does not answer, or nil when
// it does; the note then says which setting is in force where the connection
// is not sure to be encrypted, for a kind that says so.
func Check(ctx context.Context, db *duck.DB, name string, src *project.Source, lookup project.Lookup) (note string, err error) {
	conn, err := Connect(ctx, db, name, src, lookup, ConnectOptions{})
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return conn.source.check(ctx)
}

// Extension is the DuckDB extension the source is read through, which must
// be loaded before Connect; empty when it needs none.
func Extension(src *project.Source) string {
	if src.SQLServer != nil {
		return "mssql"
	}
	return ""
}

// unresolved is the error of connection values that cannot be read, or nil.
func unresolved(problems []engine.Problem) error {
	if len(problems) == 0 {
		return nil
	}
	return errors.New(problems[0].Message)
}

// described is an open source query that holds nothing on its source: its
// columns came from metadata, and stage sends the one statement of the
// extract.
type described struct {
	from  []source.Column
	stage func(ctx context.Context, duckTable string) (int64, error)
}

func (d *described) columns() []source.Column { return d.from }

func (d *described) extract(ctx context.Context, duckTable string) (int64, error) {
	return d.stage(ctx, duckTable)
}

func (d *described) close() (reusable bool) { return true }
