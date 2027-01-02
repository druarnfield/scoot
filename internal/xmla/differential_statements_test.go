package xmla_test

// The type coverage of the differential test (differential_test.go): the
// statements of #572 and #578, carried from the branches research/ssas-binxml
// and ssas-readers/578, and their generators. Each cell's value is made by
// the statement itself, but for the statements that read Adventure Works or
// the runner's Tabular model (scripts/ssas-runner/model.tmsl.json).
//
// Left on those branches: their statements over the server's own rowsets
// (the $SYSTEM views), but for the one that declares a column xsd:float;
// the long statements, which were for timings; and the statements over the
// databases those branches made for themselves.

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// diffStatement is one statement of the coverage and what it must come to.
type diffStatement struct {
	name    string
	text    string
	outcome diffOutcome
	// column and carried are for xmlCannotCarry: the column of the one cell
	// the text reader refuses, and the string the binary reader hands on.
	column, carried string
	// why is for needsStage5: what stage 5 must add to read it.
	why string
	// moves names the columns whose figure the server keeps about use, so
	// that it may move between the two reads: their cells are held to
	// their type and not to one value.
	moves []string
}

// typeCase is one cell of a statement of one row: a name and the expression
// that makes it.
type typeCase struct{ name, expr string }

// A row of DAX whose every column declares its type.
var daxCases = []typeCase{
	// Integers, at their limits and past what a double holds.
	{"i_zero", `0`},
	{"i_one", `1`},
	{"i_minus", `-1`},
	{"i_max", `9223372036854775807`},
	{"i_min", `-9223372036854775807 - 1`},
	{"i_2p53", `9007199254740993`},
	{"i_2p31", `2147483648`},
	// Doubles.
	{"d_tenth", `0.1`},
	{"d_sum", `0.1 + 0.2`},
	{"d_third", `DIVIDE(1, 3)`},
	{"d_huge", `1.5e300`},
	{"d_max", `1.7976931348623157e308`},
	{"d_16m", `16777217 * 1.0`},
	{"d_eps", `1 + 1 / 4503599627370496`},
	// Currency.
	{"c_four", `CURRENCY(1234.5678)`},
	{"c_small", `CURRENCY(0.0001)`},
	{"c_neg", `CURRENCY(-1234.5678)`},
	{"c_big", `CURRENCY(900000000000000) + CURRENCY(0.5807)`},
	{"c_eight", `CURRENCY(1.23456789)`},
	{"c_third", `CURRENCY(1) / 3`},
	// Dates.
	{"t_date", `DATE(2024, 2, 29)`},
	{"t_time", `DATE(2024, 2, 29) + TIME(13, 14, 15)`},
	{"t_ms1", `DATE(2024, 1, 1) + 1 / 86400000`},
	{"t_ms2", `DATE(2024, 1, 1) + 2 / 86400000`},
	{"t_ms5", `DATE(2024, 1, 1) + 5 / 86400000`},
	{"t_ms789", `DATE(2024, 1, 1) + 45296789 / 86400000`},
	{"t_ms999", `DATE(2024, 1, 1) + 86399999 / 86400000`},
	{"t_1899", `DATE(1899, 12, 31)`},
	{"t_1900", `DATE(1900, 3, 1)`},
	{"t_9999", `DATE(9999, 12, 31)`},
	// Booleans.
	{"b_true", `TRUE()`},
	{"b_false", `FALSE()`},
	// Strings.
	{"s_empty", `""`},
	{"s_space", `" "`},
	{"s_pad", `"  a  "`},
	{"s_xml", `"<&>""'"`},
	{"s_white", `"a" & UNICHAR(9) & "b" & UNICHAR(10) & "c" & UNICHAR(13) & "d"`},
	{"s_latin", `"héllo wörld"`},
	{"s_cjk", `"日本語"`},
	{"s_astral", `"😀"`},
	{"s_comb", `"e" & UNICHAR(769)`},
	// The lengths at which the encoding of a length grows a byte.
	{"s_127", `REPT("a", 127)`},
	{"s_128", `REPT("a", 128)`},
	{"blank", `BLANK()`},
}

// More of the same (#578): currency ending in zeros, dates at one, two and
// 299 ticks of 1/300 s, and doubles whose printing changes form.
var daxMore = []typeCase{
	{"c_zero", `CURRENCY(0)`}, {"c_two", `CURRENCY(2)`}, {"c_half", `CURRENCY(1.5)`},
	{"c_1234_50", `CURRENCY(1234.5)`}, {"c_quarter", `CURRENCY(0.25)`}, {"c_eighth", `CURRENCY(0.125)`},
	{"t_tick1", `DATE(2024, 1, 1) + 1 / 300 / 86400`}, {"t_tick2", `DATE(2024, 1, 1) + 2 / 300 / 86400`},
	{"t_tick299", `DATE(2024, 1, 1) + 299 / 300 / 86400`},
	{"d_1e15", `1e15`}, {"d_1e16", `1e16`}, {"d_1e21", `1e21`}, {"d_small", `1e-7`},
	{"d_neg", `-123.456`}, {"d_whole", `100 * 1.0`}, {"d_pi", `PI()`},
}

// Each of these is a DAX statement of its own: the server may refuse it, or
// a reader its one cell.
var daxAlone = []typeCase{
	{"s_16384", `REPT("a", 16384)`},
	{"s_16383", `REPT("a", 16383)`},
	{"s_long", `REPT("x", 70000) & "é"`},
	{"d_min", `4.9e-324`},
	{"d_negzero", `-0.0`},
	{"d_inf", `1 / 0`},
	{"d_neginf", `-1 / 0`},
	{"d_nan", `0 / 0`},
	{"c_max", `CURRENCY("922337203685477.5807")`},
	{"c_min", `CURRENCY("-922337203685477.5808")`},
	{"t_old", `DATE(1899, 12, 30) - 73000`},
	{"t_9999_end", `DATE(9999, 12, 31) + TIME(23, 59, 59)`},
	{"t_third_ms", `DATE(2024, 1, 1) + 1 / 300 / 86400`},
	{"s_ctl", `"a" & UNICHAR(1) & "b"`},
	{"s_fffe", `"a" & UNICHAR(65534) & "b"`},
}

// A row of MDX: calculated measures, whose columns declare no type, so that
// each cell says its own.
var mdxCases = []typeCase{
	{"p_int", `42`},
	{"p_big", `9007199254740993`},
	{"p_dbl", `0.1`},
	{"p_third", `1 / 3`},
	{"p_huge", `1.5e300`},
	{"p_16m", `16777217.5`},
	{"p_str", `"héllo <&> 日本 😀"`},
	{"p_empty", `""`},
	{"p_date", `CDate("2024-02-29 13:14:15")`},
	{"p_bool", `(1 = 1)`},
	{"p_false", `(1 = 2)`},
	{"p_null", `NULL`},
}

// Each of these is an MDX statement of its own. The CSng cells are the
// 4-byte reals, at their limits.
var mdxAlone = []typeCase{
	{"p_cur", `CCur(1234.5678)`},
	{"p_cur_third", `CCur(1) / 3`},
	{"p_cur_eight", `CCur(1.23456789)`},
	{"p_cur_max", `CCur("922337203685477.5807")`},
	{"p_cdec", `CDec("1.23456789")`},
	{"p_cint", `CInt(7)`},
	{"p_clng", `CLng(70000)`},
	{"p_cbyte", `CByte(200)`},
	{"p_csng", `CSng(0.1)`},
	{"p_cdbl", `CDbl(16777217)`},
	{"p_old", `CDate("1700-01-01")`},
	{"p_ms", `CDate("2024-01-01") + 45296789 / 86400000`},
	{"p_ms1", `CDate("2024-01-01") + 1 / 86400000`},
	{"p_inf", `1 / 0`},
	{"p_err", `"a" / 2`},
	{"p_ctl", `"a" + Chr(1) + "b"`},
	// #578's.
	{"p_negzero", `-0.0`}, {"p_nan", `0 / 0`}, {"p_neginf", `-1 / 0`},
	{"p_real_max", `CSng(3.4028235E38)`}, {"p_real_min", `CSng(1.4E-45)`}, {"p_real_third", `CSng(1 / 3)`},
	{"p_cur_zero", `CCur(0)`}, {"p_cur_two", `CCur(2)`}, {"p_cur_half", `CCur(1.5)`}, {"p_cur_neg", `CCur(-0.5)`},
	{"p_tick", `CDate("2024-01-01") + 1 / 300 / 86400`},
	{"p_cdec_long", `CDec("123456789012345.123456789")`},
	{"p_cbool", `CBool(1)`}, {"p_1e21", `1e21`}, {"p_small", `1e-7`},
}

// The cells of a column whose type changes down the rows: each is a
// calculated member of a hierarchy on the rows, which takes the place of the
// measure's own value.
var mixedCases = []typeCase{
	{"x_int", `42`}, {"x_str", `"héllo"`}, {"x_dbl", `0.5`}, {"x_null", `NULL`}, {"x_date", `CDate("2024-02-29 13:14:15")`},
	{"x_bool", `(1 = 1)`}, {"x_cur", `CCur(1.5)`}, {"x_real", `CSng(0.1)`}, {"x_negzero", `-0.0`}, {"x_big", `9007199254740993`},
}

// The member properties of Adventure Works that #578 read, of several types.
var (
	productProperties  = []string{"List Price", "Dealer Price", "Standard Cost", "Weight", "Days to Manufacture", "Start Date", "Color", "Reorder Point", "Safety Stock Level", "Class"}
	customerProperties = []string{"Birth Date", "Date of First Purchase", "Yearly Income", "Total Children", "Number of Cars Owned", "Phone", "Commute Distance"}
	keyedAttributes    = []string{"[Date].[Date]", "[Date].[Calendar Year]", "[Product].[List Price]", "[Product].[Weight]", "[Customer].[Yearly Income]", "[Customer].[Total Children]", "[Promotion].[Discount Percent]", "[Product].[Days to Manufacture]"}
)

// daxRow is a DAX statement of one row, a column a case.
func daxRow(cases ...typeCase) string {
	var parts []string
	for _, c := range cases {
		parts = append(parts, fmt.Sprintf("%q, %s", c.name, c.expr))
	}
	return "EVALUATE ROW(" + strings.Join(parts, ",\n  ") + ")"
}

// mdxRow is an MDX statement of one row, a calculated measure a case.
func mdxRow(cube string, cases ...typeCase) string {
	var members, names []string
	for _, c := range cases {
		members = append(members, fmt.Sprintf("MEMBER [Measures].[%s] AS %s", c.name, c.expr))
		names = append(names, "[Measures].["+c.name+"]")
	}
	return "WITH " + strings.Join(members, "\n  ") + "\nSELECT {" + strings.Join(names, ", ") + "} ON COLUMNS FROM [" + cube + "]"
}

// mdxColumn is an MDX statement of one column of values, a row a case: each
// case is a calculated member of the hierarchy, on the rows.
func mdxColumn(cube, hierarchy string, cases ...typeCase) string {
	members := []string{"MEMBER [Measures].[v] AS 1"}
	var names []string
	for _, c := range cases {
		members = append(members, fmt.Sprintf("MEMBER %s.[%s] AS %s, SOLVE_ORDER = 10", hierarchy, c.name, c.expr))
		names = append(names, hierarchy+".["+c.name+"]")
	}
	return "WITH " + strings.Join(members, "\n  ") + "\nSELECT {[Measures].[v]} ON COLUMNS,\n  {" + strings.Join(names, ", ") + "} ON ROWS\nFROM [" + cube + "]"
}

// cannotCarry is the outcome of a statement whose one cell is a string with
// a character XML cannot carry.
func cannotCarry(st diffStatement, column, carried string) diffStatement {
	st.outcome, st.column, st.carried = xmlCannotCarry, column, carried
	return st
}

// A typed value in a column declared a string: what stage 5 adds.
const typedInAString = "a member's key or value arrives as what it is, in a column declared a string"

// differentialStatements is the coverage for a server of the mode, whose
// cube or model MDX knows as cube.
func differentialStatements(mode xmlatest.ServerKind, cube string) []diffStatement {
	all := []diffStatement{
		{name: "dax-types", text: daxRow(daxCases...)},
		{name: "dax-more", text: daxRow(daxMore...)},
		{name: "dax-nulls", text: `EVALUATE UNION(
  ROW("i", 1, "d", 0.5, "c", CURRENCY(1.5), "s", "a", "t", DATE(2020, 1, 2), "b", TRUE()),
  ROW("i", BLANK(), "d", BLANK(), "c", BLANK(), "s", BLANK(), "t", BLANK(), "b", BLANK()),
  ROW("i", 2, "d", BLANK(), "c", CURRENCY(2), "s", "", "t", BLANK(), "b", FALSE()))`},
		{name: "dax-names", text: `EVALUATE ROW("a b", 1, "é col", 2, "x.y", 3, "1st", 4, "a<b", 5)`},
		{name: "dax-empty", text: `EVALUATE FILTER(ROW("n", 1, "s", "x", "c", CURRENCY(1)), FALSE())`},
		{name: "dax-fault", text: `EVALUATE ROW("x", 1 +)`, outcome: bothFail},
		{name: "dax-late-fault", outcome: failAfterRows,
			text: `EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 300000), "v", IF([Value] = 299999, ERROR("late"), [Value]))`},
		{name: "mdx-types", text: mdxRow(cube, mdxCases...)},
		{name: "mdx-empty", text: `WITH MEMBER [Measures].[one] AS 1 SELECT {[Measures].[one]} ON COLUMNS, {} ON ROWS FROM [` + cube + `]`},
		{name: "mdx-fault", text: `SELECT {[Measures].[nothing]} ON COLUMNS FROM`, outcome: bothFail},
		// The one statement found whose answer declares a column xsd:float:
		// a rowset of the server's own. No DAX or MDX statement was found
		// that returns one. The two figures are the server's count of the
		// database's use, which a read may move.
		{name: "catalogs-declared-float", moves: []string{"POPULARITY", "WEIGHTEDPOPULARITY"},
			text: `SELECT [CATALOG_NAME], [POPULARITY], [WEIGHTEDPOPULARITY] FROM $SYSTEM.DBSCHEMA_CATALOGS`},
	}
	for _, c := range daxAlone {
		st := diffStatement{name: "dax-alone-" + c.name, text: daxRow(c)}
		switch {
		// DAX will not make a string XML cannot carry: the server refuses
		// the statement.
		case c.name == "s_ctl" || c.name == "s_fffe":
			st.outcome = bothFail
		// Multidimensional refuses a string this long, with a memory error.
		case c.name == "s_long" && mode == xmlatest.Multidimensional:
			st.outcome = bothFail
		}
		all = append(all, st)
	}
	for _, c := range mdxAlone {
		st := diffStatement{name: "mdx-alone-" + c.name, text: mdxRow(cube, c)}
		switch c.name {
		case "p_ctl":
			st = cannotCarry(st, "[Measures].[p_ctl]", "a\x01b")
		case "p_err":
			// A string divided by a number is an error on Tabular, and a
			// value on Multidimensional.
			if mode == xmlatest.Tabular {
				st.outcome = bothFail
			}
		}
		all = append(all, st)
	}

	// A column whose cells change type down the rows, and an error in a
	// cell after rows: an MDX statement's fault after rows.
	hierarchy, lateError := "[Date].[Calendar Year]", bothRead
	if mode == xmlatest.Tabular {
		// On Tabular the cell is an error, and fails the read after the
		// rows before it. On Multidimensional it is a value.
		hierarchy, lateError = "[t].[id]", failAfterRows
	}
	all = append(all,
		diffStatement{name: "mdx-mixed-made", text: mdxColumn(cube, hierarchy, mixedCases...)},
		diffStatement{name: "mdx-late-cell-error", outcome: lateError,
			text: mdxColumn(cube, hierarchy, typeCase{"x_one", `1`}, typeCase{"x_two", `"two"`}, typeCase{"x_err", `"a" / 2`}, typeCase{"x_four", `4`})},
	)

	if mode == xmlatest.Tabular {
		// The model's own table: stored columns of each type, and a row of
		// nulls; then each column's members, with their keys and values.
		all = append(all, diffStatement{name: "dax-stored", text: `EVALUATE t ORDER BY t[id]`})
		all = append(all, diffStatement{name: "mdx-stored",
			text: `WITH MEMBER [Measures].[one] AS 1 SELECT {[Measures].[one]} ON COLUMNS, [t].[name].[name].ALLMEMBERS DIMENSION PROPERTIES MEMBER_CAPTION, MEMBER_UNIQUE_NAME ON ROWS FROM [` + cube + `]`})
		for _, column := range []string{"id", "name", "amount", "ratio", "at", "ok"} {
			st := diffStatement{name: "mdx-key-t-" + column, outcome: needsStage5, why: typedInAString,
				text: `WITH MEMBER [Measures].[one] AS 1 SELECT {[Measures].[one]} ON COLUMNS,
  [t].[` + column + `].[` + column + `].MEMBERS DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, MEMBER_CAPTION ON ROWS
FROM [` + cube + `]`}
			// A string's key and value are strings.
			if column == "name" {
				st.outcome, st.why = bothRead, ""
			}
			all = append(all, st)
		}
		return all
	}

	// Adventure Works: measures of several types, a column whose cells
	// change type down the rows and whose first is empty, and member keys,
	// values and properties of several types.
	all = append(all,
		diffStatement{name: "mdx-measures", text: `SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity], [Measures].[Internet Order Count],
  [Measures].[Internet Gross Profit Margin], [Measures].[Internet Average Unit Price], [Measures].[Customer Count]} ON COLUMNS,
  [Date].[Calendar Year].[Calendar Year].MEMBERS ON ROWS
FROM [` + cube + `]`},
		diffStatement{name: "mdx-mixed", text: `WITH MEMBER [Measures].[mix] AS
  CASE WHEN IsEmpty([Measures].[Internet Order Quantity]) THEN NULL
       WHEN [Measures].[Internet Order Quantity] > 20000 THEN "many"
       WHEN [Measures].[Internet Order Quantity] > 3000 THEN [Measures].[Internet Sales Amount]
       ELSE [Measures].[Internet Order Quantity] / 7 END
SELECT {[Measures].[mix], [Measures].[Internet Order Quantity]} ON COLUMNS,
  [Date].[Calendar Year].[Calendar Year].MEMBERS ON ROWS
FROM [` + cube + `]`},
		diffStatement{name: "mdx-properties", outcome: needsStage5, why: typedInAString,
			text: `SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  [Date].[Date].[Date].MEMBERS
    DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, MEMBER_UNIQUE_NAME, [Date].[Date].[Day Name] ON ROWS
FROM [` + cube + `]`},
	)
	property := func(dimension, p string) {
		all = append(all, diffStatement{
			name: "mdx-property-" + strings.ToLower(dimension) + "-" + strings.ReplaceAll(strings.ToLower(p), " ", "-"),
			text: fmt.Sprintf(`SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  HEAD([%[1]s].[%[1]s].[%[1]s].MEMBERS, 40) DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, [%[1]s].[%[1]s].[%[2]s] ON ROWS
FROM [%[3]s]`, dimension, p, cube)})
	}
	for _, p := range productProperties {
		property("Product", p)
	}
	for _, p := range customerProperties {
		property("Customer", p)
	}
	for _, attribute := range keyedAttributes {
		level := attribute[strings.LastIndex(attribute, "."):]
		st := diffStatement{
			name: "mdx-key-" + strings.NewReplacer("[", "", "]", "", ".", "-", " ", "-").Replace(strings.ToLower(attribute)), outcome: needsStage5, why: typedInAString,
			text: `SELECT {[Measures].[Internet Sales Amount]} ON COLUMNS,
  HEAD(` + attribute + level + `.MEMBERS, 40) DIMENSION PROPERTIES MEMBER_KEY, MEMBER_VALUE, MEMBER_CAPTION ON ROWS
FROM [` + cube + `]`}
		// This attribute's keys and values are strings.
		if attribute == "[Customer].[Yearly Income]" {
			st.outcome, st.why = bothRead, ""
		}
		all = append(all, st)
	}
	return all
}
