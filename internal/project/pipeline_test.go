package project_test

import (
	"strings"
	"testing"
)

// A minimal valid pipeline, to change one key at a time.
const minimal = "source: erp\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n"

const ordersPath = "pipelines/orders.yaml"

func orders(content string) files {
	return validProject().with(files{ordersPath: content})
}

func TestAMinimalPipelineIsValid(t *testing.T) {
	wantProblems(t, load(t, orders(minimal)))
}

func TestSourceMustMatchAFileInSources(t *testing.T) {
	wantProblems(t, load(t, orders("source: crm\ntable: t\ntarget: stg.orders\nstrategy: full\n")),
		ordersPath+`:1: source: "crm" is not a source…sources/crm.yaml`)
}

func TestExactlyOneOfTableQueryAndQueryFile(t *testing.T) {
	wantProblems(t, load(t, orders("source: erp\ntarget: stg.orders\nstrategy: full\n")),
		ordersPath+":1: exactly one of table, query, query_file and files is needed, found none")

	wantProblems(t, load(t, orders("source: erp\ntable: t\nquery: SELECT 1 AS a\ntarget: stg.orders\nstrategy: full\n")),
		ordersPath+":3: exactly one of table, query, query_file and files is needed, found table and query")

	wantProblems(t, load(t, orders("source: erp\ntable: t\nquery: SELECT 1 AS a\nquery_file: finance/customers.sql\ntarget: stg.orders\nstrategy: full\n")),
		ordersPath+":3: exactly one of table, query, query_file and files is needed, found table, query and query_file")

	wantProblems(t, load(t, orders("source: erp\nquery: SELECT 1 AS a\ntarget: stg.orders\nstrategy: full\n")))

	wantProblems(t, load(t, orders("source: erp\ntable: \"\"\ntarget: stg.orders\nstrategy: full\n")),
		ordersPath+":2: table: must not be empty")
	wantProblems(t, load(t, orders("source: erp\nquery: \"  \"\ntarget: stg.orders\nstrategy: full\n")),
		ordersPath+":2: query: must not be empty")
}

func TestQueryFileResolvesUnderTheQueriesDirectory(t *testing.T) {
	for written, want := range map[string]string{
		"finance/customers.sql":    "",
		"finance/missing.sql":      "query_file: queries/finance/missing.sql does not exist",
		"finance/customers":        "query_file: must end in .sql",
		"finance":                  "query_file: must end in .sql",
		"../secrets/customers.sql": "query_file: must be a path inside queries/",
		"/etc/customers.sql":       "query_file: must be a path inside queries/",
		"finance/../../x.sql":      "query_file: must be a path inside queries/",
		"dir.sql":                  "query_file: queries/dir.sql is not a file",
	} {
		f := orders("source: erp\nquery_file: " + written + "\ntarget: stg.orders\nstrategy: full\n").
			with(files{"queries/dir.sql/keep.txt": "x"})
		if want == "" {
			wantProblems(t, load(t, f))
		} else {
			wantProblems(t, load(t, f), ordersPath+":2: "+want)
		}
	}
}

func TestStrategyAndOptionRules(t *testing.T) {
	for name, tc := range map[string]struct {
		pipeline string
		want     []string
	}{
		"no strategy": {
			"source: erp\ntable: t\ntarget: stg.orders\n",
			[]string{`:1: missing required key "strategy"`},
		},
		"an unknown strategy": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: upsert\n",
			[]string{`:4: strategy: "upsert" is not a strategy…full, append, group_replace or merge`},
		},
		"group replace without group_by": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: group_replace\n",
			[]string{":4: strategy: group_replace needs group_by"},
		},
		"group_by under full": {
			minimal + "group_by: [region]\n",
			[]string{":5: group_by: only strategy group_replace takes group_by"},
		},
		"group_by under append": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: append\ngroup_by: [region]\n",
			[]string{":5: group_by: only strategy group_replace takes group_by"},
		},
		"an empty group_by": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: group_replace\ngroup_by: []\n",
			[]string{":5: group_by: at least one grouping column is needed"},
		},
		"a grouping column twice ignoring case": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: group_replace\ngroup_by:\n  - region\n  - month\n  - REGION\n",
			[]string{`:8: group_by: "REGION" is listed twice`},
		},
		"an empty grouping column": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: group_replace\ngroup_by: [\"\"]\n",
			[]string{`:5: group_by: a column name must not be empty`},
		},
		"merge with a key of two columns": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id, Line]\nclustered_index: [order_id]\ntags: [daily]\nprotected: true\n",
			nil,
		},
		"merge without a key": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\n",
			[]string{":4: strategy: merge needs key"},
		},
		"an empty key": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: []\n",
			[]string{":5: key: at least one key column is needed"},
		},
		"a key column twice ignoring case": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id, line, ORDER_ID]\n",
			[]string{`:5: key: "ORDER_ID" is listed twice`},
		},
		"an empty key column": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [\"\"]\n",
			[]string{":5: key: a column name must not be empty"},
		},
		"merge with a watermark": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\n",
			nil,
		},
		"an empty watermark": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: \" \"\n",
			[]string{":6: watermark: must not be empty"},
		},
		"a watermark under full": {
			minimal + "watermark: changed_at\n",
			[]string{":5: watermark: only strategy merge takes watermark"},
		},
		"a watermark under append": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: append\nwatermark: changed_at\n",
			[]string{":5: watermark: only strategy merge takes watermark"},
		},
		"a watermark under group replace": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: group_replace\ngroup_by: [region]\nwatermark: changed_at\n",
			[]string{":6: watermark: only strategy merge takes watermark"},
		},
		"a watermark on a query": {
			"source: erp\nquery: SELECT 1 AS id\ntarget: stg.orders\nstrategy: merge\nkey: [id]\nwatermark: id\n",
			nil,
		},
		"duplicate_keys: newest with a watermark": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\nduplicate_keys: newest\n",
			nil,
		},
		"duplicate_keys: fail, which is the default": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nduplicate_keys: fail\n",
			nil,
		},
		"duplicate_keys: newest without a watermark": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nduplicate_keys: newest\n",
			[]string{":6: duplicate_keys: newest needs watermark"},
		},
		"duplicate_keys of another value": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\nduplicate_keys: oldest\n",
			[]string{`:7: duplicate_keys: "oldest" is neither fail nor newest`},
		},
		"duplicate_keys left empty": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nduplicate_keys: \"\"\n",
			[]string{`:6: duplicate_keys: "" is neither fail nor newest`},
		},
		"duplicate_keys under full": {
			minimal + "duplicate_keys: fail\n",
			[]string{":5: duplicate_keys: only strategy merge takes duplicate_keys"},
		},
		"duplicate_keys under append": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: append\nduplicate_keys: newest\n",
			[]string{":5: duplicate_keys: only strategy merge takes duplicate_keys"},
		},
		"duplicate_keys under group replace": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: group_replace\ngroup_by: [region]\nduplicate_keys: newest\n",
			[]string{":6: duplicate_keys: only strategy merge takes duplicate_keys"},
		},
		"an overlap of a time": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 2 hours\n",
			nil,
		},
		"an overlap of a number": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 100\n",
			nil,
		},
		"the longest overlap": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 999999 days\n",
			nil,
		},
		"an overlap without a watermark": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\noverlap: 2 hours\n",
			[]string{":6: overlap: needs watermark"},
		},
		"an overlap of zero": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 0\n",
			[]string{`:7: overlap: "0" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap of zero hours": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 0 hours\n",
			[]string{`:7: overlap: "0 hours" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap below zero": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: -5\n",
			[]string{`:7: overlap: "-5" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap of a fraction": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 1.5 hours\n",
			[]string{`:7: overlap: "1.5 hours" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap of a fraction alone": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 0.5\n",
			[]string{`:7: overlap: "0.5" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap of an unknown unit": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 2 weeks\n",
			[]string{`:7: overlap: "2 weeks" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap over the limit": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 1000000\n",
			[]string{`:7: overlap: "1000000" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap of days over the limit": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: 1000000 days\n",
			[]string{`:7: overlap: "1000000 days" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap left empty": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: \"\"\n",
			[]string{`:7: overlap: "" is not an overlap…minutes, hours or days…from 1 to 999,999`},
		},
		"an overlap that is a list": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: [2 hours]\n",
			[]string{":7: overlap: expected a string, found"},
		},
		"an overlap under full": {
			minimal + "overlap: 2 hours\n",
			[]string{":5: overlap: only strategy merge takes overlap"},
		},
		"an overlap under append": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: append\noverlap: 100\n",
			[]string{":5: overlap: only strategy merge takes overlap"},
		},
		"a key under full": {
			minimal + "key: [order_id]\n",
			[]string{":5: key: only strategy merge takes key"},
		},
		"a key under append": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: append\nkey: [order_id]\n",
			[]string{":5: key: only strategy merge takes key"},
		},
		"a key under group replace": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: group_replace\ngroup_by: [region]\nkey: [order_id]\n",
			[]string{":6: key: only strategy merge takes key"},
		},
		"group_by under merge": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\ngroup_by: [region]\n",
			[]string{":6: group_by: only strategy group_replace takes group_by"},
		},
		"allow_empty under merge": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: merge\nkey: [order_id]\nallow_empty: true\n",
			[]string{":6: allow_empty: only strategy full takes allow_empty"},
		},
		"allow_empty under append": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: append\nallow_empty: true\n",
			[]string{":5: allow_empty: only strategy full takes allow_empty"},
		},
		"allow_empty under group replace, even false": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: group_replace\ngroup_by: [region]\nallow_empty: false\n",
			[]string{":6: allow_empty: only strategy full takes allow_empty"},
		},
		"protected under any strategy": {
			"source: erp\ntable: t\ntarget: stg.orders\nstrategy: append\nprotected: true\n",
			nil,
		},
		"depends_on empty": {
			minimal + "depends_on: []\n",
			nil,
		},
		"depends_on filled": {
			minimal + "depends_on: [dim_customer]\n",
			[]string{":5: depends_on: reserved…must be absent or empty"},
		},
		"a clustered index column twice": {
			minimal + "clustered_index: [id, Id]\n",
			[]string{`:5: clustered_index: "Id" is listed twice`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var want []string
			for _, w := range tc.want {
				want = append(want, ordersPath+w)
			}
			wantProblems(t, load(t, orders(tc.pipeline)), want...)
		})
	}
}

func TestTargetShape(t *testing.T) {
	for written, want := range map[string]string{
		"stg.orders":              "",
		"warehouse.stg.orders":    "",
		"_stg._orders_2":          "",
		"orders":                  `target: "orders" is not schema.table or database.schema.table`,
		"srv.db.stg.orders":       `target: "srv.db.stg.orders" is not schema.table or database.schema.table`,
		"stg.":                    `target: "stg." is not schema.table`,
		"stg.order lines":         `target: "order lines" is not a regular identifier`,
		"'[stg].[orders]'":        `target: "[stg]" is not a regular identifier`,
		"stg.2orders":             `target: "2orders" is not a regular identifier`,
		"stg.orders-old":          `target: "orders-old" is not a regular identifier`,
		"stg.scoot_load_orders":   `target: a table name starting with scoot_load_ is reserved`,
		"db.stg.SCOOT_LOAD_x":     `target: a table name starting with scoot_load_ is reserved`,
		"scoot_load_a.orders":     "",
		"stg.my_scoot_load_table": "",
	} {
		f := orders("source: erp\ntable: t\ntarget: " + written + "\nstrategy: full\n")
		if want == "" {
			wantProblems(t, load(t, f))
		} else {
			wantProblems(t, load(t, f), ordersPath+":3: "+want)
		}
	}
}

func TestNoTwoPipelinesShareATarget(t *testing.T) {
	other := "pipelines/other.yaml"
	for name, tc := range map[string]struct {
		target string
		want   string
	}{
		"a different target":             {"stg.other", ""},
		"the same, ignoring case":        {"STG.Orders", other + `:3: target: stg.orders is also the target of pipeline "orders" (pipelines/orders.yaml)`},
		"the default database of dev":    {"analytics_dev.stg.orders", other + `:3: target: analytics_dev.stg.orders is also the target of pipeline "orders" (pipelines/orders.yaml) in environment dev`},
		"the default database of prod":   {"Analytics.stg.orders", other + `:3: target: analytics.stg.orders is also the target of pipeline "orders" (pipelines/orders.yaml) in environment prod`},
		"another database":               {"archive.stg.orders", ""},
		"three parts against three":      {"warehouse.dim.CUSTOMER", other + `:3: target: warehouse.dim.customer is also the target of pipeline "dim_customer"`},
		"another schema of the database": {"warehouse.stg.orders", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := orders(minimal).with(files{other: "source: erp\ntable: t\ntarget: " + tc.target + "\nstrategy: full\n"})
			if tc.want == "" {
				wantProblems(t, load(t, f))
			} else {
				wantProblems(t, load(t, f), tc.want)
			}
		})
	}
}

// A default database given by reference is not known until the run, so a
// two-part target is compared only with other two-part targets there.
func TestTargetUniquenessWhereTheDefaultDatabaseIsAReference(t *testing.T) {
	f := orders(minimal).replace(t, projectPath, "database: analytics_dev", "database: {env: DEV_DB}")
	f = f.with(files{"pipelines/other.yaml": "source: erp\ntable: t\ntarget: analytics_dev.stg.orders\nstrategy: full\n"})
	wantProblems(t, load(t, f))

	f = f.with(files{"pipelines/other.yaml": "source: erp\ntable: t\ntarget: stg.ORDERS\nstrategy: full\n"})
	wantProblems(t, load(t, f), `pipelines/other.yaml:3: target: stg.orders is also the target of pipeline "orders"`)
}

func TestColumnOverrides(t *testing.T) {
	for name, tc := range map[string]struct {
		columns string
		want    []string
	}{
		"a type, a nullability, or both": {
			"  a: {type: int}\n  b: {nullable: false}\n  c: {type: 'decimal(18,4)', nullable: true}\n  d: {type: time(7)}\n",
			nil,
		},
		"neither": {
			"  a: {}\n",
			[]string{":6: a: a column override gives a type, nullable, or both"},
		},
		"a type scoot cannot write": {
			"  a: {type: xml}\n  b: {type: varchar}\n",
			[]string{`:6: type: "xml" is not a type scoot can write`, `:7: type: "varchar" is not a type scoot can write…needs a length`},
		},
		"types to write as datetime2(6)": {
			"  a: {type: datetimeoffset}\n  b: {type: datetime2(7)}\n  c: {type: datetime2}\n",
			[]string{":6: type: …use datetime2(6)", ":7: type: …use datetime2(6)", ":8: type: …use datetime2(6)"},
		},
		"nullable is a boolean": {
			"  a: {nullable: no}\n",
			[]string{`:6: nullable: expected true or false, found "no"`},
		},
		"an unknown key": {
			"  a: {type: int, collation: Latin1_General_CI_AS}\n",
			[]string{`:6: unknown key "collation"`},
		},
		"a column twice ignoring case": {
			"  account_id: {type: int}\n  ACCOUNT_ID: {type: bigint}\n",
			[]string{`:7: columns: "ACCOUNT_ID" is listed twice`},
		},
		"not a mapping": {
			"  a: int\n",
			[]string{`:6: a: expected a mapping of keys, found "int"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var want []string
			for _, w := range tc.want {
				want = append(want, ordersPath+w)
			}
			wantProblems(t, load(t, orders(minimal+"columns:\n"+tc.columns)), want...)
		})
	}
}

// What a watermark's record holds of a query is the SHA-256 of its text, which
// a byte order mark and the line endings do not change and anything else does.
// The sums were worked out with sha256sum, and not by scoot.
func TestTheSHA256OfAQueryIsThatOfItsTextWhateverItsLineEndings(t *testing.T) {
	const (
		sql    = "SELECT id, changed_at\nFROM dbo.orders -- all\n"
		sum    = "8fd3dc007b7c1995c5cd9afbf57911fef87be50a4e747d7fe4386435a10b3ecb"
		edited = "d955cd8586e19508020194c2e81f791a15f231bc8400f2d2c194649c5926f978"
	)
	sumOf := func(f files) string {
		t.Helper()
		loaded := load(t, f)
		wantProblems(t, loaded)
		for _, p := range loaded.Project.Pipelines {
			if p.Name == "orders" {
				return p.QuerySHA256()
			}
		}
		t.Fatal("no pipeline orders")
		return ""
	}
	fromFile := orders("source: erp\nquery_file: orders.sql\ntarget: stg.orders\nstrategy: full\n")
	for content, want := range map[string]string{
		sql: sum, strings.ReplaceAll(sql, "\n", "\r\n"): sum, "\uFEFF" + sql: sum, strings.Replace(sql, "all", "each", 1): edited,
	} {
		if got := sumOf(fromFile.with(files{"queries/orders.sql": content})); got != want {
			t.Errorf("%q gives %s, want %s", content, got, want)
		}
	}
	inline := orders("source: erp\nquery: |\n  SELECT id, changed_at\n  FROM dbo.orders -- all\ntarget: stg.orders\nstrategy: full\n")
	if got := sumOf(inline); got != sum {
		t.Errorf("the same text inline gives %s, want %s", got, sum)
	}
}

// A query file's content is the pipeline's query, exactly as an inline
// query is: nothing is trimmed, rewritten or wrapped.
func TestAQueryFilesContentIsThePipelinesQuery(t *testing.T) {
	const sql = "-- customers\r\nSELECT c.id, c.name AS [Customer Name]\nFROM dbo.customers AS c;\n"
	queryOf := func(f files) string {
		t.Helper()
		loaded := load(t, f)
		wantProblems(t, loaded)
		for _, p := range loaded.Project.Pipelines {
			if p.Name == "orders" {
				return p.SQL
			}
		}
		t.Fatal("no pipeline orders")
		return ""
	}
	fromFile := orders("source: erp\nquery_file: finance/orders.sql\ntarget: stg.orders\nstrategy: full\n").
		with(files{"queries/finance/orders.sql": sql})
	if got := queryOf(fromFile); got != sql {
		t.Errorf("the query of a query_file pipeline is %q, want the file's content %q", got, sql)
	}
	inline := orders("source: erp\nquery: \"SELECT 1 AS a\"\ntarget: stg.orders\nstrategy: full\n")
	if got := queryOf(inline); got != "SELECT 1 AS a" {
		t.Errorf("the query of a query pipeline is %q", got)
	}
	if got := queryOf(orders(minimal)); got != "" {
		t.Errorf("a table pipeline has the query %q", got)
	}
	// A byte order mark is the file's encoding, not the query.
	if got := queryOf(fromFile.with(files{"queries/finance/orders.sql": "\uFEFF" + sql})); got != sql {
		t.Errorf("a byte order mark was kept: %q", got)
	}

	// An empty query file is an empty query; one that is not UTF-8 cannot be sent.
	wantProblems(t, load(t, fromFile.with(files{"queries/finance/orders.sql": " \n"})),
		ordersPath+":2: query_file: queries/finance/orders.sql must not be empty")
	wantProblems(t, load(t, fromFile.with(files{"queries/finance/orders.sql": "SELECT '\xff' AS a"})),
		ordersPath+":2: query_file: queries/finance/orders.sql is not UTF-8")
}
