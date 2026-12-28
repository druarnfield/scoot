package extract_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The design size of a sheet, and the longest its extract may take.
const (
	excelFloorRows = 400_000
	excelFloor     = 60 * time.Second
)

// ledgerColumns are the 30 columns of the generated ledger as a pipeline
// declares them, and ledgerTypes the DuckDB type of each.
func ledgerColumns() (columns []extract.FileColumn, types []string) {
	add := func(name, declared, duckType string) {
		columns = append(columns, extract.FileColumn{Name: name, Type: declared, Nullable: true})
		types = append(types, duckType)
	}
	add("entry", "varchar(11)", "VARCHAR")
	add("posted", "date", "DATE")
	add("period", "int", "INTEGER")
	for _, name := range []string{"company", "account", "cost_centre", "supplier", "document"} {
		add(name, "varchar(20)", "VARCHAR")
	}
	add("line_text", "nvarchar(60)", "VARCHAR")
	for _, name := range []string{"debit", "credit", "net"} {
		add(name, "decimal(18,2)", "DECIMAL(18,2)")
	}
	for i := range 12 {
		add("analysis_"+strconv.Itoa(i+1), "nvarchar(20)", "VARCHAR")
	}
	for i := range 6 {
		add("quantity_"+strconv.Itoa(i+1), "decimal(18,2)", "DECIMAL(18,2)")
	}
	return columns, types
}

// The Excel read floor (file sources spec #394, section 26; ADR 0027): the
// generated ledger, a sheet of 400,000 rows by 30 columns with titles above
// it, a blank row between months and a total below, through the extract stage
// of a pipeline that declares it: the workbook hashed, opened, read and
// converted, to its last row in the extract table. It is read five times,
// each into a DuckDB of its own, and every read must land the table the
// generator says the ledger holds. The figure is the middle one of the five
// times (docs/maintainers/benchmarks.md has what the floor was set from).
//
// Beside it stands the most memory the process held, DuckDB's and with it the
// extract table included, as Linux counts it.
//
// It is a measurement, so it runs only when asked, with the ledger's folder in
// SCOOT_EXCEL_FLOOR_LEDGER and its rows in SCOOT_EXCEL_FLOOR_ROWS. `make
// test-excel-read-floor` makes the ledger and runs it, and the workflow "Excel
// read floor" runs that on a GitHub runner, started by hand. The floor is a
// time, so it is held for the design size alone, and a development machine's
// figure is not the floor's.
func TestExcelReadFloor(t *testing.T) {
	dir, asked := os.Getenv("SCOOT_EXCEL_FLOOR_LEDGER"), os.Getenv("SCOOT_EXCEL_FLOOR_ROWS")
	if dir == "" && asked == "" {
		t.Skip("a measurement: make test-excel-read-floor makes the ledger and runs it")
	}
	rows, err := strconv.Atoi(asked)
	if err != nil || rows <= 0 {
		t.Fatalf("SCOOT_EXCEL_FLOOR_ROWS is %q, not a number of rows", asked)
	}
	const rounds, workbook = 5, "ledger-2026.xlsx"
	info, err := os.Stat(filepath.Join(dir, workbook))
	if err != nil {
		t.Fatal(err)
	}

	var stage, reader []time.Duration
	var held []uint64
	var table uint64
	for range rounds {
		read := extractLedger(t, dir, workbook, rows)
		stage, reader, held, table = append(stage, read.stage), append(reader, read.reader), append(held, read.held), read.table
	}
	t.Logf("the extract stage %v, of it the reader %v, memory %v", stage, reader, held)

	slices.Sort(stage)
	slices.Sort(reader)
	middle, within := stage[rounds/2], "yes"
	switch {
	case rows != excelFloorRows:
		within = "not held: it is for the design size"
	case middle > excelFloor:
		within = "**no**"
	}
	seconds := func(d time.Duration) string { return fmt.Sprintf("%.2f s", d.Seconds()) }
	memory := "not read"
	if most := slices.Max(held); most > 0 {
		memory = fmt.Sprintf("%d MiB", most>>20)
	}
	report := fmt.Sprintf("## Excel read floor\n\nThe ledger read %d times on %d cores (%s). The figure is the middle one of the times of the extract stage: the workbook hashed, opened, read and converted, to its last row in the extract table. The floor is %s for %d rows.\n\n"+
		"| rows | columns | workbook | extract stage, middle (least to most) | of it from opening the workbook, middle | most memory held, the extract table included | the extract table | within the floor |\n|---|---|---|---|---|---|---|---|\n"+
		"| %d | %d | %d MiB | %s (%s to %s) | %s | %s | %d MiB | %s |\n",
		rounds, runtime.GOMAXPROCS(0), processor(), seconds(excelFloor), excelFloorRows,
		rows, 30, info.Size()>>20, seconds(middle), seconds(stage[0]), seconds(stage[rounds-1]), seconds(reader[rounds/2]), memory, table>>20, within)
	t.Log("\n" + report)
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if err := os.WriteFile(summary, []byte(report), 0o644); err != nil {
			t.Errorf("write the job's summary: %v", err)
		}
	}
	if rows == excelFloorRows && middle > excelFloor {
		t.Errorf("the extract stage of the ledger takes %s, over the floor of %s", seconds(middle), seconds(excelFloor))
	}
}

// ledgerRead is what one read of the ledger took: the whole extract stage, the
// part of it from opening the workbook on, the most memory the process held
// meanwhile (0 where that cannot be read) and what the extract table takes.
type ledgerRead struct {
	stage, reader time.Duration
	held, table   uint64
}

// extractLedger reads the ledger once, and checks what landed.
func extractLedger(t *testing.T, dir, workbook string, rows int) (read ledgerRead) {
	t.Helper()
	ctx := context.Background()
	db, err := duck.Open(ctx, duck.Options{TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	src := &project.Source{Name: "share", Type: project.SourceLocal, Local: &project.LocalSource{Root: literal(dir)}}
	conn, err := extract.Connect(ctx, db, src, noVariables, extract.ConnectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	columns, types := ledgerColumns()
	query, err := conn.Open(ctx, extract.Query{Files: &extract.Files{
		Pattern: workbook, Format: project.FormatExcel, Columns: columns,
		Excel: extract.ExcelKeys{Sheet: "Ledger", EveryRowHas: []string{"entry"}, EndsAt: "Total"},
	}}, extract.Options{Progress: extract.Progress{FileFinished: func(f extract.FileRead) { read.reader = f.Took }}})
	if err != nil {
		t.Fatal(err)
	}

	// What the round before left goes back to the system first.
	debug.FreeOSMemory()
	forgetMostHeld()
	started := time.Now()
	landed, err := query.Extract(ctx, "landed")
	read.stage, read.held = time.Since(started), mostHeld()
	if err != nil {
		t.Fatal(err)
	}
	if landed != int64(rows) {
		t.Fatalf("%d rows landed, want %d", landed, rows)
	}
	if err := db.QueryRowContext(ctx, "SELECT CAST(sum(memory_usage_bytes) AS UBIGINT) FROM duckdb_memory()").Scan(&read.table); err != nil {
		t.Fatal(err)
	}

	typed := make([]string, len(columns))
	for i, c := range columns {
		typed[i] = sqltext.String(c.Name) + ": " + sqltext.String(types[i])
	}
	expected := filepath.Join(dir, strings.TrimSuffix(workbook, ".xlsx")+".expected.csv")
	if _, err := db.ExecContext(ctx, fmt.Sprintf("CREATE TABLE expected AS SELECT * FROM read_csv(%s, auto_detect = false, header = true, delim = ',', quote = '\"', escape = '\"', columns = {%s})",
		sqltext.String(expected), strings.Join(typed, ", "))); err != nil {
		t.Fatal(err)
	}
	var differ int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM landed l POSITIONAL JOIN expected e WHERE l IS DISTINCT FROM e").Scan(&differ); err != nil {
		t.Fatal(err)
	}
	if differ != 0 {
		t.Fatalf("%d rows that landed are not the ledger's expected ones", differ)
	}
	return read
}

// forgetMostHeld has Linux count the most memory this process held from now
// on. Where it cannot, mostHeld is of the process's whole life.
func forgetMostHeld() { _ = os.WriteFile("/proc/self/clear_refs", []byte("5"), 0) }

// mostHeld is the most memory this process held at once, DuckDB's included,
// in bytes; 0 on a system that is not Linux.
func mostHeld() uint64 {
	of := strings.Fields(procLine("/proc/self/status", "VmHWM:"))
	if len(of) == 0 {
		return 0
	}
	kib, _ := strconv.ParseUint(of[0], 10, 64)
	return kib << 10
}

// processor is the processor's name as Linux gives it: a time is compared
// between runners by it.
func processor() string {
	name := procLine("/proc/cpuinfo", "model name")
	if name == "" {
		return "processor not known"
	}
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), ":"))
}

// procLine is what follows a field's name in the first line of a file of
// /proc that starts with it.
func procLine(file, field string) string {
	text, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(text)) {
		if rest, ok := strings.CutPrefix(line, field); ok {
			return rest
		}
	}
	return ""
}
