// SKETCH for #527.
//
// Package extract after the refactor. It stays the one interface to a
// source that pipelinerun and engine/local import (ADR 0012), and it names
// no kind but in this list.
//
// WHAT IS LEFT IN extract, of 2,892 lines in 14 files today:
//
//	extract.go   Connection and SourceQuery: the order of a read (open,
//	             extract or close, spent), the type assertions to the
//	             optional interfaces, and their error sentences. With the
//	             methods of SourceQuery over data files that are in files.go,
//	             parquet.go and preview.go today, which stay as they only
//	             assert and delegate.
//	connect.go   Connect and Check, below.
//	kinds.go     this list.
//	aliases.go   type Query = connected.Query, and so on for each type that
//	             moved to the contract, and the four Err names.
//
// About 450 lines. The rest leaves: about 1,700 to filekind/fileconn, about
// 700 to the seven connections, about 350 to connected (the contract's
// types, and the catalogued source).
package extract

import (
	"context"
	"errors"
	"fmt"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/oracle/oracleconn"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/s3/s3conn"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/kinds/ssas/ssasconn"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind"
	"github.com/druarnfield/scoot/sketch/kind-contract/internal/sourcekind/connected"
)

// connections are the connections of the source kinds: the second of the
// two lists. The test of #528 holds it to kinds.All by each line's Kind.
//
// A NEW KIND IS ONE LINE HERE.
var connections = []connected.Connection{
	oracleconn.Connection,
	// sqlserverconn.Connection,
	ssasconn.Connection,
	// localconn.Connection,
	// sftpconn.Connection,
	// ftpconn.Connection,
	s3conn.Connection,
}

// Connection is one connection to a source (extract/extract.go:227).
type Connection struct{ source connected.Source }

// Connect connects to a declared source. The switch of extract/connect.go:38
// is this loop, and the assertion to *fileSource after it is gone: every
// connection is handed the lookup.
func Connect(ctx context.Context, db *duck.DB, kind sourcekind.Description, src connected.Declared, lookup sourcekind.Lookup, o connected.ConnectOptions) (*Connection, error) {
	if kind == nil {
		return nil, fmt.Errorf("the source %s has no type", src.Name)
	}
	for _, c := range connections {
		if c.Kind.Name() != kind.Name() {
			continue
		}
		to, err := c.Connect(ctx, db, src, lookup, o)
		switch {
		case err == nil:
			return &Connection{source: to}, nil
		case ctx.Err() != nil || errors.Is(err, connected.ErrLoginRefused):
			return nil, err
		}
		return nil, connected.Failure(connected.ErrUnreachable, err)
	}
	// A description with no connection: a fault of scoot's own, which the
	// test of #528 finds first.
	panic("extract: no connection for the source kind " + kind.Name())
}

// Check tries a source once (extract/connect.go:84). Reached, the note and
// AgeUnknown all come from the connection: extract.Reached, a switch over
// kind in files.go, is gone.
func Check(ctx context.Context, conn *Connection) (connected.Checked, error) {
	return conn.source.Check(ctx)
}
