package project_test

import (
	"fmt"
	"strconv"
	"testing"
)

// The read-only guard (SSAS spec, section 2), seen as validate reports it.
// The statement is on line 5 of the pipeline file.

// wantGuard checks what is said of one statement given inline: nothing when
// want is empty.
func wantGuard(t *testing.T, language, statement, want string) {
	t.Helper()
	keys := fmt.Sprintf("language: %s\nquery: %s\n", language, strconv.Quote(statement))
	if want == "" {
		wantSales(t, keys)
		return
	}
	wantSales(t, keys, ":5: query: "+want)
}

func TestAStatementThatChangesSomethingIsRefused(t *testing.T) {
	const notDAX = "only a query may be sent…a dax query begins with EVALUATE or DEFINE"
	const notMDX = "only a query may be sent…an mdx query begins with SELECT or WITH"
	for _, tc := range []struct{ statement, begins string }{
		{"UPDATE CUBE [Sales] SET ([Measures].[Amount]) = 0", "UPDATE"},
		{"update cube [Sales] SET ([Measures].[Amount]) = 0", "UPDATE"},
		{"INSERT INTO [Model] (col) VALUES (1)", "INSERT"},
		{"DELETE FROM [Mining Model].CONTENT", "DELETE"},
		{"DROP MINING MODEL [M]", "DROP"},
		{"CREATE MINING MODEL [M] ([k] LONG KEY)", "CREATE"},
		{"CREATE SESSION MEMBER [Sales].[Measures].[X] AS 1", "CREATE"},
		{"CREATE SESSION CUBE [S] FROM [Sales] (MEASURE [Sales].[Amount])", "CREATE"},
		{"CREATE MEASURE Sales[X] = 1", "CREATE"},
		{"ALTER CUBE [Sales] UPDATE DIMENSION [D], DEFAULT_MEMBER = ''", "ALTER"},
		{"CLEAR CALCULATIONS", "CLEAR"},
		{"CALL SystemRestoreBackup('x')", "CALL"},
		{"REFRESH CUBE [Sales]", "REFRESH"},
		{"BACKUP DATABASE [Model] TO 'x.abf'", "BACKUP"},
		{"/* EVALUATE SELECT */ UPDATE CUBE [S] SET (x) = 0", "UPDATE"},
		{"// EVALUATE SELECT\nDROP MINING MODEL [M]", "DROP"},
		{"-- EVALUATE SELECT\r\n \t CALL Something()", "CALL"},
		{"SELECTED", "SELECTED"},
		{"EVALUATE_2", "EVALUATE_2"},
	} {
		t.Run(tc.statement, func(t *testing.T) {
			wantGuard(t, "dax", tc.statement, notDAX+"…this one begins with "+tc.begins)
			wantGuard(t, "mdx", tc.statement, notMDX+"…this one begins with "+tc.begins)
		})
	}

	// What begins with no word: XMLA, TMSL, a comment alone, a placeholder.
	for _, statement := range []string{
		`<Batch xmlns="http://schemas.microsoft.com/analysisservices/2003/engine"><Process/></Batch>`,
		`{"refresh": {"type": "full"}}`,
		"-- EVALUATE SELECT",
		"[SELECT]",
		"(SELECT {} ON 0 FROM [Sales])",
	} {
		t.Run(statement, func(t *testing.T) {
			wantGuard(t, "dax", statement, notDAX)
			wantGuard(t, "mdx", statement, notMDX)
		})
	}

	// Each language has its own opening words.
	wantGuard(t, "dax", "SELECT * FROM $SYSTEM.DISCOVER_SESSIONS", notDAX+"…begins with SELECT")
	wantGuard(t, "dax", "VAR x = 1 RETURN x", notDAX+"…begins with VAR")
	wantGuard(t, "mdx", "EVALUATE Sales", notMDX+"…begins with EVALUATE")
}

func TestAQueryIsLetThrough(t *testing.T) {
	for language, statements := range map[string][]string{
		"dax": {
			"EVALUATE Sales",
			"evaluate 'Net Sales'",
			"EVALUATE'Sales'",
			" \t\r\n EVALUATE Sales",
			"DEFINE VAR x = 1 EVALUATE ROW(\"a\", x)",
			"DEFINE MEASURE Sales[Update] = 1 EVALUATE ROW(\"a\", [Update])",
			"// a comment\nEVALUATE Sales",
			"-- dashes\r\nEVALUATE Sales",
			"/* a block */ EVALUATE Sales",
		},
		"mdx": {
			"SELECT {} ON 0 FROM [Sales]",
			"select{} on 0 from [Sales]",
			"WITH MEMBER [Measures].[X] AS 1 SELECT {} ON 0 FROM [Sales]",
			"SELECT {} ON 0 FROM (SELECT {[D].[A]} ON 0 FROM [Sales])",
			"/* a block */ -- and a line\nwith set [S] as {} select {} on 0 from [Sales]",
		},
	} {
		for _, statement := range statements {
			t.Run(language+" "+statement, func(t *testing.T) { wantGuard(t, language, statement, "") })
		}
	}
}

func TestABatchOfMoreThanOneStatementIsRefused(t *testing.T) {
	const batch = "only one statement may be sent…a ; with more after it"
	for language, statements := range map[string][]string{
		"dax": {
			"EVALUATE Sales; EVALUATE Other",
			"EVALUATE Sales ;\n  DELETE FROM [M].CONTENT",
			"EVALUATE Sales; // not the end\nCALL X()",
			"EVALUATE Sales -- a comment ends with its line\r; CALL X()",
			"EVALUATE Sales;;",
			"EVALUATE FILTER('It''s; here', [a]]; b] = \"say \"\"x;y\"\"\"); DROP MINING MODEL [M]",
			"EVALUATE FILTER(Sales, Sales[Month] = \"/*\"); CALL X() /* */",
		},
		"mdx": {
			"SELECT {} ON 0 FROM [Sales]; UPDATE CUBE [Sales] SET ([Measures].[Amount]) = 0",
			"WITH MEMBER [M] AS 1 SELECT {} ON 0 FROM [S]; DROP MINING MODEL [M]",
			"SELECT {} ON 0 FROM [a]]; b]; SELECT {} ON 0 FROM [S]",
			"WITH MEMBER [M] AS 'It''s; \"1' SELECT {} ON 0 FROM [S]; CALL X() -- \"",
		},
	} {
		for _, statement := range statements {
			t.Run(language+" "+statement, func(t *testing.T) { wantGuard(t, language, statement, batch) })
		}
	}

	// DAX needs no separator between two of them.
	const two = "only one statement may be sent…EVALUATE more than once"
	wantGuard(t, "dax", "EVALUATE Sales EVALUATE Other", two)
	wantGuard(t, "dax", "DEFINE VAR x = 1 EVALUATE Sales\nevaluate Other", two)
}

func TestASeparatorThatSeparatesNothingIsLetThrough(t *testing.T) {
	for language, statements := range map[string][]string{
		"dax": {
			"EVALUATE Sales;",
			"EVALUATE Sales; \n\t ",
			"EVALUATE Sales; // UPDATE CUBE [S] SET (x) = 0",
			"EVALUATE Sales; /* nothing */ -- more",
			"EVALUATE FILTER(T, [a;b] = \"x;y\")",
			"EVALUATE 'a;b' // c;d\n",
			"EVALUATE /* a;b */ Sales",
			"EVALUATE FILTER('Evaluate', [Evaluate] = \"EVALUATE\") -- EVALUATE",
			"EVALUATE EVALUATEANDLOG(Sales)",
			"EVALUATE ÉVALUATE_EVALUATE",
		},
		"mdx": {
			"SELECT {} ON 0 FROM [Cube;With;Semicolons];",
			"WITH MEMBER [M] AS 'a;b' SELECT {} ON 0 FROM [S]",
			"WITH MEMBER [M] AS \"a;b\" SELECT {} ON 0 FROM [S] // c;d",
		},
	} {
		for _, statement := range statements {
			t.Run(language+" "+statement, func(t *testing.T) { wantGuard(t, language, statement, "") })
		}
	}
}

// What follows something left open cannot be told apart from what is in it.
func TestAStatementWithSomethingLeftOpenIsRefused(t *testing.T) {
	for end, what := range map[string]string{
		"/* ; UPDATE CUBE [S] SET (x) = 0": "a comment opened with /*",
		"; /* UPDATE CUBE [S] SET (x) = 0": "a comment opened with /*",
		"\" ; UPDATE CUBE [S] SET (x) = 0": "a quote (\")",
		"' ; UPDATE CUBE [S] SET (x) = 0":  "a quote (')",
		"'It'' ; UPDATE CUBE [S] SET (x)":  "a quote (')",
		"[a]] ; UPDATE CUBE S SET (x) = 0": "a bracket ([)",
		"; [a":                             "a bracket ([)",
	} {
		t.Run(end, func(t *testing.T) {
			want := "the statement cannot be checked…" + what + "…never closed"
			wantGuard(t, "dax", "EVALUATE Sales "+end, want)
			wantGuard(t, "mdx", "SELECT {} ON 0 FROM [S] "+end, want)
		})
	}
	wantGuard(t, "dax", "/* EVALUATE Sales", "the statement cannot be checked…never closed")
}

// The DMX statement that begins as a query does and makes a mining model.
func TestSelectIntoIsRefused(t *testing.T) {
	const into = "only a query may be sent…SELECT INTO makes a mining model"
	wantGuard(t, "mdx", "SELECT INTO [New] USING Microsoft_Clustering FROM [Old]", into)
	wantGuard(t, "mdx", "select /* x */ into [New] USING Microsoft_Clustering FROM [Old]", into)
	wantGuard(t, "mdx", "SELECT [Into] ON 0 FROM [Sales]", "")
}

func TestAValuesStatementIsCheckedByTheSameRule(t *testing.T) {
	const dax, mdx = "query_file: chunked.dax\nchunks:\n", "query_file: chunked_raw.mdx\nchunks:\n"
	for name, tc := range map[string]struct{ keys, want string }{
		"a command, in dax":     {dax + "  query: CALL X()\n", "query: only a query may be sent…a dax query begins with EVALUATE or DEFINE…begins with CALL"},
		"a command, in mdx":     {mdx + "  query: UPDATE CUBE [S] SET (x) = 0\n", "query: only a query may be sent…an mdx query begins with SELECT or WITH…begins with UPDATE"},
		"a batch, in dax":       {dax + "  query: EVALUATE A; EVALUATE B\n", "query: only one statement may be sent"},
		"a batch, in mdx":       {mdx + "  query: SELECT FROM [A]; CALL X()\n", "query: only one statement may be sent"},
		"a command from a file": {dax + "  query_file: drop.dax\n", "query_file: only a query may be sent…begins with DROP"},
		"a batch from a file":   {mdx + "  query_file: batch.mdx\n", "query_file: only one statement may be sent"},
	} {
		t.Run(name, func(t *testing.T) {
			wantProblems(t, load(t, sales(tc.keys).with(files{
				"queries/drop.dax":  "DROP MINING MODEL [M]\n",
				"queries/batch.mdx": "SELECT FROM [A];\nDROP MINING MODEL [M]\n",
			})), salesPath+":6: chunks: "+tc.want)
		})
	}
}

func TestTheGuardReadsTheStatementAsWritten(t *testing.T) {
	const chunks = "chunks: {type: text, values: [\"a;b\"]}\n"
	for name, tc := range map[string]struct {
		file, content, want string
	}{
		"a placeholder in a query":          {"g.dax", "EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>);\n", ""},
		"a raw placeholder in a name":       {"g.mdx", "SELECT FROM [Sales] WHERE [Date].&[<<chunk:raw>>]\n", ""},
		"a command with a placeholder":      {"g.mdx", "UPDATE CUBE [Sales] SET ([D].&[<<chunk:raw>>]) = 0\n", "only a query may be sent…begins with UPDATE"},
		"a batch with a placeholder":        {"g.dax", "EVALUATE A;\nEVALUATE FILTER(B, B[c] = <<chunk>>)\n", "only one statement may be sent"},
		"a placeholder where a query opens": {"g.dax", "<<chunk:raw>> Sales\n", "only a query may be sent"},
	} {
		t.Run(name, func(t *testing.T) {
			var want []string
			if tc.want != "" {
				want = []string{salesPath + ":4: query_file: " + tc.want}
			}
			wantProblems(t, load(t, sales("query_file: "+tc.file+"\n"+chunks).with(files{"queries/" + tc.file: tc.content})), want...)
		})
	}
}

// A statement in no settled language gets that problem alone, and a pipeline
// on another type of source is not the guard's.
func TestTheGuardNeedsALanguage(t *testing.T) {
	wantSales(t, "query: DROP MINING MODEL [M]\n", ":4: language: needed with an inline query")
	wantProblems(t, load(t, orders("source: erp\nquery: \"SELECT 1 AS a; SELECT 2 AS a\"\ntarget: stg.orders\nstrategy: full\n")))
}
