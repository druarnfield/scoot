package state_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// What a pipeline run of a pipeline that reads data files records (file
// sources spec #394, section 23): its source kind, an empty source object,
// its file pattern and the counts of its files.
func TestAFilePipelinesRunRecordsItsPatternAndItsFileCounts(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	if state.Version < 5 {
		t.Fatalf("the state schema is at version %d: the columns of a file pipeline came with version 5", state.Version)
	}
	run := state.Run{ID: "01890000-0000-7000-8000-00000000f11e", Project: "p", Environment: "dev", EngineVersion: "dev"}
	if _, err := state.StartRun(ctx, srv.Server(), run); err != nil {
		t.Fatal(err)
	}
	files := state.PipelineRun{RunID: run.ID, Pipeline: "orders", Target: "db.stg.orders", Strategy: "full", Declaration: state.Declaration{
		Fingerprint: strings.Repeat("a", 64), Source: "share", SourceKind: "local", FilePattern: "2026/orders.csv",
	}}
	table := state.PipelineRun{RunID: run.ID, Pipeline: "customers", Target: "db.stg.customers", Strategy: "full", Declaration: state.Declaration{
		Fingerprint: strings.Repeat("b", 64), Source: "erp", SourceKind: "sqlserver", SourceObject: "dbo.customers",
	}}
	for _, p := range []state.PipelineRun{files, table} {
		if err := state.StartPipelineRun(ctx, srv.Server(), p); err != nil {
			t.Fatal(err)
		}
	}
	row := func(pipeline string) string {
		t.Helper()
		rows, err := srv.Query(ctx, `SELECT source_kind, source_object, file_pattern, files_listed, files_matched, files_read, files_left_out, rows_dropped
FROM _scoot.pipeline_runs WHERE pipeline = N'`+pipeline+`'`)
		if err != nil || len(rows) != 1 {
			t.Fatalf("the row of %s: %v, %v", pipeline, rows, err)
		}
		var out []string
		for _, v := range rows[0] {
			if mssql.Null(v) {
				out = append(out, "NULL")
			} else {
				out = append(out, fmt.Sprintf("%q", fmt.Sprint(v)))
			}
		}
		return strings.Join(out, " ")
	}
	// The source object is empty, and not missing: a file pipeline has none.
	if got, want := row("orders"), `"local" "" "2026/orders.csv" NULL NULL NULL NULL NULL`; got != want {
		t.Errorf("a file pipeline's row when it starts is\n%s\nwant\n%s", got, want)
	}

	if err := state.FilesListed(ctx, srv.Server(), run.ID, "orders", state.FileCounts{Listed: 36, Matched: 3, LeftOut: 1}); err != nil {
		t.Fatal(err)
	}
	if got, want := row("orders"), `"local" "" "2026/orders.csv" "36" "3" NULL "1" NULL`; got != want {
		t.Errorf("once its files are listed the row is\n%s\nwant\n%s", got, want)
	}
	total := int64(9)
	if err := state.Succeed(ctx, srv.Server(), run.ID, "orders", state.Success{RowsExtracted: 9, RowsInserted: 9, TotalRows: &total, Files: &state.FilesRead{Read: 2, RowsDropped: 0}}); err != nil {
		t.Fatal(err)
	}
	if err := state.Succeed(ctx, srv.Server(), run.ID, "customers", state.Success{RowsExtracted: 4, RowsInserted: 4, TotalRows: &total}); err != nil {
		t.Fatal(err)
	}
	if got, want := row("orders"), `"local" "" "2026/orders.csv" "36" "3" "2" "1" "0"`; got != want {
		t.Errorf("once it succeeded the row is\n%s\nwant\n%s", got, want)
	}
	// All are NULL for any other source.
	if got, want := row("customers"), `"sqlserver" "dbo.customers" NULL NULL NULL NULL NULL NULL`; got != want {
		t.Errorf("a database pipeline's row is\n%s\nwant\n%s", got, want)
	}

	_, recorded, err := state.ReadRun(ctx, srv.Server(), "p", "dev", run.ID)
	if err != nil || len(recorded) != 2 {
		t.Fatalf("ReadRun: %d pipeline runs, %v", len(recorded), err)
	}
	customers, orders := recorded[0], recorded[1]
	text := func(s *string) string {
		if s == nil {
			return "nil"
		}
		return fmt.Sprintf("%q", *s)
	}
	count := func(n *int64) string {
		if n == nil {
			return "nil"
		}
		return fmt.Sprint(*n)
	}
	values := func(r state.Recorded) string {
		return strings.Join([]string{text(r.SourceKind), text(r.SourceObject), text(r.FilePattern),
			count(r.FilesListed), count(r.FilesMatched), count(r.FilesRead), count(r.FilesLeftOut), count(r.RowsDropped)}, " ")
	}
	if got, want := values(orders), `"local" "" "2026/orders.csv" 36 3 2 1 0`; got != want {
		t.Errorf("status reads a file pipeline's run as\n%s\nwant\n%s", got, want)
	}
	if got, want := values(customers), `"sqlserver" "dbo.customers" nil nil nil nil nil nil`; got != want {
		t.Errorf("status reads a database pipeline's run as\n%s\nwant\n%s", got, want)
	}
	// Nothing of either is "not recorded": an empty source object is what a
	// file pipeline has, and a database pipeline has no file pattern.
	for _, r := range recorded {
		if len(r.NotRecorded) != 0 {
			t.Errorf("%s: not recorded: %v", r.Pipeline, r.NotRecorded)
		}
	}
}

// A file pipeline's run made by an engine too old to record a file pattern
// cannot be: no engine before the column read a data file. The row of one
// whose pattern is missing all the same says so.
func TestAFilePipelinesRunWithNoPatternSaysItWasNotRecorded(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	run := state.Run{ID: "01890000-0000-7000-8000-00000000f12e", Project: "p", Environment: "dev", EngineVersion: "dev"}
	if _, err := state.StartRun(ctx, srv.Server(), run); err != nil {
		t.Fatal(err)
	}
	p := state.PipelineRun{RunID: run.ID, Pipeline: "orders", Target: "db.stg.orders", Strategy: "full", Declaration: state.Declaration{
		Fingerprint: strings.Repeat("a", 64), Source: "share", SourceKind: "local", FilePattern: "orders.csv",
	}}
	if err := state.StartPipelineRun(ctx, srv.Server(), p); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Exec(ctx, "UPDATE _scoot.pipeline_runs SET file_pattern = NULL"); err != nil {
		t.Fatal(err)
	}
	_, recorded, err := state.ReadRun(ctx, srv.Server(), "p", "dev", run.ID)
	if err != nil || len(recorded) != 1 {
		t.Fatalf("ReadRun: %d pipeline runs, %v", len(recorded), err)
	}
	if got := strings.Join(recorded[0].NotRecorded, " "); got != "file_pattern" {
		t.Errorf("not recorded: %q, want file_pattern", got)
	}
}
