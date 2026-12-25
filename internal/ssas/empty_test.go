package ssas_test

// An MDX chunk with no row (#306), as the reader meets it.

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

var (
	regionAxis = []xmlatest.Field{{Name: "[Region].[Region].[Region].[MEMBER_CAPTION]", Type: "xsd:string"}}
	quantity   = []xmlatest.Field{{Name: "[Measures].[Quantity]"}}
)

// regionsSold is the answer to an MDX chunk of these regions, a row each.
func regionsSold(regions ...string) string {
	rows := make([]string, len(regions))
	for i, region := range regions {
		rows[i] = row(regionAxis, region)
	}
	return xmlatest.MDXRowset(regionAxis, quantity, rows...)
}

func mdxChunked(srv *xmlatest.Server, n int) *ssas.Chunked {
	c := chunked(srv, n)
	c.MDX = true
	return c
}

// Each empty chunk is told of as finished, with no row, before the first with
// rows as after it, and each chunk's statement is sent once.
func TestAnEmptyMDXChunkIsAFinishedChunkOfNoRows(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	// Each statement takes longer than a tick of a coarse clock, as Windows
	// has one, so that the time told is not zero.
	const each = 40 * time.Millisecond
	for i, regions := range [][]string{nil, nil, {"north", "south"}, nil, {"east"}} {
		srv.ReplyAfter(chunkOf(i), regionsSold(regions...), each)
	}
	c := mdxChunked(srv, 5)
	var mu sync.Mutex
	finished := map[string]int64{}
	c.Finished = func(value ssas.ChunkValue, rows int64, took time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		finished[value.String()] = rows
		if took < each/2 {
			t.Errorf("chunk %s took %s, want about %s", value, took, each)
		}
	}
	db, n, err := read(t, srv, c)
	if err != nil || n != 3 {
		t.Fatalf("Stage read %d rows, %v; want 3", n, err)
	}
	if got := fmt.Sprint(finished); got != "map[0:0 1:0 2:2 3:0 4:1]" {
		t.Errorf("the finished chunks: %s", got)
	}
	if got := table(t, db, "SELECT count(*), count(DISTINCT \""+regionAxis[0].Name+"\") FROM extract")[0]; !equal(got, []string{"3", "3"}) {
		t.Errorf("the extract table holds %v, want 3 rows of 3 regions", got)
	}
	if stats := srv.Stats(); stats.Statements != 5 {
		t.Errorf("the server saw %d statements, want 5", stats.Statements)
	}
}

// A chunk with no row that ends in an error is not an empty chunk. It is read
// again as any chunk is, wherever it stands, and is empty when that ends well.
func TestAnMDXChunkWithNoRowThatFailsIsNotAnEmptyOne(t *testing.T) {
	lost := xmlatest.AfterRows(regionsSold(), xmlatest.Exception(lockConflict))
	for _, at := range []int{0, 1} {
		t.Run(fmt.Sprintf("chunk %d", at), func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.Reply(chunkOf(1-at), regionsSold("north"))
			srv.InTurn(chunkOf(at), xmlatest.Turn{Document: lost}, xmlatest.Turn{Document: regionsSold()})
			c := mdxChunked(srv, 2)
			var told retries
			c.Retried = told.add
			if _, n, err := read(t, srv, c); err != nil || n != 1 {
				t.Errorf("Stage read %d rows, %v; want 1", n, err)
			}
			if got, want := told.values(), fmt.Sprintf("%d#1", at); got != want {
				t.Errorf("the retried attempts: %s, want %s", got, want)
			}

			srv.Reply(chunkOf(at), lost)
			_, _, err := read(t, srv, mdxChunked(srv, 2))
			var chunk *ssas.ChunkError
			if !errors.As(err, &chunk) || chunk.Value.String() != fmt.Sprint(at) || !strings.Contains(err.Error(), "after 3 attempts") {
				t.Errorf("the error is %v, want chunk value %d's after 3 attempts", err, at)
			}
		})
	}
}

// An MDX statement with no row axis has one row of measures for every chunk,
// and lacks nothing: the first chunk is not passed over.
func TestAnMDXStatementWithNoRowAxisIsReadAsItWas(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	for i := range 3 {
		name := xmlatest.ElementName(quantity[0].Name)
		srv.Reply(chunkOf(i), xmlatest.Rowset(quantity, fmt.Sprintf(`<%s xsi:type="xsd:int">%d</%[1]s>`, name, i)))
	}
	db, n, err := read(t, srv, mdxChunked(srv, 3))
	if err != nil || n != 3 {
		t.Fatalf("Stage read %d rows, %v; want 3", n, err)
	}
	if got := table(t, db, `SELECT sum("[Measures].[Quantity]") FROM extract`)[0]; !equal(got, []string{"3"}) {
		t.Errorf("the quantities add up to %v, want 3", got)
	}
}

// DAX is as it was: a result with no row has all its columns there, so a
// chunk that lacks one is refused, with a row or without.
func TestADAXChunkWithNoRowThatLacksAColumnIsRefused(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(chunkOf(0), regionsSold("north"))
	srv.Reply(chunkOf(1), regionsSold())
	_, _, err := read(t, srv, chunked(srv, 2))
	if err == nil || !strings.Contains(err.Error(), "chunk value 1: column 1 of the chunk's statement is [Measures].[Quantity]") {
		t.Errorf("the error is %v, want the columns' difference", err)
	}
}

// With every chunk empty, one that has other columns than the last is refused,
// and the error does not call the last one a chunk with a row.
func TestEmptyMDXChunksOfDifferentColumnsAreRefused(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(chunkOf(0), xmlatest.Rowset(nil))
	srv.Reply(chunkOf(1), regionsSold())
	_, _, err := read(t, srv, mdxChunked(srv, 2))
	if err == nil || !strings.Contains(err.Error(), "chunk value 0: ") || !strings.Contains(err.Error(), "in that of the last chunk value, 1, they are [Measures].[Quantity]") {
		t.Errorf("the error is %v, want chunk value 0's, compared with the last", err)
	}

	srv.Reply(chunkOf(1), xmlatest.Rowset(nil))
	c := mdxChunked(srv, 1)
	c.Chunks[0].Statement = chunkOf(1)
	if _, _, err = read(t, srv, c); err == nil || !strings.Contains(err.Error(), "no row and no column. NON EMPTY on the column axis") {
		t.Errorf("the error is %v, want that the chunk has no column", err)
	}
}
