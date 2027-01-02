package local_test

// Acceptance bar 4 of the SSAS spec #123: a connection dropped in the middle
// of a run, its socket cut under the client through the dial hook. Once
// against the fake, on every pull request, and once against Adventure Works
// on the SSAS test VM, which `make test-ssas-dropped` runs.

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// recovers runs the cube with one socket cut once it has received after
// bytes, which must be some way into a chunk's rows, and wants the run to
// succeed all the same: one attempt lost its connection and was made again,
// and the target holds each of the rows once. key is an expression that
// tells any two rows apart.
func (c *cube) recovers(t *testing.T, after, rows int64, key string) {
	t.Helper()
	sockets := &xmlatest.Sockets{CutAfter: after}
	result, warnings, err := c.retriedUnder(ssas.WithDial(context.Background(), sockets.Dial), t)
	p := succeeded(t, result, err)
	if !sockets.Cut() {
		t.Fatalf("no socket was cut: none received %d bytes", after)
	}
	counts(t, p, rows, rows, 0)
	got := c.f.Query("SELECT COUNT(*), COUNT(DISTINCT " + key + ") FROM " + c.f.Table("sales"))[0]
	if n, distinct := mssql.Int(got[0]), mssql.Int(got[1]); int64(n) != rows || int64(distinct) != rows {
		t.Errorf("the target holds %d rows, %d of them distinct, want %d of each", n, distinct, rows)
	}
	if len(warnings) != 1 {
		t.Fatalf("%d attempts were logged as retried, want 1: %q", len(warnings), warnings)
	}
	says(t, warnings[0], "attempt 1 of 3", "chunk ", "connection")
	lostAmongRows(t, warnings[0])
}

func TestARunRecoversWhenItsSocketIsCut(t *testing.T) {
	t.Parallel()
	const each = 3000
	// The server does not compress, so the cut is counted in the text: half
	// of one chunk's, with the login's few bytes before it, is among the
	// first chunk's rows. A chunk of these rows compressed is some 15 KB,
	// which the client reads from its socket at once and whole.
	c := newChunkedCubeOn(t, uncompressed, "1, 2, 3", "strategy: full\n")
	for _, month := range []string{"1", "2", "3"} {
		c.srv.Reply(monthOf(month), manyMonths(month, each))
	}
	c.recovers(t, int64(len(manyMonths("1", each))/2), 3*each, "Region")
	if stats := c.srv.Stats(); stats.Statements != 4 {
		t.Errorf("the server saw %d statements, want 4: the three chunks, and the one that was cut again", stats.Statements)
	}
}

// The rows are Adventure Works' internet sales, one chunk for each remainder
// of the product's id, and each chunk is several MB as text.
func TestVMARunRecoversWhenItsSocketIsCut(t *testing.T) {
	srv := xmlatest.OnVM(t, xmlatest.Tabular)
	c := cubeOn(t, srv)
	c.pipeline(t, "sales", `EVALUATE SELECTCOLUMNS(FILTER('Internet Sales', MOD('Internet Sales'[Product Id], 3) = <<chunk>>),`+
		` "Order Line", 'Internet Sales'[Sales Order Number] & "/" & 'Internet Sales'[Sales Order Line Number],`+
		` "Product", RELATED('Product'[Product Name]), "Description", RELATED('Product'[Description]),`+
		` "Sales Amount", 'Internet Sales'[Sales Amount], "Order Date", 'Internet Sales'[Order Date])`,
		"chunks: {type: integer, values: [0, 1, 2]}\nstrategy: full\n")
	// Compressed, a chunk of several MB of text is a few hundred KB on the
	// wire: the cut is at 64 KiB, inside the first.
	c.recovers(t, 1<<16, xmlatest.InternetSalesRows, "[Order Line]")
}
