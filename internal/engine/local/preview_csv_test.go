package local_test

// scoot preview for CSV (file sources spec #394, section 22; issue #403), at
// the engine interface. No test here has a database: a preview needs the
// source and reads no environment. That its words are a run's is held
// against a run in preview_run_test.go.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	p "github.com/druarnfield/scoot/internal/fileread/parquettest"
)

// previewed is a project whose one pipeline, orders, reads files of a local
// source, share. Its environment's variables are never set.
type previewed struct{ dir, root string }

func newPreviewed(t *testing.T, pipeline string) previewed {
	t.Helper()
	return previewed{root: t.TempDir(), dir: writeProject(t, map[string]string{
		"scoot_project.yaml":    "name: demo\nengine: 0.0.0\ndefault_environment: dev\nenvironments:\n  dev:\n    host: {env: NO_SUCH_HOST}\n    port: 1433\n    database: Demo\n    user: {env: NO_SUCH_USER}\n    password: {env: NO_SUCH_PASSWORD}\n",
		"sources/share.yaml":    "type: local\nroot: {env: SHARE_ROOT}\n",
		"pipelines/orders.yaml": "source: share\ntarget: dbo.orders\nstrategy: full\n" + pipeline,
	})}
}

func (s previewed) put(t *testing.T, name, content string) {
	t.Helper()
	writeIn(t, s.root, map[string]string{name: content})
}

func (s previewed) preview(req engine.PreviewRequest) (engine.PreviewResult, error) {
	req.ProjectDir, req.Pipeline = s.dir, "orders"
	return local.New(engine.Options{LookupEnv: env(map[string]string{"SHARE_ROOT": s.root})}).Preview(context.Background(), req)
}

func (s previewed) shown(t *testing.T, req engine.PreviewRequest) engine.PreviewResult {
	t.Helper()
	r, err := s.preview(req)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func orNone(s *string) string {
	if s == nil {
		return "-"
	}
	return *s
}

// columnLines are a preview's columns, each as name | from | in the file |
// position | value | declared | lands as | note.
func columnLines(r engine.PreviewResult) (out []string) {
	for _, c := range r.Columns {
		position := "-"
		if c.Position != nil {
			position = fmt.Sprint(*c.Position)
		}
		out = append(out, strings.Join([]string{c.Column, orNone(c.From), orNone(c.InFile), position, orNone(c.Value), orNone(c.Declared), orNone(c.LandsAs), c.Note}, " | "))
	}
	return out
}

func recordLines(r engine.PreviewResult) (out []string) {
	if r.Records == nil {
		return nil
	}
	for _, record := range r.Records.Shown {
		line := fmt.Sprint(record.Number)
		for _, v := range record.Values {
			line += " | " + v.Column + " " + orNone(v.InFile) + " > " + orNone(v.Became)
			if v.Rounded {
				line += " rounded"
			}
			if v.TimeDropped {
				line += " time dropped"
			}
			if v.Misfit != "" {
				line += " " + v.Misfit
			}
		}
		out = append(out, line)
	}
	return out
}

func TestPreviewShowsACSVFilesHeaderAndEachRecordBesideWhatItBecame(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, `files: "in/{region}/orders-{month}.csv"
format: csv
csv: {null_words: [n/a]}
columns:
  order_no: nvarchar(20)
  units: {type: int, header: "Units*"}
  net: decimal(9,2)
  ordered_on: date
  note: {type: nvarchar(10), optional: true}
  month: {type: date, format: yyyy-MM}
  source_file: {from: file_name}
  source_row: {from: row_number}
`)
	s.put(t, "in/north/orders-2026-10.csv", "Order No,Units\nA-0,1\n")
	s.put(t, "in/north/orders-2026-11.csv", "Order No,Units sold,Net,Ordered On,Internal Note\nA-1, 5 ,1.005,2026-11-03 14:05:00,x\nA-2,n/a,\"7\",2026-11-04,\n")
	r := s.shown(t, engine.PreviewRequest{File: "in/north/orders-2026-11.csv"})
	if r.File != "in/north/orders-2026-11.csv" || r.Matched != 2 || r.Format != "csv" || r.Source != "share" || r.Pipeline != "orders" || r.Compared != nil {
		t.Errorf("the preview is of %+v", r)
	}
	sameLines(t, "the columns are", columnLines(r), []string{
		"order_no | - | Order No | 1 | - | nvarchar(20) | nvarchar(20) | ",
		"units | - | Units sold | 2 | - | int | int | ",
		"net | - | Net | 3 | - | decimal(9,2) | decimal(9,2) | ",
		"ordered_on | - | Ordered On | 4 | - | date | date | ",
		"note | - | - | - | - | nvarchar(10) | nvarchar(10) | not in the file: NULL",
		"region | name_part | - | - | north | - | nvarchar(450) | ",
		"month | name_part | - | - | 2026-11-01 | date | date | ",
		"source_file | file_name | - | - | in/north/orders-2026-11.csv | - | nvarchar(450) | ",
		"source_row | row_number | - | - | - | - | int | ",
	})
	if len(r.NotLoaded) != 1 || r.NotLoaded[0] != (engine.PreviewFileColumn{Name: "Internal Note", Position: 5}) {
		t.Errorf("not loaded: %+v, want the 5th, Internal Note", r.NotLoaded)
	}
	sameLines(t, "the records are", recordLines(r), []string{
		"1 | order_no A-1 > A-1 | units  5  > 5 | net 1.005 > 1.01 rounded | ordered_on 2026-11-03 14:05:00 > 2026-11-03 time dropped | note - > -",
		"2 | order_no A-2 > A-2 | units n/a > - | net 7 > 7.00 | ordered_on 2026-11-04 > 2026-11-04 | note - > -",
	})
	if r.Records == nil || r.Records.Count != 2 || len(r.Problems) != 0 {
		t.Errorf("%+v records and the problems %q, want 2 and none", r.Records, r.Problems)
	}
}

func TestPreviewReadsTheNewestMatchingFile(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: in/orders-*.csv\nformat: csv\ncolumns:\n  units: int\n")
	now := time.Now()
	for i, name := range []string{"in/orders-1.csv", "in/orders-2.csv", "in/orders-3.csv"} {
		s.put(t, name, fmt.Sprintf("units\n%d\n", i+1))
		at := now.Add([]time.Duration{-2 * time.Hour, -time.Hour, -3 * time.Hour}[i])
		if err := os.Chtimes(filepath.Join(s.root, filepath.FromSlash(name)), at, at); err != nil {
			t.Fatal(err)
		}
	}
	if r := s.shown(t, engine.PreviewRequest{}); r.File != "in/orders-2.csv" || len(recordLines(r)) != 1 || recordLines(r)[0] != "1 | units 2 > 2" {
		t.Errorf("the preview is of %s, with the records %q; want the newest, in/orders-2.csv", r.File, recordLines(r))
	}
}

func TestPreviewOfTheFirstRecordsStillReadsTheWholeFile(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: orders.csv\nformat: csv\ncolumns:\n  units: int\n")
	s.put(t, "orders.csv", "units\n1\n2\nmany\n")
	r := s.shown(t, engine.PreviewRequest{MaxRecords: 2})
	sameLines(t, "the records are", recordLines(r), []string{"1 | units 1 > 1", "2 | units 2 > 2"})
	if r.Records.Count != 3 || len(r.Problems) != 1 || !strings.Contains(r.Problems[0], `orders.csv, record 3: "many" is not a number`) {
		t.Errorf("%d records and the problems %q; want 3, and record 3 reported", r.Records.Count, r.Problems)
	}
}

// What a file's name says is shown and checked for every format, whichever
// file is shown: a run reads nothing while one matching name does not fit.
func TestPreviewSaysThatANamePartDoesNotFitItsType(t *testing.T) {
	t.Parallel()
	for format, columns := range map[string]string{"csv": "  units: int\n", "parquet": "  units:\n"} {
		s := newPreviewed(t, "files: orders-{month}."+format+"\nformat: "+format+"\ncolumns:\n"+columns+"  month: {type: date, format: yyyy-MM}\n")
		good, bad := "orders-2026-10."+format, "orders-2026-13."+format
		for _, name := range []string{good, bad} {
			if format == "csv" {
				s.put(t, name, "units\n1\n")
			} else {
				p.Write(t, filepath.Join(s.root, name), "SELECT 1::INTEGER AS units")
			}
		}
		want := `the name of 1 matching file on the source share does not fit the types declared for the name parts of orders-{month}.` + format +
			`, so nothing is read: ` + bad + `, month "2026-13" is no date of the calendar, read as yyyy-MM; correct the name or the entry of the name part under columns, or leave the file out with except`
		r := s.shown(t, engine.PreviewRequest{File: bad})
		sameLines(t, format+": a run would fail on", r.Problems, []string{want})
		if last := columnLines(r)[1]; last != `month | name_part | - | - | - | date | date | "2026-13" is no date of the calendar, read as yyyy-MM` {
			t.Errorf("%s: the name part is shown as %s", format, last)
		}
		r = s.shown(t, engine.PreviewRequest{File: good})
		sameLines(t, format+": beside another file a run would fail on", r.Problems, []string{want})
		if last := columnLines(r)[1]; last != "month | name_part | - | - | 2026-10-01 | date | date | " {
			t.Errorf("%s: the name part is shown as %s", format, last)
		}
	}
}

func TestPreviewSaysThatANameCanBeReadInTwoWays(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: \"{a}-{b}.csv\"\nformat: csv\ncolumns:\n  units: int\n")
	s.put(t, "x-y-z.csv", "units\n1\n")
	if _, err := s.preview(engine.PreviewRequest{}); err == nil || !strings.Contains(err.Error(), "x-y-z.csv on the source share fits {a}-{b}.csv in more than one way") {
		t.Errorf("the only file fits in two ways, and the preview ended with %v", err)
	}
	s.put(t, "x-y.csv", "units\n1\n")
	r := s.shown(t, engine.PreviewRequest{})
	if r.File != "x-y.csv" || len(r.Problems) != 1 || !strings.Contains(r.Problems[0], "x-y-z.csv on the source share fits {a}-{b}.csv in more than one way") {
		t.Errorf("the preview of %s has the problems %q", r.File, r.Problems)
	}
}

func TestPreviewOfACSVFileComparesNoOthers(t *testing.T) {
	t.Parallel()
	s := newPreviewed(t, "files: orders.csv\nformat: csv\ncolumns:\n  units: int\n")
	s.put(t, "orders.csv", "units\n1\n")
	_, err := s.preview(engine.PreviewRequest{AllFiles: true})
	var refused *engine.Error
	if !errors.As(err, &refused) || refused.Code != engine.CodePreviewRefused || !strings.Contains(err.Error(), "each CSV file is matched to the pipeline's columns by its own header") {
		t.Errorf("--all-files of a CSV pipeline ended with %v, want it refused", err)
	}
}
