package project_test

// What validate takes of a pipeline that reads Parquet files (file sources
// spec #394, sections 9 and 18; issue #412).

import (
	"strings"
	"testing"
)

const shareEvents = `source: sales_share
files: 2026/events-*.parquet
format: parquet
target: stg.events
strategy: full
`

func TestAPipelineThatReadsParquetFiles(t *testing.T) {
	const local = "type: local\nroot: /mnt/sales\n"
	for name, tc := range map[string]struct {
		pipeline string
		want     []string
	}{
		"no columns: every column of the files, under its file's type": {shareEvents, nil},
		"columns, some with no type": {
			shareEvents + "columns:\n  id:\n  note: {}\n  region: {optional: true}\n  units: bigint\n  net: {type: \"decimal(18,2)\", nullable: false}\n  seen: {nullable: false}\n", nil,
		},
		"a declared type is a column override: any type scoot can write": {
			shareEvents + "columns:\n  photo: varbinary(max)\n  sum: binary(32)\n  id: uniqueidentifier\n  at: datetime\n", nil,
		},
		"a type scoot cannot write": {
			shareEvents + "columns:\n  at: datetimeoffset\n  tags: {type: \"int[]\"}\n",
			[]string{`:7: type: "datetimeoffset" is not a type scoot can write; use datetime2(6)`, `:8: type: "int[]" is not a type scoot can write`},
		},
		"columns that lists none": {
			shareEvents + "columns: {}\n",
			[]string{":6: columns: it lists no column…leave columns out to load every column of the files"},
		},
		"a column listed twice": {
			shareEvents + "columns:\n  id:\n  ID: int\n",
			[]string{`:8: columns: "ID" is listed twice; columns match ignoring case`},
		},
		"an unknown key": {
			shareEvents + "columns:\n  id: {heading: Id}\n",
			[]string{`:7: unknown key "heading"`},
		},
		"the keys of a column found by its header or its place": {
			shareEvents + "columns:\n  id: {header: Id}\n  net: {column: 2}\n",
			[]string{":7: header: a column of a parquet file is found by its name alone", ":8: column: a column of a parquet file is found by its name alone"},
		},
		"the keys of a value read from text": {
			shareEvents + "columns:\n  net: {type: \"decimal(9,2)\", decimal_mark: \",\"}\n  day: {type: date, format: yyyy-MM-dd}\n",
			[]string{":7: decimal_mark: a column of a parquet file takes no decimal_mark: its values have the type the file states", ":8: format: a column of a parquet file takes no format"},
		},
		"the block of another format": {
			shareEvents + "csv: {delimiter: tab}\n",
			[]string{":6: csv: is the block of format: csv, and this pipeline's format is parquet"},
		},
		"a name part given an entry, and the other file columns": {
			strings.Replace(shareEvents, "events-*", "events-{month}", 1) +
				"columns:\n  id:\n  month: {type: date, format: yyyy-MM}\n  source_file: {from: file_name}\n  source_row: {from: row_number, type: bigint, nullable: false}\n", nil,
		},
		"a file column's rules are those of every format": {
			strings.Replace(shareEvents, "events-*", "events-{month}", 1) + "columns:\n  id:\n  month: {type: date}\n  sheet: {from: sheet_name}\n  source_row: {from: row_number, optional: true}\n",
			[]string{":8: type: a date in a name needs format:", ":9: from: sheet_name is for format: excel alone, and this pipeline's format is parquet", ":10: optional: source_row is given by from:, and its entry takes type and nullable beside it, nothing else"},
		},
		"file columns alone are not every column of the files": {
			strings.Replace(shareEvents, "events-*", "events-{month}", 1) + "columns:\n  month: int\n  source_row: {from: row_number}\n",
			[]string{":7: columns: every column listed is a file column, and where columns is given it is every column the pipeline loads: list the columns of the data too, each of which may be its name alone"},
		},
		"a strategy that is not built for data files": {
			strings.Replace(shareEvents, "strategy: full", "strategy: group_replace\ngroup_by: [id]", 1),
			[]string{":5: strategy: group_replace is not yet built for a pipeline that reads data files"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = shareOrdersPath + w
			}
			wantProblems(t, load(t, share(local, tc.pipeline)), want...)
		})
	}
}

// A CSV file states no type, so an entry with nothing after its name is
// refused there as one with no type is.
func TestACSVColumnWithNothingAfterItsNameNeedsAType(t *testing.T) {
	pipeline := replaced(t, shareOrders, "  units: int\n", "  units:\n")
	wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", pipeline)), shareOrdersPath+":6: units: a column of a csv file needs a type")
}

// The columns a Parquet pipeline lists, as the read is given them: a column
// is nullable unless its entry says otherwise, and may be optional and may
// have no type.
func TestTheColumnsOfAParquetPipeline(t *testing.T) {
	loaded := load(t, share("type: local\nroot: /mnt/sales\n", shareEvents+"columns:\n  id:\n  region: {optional: true}\n  net: {type: \"decimal(18,2)\", nullable: false}\n"))
	wantProblems(t, loaded)
	for _, p := range loaded.Project.Pipelines {
		if p.Name != "orders" {
			continue
		}
		var got []string
		for _, c := range p.FileColumns() {
			line := c.Name + " [" + c.Type + "]"
			if c.Nullable {
				line += " null"
			}
			if c.Optional {
				line += " optional"
			}
			got = append(got, line)
		}
		if want := "id [] null, region [] null optional, net [decimal(18,2)]"; strings.Join(got, ", ") != want {
			t.Errorf("the columns are %s, want %s", strings.Join(got, ", "), want)
		}
		return
	}
	t.Fatal("the project has no pipeline orders")
}

// The hash of how files are read tells a Parquet pipeline's columns apart:
// a column with no type, an optional one, and none listed at all. By hand:
//
//	printf 'format\tparquet\n' | sha256sum
//	printf 'format\tparquet\ncolumn\tid\t\tnull\ncolumn\tregion\t\tnull\nkey\toptional\ttrue\n' | sha256sum
func TestTheHashOfHowParquetFilesAreRead(t *testing.T) {
	reading := func(pipeline string) string {
		t.Helper()
		loaded := load(t, share("type: local\nroot: /mnt/sales\n", pipeline))
		wantProblems(t, loaded)
		for _, p := range loaded.Project.Pipelines {
			if p.Name == "orders" {
				return p.ReadingSHA256()
			}
		}
		t.Fatal("the project has no pipeline orders")
		return ""
	}
	const noColumns, twoColumns = "27c815a4469f355fee4a845c99b5ced574c8da79cea3848e0525b37a3eedd168", "0c9d4530f908ef8b809553671d484b578487f2bd654d231f65cf9195f1661400"
	if got := reading(shareEvents); got != noColumns {
		t.Errorf("with no columns the hash is %s, want %s", got, noColumns)
	}
	listed := shareEvents + "columns:\n  id:\n  region: {optional: true}\n"
	if got := reading(listed); got != twoColumns {
		t.Errorf("with two columns the hash is %s, want %s", got, twoColumns)
	}
	for name, pipeline := range map[string]string{
		"a column that is no longer optional": strings.Replace(listed, "{optional: true}", "{optional: false}", 1),
		"a column given a type":               strings.Replace(listed, "  id:\n", "  id: bigint\n", 1),
	} {
		if got := reading(pipeline); got == twoColumns || got == noColumns {
			t.Errorf("%s leaves the hash as it was", name)
		}
	}
}
