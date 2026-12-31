// SKETCH for #527.
//
// Package fileconn is the connected file source the four kinds share: the
// one implementation of connected.Source over a filesource.Driver. It takes
// fileSource and the read from extract (files.go, fetch.go, parquet.go,
// preview.go, file_columns.go: about 1,700 lines), and imports fileread,
// fetched and filepattern as extract does today.
package fileconn

import (
	"context"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/filesource"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind/connected"
)

// Reached is everything a file kind's connection hands the shared file
// source: the fields its connect function sets on fileSource today.
type Reached struct {
	DB *duck.DB
	// Kind is the description, for its file facts. "Read in place" is
	// stated there and nowhere else: New reads Kind.Reads().InPlace, and
	// only then asserts the driver to filesource.InPlace, failing as a
	// fault of scoot's own when the driver has not the two methods. The
	// driver's interface is how a file is read in place; it no longer says
	// whether. So there is one statement, and the line of #528 that held two
	// together is not needed.
	Kind   sourcekind.Description
	Driver filesource.Driver
	// Dial connects again after a lost connection; nil where there is none
	// to lose.
	Dial func(ctx context.Context) (filesource.Driver, error)
	// Address is where the files are, as the records keep it for ever.
	Address connected.Address
	// Says is what doctor says was done; Note and AgeUnknown as today.
	Says, Note, AgeUnknown string
	// Lookup reads the password of an encrypted workbook.
	Lookup sourcekind.Lookup
}

// New is the connected source of a file kind.
func New(Reached) (connected.Source, error) { panic("sketch") }

// Dial is what the three remote connections repeat (#525, point 8): connect,
// check, close on a failed check, and word a failure by its step ("could not
// <part>: ..."), under ErrLoginRefused when the source refused. It returns
// the first driver and the dial for the next.
func Dial(ctx context.Context, connect func(context.Context) (filesource.Driver, error)) (first filesource.Driver, again func(context.Context) (filesource.Driver, error), err error) {
	panic("sketch")
}
