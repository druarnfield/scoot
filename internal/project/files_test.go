package project_test

// A file source and a pipeline that reads data files (file sources spec #394,
// sections 3, 4, 7 and 18), as far as the tracer builds them: a local source,
// one CSV file by its path, under full.

import (
	"reflect"
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const (
	sharePath       = "sources/sales_share.yaml"
	shareOrdersPath = "pipelines/orders.yaml"
)

const shareOrders = `source: sales_share
files: 2026/orders.csv
format: csv
columns:
  order_no: nvarchar(20)
  units: int
  net: {type: "decimal(18,2)", nullable: false}
target: stg.orders
strategy: full
`

// share is the valid project with a local file source as given, and a
// pipeline that reads one CSV file of it.
func share(source, pipeline string) files {
	return validProject().with(files{sharePath: source, shareOrdersPath: pipeline})
}

func TestALocalSourceFile(t *testing.T) {
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"a root":                  {"type: local\nroot: /mnt/sales\n", nil},
		"a root by reference":     {"type: local\nroot: {env: SALES_ROOT}\n", nil},
		"a root of a Windows box": {"type: local\nroot: 'D:\\shares\\sales'\n", nil},
		"a share by its UNC name": {"type: local\nroot: '\\\\files01\\sales'\n", nil},
		"no root":                 {"type: local\n", []string{`:1: missing required key "root"`}},
		"a root that is not absolute": {
			"type: local\nroot: shares/sales\n",
			[]string{`:2: root: "shares/sales" is not an absolute path`},
		},
		"an empty root":                   {"type: local\nroot: \"\"\n", []string{":2: root: must not be empty"}},
		"a key of another type of source": {"type: local\nroot: /mnt/sales\nhost: files01\n", []string{`:3: unknown key "host"`}},
		"a password":                      {"type: local\nroot: /mnt/sales\npassword: {env: P}\n", []string{`:3: unknown key "password"`}},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = sharePath + w
			}
			wantProblems(t, load(t, share(tc.source, shareOrders)), want...)
		})
	}
}

func TestAFileSourceTypeThatIsNotYetBuiltIsRefusedByName(t *testing.T) {
	for _, typ := range []string{"sftp", "ftp", "s3"} {
		t.Run(typ, func(t *testing.T) {
			f := validProject().with(files{sharePath: "type: " + typ + "\nroot: /outbound\n"})
			wantProblems(t, load(t, f), sharePath+":1: type: "+typ+" is not yet built…only local")
		})
	}
}

func TestALocalSourceNeedsOnlyItsRootsVariable(t *testing.T) {
	loaded := load(t, share("type: local\nroot: {env: SALES_ROOT}\n", shareOrders))
	wantProblems(t, loaded)
	src := loaded.Project.Source("sales_share")
	if got := src.EnvVars(); !slices.Equal(got, []string{"SALES_ROOT"}) {
		t.Errorf("EnvVars = %v, want SALES_ROOT alone", got)
	}
	if slices.Contains(loaded.Project.SecretEnvVars(), "SALES_ROOT") {
		t.Error("the root is redacted as a secret is, and it is an address")
	}

	holds := func(value string) project.Lookup {
		return func(string) (string, bool) { return value, true }
	}
	if problems := src.ResolveProblems(holds("/mnt/sales")); len(problems) != 0 {
		t.Errorf("an absolute root has problems: %+v", problems)
	}
	problems := src.ResolveProblems(holds("shares/sales"))
	if len(problems) != 1 || problems[0].Message != "root: the variable SALES_ROOT does not hold an absolute path" || problems[0].Path != sharePath {
		t.Errorf("a root that is not absolute has the problems %+v", problems)
	}
}

func TestAPipelineThatReadsDataFiles(t *testing.T) {
	const local = "type: local\nroot: /mnt/sales\n"
	for name, tc := range map[string]struct {
		pipeline string
		want     []string
	}{
		"one file, its format and its columns": {shareOrders, nil},
		"files and a table": {
			shareOrders + "table: dbo.orders\n",
			[]string{":2: exactly one of table, query, query_file and files is needed, found table and files"},
		},
		"a table on a file source": {
			"source: sales_share\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n",
			[]string{":2: table: a local source has no source objects and takes no query: give files and format"},
		},
		"a query on a file source": {
			"source: sales_share\nquery: SELECT 1\ntarget: stg.orders\nstrategy: full\n",
			[]string{":2: query: a local source has no source objects and takes no query: give files and format"},
		},
		"nothing to read": {
			"source: sales_share\ntarget: stg.orders\nstrategy: full\n",
			[]string{":1: exactly one of table, query, query_file and files is needed, found none"},
		},
		"no format": {
			replaced(t, shareOrders, "format: csv\n", ""),
			[]string{":2: files: needs format: csv, parquet or excel"},
		},
		"a format that is none": {
			replaced(t, shareOrders, "format: csv", "format: json"),
			[]string{`:3: format: "json" is not a format; it is csv, parquet or excel`},
		},
		"parquet": {
			replaced(t, shareOrders, "format: csv", "format: parquet"),
			[]string{":3: format: parquet is not yet built…only csv"},
		},
		"excel": {
			replaced(t, shareOrders, "format: csv", "format: excel"),
			[]string{":3: format: excel is not yet built…only csv"},
		},
		"no columns": {
			"source: sales_share\nfiles: orders.csv\nformat: csv\ntarget: stg.orders\nstrategy: full\n",
			[]string{":3: format: csv needs columns…every column…type"},
		},
		"no column at all": {
			"source: sales_share\nfiles: orders.csv\nformat: csv\ncolumns: {}\ntarget: stg.orders\nstrategy: full\n",
			[]string{":4: columns: at least one column is needed"},
		},
		"a column with no type": {
			replaced(t, shareOrders, "units: int", "units: {nullable: false}"),
			[]string{":6: units: a column of a csv file needs a type"},
		},
		"a type that is not on the list": {
			replaced(t, shareOrders, "units: int", "units: number"),
			[]string{`:6: type: "number" is not a type scoot can write`},
		},
		"binary": {
			replaced(t, shareOrders, "units: int", "units: binary(16)"),
			[]string{":6: type: binary(16) is in no family of types a csv value is read as: binary and varbinary are refused"},
		},
		"varbinary": {
			replaced(t, shareOrders, "units: int", "units: {type: varbinary(max)}"),
			[]string{":6: type: varbinary(max) is in no family of types a csv value is read as: binary and varbinary are refused"},
		},
		"uniqueidentifier": {
			replaced(t, shareOrders, "units: int", "units: uniqueidentifier"),
			[]string{":6: type: uniqueidentifier is not yet built for a csv column"},
		},
		"a pattern": {
			replaced(t, shareOrders, "2026/orders.csv", "2026/orders-*.csv"),
			[]string{`:2: files: a file pattern is not yet built…path of one file…"*"`},
		},
		"a name part": {
			replaced(t, shareOrders, "2026/orders.csv", "'{year}/orders.csv'"),
			[]string{`:2: files: a file pattern is not yet built…path of one file…"{"`},
		},
		"a path from the top": {
			replaced(t, shareOrders, "2026/orders.csv", "/mnt/sales/orders.csv"),
			[]string{`:2: files: "/mnt/sales/orders.csv" starts with /: a file's name is written from the source's root`},
		},
		"a path that leaves the root": {
			replaced(t, shareOrders, "2026/orders.csv", "../orders.csv"),
			[]string{`:2: files: "../orders.csv" holds ..: a file's name is written from the source's root, and never leaves it`},
		},
		"no path": {
			replaced(t, shareOrders, "2026/orders.csv", `""`),
			[]string{":2: files: must not be empty"},
		},
		"another strategy": {
			replaced(t, shareOrders, "strategy: full", "strategy: append"),
			[]string{":9: strategy: append is not yet built for a pipeline that reads data files…only full"},
		},
		"chunks": {
			shareOrders + "chunks: {type: text, values: [a]}\n",
			[]string{":10: chunks: only an ssas source takes chunks"},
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

func replaced(t *testing.T, text, old, new string) string {
	t.Helper()
	return files{"x": text}.replace(t, "x", old, new)["x"]
}

func TestOnlyAFileSourceTakesFilesAndFormat(t *testing.T) {
	onOracle := replaced(t, shareOrders, "source: sales_share", "source: oracle_prod")
	wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", onOracle)),
		shareOrdersPath+":2: files: only a file source takes files, and oracle_prod is of type oracle",
	)
	format := "source: oracle_prod\ntable: FIN.ORDERS\nformat: csv\ntarget: stg.orders\nstrategy: full\n"
	wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", format)),
		shareOrdersPath+":3: format: only a pipeline that gives files takes format",
	)
}

func TestTheColumnsOfAFilePipelineAreItsWholeTableInTheOrderListed(t *testing.T) {
	loaded := load(t, share("type: local\nroot: /mnt/sales\n", shareOrders))
	wantProblems(t, loaded)
	var orders *project.Pipeline
	for _, p := range loaded.Project.Pipelines {
		if p.Name == "orders" {
			orders = p
		}
	}
	if !orders.ReadsFiles() || orders.ReadsQuery() {
		t.Errorf("ReadsFiles = %v and ReadsQuery = %v, want a pipeline that reads data files and no query", orders.ReadsFiles(), orders.ReadsQuery())
	}
	want := []project.FileColumn{
		{Name: "order_no", Type: "nvarchar(20)", Nullable: true},
		{Name: "units", Type: "int", Nullable: true},
		{Name: "net", Type: "decimal(18,2)", Nullable: false},
	}
	if got := orders.FileColumns(); !reflect.DeepEqual(got, want) {
		t.Errorf("FileColumns = %+v, want %+v", got, want)
	}
}

// The short form is a file pipeline's: a column override stays a mapping.
func TestAColumnOverrideOfADatabasePipelineIsNotATypeAlone(t *testing.T) {
	f := validProject().with(files{"pipelines/short.yaml": "source: erp\ntable: dbo.orders\ntarget: stg.short\nstrategy: full\ncolumns:\n  amount: decimal(18,2)\n"})
	wantProblems(t, load(t, f), `pipelines/short.yaml:6: amount: expected a mapping of keys, found "decimal(18,2)"`)
}
