// SKETCH for #527.
//
// What oracle and sqlserver share once connected: a source whose columns
// come from its catalogue and whose extract is one statement.
// extract/connect.go:103-249, moved whole and exported (#523, point 6). The
// opened query it returns for a table, or for a query opened as Startable,
// is the one implementation of Startable there is.
//
// It is an implementation in a contract package. The other home is a
// package of its own, which is one more package for 150 lines.
package connected

import (
	"context"

	"github.com/druarnfield/scoot/internal/source"
)

// Catalogued is what a kind's driver gives the shared implementation, for a
// source object of type O.
type Catalogued[O any] interface {
	TableColumns(ctx context.Context, object O) ([]source.Column, error)
	QueryColumns(ctx context.Context, statement string) ([]source.Column, error)
	Stage(ctx context.Context, duckTable string, object O, columns []source.Column, start *source.Start) (int64, error)
	StageQuery(ctx context.Context, duckTable, statement string, columns []source.Column) (int64, error)
	StageQueryFrom(ctx context.Context, duckTable, statement string, columns []source.Column, start *source.Start) (int64, error)
	CheckQueryFrom(ctx context.Context, statement string, columns []source.Column) (problem string, err error)
	Close()
}

// CataloguedSource is a Source over one.
type CataloguedSource[O any] struct {
	Driver  Catalogued[O]
	Parse   func(string) (O, error)
	Missing func(error) bool
	Note    func() string
}

func (s *CataloguedSource[O]) Open(context.Context, Query, Options) (Opened, error) { panic("sketch") }
func (s *CataloguedSource[O]) Check(context.Context) (Checked, error)               { panic("sketch") }
func (s *CataloguedSource[O]) Close()                                               { panic("sketch") }
