package local_test

// File columns (ADR 0024, file sources spec #394, section 6; issue #401), at
// the engine interface.

import (
	"compress/gzip"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestFileColumnsLoadBesideTheData(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "drop/{region}/{shop}/{month}.csv*", `  source_row: {from: row_number, nullable: false}
  month: {type: date, format: yyyy-MM, nullable: false}
  shop: int
  source_file: {from: file_name, type: nvarchar(200)}
clustered_index: [month, source_file, source_row]
`)
	s.put(t, "drop/north/007/2026-10.csv", "order_no,units\nA-1,1\n\"A\n-2\",2\n\nA-3,3\n")
	var packed strings.Builder
	zip := gzip.NewWriter(&packed)
	_, _ = zip.Write([]byte("units,order_no\n4,B-1\n5,B-2\n"))
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	s.put(t, "drop/it's/12/2026-11.csv.gz", packed.String())

	entry := s.plan(t)
	var definition []string
	for _, c := range entry.Definition {
		null := " NULL"
		if !c.Nullable {
			null = " NOT NULL"
		}
		definition = append(definition, c.Column+" "+c.Type+null)
	}
	// The data's columns, the name parts in the pattern's order, and then
	// the from: columns as listed.
	sameLines(t, "the planned definition is", definition, []string{
		"order_no nvarchar(20) NULL", "units int NULL", "region nvarchar(450) NULL", "shop int NULL", "month date NOT NULL",
		"source_row int NOT NULL", "source_file nvarchar(200) NULL",
	})

	loaded(t, first(s.run(t)))
	rows := func() []string {
		return s.lines(`SELECT CONCAT_WS(N' | ', REPLACE(order_no, NCHAR(10), N'/'), units, region, shop, CONVERT(nchar(10), month, 23), source_row, source_file)
FROM ` + f.Table("sales") + ` ORDER BY month, source_row`)
	}
	want := []string{
		"A-1 | 1 | north | 7 | 2026-10-01 | 1 | drop/north/007/2026-10.csv", "A/-2 | 2 | north | 7 | 2026-10-01 | 2 | drop/north/007/2026-10.csv",
		"A-3 | 3 | north | 7 | 2026-10-01 | 3 | drop/north/007/2026-10.csv",
		"B-1 | 4 | it's | 12 | 2026-11-01 | 1 | drop/it's/12/2026-11.csv.gz", "B-2 | 5 | it's | 12 | 2026-11-01 | 2 | drop/it's/12/2026-11.csv.gz",
	}
	sameLines(t, "the target holds", rows(), want)
	// The live table is the definition: a second run finds no change.
	if again := s.plan(t); len(again.DefinitionChanges) != 0 || again.Block != nil {
		t.Errorf("the second plan has the changes %+v and the block %+v, want neither", again.DefinitionChanges, again.Block)
	}
	loaded(t, first(s.run(t)))
	sameLines(t, "after a second run the target holds", rows(), want)
}

func TestANamePartThatDoesNotFitItsTypeStopsTheRunBeforeAnythingIsRead(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "sales-{month}.csv", "  month: {type: date, format: yyyy-MM}\n")
	s.put(t, "sales-2026-10.csv", "order_no,units\nA-1,1\n")
	s.put(t, "sales-2026-13.csv", "order_no,units\nA-2,1\n")
	s.put(t, "sales-total.csv", "order_no,units\nA-3,1\n")
	entry := s.plan(t)
	if entry.Block == nil || entry.Block.Code != engine.BlockInvalidNamePart {
		t.Fatalf("the plan's block is %+v, want invalid_name_part", entry.Block)
	}
	for _, want := range []string{
		"the names of 2 matching files", `sales-2026-13.csv, month "2026-13" is no date of the calendar, read as yyyy-MM`, `sales-total.csv, month "total" does not fit the format yyyy-MM`,
	} {
		if !strings.Contains(entry.Block.Message, want) {
			t.Errorf("the block lacks\n  %s\nit is\n  %s", want, entry.Block.Message)
		}
	}
	result, evs := s.run(t)
	if message := fileRunFailed(t, result, engine.BlockInvalidNamePart); message != entry.Block.Message {
		t.Errorf("the run failed with\n  %s\nand the plan is blocked with\n  %s", message, entry.Block.Message)
	}
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished {
			t.Errorf("the data file %s was read", *ev.File)
		}
	}
	if exists(t, f, "sales") {
		t.Error("the target was created")
	}
}

func TestAFileNameLongerThanItsColumnFailsTheCheck(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "*.csv", "  source_file: {from: file_name, type: nvarchar(10)}\n")
	s.put(t, "sales-2026-10.csv", "order_no,units\nA-1,1\n")
	message := fileRunFailed(t, first(s.run(t)), engine.FailCheckFailed)
	if !strings.Contains(message, "source_file") || !strings.Contains(message, "sales-2026-10.csv") {
		t.Errorf("the failure is %s, want one that names the column and the name", message)
	}
}

// A loaded file's name is held to the declared type as a new one's is, and a
// file column added later is NULL on the rows of loaded files.
func TestFileColumnsUnderAppend(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "sales-*.csv", "")
	pipeline := func(files, more string) {
		writeIn(t, s.dir, map[string]string{
			"pipelines/sales.yaml": "source: share\nfiles: '" + files + "'\nformat: csv\ntarget: " + f.Table("sales") + "\nstrategy: append\n" + salesColumns + more,
		})
	}
	pipeline("sales-*.csv", "")
	s.put(t, "sales-one.csv", "order_no,units\nA-1,1\n")
	loaded(t, first(s.run(t)))

	pipeline("sales-*.csv", "  source_file: {from: file_name}\n  source_row: {from: row_number}\n")
	s.put(t, "sales-two.csv", "order_no,units\nA-2,2\n")
	loaded(t, first(s.run(t)))
	sameLines(t, "the target holds", s.lines(`SELECT CONCAT_WS(N' | ', order_no, ISNULL(source_file, N'NULL'), ISNULL(CONVERT(nvarchar(10), source_row), N'NULL')) FROM `+f.Table("sales")+` ORDER BY order_no`), []string{
		"A-1 | NULL | NULL", "A-2 | sales-two.csv | 1",
	})

	pipeline("sales-{n}.csv", "  source_file: {from: file_name}\n  source_row: {from: row_number}\n  n: int\n")
	message := fileRunFailed(t, first(s.run(t)), engine.BlockInvalidNamePart)
	if !strings.Contains(message, `sales-one.csv, n "one" is not a whole number written as digits alone`) {
		t.Errorf("the failure is %s, want one that names the loaded file sales-one.csv", message)
	}
}
