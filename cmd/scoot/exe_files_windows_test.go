package main_test

// scoot.exe over data files on Windows (file sources spec #394): the built
// program run as a process, as in exe_windows_test.go, with a local file
// source into the SQL Server of SCOOT_TEST_MSSQL_*. Every data file is made
// here, under made-up names.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

// exeDrop is a folder of data files, and a project whose one pipeline,
// orders, reads them through a local source into the table orders.
type exeDrop struct {
	f         *testdb.Fixture
	dir, root string
}

// newExeDrop makes both, each in the folder given, which it makes. The
// pipeline is given without its source and its target.
func newExeDrop(t *testing.T, f *testdb.Fixture, dir, root, pipeline string) exeDrop {
	t.Helper()
	d := exeDrop{f: f, dir: dir, root: root}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	// The root as Windows writes it, with backslashes, which single quotes
	// in YAML leave alone.
	made := imageProject(t, f, map[string]string{
		"orders": "source: share\ntarget: " + f.Table("orders") + "\n" + pipeline,
	}, map[string]string{"sources/share.yaml": "type: local\nroot: '" + root + "'\n"})
	if err := os.CopyFS(dir, os.DirFS(made)); err != nil {
		t.Fatal(err)
	}
	return d
}

// put writes a data file, by its name under the root.
func (d exeDrop) put(t *testing.T, name, content string) {
	t.Helper()
	path := filepath.Join(d.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run runs the pipeline in the project's directory, and is loaded's check of
// it.
func (d exeDrop) run(t *testing.T, what, said string) {
	t.Helper()
	loaded(t, what, runExe(t, d.dir, d.f.Env(), "run"), said)
}

// loaded checks that a run succeeded and that the closing line of its
// pipeline says the text given.
func loaded(t *testing.T, what string, r result, said string) {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("%s: exit %d, want 0:\n%s", what, r.code, r.stderr)
	}
	lines := logLines(t, r)
	if closing := lines[len(lines)-1]; !strings.HasSuffix(closing[2], ": 1 succeeded") {
		t.Errorf("%s: closing line: %v", what, closing)
	}
	for _, line := range lines {
		if line[1] == "orders" && strings.HasPrefix(line[2], "succeeded: ") {
			if !strings.Contains(line[2], said) {
				t.Errorf("%s: the pipeline's closing line is %q, want it to say %q", what, line[2], said)
			}
			return
		}
	}
	t.Errorf("%s: no closing line of the pipeline:\n%s", what, r.stderr)
}

// holds checks the target's rows, each the text the expression makes of it,
// in the order of their order numbers.
func (d exeDrop) holds(t *testing.T, when, row string, want ...string) {
	t.Helper()
	var got []string
	for _, r := range d.f.Query("SELECT " + row + " FROM " + d.f.Table("orders") + " ORDER BY order_no") {
		got = append(got, mssql.String(r[0]))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s the target holds\n%s\nwant\n%s", when, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// ordersPipeline is an append of the CSV files that fit a pattern.
func ordersPipeline(files string) string {
	return "files: " + files + `
format: csv
strategy: append
columns:
  order_no: nvarchar(20)
  shop: nvarchar(20)
  units: int
`
}

const orderRow = "CONCAT_WS(N' ', order_no, ISNULL(shop, N'NULL'), units)"

// One file ends its lines as Windows does and the others as Linux does.
func TestExeLoadsEachCSVFileOfAFolderOnce(t *testing.T) {
	exe(t)
	d := newExeDrop(t, testdb.New(t), t.TempDir(), t.TempDir(), ordersPipeline("orders-*.csv"))
	d.put(t, "orders-1.csv", "Order No,Shop,Units\r\nA-0001,Café,3\r\nA-0002,,5\r\n")
	d.put(t, "orders-2.csv", "Order No,Shop,Units\nA-0003,North,7\n")
	d.put(t, "returns-1.csv", "Order No,Shop,Units\nR-0001,North,1\n")

	d.run(t, "the first run", "; from 2 data files")
	two := []string{"A-0001 Café 3", "A-0002 NULL 5", "A-0003 North 7"}
	d.holds(t, "after the first run", orderRow, two...)

	d.run(t, "the second run", "no new data file: the 2 matching files are loaded already")
	d.holds(t, "after the second run", orderRow, two...)

	d.put(t, "orders-3.csv", "Order No,Shop,Units\nA-0004,South,9\n")
	d.run(t, "the run after one more file", "; 1 new data file, 2 left out as loaded")
	d.holds(t, "after the third run", orderRow, append(two, "A-0004 South 9")...)
}

func TestExeLoadsAWorkbook(t *testing.T) {
	exe(t)
	d := newExeDrop(t, testdb.New(t), t.TempDir(), t.TempDir(), `files: orders-*.xlsx
format: excel
excel:
  sheet: Orders
  every_row_has: [order_no, units]
  drop_rows: [Total *]
  ends_at: All shops
strategy: append
columns:
  order_no: nvarchar(20)
  order_date: date
  units: int
  net_sales: "decimal(18,2)"
`)
	b := workbooktest.New()
	b.Sheet("Notes").Row(1, "Made for a test")
	b.Sheet("Orders").
		Row(1, "Orders of November").
		Row(3, "Order No", "Order Date", "Units", "Net Sales").
		Row(4, "A-0001", workbooktest.Formatted{Number: "46328", Format: "dd/mm/yyyy"}, 4, 12.34).
		Row(5, "Total North", nil, 4, 12.34).
		Row(6, "A-0002", nil, 5, nil).
		Row(7, "All shops", nil, 9, 12.34).
		Row(8, "Not an order")
	d.put(t, "orders-11.xlsx", string(b.Bytes()))

	d.run(t, "the run", "; from 1 data file")
	d.holds(t, "after the run", "CONCAT_WS(N' ', order_no, ISNULL(CONVERT(nvarchar(10), order_date, 23), N'NULL'), units, ISNULL(CONVERT(nvarchar(20), net_sales), N'NULL'))",
		"A-0001 2026-11-02 4 12.34", "A-0002 NULL 5 NULL")
}

// The project and the root are on paths with a space in them, and the root
// is written with backslashes. The files pattern has `/` between folders on
// every machine, as docs/reference/data-files.md says, and so has the name a file is
// recorded and loaded by.
func TestExeReadsSubfoldersOnPathsWithASpace(t *testing.T) {
	exe(t)
	d := newExeDrop(t, testdb.New(t), filepath.Join(t.TempDir(), "month end"), filepath.Join(t.TempDir(), "sales share"),
		ordersPipeline("north shops/**/{month}/orders-*.csv")+"  source_file: {from: file_name}\n")
	d.put(t, "north shops/2026/11/orders-1.csv", "Order No,Shop,Units\nA-0001,North,3\n")
	d.put(t, "north shops/12/orders 2.csv", "Order No,Shop,Units\nR-0001,North,1\n")
	d.put(t, "north shops/12/orders-2.csv", "Order No,Shop,Units\nA-0002,North,5\n")
	d.put(t, "south shops/12/orders-3.csv", "Order No,Shop,Units\nS-0001,South,7\n")

	const row = "CONCAT_WS(N' ', order_no, month, source_file)"
	want := []string{"A-0001 11 north shops/2026/11/orders-1.csv", "A-0002 12 north shops/12/orders-2.csv"}
	d.run(t, "the run in the project's directory", "; from 2 data files")
	d.holds(t, "after the first run", row, want...)

	r := runExe(t, t.TempDir(), d.f.Env(), "run", "--project-dir", d.dir)
	loaded(t, "the run from elsewhere", r, "no new data file: the 2 matching files are loaded already")
	d.holds(t, "after the second run", row, want...)
}

// Two runs of one pipeline started together: one takes the target's lock,
// and the other finds it held and fails at once with exit code 1, as
// docs/how-to/recover-from-a-failed-run.md says. The test holds the target table until the second
// has ended, so the first cannot be over before the second asks.
func TestExeTwoRunsTogetherLoadAFileOnce(t *testing.T) {
	path := exe(t)
	f := testdb.New(t)
	d := newExeDrop(t, f, t.TempDir(), t.TempDir(), ordersPipeline("orders-*.csv"))
	d.put(t, "orders-1.csv", "Order No,Shop,Units\nA-0001,North,3\n")
	d.run(t, "the run that makes the target", "; from 1 data file")
	d.put(t, "orders-2.csv", "Order No,Shop,Units\nA-0002,North,5\n")

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	reader, err := f.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()
	if _, err := reader.Exec(ctx, "SELECT TOP 0 * FROM "+f.Table("orders")+" WITH (TABLOCKX, HOLDLOCK)"); err != nil {
		t.Fatal(err)
	}

	type ended struct {
		result
		err error
	}
	ends := make(chan ended, 2)
	for range 2 {
		var stdout, stderr bytes.Buffer
		cmd := exec.Command(path, "run")
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = d.dir, exeEnv(f.Env()), &stdout, &stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("start a run: %v", err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		go func() {
			err := cmd.Wait()
			ends <- ended{result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}, err}
		}()
	}
	next := func(which string) result {
		t.Helper()
		select {
		case e := <-ends:
			var exit *exec.ExitError
			if e.err != nil && !errors.As(e.err, &exit) {
				t.Fatalf("scoot.exe: %v", e.err)
			}
			return e.result
		case <-time.After(45 * time.Second):
			t.Fatalf("%s run to end had not ended within 45 seconds", which)
			return result{}
		}
	}

	refused := next("the first")
	if refused.code != 1 {
		t.Errorf("the run that found the lock held: exit %d, want 1:\n%s", refused.code, refused.stderr)
	}
	if want := " ERROR orders failed: target_lock_held: another run holds the lock on "; !strings.Contains(refused.stderr, want) {
		t.Errorf("the run that found the lock held does not say %q:\n%s", want, refused.stderr)
	}
	lines := logLines(t, refused)
	if closing := lines[len(lines)-1]; !strings.HasSuffix(closing[2], ": 0 succeeded, 1 failed") {
		t.Errorf("the closing line of the run that found the lock held: %v", closing)
	}

	reader.Rollback()
	loaded(t, "the run that held the lock", next("the second"), "; 1 new data file, 1 left out as loaded")
	d.holds(t, "after both runs", orderRow, "A-0001 North 3", "A-0002 North 5")
}
