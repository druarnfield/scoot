package project_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/project"
)

const cubePath = "sources/sales_cube.yaml"

const cubeSource = `type: ssas
host: {env: SSAS_HOST}
instance: FINANCE
database: Sales
user: {env: SSAS_USER}
password: {env: SSAS_PASSWORD}
chunk_connections: 2
time_limit_minutes: 45
`

// cube is the valid project with an SSAS source as given.
func cube(source string) files {
	return validProject().with(files{cubePath: source})
}

func TestAnSSASSourceFile(t *testing.T) {
	required := "type: ssas\nhost: ssas01\ndatabase: Sales\nuser: CORP\\reader\npassword: {env: P}\n"
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"every key with an instance": {cubeSource, nil},
		"only the required keys":     {required, nil},
		"a port":                     {required + "port: 2383\n", nil},
		"a port and an instance": {
			required + "port: 2383\ninstance: FINANCE\n",
			[]string{":7: instance: …port…one of the two"},
		},
		"a port and an instance, both by reference": {
			required + "instance: {env: I}\nport: {env: PORT}\n",
			[]string{":6: instance: …port…one of the two"},
		},
		"a missing database": {
			"type: ssas\nhost: ssas01\nuser: reader\npassword: {env: P}\n",
			[]string{`:1: missing required key "database"`},
		},
		"a literal password": {
			"type: ssas\nhost: ssas01\ndatabase: Sales\nuser: reader\npassword: hunter2hunter2\n",
			[]string{":5: password: a literal password is refused"},
		},
		"a domain key":                    {required + "domain: CORP\n", []string{`:6: unknown key "domain"`}},
		"an empty instance":               {required + "instance: \"\"\n", []string{":6: instance: must not be empty"}},
		"a port out of range":             {required + "port: 0\n", []string{":6: port: 0 is not a port"}},
		"no chunk connections":            {required + "chunk_connections: 0\n", []string{":6: chunk_connections: at least 1 is needed, found 0"}},
		"the shortest time limit":         {required + "time_limit_minutes: 1\n", nil},
		"a time limit of nothing":         {required + "time_limit_minutes: 0\n", []string{":6: time_limit_minutes: at least 1 is needed, found 0…cannot be turned off"}},
		"a time limit switched off":       {required + "time_limit_minutes: off\n", []string{`:6: time_limit_minutes: expected a whole number, found "off"`}},
		"a key of another type of source": {required + "service_name: S\n", []string{`:6: unknown key "service_name"`}},
	} {
		t.Run(name, func(t *testing.T) {
			var want []string
			for _, w := range tc.want {
				want = append(want, cubePath+w)
			}
			wantProblems(t, load(t, cube(tc.source)), want...)
		})
	}
}

func TestAnSSASSourceResolves(t *testing.T) {
	p := loadValid(t, cube(cubeSource).with(files{
		"sources/plain.yaml": "type: ssas\nhost: ssas01\ndatabase: Sales\nuser: reader@corp.example\npassword: {env: PLAIN_PASSWORD}\n",
		"sources/fixed.yaml": "type: ssas\nhost: ssas01\nport: {env: FIXED_PORT}\ndatabase: Sales\nuser: reader\npassword: {env: PLAIN_PASSWORD}\n",
	}))
	src := p.Source("sales_cube")
	if got, want := src.EnvVars(), []string{"SSAS_HOST", "SSAS_PASSWORD", "SSAS_USER"}; src.Type != "ssas" || !reflect.DeepEqual(got, want) {
		t.Errorf("type %q, EnvVars = %v, want ssas and %v", src.Type, got, want)
	}
	vars := lookup(map[string]string{
		"SSAS_HOST": "ssas01", "SSAS_USER": `CORP\reader`, "SSAS_PASSWORD": "pw-of-cube", "PLAIN_PASSWORD": "pw-of-plain", "FIXED_PORT": "2400",
	})
	for name, want := range map[string]project.ResolvedSSASSource{
		// With an instance there is no port: it is looked up.
		"sales_cube": {Authentication: "password", Host: "ssas01", Instance: "FINANCE", Database: "Sales", User: `CORP\reader`, Password: "pw-of-cube", ChunkConnections: 2, TimeLimitMinutes: 45},
		// The defaults of the SSAS spec, section 2.
		"plain": {Authentication: "password", Host: "ssas01", Port: 2383, Database: "Sales", User: "reader@corp.example", Password: "pw-of-plain", ChunkConnections: 4, TimeLimitMinutes: 30},
		"fixed": {Authentication: "password", Host: "ssas01", Port: 2400, Database: "Sales", User: "reader", Password: "pw-of-plain", ChunkConnections: 4, TimeLimitMinutes: 30},
	} {
		src := p.Source(name)
		got, problems := src.SSAS.ResolveAt(src.Path, vars)
		if len(problems) != 0 || got != want {
			t.Errorf("%s resolved:\n got %+v %+v\nwant %+v", name, got, problems, want)
		}
	}

	problems := p.Source("fixed").ResolveProblems(lookup(map[string]string{"PLAIN_PASSWORD": "pw", "FIXED_PORT": "x"}))
	if len(problems) != 1 || problems[0].Path != "sources/fixed.yaml" || problems[0].Line != 3 {
		t.Errorf("problems of a port that is not a number: %+v", problems)
	}

	// What the engine redacts.
	if got, want := p.SecretEnvVars(), []string{"ERP_PASSWORD", "ORA_PASSWORD", "PLAIN_PASSWORD", "SCOOT_DEV_PASSWORD", "SCOOT_PROD_PASSWORD", "SSAS_PASSWORD"}; !reflect.DeepEqual(got, want) {
		t.Errorf("SecretEnvVars = %v, want %v", got, want)
	}
}

const salesPath = "pipelines/sales.yaml"

// sales is a project with an SSAS source, query files for it and one pipeline
// on it: the keys given, after a source, a target and a strategy on lines 1
// to 3.
func sales(keys string) files {
	return cube(cubeSource).with(files{
		salesPath:                 "source: sales_cube\ntarget: stg.sales\nstrategy: full\n" + keys,
		"queries/sales.dax":       "EVALUATE Sales\n",
		"queries/sales.mdx":       "SELECT FROM [Sales]\n",
		"queries/sales.sql":       "SELECT 1 AS a\n",
		"queries/chunked.dax":     "EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)\n",
		"queries/chunked_raw.mdx": "SELECT FROM [Sales] WHERE [Date].[Month].&[<<chunk:raw>>]\n",
		"queries/months.dax":      "EVALUATE VALUES(Sales[Month])\n",
		"queries/months.mdx":      "SELECT [Date].[Month].MEMBERS ON 0 FROM [Sales]\n",
	})
}

// wantSales checks the problems of a pipeline on an SSAS source, each given
// as ":line: text".
func wantSales(t *testing.T, keys string, want ...string) {
	t.Helper()
	var full []string
	for _, w := range want {
		full = append(full, salesPath+w)
	}
	wantProblems(t, load(t, sales(keys)), full...)
}

func TestAnSSASPipelineGivesExactlyOneStatement(t *testing.T) {
	for name, tc := range map[string]struct {
		keys string
		want []string
	}{
		"an inline query":          {"language: dax\nquery: EVALUATE Sales\n", nil},
		"a .dax file":              {"query_file: sales.dax\n", nil},
		"a .mdx file":              {"query_file: sales.mdx\n", nil},
		"a table":                  {"table: Sales\n", []string{":4: table: an ssas source has no source objects…query or query_file"}},
		"a table beside a query":   {"table: Sales\nquery_file: sales.dax\n", []string{":4: table: an ssas source has no source objects"}},
		"neither":                  {"", []string{":1: exactly one of query and query_file is needed, found none"}},
		"both":                     {"query: EVALUATE Sales\nquery_file: sales.dax\n", []string{":5: exactly one of query and query_file is needed, found query and query_file"}},
		"a .sql file":              {"query_file: sales.sql\n", []string{`:4: query_file: must end in .dax or .mdx, found "sales.sql"`}},
		"a file that is not there": {"query_file: missing.dax\n", []string{":4: query_file: queries/missing.dax does not exist"}},
		"an empty query":           {"language: dax\nquery: \"\"\n", []string{":5: query: must not be empty"}},
	} {
		t.Run(name, func(t *testing.T) { wantSales(t, tc.keys, tc.want...) })
	}

	// The two extensions are an SSAS source's alone.
	wantProblems(t, load(t, sales("query_file: sales.dax\n").with(files{
		"pipelines/orders.yaml": "source: erp\nquery_file: sales.dax\ntarget: stg.orders\nstrategy: full\n",
	})), `pipelines/orders.yaml:2: query_file: must end in .sql, found "sales.dax"`)
}

// Scoot adds no filter to a statement, so no strategy takes a watermark here,
// and the problem says why and what to use instead (#286, section 4). A merge
// without one is allowed.
func TestAnSSASPipelineTakesNoWatermark(t *testing.T) {
	const why = ": watermark: an ssas source takes no watermark…never rewrites a DAX or MDX statement…group_replace with chunks"
	wantSales(t, "query_file: sales.dax\nwatermark: Month\n", ":5"+why)
	merge := func(keys string) files {
		return sales("").with(files{salesPath: "source: sales_cube\ntarget: stg.sales\nstrategy: merge\nkey: [Month]\nquery_file: sales.dax\n" + keys})
	}
	wantProblems(t, load(t, merge("watermark: Month\n")), salesPath+":6"+why)
	wantProblems(t, load(t, merge("")))
	// The newest row is the one with the greatest watermark.
	wantProblems(t, load(t, merge("duplicate_keys: newest\n")), salesPath+":6: duplicate_keys: newest needs a watermark, and an ssas source takes none")
	wantProblems(t, load(t, merge("duplicate_keys: fail\n")))
	// An overlap counts back from the watermark.
	wantProblems(t, load(t, merge("overlap: 2 hours\n")), salesPath+":6: overlap: needs a watermark, and an ssas source takes none")
}

func TestTheLanguageOfAnSSASPipeline(t *testing.T) {
	for name, tc := range map[string]struct {
		keys     string
		language string
		want     []string
	}{
		"given with an inline query":   {"language: mdx\nquery: SELECT FROM [Sales]\n", "mdx", nil},
		"taken from a .dax file":       {"query_file: sales.dax\n", "dax", nil},
		"taken from a .mdx file":       {"query_file: sales.mdx\n", "mdx", nil},
		"agreeing with the file":       {"language: mdx\nquery_file: sales.mdx\n", "mdx", nil},
		"missing with an inline query": {"query: EVALUATE Sales\n", "", []string{":4: language: needed with an inline query: dax or mdx"}},
		"disagreeing with the file":    {"query_file: sales.mdx\nlanguage: dax\n", "", []string{":5: language: dax does not agree with query_file, which ends in .mdx"}},
		"neither dax nor mdx":          {"language: DAX\nquery: EVALUATE Sales\n", "", []string{`:4: language: "DAX" is not a language; it is dax or mdx`}},
		"never from a chunks.query_file": {
			"query: EVALUATE <<chunk>>\nchunks:\n  query_file: months.dax\n", "",
			[]string{":4: language: needed with an inline query"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			wantSales(t, tc.keys, tc.want...)
			if got := salesOf(t, tc.keys).Language; got != tc.language {
				t.Errorf("the language is %q, want %q", got, tc.language)
			}
		})
	}
}

// salesOf is the pipeline as loaded.
func salesOf(t *testing.T, keys string) *project.Pipeline {
	t.Helper()
	for _, p := range load(t, sales(keys)).Project.Pipelines {
		if p.Name == "sales" {
			return p
		}
	}
	t.Fatal("no pipeline sales")
	return nil
}

func TestTheStatementIsKeptAsWritten(t *testing.T) {
	if got := salesOf(t, "query_file: chunked.dax\nchunks: {type: date, values: [2026-01-01]}\n").SQL; got != "EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)\n" {
		t.Errorf("the statement is %q", got)
	}
}

func TestTheChunksOfAnSSASPipeline(t *testing.T) {
	// The keys under chunks start on line 6.
	const dax, mdx = "query_file: chunked.dax\nchunks:\n", "query_file: chunked_raw.mdx\nchunks:\n"
	for name, tc := range map[string]struct {
		keys string
		want []string
	}{
		"a list of dates":                  {dax + "  type: date\n  values: [2026-01-01, 2026-02-01]\n", nil},
		"a list of whole numbers":          {dax + "  type: integer\n  values: [202601, -3, 0]\n", nil},
		"a list of text, kept as written":  {mdx + "  type: text\n  values: [no, 012, 12, \"\"]\n", nil},
		"an inline values statement":       {dax + "  query: EVALUATE VALUES(Sales[Month])\n", nil},
		"a values statement from a file":   {mdx + "  query_file: months.mdx\n", nil},
		"nothing under chunks":             {"query_file: chunked.dax\nchunks: {}\n", []string{":5: chunks: exactly one of values, query and query_file is needed, found none"}},
		"not a mapping":                    {"query_file: chunked.dax\nchunks: [1, 2]\n", []string{":5: chunks: expected a mapping of keys, found a list"}},
		"values and a values statement":    {dax + "  type: integer\n  values: [1]\n  query: EVALUATE X\n", []string{":8: chunks: exactly one of values, query and query_file is needed, found values and query"}},
		"two values statements":            {dax + "  query: EVALUATE X\n  query_file: months.dax\n", []string{":7: chunks: exactly one of values, query and query_file is needed, found query and query_file"}},
		"an unknown key":                   {dax + "  query: EVALUATE X\n  size: 3\n", []string{`:7: unknown key "size"`}},
		"values without a type":            {dax + "  values: [1]\n", []string{":6: chunks: values needs type: text, integer or date"}},
		"a type of no kind":                {dax + "  type: number\n  values: [1]\n", []string{`:6: chunks: type: "number" is not a type of chunk value; it is text, integer or date`}},
		"a type with a query":              {dax + "  type: date\n  query: EVALUATE X\n", []string{":6: chunks: type: goes with values only"}},
		"a type with a query_file":         {dax + "  query_file: months.dax\n  type: date\n", []string{":7: chunks: type: goes with values only"}},
		"an empty list":                    {dax + "  type: date\n  values: []\n", []string{":7: chunks: values: at least one chunk value is needed"}},
		"a null":                           {dax + "  type: text\n  values:\n    - a\n    - null\n", []string{":9: values: expected a string, found nothing"}},
		"a null left blank":                {dax + "  type: text\n  values:\n    - a\n    -\n", []string{":9: values: expected a string, found nothing"}},
		"a text value twice":               {dax + "  type: text\n  values:\n    - a\n    - A\n    - a\n", []string{`:10: chunks: values: "a" is listed twice`}},
		"a date twice":                     {dax + "  type: date\n  values: [2026-01-01, 2026-01-01]\n", []string{`:7: chunks: values: "2026-01-01" is listed twice`}},
		"a whole number twice":             {dax + "  type: integer\n  values: [0, -0]\n", []string{`:7: chunks: values: "-0" is listed twice`}},
		"a value that is no whole number":  {dax + "  type: integer\n  values: [1, 1.5, 012, 9223372036854775808]\n", []string{`:7: chunks: values: "1.5" is not a whole number`, `:7: chunks: values: "012" is not a whole number`, `:7: chunks: values: "9223372036854775808" is not a whole number`}},
		"a value that is no date":          {dax + "  type: date\n  values: [2026-02-30, 2026-1-1, 2026-01-01T00:00:00]\n", []string{`:7: chunks: values: "2026-02-30" is not a date…yyyy-mm-dd`, `:7: chunks: values: "2026-1-1" is not a date`, `:7: chunks: values: "2026-01-01T00:00:00" is not a date`}},
		"an empty values statement":        {dax + "  query: \" \"\n", []string{":6: chunks: query: must not be empty"}},
		"a file in the other language":     {dax + "  query_file: months.mdx\n", []string{`:6: chunks: query_file: must end in .dax, found "months.mdx"`}},
		"a file not in the language given": {"language: mdx\nquery: SELECT <<chunk>>\nchunks: {query_file: months.dax}\n", []string{`:6: chunks: query_file: must end in .mdx, found "months.dax"`}},
		"a .sql file":                      {dax + "  query_file: sales.sql\n", []string{`:6: chunks: query_file: must end in .dax, found "sales.sql"`}},
		"a file that is not there":         {dax + "  query_file: missing.dax\n", []string{":6: chunks: query_file: queries/missing.dax does not exist"}},
	} {
		t.Run(name, func(t *testing.T) { wantSales(t, tc.keys, tc.want...) })
	}
}

func TestTheValuesStatementIsLoadedWithThePipeline(t *testing.T) {
	for keys, want := range map[string]string{
		"chunks: {query_file: months.dax}\n":        "EVALUATE VALUES(Sales[Month])\n",
		"chunks: {query: EVALUATE X}\n":             "EVALUATE X",
		"chunks: {type: integer, values: [1, 2]}\n": "",
	} {
		if got := salesOf(t, "query_file: chunked.dax\n"+keys).ValuesStatement; got != want {
			t.Errorf("%s: the values statement is %q, want %q", keys, got, want)
		}
	}
}

func TestThePlaceholderIsThereExactlyWhenChunksIs(t *testing.T) {
	const chunks = "chunks: {type: integer, values: [1]}\n"
	for name, tc := range map[string]struct {
		keys string
		want []string
	}{
		"the literal form":        {"language: dax\nquery: EVALUATE F(<<chunk>>)\n" + chunks, nil},
		"the raw form":            {"language: mdx\nquery: SELECT &[<<chunk:raw>>]\n" + chunks, nil},
		"chunks with none":        {"query_file: sales.dax\n" + chunks, []string{":4: query_file: …no placeholder…<<chunk>> or <<chunk:raw>>"}},
		"chunks with a near miss": {"language: dax\nquery: EVALUATE F(<<Chunk>>, {{chunk}})\n" + chunks, []string{":5: query: …no placeholder"}},
		"the literal form alone":  {"query_file: chunked.dax\n", []string{":4: query_file: …<<chunk>>…no chunks"}},
		"the raw form alone":      {"language: mdx\nquery: SELECT &[<<chunk:raw>>]\n", []string{":5: query: …<<chunk:raw>>…no chunks"}},
		"in a values statement": {
			"query_file: chunked.dax\nchunks: {query: \"EVALUATE <<chunk>>\"}\n",
			[]string{":5: chunks: query: …<<chunk>>…values statement"},
		},
	} {
		t.Run(name, func(t *testing.T) { wantSales(t, tc.keys, tc.want...) })
	}
}

func TestRenameAndTheTimeLimitOfAnSSASPipeline(t *testing.T) {
	const file = "query_file: sales.mdx\n"
	for name, tc := range map[string]struct {
		keys string
		want []string
	}{
		"a rename":                     {file + "rename:\n  \"[Measures].[Net Sales]\": net_sales\n  \"Sales[Month]\": month\n", nil},
		"to nothing":                   {file + "rename: {a: \"\"}\n", []string{`:5: rename: "a": the target column's name must not be empty`}},
		"to null":                      {file + "rename: {a: }\n", []string{":5: rename: expected a string, found nothing"}},
		"from nothing":                 {file + "rename: {\"\": a}\n", []string{":5: rename: a server column's name must not be empty"}},
		"two to one, ignoring case":    {file + "rename:\n  a: net\n  b: Net\n", []string{`:7: rename: "Net" is listed twice; columns match ignoring case`}},
		"the same server column twice": {file + "rename:\n  a: x\n  a: y\n", []string{`:7: duplicate key "a"`}},
		"not a mapping":                {file + "rename: [a]\n", []string{":5: rename: expected a mapping of names, found a list"}},
		"a time limit":                 {file + "time_limit_minutes: 1\n", nil},
		"a time limit of nothing":      {file + "time_limit_minutes: 0\n", []string{":5: time_limit_minutes: at least 1 is needed, found 0"}},
	} {
		t.Run(name, func(t *testing.T) { wantSales(t, tc.keys, tc.want...) })
	}
	if got := salesOf(t, file+"rename: {\"Sales[Month]\": month}\n").File.Rename["Sales[Month]"]; got != "month" {
		t.Errorf("rename gives %q", got)
	}
}

// A pipeline gives a time limit of its own, or none, and then its source's
// applies (SSAS spec #123, section 2; package extract picks between them).
func TestAPipelinesOwnTimeLimit(t *testing.T) {
	const file = "query_file: sales.mdx\n"
	for keys, want := range map[string]time.Duration{
		file:                              0,
		file + "time_limit_minutes: 1\n":  time.Minute,
		file + "time_limit_minutes: 90\n": 90 * time.Minute,
	} {
		if got := salesOf(t, keys).OwnTimeLimit(); got != want {
			t.Errorf("%q: a time limit of %s, want %s", keys, got, want)
		}
	}
}

func TestTheKeysOnlyAnSSASSourceTakes(t *testing.T) {
	const keys = "language: dax\nchunks: {type: date, values: []}\nrename: {a: b}\ntime_limit_minutes: 5\n"
	for _, source := range []string{"erp", "oracle_prod"} {
		f := orders("source: " + source + "\ntable: A.T\ntarget: stg.orders\nstrategy: full\n" + keys)
		wantProblems(t, load(t, f),
			ordersPath+":5: language: only an ssas source takes language",
			ordersPath+":6: chunks: only an ssas source takes chunks",
			ordersPath+":7: rename: only an ssas source takes rename",
			ordersPath+":8: time_limit_minutes: only an ssas source takes time_limit_minutes")
	}
	// What reads like a placeholder is the author's own SQL elsewhere.
	wantProblems(t, load(t, orders("source: erp\nquery: SELECT '<<chunk>>' AS a\ntarget: stg.orders\nstrategy: full\n")))
}

// A pipeline whose source cannot be told is not judged by the rules of one
// type of source: the problem is the source.
func TestAPipelineWhoseSourceIsMissingIsNotJudgedByItsType(t *testing.T) {
	wantProblems(t, load(t, sales("").with(files{
		salesPath: "source: cube\nquery_file: chunked.dax\nchunks: {type: integer, values: [1]}\ntarget: stg.sales\nstrategy: full\n",
	})), salesPath+`:1: source: "cube" is not a source`)
}
