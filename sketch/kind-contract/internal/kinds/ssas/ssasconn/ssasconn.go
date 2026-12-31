// SKETCH for #527.
//
// Package ssasconn is the connection of the ssas source kind: internal/ssas
// moved here whole, with all of extract/ssas.go (352 lines: the one read
// that is written in extract today) and extract/trace.go. It stays the only
// importer of the XMLA client.
package ssasconn

import (
	"context"
	"errors"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/source"
	driver "github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/ssas"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind/connected"
)

// Connection is the line of extract's list.
var Connection = connected.Connection{Kind: ssas.Kind, Connect: connect}

// connect is extract/ssas.go:36. It is the one connect function that reads
// the options: the retry, and the warning of the XMLA trace.
func connect(ctx context.Context, db *duck.DB, src connected.Declared, lookup sourcekind.Lookup, o connected.ConnectOptions) (connected.Source, error) {
	cfg, problems := src.Declaration.(*ssas.Source).ResolveAt(src.Path, lookup)
	if len(problems) > 0 {
		return nil, errors.New(problems[0].Message)
	}
	// ... open the trace file, warn of it through o.Warn ...
	var (
		conn *driver.Connection
		err  error
	)
	if o.Retry {
		conn, err = driver.OpenRetrying(ctx, config(cfg), nil)
	} else {
		conn, err = driver.Open(ctx, config(cfg))
	}
	if err != nil {
		return nil, failure(err)
	}
	return &connectedSource{conn: conn, db: db, cfg: cfg}, nil
}

// failure is extract/ssas.go:78 ssasFailure, and one line more: the mark.
// plan words an SSAS failure apart when its text ends in a full stop
// (plan/decide.go:429). The same test is made here, where the kind is
// known, so that plan asks for the mark and for no kind.
func failure(err error) error {
	var limit *driver.TimeLimitError
	switch {
	case errors.As(err, &limit):
		err = connected.Failure(connected.ErrTimeLimit, err)
	case driver.Refused(err):
		err = connected.Failure(connected.ErrLoginRefused, err)
	}
	if strings.HasSuffix(err.Error(), ".") {
		return connected.InSentences(err)
	}
	return err
}

func config(ssas.Resolved) driver.Config { panic("sketch") }

// connectedSource was extract.ssasSource.
type connectedSource struct {
	conn *driver.Connection
	db   *duck.DB
	cfg  ssas.Resolved
}

// Open sends the values statement and the first statement, in chunks where
// the query has them. Chunks are a field of the query, not a capability.
func (s *connectedSource) Open(context.Context, connected.Query, connected.Options) (connected.Opened, error) {
	return &statement{}, nil
}

func (s *connectedSource) Check(context.Context) (connected.Checked, error) {
	return connected.Checked{Reached: connected.ReachedByQuery}, nil
}

func (s *connectedSource) Close() {}

// statement is an opened DAX or MDX statement. It is not Startable: no
// SELECT of it is generated. It is ColumnsLacking: an MDX statement with no
// row lacks the columns of an axis.
type statement struct{}

var (
	_ connected.Opened         = (*statement)(nil)
	_ connected.ColumnsLacking = (*statement)(nil)
)

func (*statement) Columns() []source.Column                       { panic("sketch") }
func (*statement) Extract(context.Context, string) (int64, error) { panic("sketch") }
func (*statement) Close() bool                                    { panic("sketch") }
func (*statement) NoRow() bool                                    { panic("sketch") }
func (*statement) AddColumns([]definition.Column)                 { panic("sketch") }
