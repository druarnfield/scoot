package local_test

// The csv block and odd CSV files (file sources spec #394, section 8; #402)
// at the engine interface: the keys reach the reader, and a file that cannot
// be read faithfully fails the pipeline run with the target as it was.

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// csvShare is a share whose pipeline reads a file as a csv block says, into
// the columns ordersColumns has.
func csvShare(t *testing.T, f *testdb.Fixture, files, block, columns string) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"orders": "source: share\nfiles: " + files + "\nformat: csv\ncsv: " + block + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n" + columns,
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

func TestACSVFileIsReadAsItsBlockSays(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := csvShare(t, f, "2026/orders.csv.gz", `{delimiter: ";", quote: "'", skip_rows: 2, encoding: latin-1}`, `columns:
  order_no: {type: nvarchar(20), header: ["Bestellung*", "Order ?o"]}
  units: {type: int, column: 3}
  net: {type: "decimal(18,2)", nullable: false}
  paid: {type: bit, optional: true}
  ordered_on: {type: date, optional: true, header: "Ordered*"}
  packed_at: {type: datetime2(3), optional: true}
`)
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte("Orders of November\r\n\r\nOrder No;Net;;Ordered on (day)\r\n'\xc4;1';7.5;3;2026-11-02\r\n\xdc2;8;;\r\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	s.put(t, "2026/orders.csv.gz", b.String())
	result, _ := s.run(t)
	loaded(t, result)
	sameLines(t, "the target holds", s.target(t), []string{
		"Ä;1 | 3 | 7.50 | NULL | 2026-11-02 | NULL",
		"Ü2 | NULL | 8.00 | NULL | NULL | NULL",
	})
}

func TestAFileThatCannotBeReadFaithfullyFailsWithTheTargetAsItWas(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := csvShare(t, f, "2026/orders.csv", "{header_rows: 0}", `columns:
  order_no: {type: nvarchar(20), column: 1}
  units: {type: int, column: 2}
  net: {type: "decimal(18,2)", column: 3}
  paid: {type: bit, column: 4, optional: true}
  ordered_on: {type: date, column: 5, optional: true}
  packed_at: {type: datetime2(3), column: 6, optional: true}
`)
	s.put(t, "2026/orders.csv", "A-0001,5,1.5\nA-0002,6,2.5\n")
	result, _ := s.run(t)
	loaded(t, result)
	before := s.target(t)
	sameLines(t, "the target holds", before, []string{"A-0001 | 5 | 1.50 | NULL | NULL | NULL", "A-0002 | 6 | 2.50 | NULL | NULL | NULL"})

	for content, want := range map[string]string{
		"B-1,1,1\n\nB-2,\"2\",2\nB-3,3\n": "the data file 2026/orders.csv could not be read: record 3 has 2 fields, and its first record has 3",
		"B-1,1,1\nB-2,\"2,2\n":            "the data file 2026/orders.csv could not be read: record 2 opens a quote that is never closed",
		"B-1,1,1\nB-\xe9,2,2\n":           "the data file 2026/orders.csv could not be read: record 2 holds the byte 0xe9",
		"B-1,1,1\nB-2,2,2\r\n":            "the data file 2026/orders.csv could not be read: record 2 has the line break CRLF",
		"B-1,1\nB-2,2\n":                  "the data file 2026/orders.csv has no 3rd column, which is net",
	} {
		s.put(t, "2026/orders.csv", content)
		result, _ := s.run(t)
		if got := fileRunFailed(t, result, engine.FailExtractFailed); !strings.Contains(got, want) {
			t.Errorf("the failure is\n  %s\nwant it to say\n  %s", got, want)
		}
		sameLines(t, "after the failure the target holds", s.target(t), before)
	}
}
