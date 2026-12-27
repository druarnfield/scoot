package local_test

// A sheet laid out for a reader loads through a pipeline run (file sources
// spec #394, sections 6, 10 and 15; issue #415), tested at the engine
// interface: the layout keys of the excel block and of its columns, several
// tables of one sheet as several pipelines, and a workbook pipeline under
// group_replace and from an sftp source. Every workbook is generated here,
// under made-up names.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// workbooks is a project with one local file source, share, and the
// pipelines given, each by its name.
func workbooks(t *testing.T, f *testdb.Fixture, pipelines map[string]string) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, pipelines)
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

// rowsOf are the rows of a target table, each as one text, in their order.
func (s share) rowsOf(t *testing.T, table, columns, order string) []string {
	t.Helper()
	var out []string
	for _, r := range s.f.Query("SELECT CONCAT_WS(N' | ', " + columns + ") FROM " + s.f.Table(table) + " ORDER BY " + order) {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

// shop is a sheet of one shop's roster: the region in a cell above the
// table, a header two rows deep with merged cells, a team given once and
// blank below, and a heading over each block of rows.
func shop(b *workbooktest.Book, sheet, region string, rows ...[]any) {
	s := b.Sheet(sheet).
		Row(1, "Roster").
		Row(2, "Region:", region).
		Row(4, "Team", "Name", "Week 1", nil, "Hours").
		Row(5, nil, nil, "Mon", "Tue").
		Merge("A4:A5", "B4:B5", "C4:D4", "E4:E5")
	for i, row := range rows {
		s.Row(6+i, row...)
	}
}

func TestASheetLaidOutForAReaderLoadsThroughAPipelineRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := workbooks(t, f, map[string]string{
		"roster": "source: share\nfiles: roster-{year}.xlsx\nformat: excel\ntarget: " + f.Table("roster") + "\nstrategy: full\n" + `
excel:
  sheets: Shop {shop} from {opened}
  header_rows: 2
  every_row_has: [name]
  drop_rows: [On shift]
columns:
  region: {type: nvarchar(20), right_of: "Region:"}
  shift: {type: nvarchar(20), heading_in: team, like: "* shift"}
  team: {type: nvarchar(20), fill_down: true}
  name: nvarchar(30)
  monday: {type: nvarchar(3), header: Week 1 / Mon}
  tuesday: {type: nvarchar(3), header: ["Week ? / Tue", Tuesday], column: D}
  hours: {type: "decimal(5,2)", duration: hours}
  shop: int
  opened: {type: date, format: MMM yyyy}
  year: int
  at_row: {from: row_number}
`,
	})
	hours := func(serial string) workbooktest.Formatted {
		return workbooktest.Formatted{Number: serial, Format: "[h]:mm"}
	}
	b := workbooktest.New()
	b.Sheet("Read me").Row(1, "Team", "Name")
	shop(b, "Shop 7 from Mar 2019", "North",
		[]any{"Day shift"},
		[]any{"Inbound", "A. Trevanion", "E", "E", hours("3.1875")},
		[]any{nil, "R. Oduya", "L", nil, hours("1.5")},
		[]any{nil, "On shift", 2, 1},
		[]any{"Night shift"},
		[]any{"Outbound", "J. Whitlock", "N", "N", hours("3.3333333333333335")},
	)
	shop(b, "Shop 12 from Nov 2024", "South", []any{"Day shift"}, []any{"Inbound", "P. Lindqvist", "E", "E", hours("3.1666666666666665")})
	s.put(t, "roster-2026.xlsx", string(b.Bytes()))

	result, evs := s.run(t)
	loaded(t, result)
	sameLines(t, "the target holds", s.rowsOf(t, "roster", "region, shift, ISNULL(team, N'NULL'), name, monday, ISNULL(CONVERT(nvarchar(10), tuesday), N'NULL'), hours, shop, CONVERT(nvarchar(10), opened, 23), year, at_row", "shop, at_row"), []string{
		"North | Day shift | Inbound | A. Trevanion | E | E | 76.50 | 7 | 2019-03-01 | 2026 | 7",
		"North | Day shift | Inbound | R. Oduya | L | NULL | 36.00 | 7 | 2019-03-01 | 2026 | 8",
		"North | Night shift | Outbound | J. Whitlock | N | N | 80.00 | 7 | 2019-03-01 | 2026 | 11",
		"South | Day shift | Inbound | P. Lindqvist | E | E | 76.00 | 12 | 2024-11-01 | 2026 | 7",
	})
	// The name part of the sheet pattern has the type its entry gives, and
	// stands with the name part of files, before the from: column.
	sameLines(t, "the target's columns", targetColumns(t, f, "roster"), []string{
		"region nvarchar(20) NULL", "shift nvarchar(20) NULL", "team nvarchar(20) NULL", "name nvarchar(30) NULL", "monday nvarchar(3) NULL",
		"tuesday nvarchar(3) NULL", "hours decimal(5,2) NULL", "year int NULL", "shop int NULL", "opened date NULL", "at_row int NULL",
	})
	finished := eventsOf(evs, engine.EventFileFinished)
	if len(finished) != 1 || finished[0].RowsDropped == nil || *finished[0].RowsDropped != 4 {
		t.Fatalf("the workbook's event is %+v, want one with 4 rows dropped", finished)
	}
	if got, want := finished[0].Dropped, map[string]int64{"blank": 0, "repeated_header": 0, "heading": 3, "drop_rows: On shift": 1}; !sameCounts(got, want) {
		t.Errorf("dropped %v, want %v", got, want)
	}

	// A sheet whose name gives a name part what its type does not take
	// fails the run, and the target keeps its rows.
	shop(b, "Shop nine from Mar 2020", "East", []any{"Inbound", "K. Abernethy", "E", "E", hours("1")})
	s.put(t, "roster-2026.xlsx", string(b.Bytes()))
	result, _ = s.run(t)
	if said := fileRunFailed(t, result, engine.FailExtractFailed); !strings.Contains(said, `sheet "Shop nine from Mar 2020": the name part shop of the sheet's name is "nine", which is not a whole number written as digits alone`) {
		t.Errorf("the run failed with %s", said)
	}
	if rows := s.rowsOf(t, "roster", "shop, name", "name"); len(rows) != 4 {
		t.Errorf("the target holds %d rows after the failed run, want its 4", len(rows))
	}
}

func sameCounts(got, want map[string]int64) bool {
	if len(got) != len(want) {
		return false
	}
	for rule, rows := range want {
		if n, ok := got[rule]; !ok || n != rows {
			return false
		}
	}
	return true
}

func TestSeveralTablesOnOneSheetLoadAsSeveralPipelinesEachWithItsOwnRange(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	pipeline := func(target, block, columns string) string {
		return "source: share\nfiles: ops-week-*.xlsx\nformat: excel\ntarget: " + f.Table(target) + "\nstrategy: full\nexcel:\n" + block + "columns:\n" + columns
	}
	s := workbooks(t, f, map[string]string{
		"depots":    pipeline("depots", "  range: B:C\n  every_row_has: [depot]\n  ends_at: All depots\n", "  depot: nvarchar(20)\n  orders: int\n"),
		"incidents": pipeline("incidents", "  range: E3:F6\n  every_row_has: [ref]\n", "  ref: nvarchar(10)\n  depot: nvarchar(20)\n"),
		"carriers":  pipeline("carriers", "  excel_table: Carriers\n  every_row_has: [carrier]\n  drop_rows: [All carriers]\n", "  carrier: nvarchar(20)\n  cost: {type: \"decimal(9,2)\", column: D}\n"),
		"rates":     pipeline("rates", "  named_range: Rates\n  header_rows: 0\n  every_row_has: [zone]\n", "  zone: {type: nvarchar(5), column: F}\n  rate: {type: \"decimal(9,2)\", column: G}\n"),
	})
	b := workbooktest.New()
	b.Sheet("Week 45").
		Row(1, nil, "Operations, week 45").
		Row(3, nil, "Depot", "Orders", nil, "Ref", "Depot").
		Row(4, nil, "Kelso Street", 1412, nil, "INC-1", "Tarn Road").
		Row(5, nil, "Tarn Road", 906, nil, "INC-2", "Kelso Street").
		Row(6, nil, "All depots", 2318, nil, "INC-3", "Pier Nine").
		Row(9, nil, "Carrier", "Parcels", "Cost", nil, "A", 6.2).
		Row(10, nil, "Swiftway", 410, 2050.5, nil, "B", 8.9).
		Row(11, nil, "Own van", 90, 0, nil, "not a rate", "x").
		Row(12, nil, "All carriers", 500, 2050.5).
		Table("Carriers", "B9:D12", true)
	b.Name("Rates", "'Week 45'!$F$9:$G$10")
	s.put(t, "ops-week-45.xlsx", string(b.Bytes()))

	result, _ := s.run(t)
	if got, want := reasons(result), "carriers:succeeded depots:succeeded incidents:succeeded rates:succeeded"; got != want {
		t.Fatalf("the run: %s, want %s", got, want)
	}
	sameLines(t, "depots holds", s.rowsOf(t, "depots", "depot, orders", "depot"), []string{"Kelso Street | 1412", "Tarn Road | 906"})
	sameLines(t, "incidents holds", s.rowsOf(t, "incidents", "ref, depot", "ref"), []string{"INC-1 | Tarn Road", "INC-2 | Kelso Street", "INC-3 | Pier Nine"})
	sameLines(t, "carriers holds", s.rowsOf(t, "carriers", "carrier, cost", "carrier"), []string{"Own van | 0.00", "Swiftway | 2050.50"})
	sameLines(t, "rates holds", s.rowsOf(t, "rates", "zone, rate", "zone"), []string{"A | 6.20", "B | 8.90"})
}

// month is a workbook of one month's sales of one region.
func month(rows ...[]any) string {
	b := workbooktest.New()
	s := b.Sheet("Sales").Row(1, "Monthly sales").Row(3, "Shop", "Units")
	for i, row := range rows {
		s.Row(4+i, row...)
	}
	return string(b.Bytes())
}

func TestWorkbooksGroupedByANamePartOfFilesLoadUnderGroupReplace(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := workbooks(t, f, map[string]string{
		"sales": "source: share\nfiles: '{region}/sales-{month}.xlsx'\nformat: excel\ntarget: " + f.Table("sales") + "\nstrategy: group_replace\ngroup_by: [month]\n" +
			"excel:\n  every_row_has: [shop]\ncolumns:\n  shop: nvarchar(20)\n  units: int\n  month: {type: date, format: yyyy-MM}\n",
	})
	s.put(t, "north/sales-2026-10.xlsx", month([]any{"Shop 1", 4}))
	s.put(t, "south/sales-2026-10.xlsx", month([]any{"Shop 7", 9}))
	s.put(t, "north/sales-2026-11.xlsx", month([]any{"Shop 1", 6}, []any{"Shop 2", 5}))
	loaded(t, first(s.run(t)))
	held := func() []string {
		return s.rowsOf(t, "sales", "CONVERT(nvarchar(7), month, 23), region, shop, units", "month, region, shop")
	}
	sameLines(t, "the target holds", held(), []string{
		"2026-10 | north | Shop 1 | 4", "2026-10 | south | Shop 7 | 9", "2026-11 | north | Shop 1 | 6", "2026-11 | north | Shop 2 | 5",
	})

	// One workbook of October changes: the whole of October is read again,
	// the workbook that did not change with it, and November is left alone.
	s.put(t, "north/sales-2026-10.xlsx", month([]any{"Shop 1", 40}, []any{"Shop 3", 1}))
	result, evs := s.run(t)
	loaded(t, result)
	var read []string
	for _, ev := range eventsOf(evs, engine.EventFileFinished) {
		read = append(read, *ev.File)
	}
	sameLines(t, "the second run read", read, []string{"north/sales-2026-10.xlsx", "south/sales-2026-10.xlsx"})
	sameLines(t, "the target holds", held(), []string{
		"2026-10 | north | Shop 1 | 40", "2026-10 | north | Shop 3 | 1", "2026-10 | south | Shop 7 | 9", "2026-11 | north | Shop 1 | 6", "2026-11 | north | Shop 2 | 5",
	})
}

func TestAWorkbookIsFetchedFromAnSFTPServerAndRead(t *testing.T) {
	t.Parallel()
	r := newRemote(t, "in/sales-*.xlsx", "append")
	writeIn(t, r.dir, map[string]string{
		"pipelines/orders.yaml": "source: drop\nfiles: in/sales-*.xlsx\nformat: excel\ntarget: " + r.f.Table("orders") + "\nstrategy: append\n" +
			"excel:\n  header_rows: 2\n  every_row_has: [shop]\ncolumns:\n  shop: nvarchar(20)\n  units: {type: int, header: October / Units}\n  in_file: {from: file_name}\n",
	})
	b := workbooktest.New()
	b.Sheet("Sales").Row(1, "Monthly sales").Row(3, "Shop", "October").Row(4, nil, "Units", "Net").Row(5, "Shop 1", 4, 10.5).Row(6, "Shop 2", 5, 12).
		Merge("A3:A4", "B3:C3")
	r.put(t, "in/sales-10.xlsx", string(b.Bytes()), monday)
	r.put(t, "in/~$sales-10.xlsx", "not a workbook", monday)

	result, evs, err := runWith(t, env(r.vars), engine.RunRequest{ProjectDir: r.dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	loaded(t, result)
	sameLines(t, "the target holds", r.rowsOf(t, "orders", "shop, units, in_file", "shop"), []string{"Shop 1 | 4 | in/sales-10.xlsx", "Shop 2 | 5 | in/sales-10.xlsx"})
	if finished := eventsOf(evs, engine.EventFileFinished); len(finished) != 1 || *finished[0].File != "in/sales-10.xlsx" {
		t.Errorf("the run read %+v, want the one workbook", finished)
	}
	// The fetched copy is gone once the extract table is filled.
	if copies := r.copies(t); len(copies) != 0 {
		t.Errorf("fetched copies are left: %v", copies)
	}
}
