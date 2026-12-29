package local_test

// The warning of a loaded file that holds no row now sends the reader to
// --full-refresh, which fails where no matching file holds a row (the fix
// pass of file sources spec #394): the warning says so. Every file is
// generated here, under made-up names.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/fileread/parquettest"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestTheWarningOfALoadedFileWithNoRowSaysWhenAFullRefreshFails(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newGroups(t, f, "sales-{month}.parquet", "[month, order_no]", byMonthDate)
	writeIn(t, s.dir, map[string]string{
		"pipelines/sales.yaml": "source: share\nfiles: 'sales-{month}.parquet'\nformat: parquet\ntarget: " + f.Table("sales") +
			"\nstrategy: group_replace\ngroup_by: [month, units]\ncolumns:\n" + byMonthDate + "  order_no: {}\n  units: {}\n",
	})
	at := filepath.Join(s.root, "sales-2026-01.parquet")
	parquettest.Write(t, at, "SELECT 'A-1' AS order_no, 1 AS units")
	loaded(t, first(s.run(t)))
	parquettest.Write(t, at, "SELECT 'A-1' AS order_no, 1 AS units WHERE false")

	const want = "--full-refresh takes them out where a matching file still holds a row, and fails on an empty extract where none does"
	said := ""
	for _, w := range s.plan(t).Warnings {
		if w.Code == engine.WarnLoadedFilesEmpty {
			said = w.Message
		}
	}
	if !strings.Contains(said, want) {
		t.Errorf("the plan's warning says\n  %s\nwant it to say\n  %s", said, want)
	}
	// And so it does: the only matching file holds no row.
	result, _, err := runWith(t, env(s.vars), engine.RunRequest{ProjectDir: s.dir, FullRefresh: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := result.Pipelines[0]; p.Error == nil || p.Error.Code != engine.FailEmptyExtract {
		t.Errorf("the full refresh ended with %+v, want empty_extract", p.Error)
	}
	theyAre(t, "after the full refresh that failed the target holds", s.salesHeld(), "A-1:1")
}
