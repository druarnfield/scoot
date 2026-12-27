package local_test

// The conversion's keys at the engine interface (spec #394, section 7; issue
// #399): a pipeline declares how its columns' text is written, on a column
// and once in the csv block, and a run that meets values that do not fit
// reports every column of the whole file set in one pass.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

const keyedColumns = `csv:
  decimal_mark: ","
  thousands_mark: "."
  negative: [brackets]
  formats: [d/M/yyyy, "d/M/yyyy H:mm"]
  null_words: ["-", n/a]
columns:
  order_no: {type: nvarchar(20), nullable: false}
  ref: uniqueidentifier
  net: {type: "decimal(18,2)", symbols: ["£"]}
  share: {type: "decimal(9,4)", percent: true, decimal_mark: ".", thousands_mark: ","}
  paid: {type: bit, yes: [ja, J], no: [nein, N]}
  sold_on: date
  packed_at: datetime2(0)
  worked: {type: "decimal(9,2)", duration: hours}
`

func newKeyed(t *testing.T, f *testdb.Fixture) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"sales": "source: share\nfiles: 'sales-*.csv'\nformat: csv\ntarget: " + f.Table("sales") + "\nstrategy: full\n" + keyedColumns,
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

const keyedHeader = "order_no,ref,net,share,paid,sold_on,packed_at,worked\n"

func TestAPipelineReadsItsColumnsByTheKeysItDeclares(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newKeyed(t, f)
	s.put(t, "sales-1.csv", keyedHeader+
		"A-1,0F8FAD5B-D9CB-469F-A165-70867728950E,\"(£ 1.204,50)\",15%,JA,3/4/2026,27/12/2026 9:05,36:30\n"+
		"A-2,-,\"12,5\",0.5,nein,2026-04-05,2026-12-27T14:05:00Z,0:45\n"+
		"A-3,n/a,-,N/A,-,-,-,-\n")
	loaded(t, first(s.run(t)))
	got := s.lines(`SELECT CONCAT_WS(N' | ', order_no, ISNULL(LOWER(CONVERT(nvarchar(36), ref)), N'NULL'), ISNULL(CONVERT(nvarchar(30), net), N'NULL'),
	ISNULL(CONVERT(nvarchar(30), share), N'NULL'), ISNULL(CONVERT(nvarchar(5), paid), N'NULL'), ISNULL(CONVERT(nvarchar(10), sold_on, 23), N'NULL'),
	ISNULL(CONVERT(nvarchar(30), packed_at, 120), N'NULL'), ISNULL(CONVERT(nvarchar(30), worked), N'NULL'))
FROM ` + f.Table("sales") + ` ORDER BY order_no`)
	sameLines(t, "the target holds", got, []string{
		"A-1 | 0f8fad5b-d9cb-469f-a165-70867728950e | -1204.50 | 0.1500 | 1 | 2026-04-03 | 2026-12-27 09:05:00 | 36.50",
		"A-2 | NULL | 12.50 | 0.5000 | 0 | 2026-04-05 | 2026-12-27 14:05:00 | 0.75",
		"A-3 | NULL | NULL | NULL | NULL | NULL | NULL | NULL",
	})
}

func TestEveryColumnOfTheWholeFileSetIsConvertedBeforeTheRunFailsAndEachIsReportedOnce(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newKeyed(t, f)
	s.put(t, "sales-1.csv", keyedHeader+"A-1,,\"1,5\",5%,ja,1/2/2026,,\n")
	loaded(t, first(s.run(t)))
	before := s.lines(`SELECT order_no FROM ` + f.Table("sales"))

	s.put(t, "sales-2.csv", keyedHeader+
		"B-1,{0F8FAD5B-D9CB-469F-A165-70867728950E},\"1,204.50\",5,yes,2026/02/01,,7.5\n"+
		",,$5,,,,,\n")
	s.put(t, "sales-3.csv", keyedHeader+
		"C-1,,5-,,,February 1 2026,,\n"+
		"-,,,,,,,\n")
	message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	for _, want := range []string{
		"10 values of the 3 data files read do not fit the types their columns declare.",
		// A NULL where the column is declared nullable: false, by its record.
		`order_no: 2 values do not fit nvarchar(20). sales-2.csv, record 2: there is no value, and the column is declared nullable: false. sales-3.csv, record 2: "-" is a null word, and the column is declared nullable: false.`,
		`ref: 1 value does not fit uniqueidentifier. sales-2.csv, record 1: "{0F8FAD5B-D9CB-469F-A165-70867728950E}" is not in the form 8-4-4-4-12`,
		// Each with the key that would have made it fit, found by trying it.
		`net: 3 values do not fit decimal(18,2). sales-2.csv, record 1: "1,204.50" is not a number as the keys of its column take one; declare thousands_mark: "," and decimal_mark: ".". ` +
			`sales-2.csv, record 2: "$5" is not a number as the keys of its column take one; declare symbols: ["$"]. ` +
			`sales-3.csv, record 1: "5-" has its minus sign at the end; declare negative: [trailing_minus].`,
		`paid: 1 value does not fit bit. sales-2.csv, record 1: "yes" is not one of the words declared for yes and for no`,
		`sold_on: 2 values do not fit date. sales-2.csv, record 1: "2026/02/01" is not ISO text and fits none of the formats declared; declare formats: ["yyyy/M/d"]. ` +
			`sales-3.csv, record 1: "February 1 2026" is not ISO text and fits none of the formats declared.`,
		`worked: 1 value does not fit decimal(9,2). sales-2.csv, record 1: "7.5" is not a duration written as h:mm or h:mm:ss.`,
	} {
		if !strings.Contains(message, want) {
			t.Errorf("the failure lacks\n  %s\nit is\n  %s", want, message)
		}
	}
	sameLines(t, "the target, which the failed run must not touch, holds", s.lines(`SELECT order_no FROM `+f.Table("sales")), before)
}
