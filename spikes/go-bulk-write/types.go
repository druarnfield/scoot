// Prototype for issue #185: every type a target definition can hold, loaded
// by the vector encoder and by the mssql extension as scoot drives it, and
// every landed cell compared byte for byte.
//
// Throwaway. A case is one target column type with the DuckDB type scoot
// stages for it and a list of values at the edges of its range. Values the
// check before writing rejects today are in the list too, marked, so what
// each path does with them if they ever arrived is on record.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

type tval struct {
	sql     string // a DuckDB expression
	checked string // not empty: the check before writing rejects it today, by this test
}

type tcase struct {
	col   string // the target column's type as the DDL writes it
	duck  string // the DuckDB type scoot stages for it
	style int    // CONVERT style that prints it
	vals  []tval
	modes []string // encoder wire modes to run; none means nvarchar
}

type cell struct {
	Case    string `json:"case"`
	NotNull bool   `json:"not_null"`
	Mode    string `json:"wire_mode"`
	ID      int    `json:"id"`
	Sent    string `json:"sent_sql"`
	Staged  string `json:"staged_as"`
	Checked string `json:"check_rejects_today,omitempty"`
	Enc     string `json:"encoder_landed"`
	Ext     string `json:"extension_landed"`
	EncShow string `json:"encoder_reads_as,omitempty"`
	ExtShow string `json:"extension_reads_as,omitempty"`
	EncErr  string `json:"encoder_error,omitempty"`
	ExtErr  string `json:"extension_error,omitempty"`
	Verdict string `json:"verdict"`
	// Lossy: both paths landed the same bytes, and they are not the text sent
	// (a character the code page lacks, or a cut).
	Lossy bool `json:"same_but_not_the_text_sent,omitempty"`
}

func v(sqls ...string) []tval {
	out := make([]tval, len(sqls))
	for i, s := range sqls {
		out[i] = tval{sql: s}
	}
	return out
}

func rejected(test string, sqls ...string) []tval {
	out := v(sqls...)
	for i := range out {
		out[i].checked = test
	}
	return out
}

func join(lists ...[]tval) []tval {
	var out []tval
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func q(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

var texts = []string{"plain ascii", "café", "naïve Zoë", "price €5", "Ærøskøbing", "", "日本語 text", "smile 😀 end", "Привет",
	"Ā best fit", "ｆｕｌｌ", "trail  ", "¥5 ‾ 〜", "Ω√∞", " lead", "it's \"q\""}

func textVals() []tval {
	var out []tval
	for _, t := range texts {
		out = append(out, tval{sql: q(t)})
	}
	return append(out, v(`'a' || chr(0) || 'b'`, `'a\' || chr(10) || 'b'`, `'a\' || chr(13) || chr(10) || 'b'`, `chr(128) || 'c1'`, `'\'`)...)
}

func typeCases() []tcase {
	var cases []tcase
	add := func(col, duck string, style int, vals ...[]tval) {
		cases = append(cases, tcase{col: col, duck: duck, style: style, vals: join(vals...)})
	}
	add("bit", "BOOLEAN", 0, v("true", "false"))
	add("tinyint", "UTINYINT", 0, v("0", "1", "127", "128", "255"))
	add("smallint", "SMALLINT", 0, v("-32768", "-1", "0", "1", "32767"))
	add("int", "INTEGER", 0, v("-2147483648", "-1", "0", "1", "2147483647"))
	add("bigint", "BIGINT", 0, v("-9223372036854775808", "-1", "0", "1", "9223372036854775807"))

	nines := func(n int) string { return strings.Repeat("9", n) }
	for _, d := range [][2]int{{1, 0}, {4, 0}, {4, 4}, {9, 2}, {9, 9}, {10, 0}, {18, 0}, {18, 4}, {18, 18}, {19, 0}, {19, 4}, {28, 10}, {28, 28}, {29, 0}, {38, 0}, {38, 10}, {38, 38}} {
		p, s := d[0], d[1]
		most := nines(p-s) + "." + nines(s)
		if s == 0 {
			most = nines(p)
		}
		if p == s {
			most = "0." + nines(s)
		}
		small := "1"
		if s > 0 {
			small = "0." + strings.Repeat("0", s-1) + "1"
		}
		for _, name := range []string{"decimal", "numeric"} {
			if name == "numeric" && p != 18 && p != 38 {
				continue
			}
			add(fmt.Sprintf("%s(%d,%d)", name, p, s), fmt.Sprintf("DECIMAL(%d,%d)", p, s), 0, v("0", q(small), q("-"+small), q(most), q("-"+most)))
		}
	}
	add("money", "DECIMAL(19,4)", 2, v("0", "0.0001", "-0.0001", "1.5", "-1.5", "214748.3647", "214748.3648", "-214748.3649", "429496.7296",
		"922337203685477.5807", "-922337203685477.5808", "922337203685477.5808", "-922337203685477.5809", "999999999999999.9999", "-999999999999999.9999"))
	add("smallmoney", "DECIMAL(10,4)", 2, v("0", "0.0001", "-0.0001", "1.5", "214748.3647", "-214748.3648", "214748.3648", "-214748.3649", "999999.9999", "-999999.9999"))

	add("float", "DOUBLE", 3, v("0", "'-0.0'", "0.1", "-0.1", "4.9406564584124654e-324", "-4.9406564584124654e-324", "2.2250738585072014e-308", "2.2250738585072009e-308",
		"1.7976931348623157e308", "-1.7976931348623157e308", "1.0000000000000002", "123456789.123456789"), rejected("range", "'nan'", "'inf'", "'-inf'"))
	add("real", "FLOAT", 3, v("0", "'-0.0'", "0.1", "-0.1", "1e-45", "-1e-45", "1.17549435e-38", "1.17549421e-38", "3.4028235e38", "-3.4028235e38", "16777217", "1.0000001"),
		rejected("range", "'nan'", "'inf'", "'-inf'"))

	add("date", "DATE", 121, v("'0001-01-01'", "'0001-01-02'", "'1582-10-04'", "'1582-10-15'", "'1752-12-31'", "'1753-01-01'", "'1899-12-31'", "'1900-01-01'", "'1969-12-31'", "'1970-01-01'",
		"'2024-02-29'", "'2079-06-06'", "'9999-12-31'"), rejected("range", "'0001-01-01'::DATE - 1", "'10000-01-01'", "'0044-03-15 (BC)'", "'infinity'", "'-infinity'", "'5877641-06-10'", "'32768-01-01'", "'47937-06-25'"))

	stamps := v("'0001-01-01 00:00:00'", "'0001-01-01 00:00:00.000001'", "'1969-12-31 23:59:59.999999'", "'1970-01-01 00:00:00'", "'1600-06-15 12:34:56.654321'",
		"'2024-02-29 12:34:56.123456'", "'2024-02-29 12:34:56.5'", "'2024-02-29 12:34:57.5'", "'2024-02-29 12:34:56.499999'", "'2024-02-29 12:34:56.500001'",
		"'2024-02-29 12:34:56.05'", "'2024-02-29 12:34:56.15'", "'2024-02-29 12:34:56.25'", "'2024-02-29 12:34:56.005'", "'2024-02-29 12:34:56.015'", "'2024-02-29 12:34:56.0005'", "'2024-02-29 12:34:56.0015'",
		"'2024-02-29 12:34:56.00005'", "'2024-02-29 12:34:56.00015'", "'2024-02-29 12:34:56.000005'", "'2024-02-29 12:34:56.000015'", "'2024-02-29 12:34:56.000004'", "'2024-02-29 12:34:56.000006'",
		"'1960-02-29 12:34:56.5'", "'1960-02-29 12:34:56.499999'", "'1960-02-29 12:34:56.000005'", "'0001-01-01 00:00:00.5'",
		"'2024-12-31 23:59:59.999999'", "'2024-02-28 23:59:59.5'", "'9999-12-31 23:59:59'")
	for n := 0; n <= 6; n++ {
		last := "9999-12-31 23:59:59"
		if n > 0 {
			last += "." + nines(n)
		}
		vals := join(stamps, v("'"+last+"'"))
		if n < 6 {
			vals = append(vals, rejected("range", "'"+last+"' || '"+map[bool]string{true: ".", false: ""}[n == 0]+"5'", "'9999-12-31 23:59:59.999999'")...)
		}
		vals = append(vals, rejected("range", "'0001-01-01 00:00:00'::TIMESTAMP - INTERVAL 1 MICROSECOND", "'10000-01-01 00:00:00'", "'0044-03-15 (BC) 00:00:00'", "'infinity'", "'-infinity'", "'294247-01-10 04:00:54.775806'", "'290309-12-22 (BC) 00:00:00'")...)
		add(fmt.Sprintf("datetime2(%d)", n), "TIMESTAMP", 121, vals)
	}
	add("datetime", "TIMESTAMP", 121, v("'1753-01-01 00:00:00'", "'1899-12-31 23:59:59.997'", "'1900-01-01 00:00:00'", "'1969-12-31 23:59:59.999'", "'2024-02-29 12:34:56'",
		"'2024-02-29 12:34:56.001'", "'2024-02-29 12:34:56.002'", "'2024-02-29 12:34:56.003'", "'2024-02-29 12:34:56.004'", "'2024-02-29 12:34:56.005'", "'2024-02-29 12:34:56.006'",
		"'2024-02-29 12:34:56.007'", "'2024-02-29 12:34:56.008'", "'2024-02-29 12:34:56.009'", "'2024-02-29 12:34:56.0015'", "'2024-02-29 12:34:56.001666'", "'2024-02-29 12:34:56.001667'",
		"'2024-02-29 12:34:56.004999'", "'2024-02-29 12:34:56.0085'", "'2024-02-29 12:34:56.123456'", "'2024-02-29 12:34:56.9985'", "'2024-02-29 12:34:56.998333'", "'2024-02-29 12:34:56.998334'",
		"'2024-02-29 12:34:56.999'", "'2024-12-31 23:59:59.999'", "'1800-06-15 12:34:56.123456'", "'1800-06-15 12:34:56.0015'", "'9999-12-31 23:59:59.997'", "'9999-12-31 23:59:59.998'"),
		rejected("range", "'9999-12-31 23:59:59.999'", "'9999-12-31 23:59:59.998001'", "'1752-12-31 23:59:59.999'", "'1752-12-31 00:00:00'", "'0001-01-01 00:00:00'", "'10000-01-01 00:00:00'", "'infinity'", "'-infinity'"))
	add("smalldatetime", "TIMESTAMP", 121, v("'1900-01-01 00:00:00'", "'1900-01-01 00:00:29.998'", "'1900-01-01 00:00:29.999'", "'1900-01-01 00:00:30'", "'2024-02-29 12:34:56'",
		"'2024-02-29 12:34:29.998'", "'2024-02-29 12:34:29.999'", "'2024-02-29 12:34:29.999999'", "'2024-02-29 12:34:29.9985'", "'2024-02-29 12:34:29.998333'", "'2024-02-29 12:34:29.998334'", "'2024-02-29 12:34:30'", "'2024-02-29 12:35:30'", "'2024-02-29 23:59:30'", "'2024-12-31 23:59:59.999999'",
		"'1960-02-29 12:34:29.999'", "'1960-02-29 12:34:30'", "'2079-06-06 23:59:00'", "'2079-06-06 23:59:29.998'", "'2079-06-06 23:59:29.999'", "'2079-06-06 23:59:29.999999'"),
		rejected("range", "'2079-06-06 23:59:30'", "'2079-06-07 00:00:00'", "'1899-12-31 23:59:59.999999'", "'1899-12-31 23:59:30'", "'1899-12-31 23:59:29'", "'1899-12-31 00:00:00'", "'0001-01-01 00:00:00'", "'9999-12-31 00:00:00'", "'infinity'", "'-infinity'"))
	for n := 0; n <= 7; n++ {
		add(fmt.Sprintf("time(%d)", n), "TIME", 121, v("'00:00:00'", "'00:00:00.000001'", "'12:34:56.123456'", "'12:34:56.5'", "'12:34:57.5'", "'12:34:56.499999'", "'12:34:56.05'", "'12:34:56.15'",
			"'12:34:56.005'", "'12:34:56.015'", "'12:34:56.0005'", "'12:34:56.0015'", "'12:34:56.00005'", "'12:34:56.00015'", "'12:34:56.000005'", "'12:34:56.000015'",
			"'23:59:59'", "'23:59:59.4'", "'23:59:59.5'", "'23:59:59.95'", "'23:59:59.995'", "'23:59:59.9995'", "'23:59:59.99995'", "'23:59:59.999995'", "'23:59:59.999999'"),
			rejected("range", "'24:00:00'"))
	}
	add("datetimeoffset(6)", "TIMESTAMPTZ", 121, v("'0001-01-01 00:00:00+00'", "'1969-12-31 23:59:59.999999+00'", "'1970-01-01 00:00:00+00'", "'2024-02-29 12:34:56.123456+00'",
		"'2024-02-29 12:34:56.123456+05:30'", "'2024-02-29 23:30:00-08:00'", "'9999-12-31 23:59:59.999999+00'"),
		rejected("range", "'0001-01-01 00:00:00+00'::TIMESTAMPTZ - INTERVAL 1 MICROSECOND", "'10000-01-01 00:00:00+00'", "'infinity'", "'-infinity'"))
	add("uniqueidentifier", "UUID", 0, v("'00000000-0000-0000-0000-000000000000'", "'ffffffff-ffff-ffff-ffff-ffffffffffff'", "'00112233-4455-6677-8899-aabbccddeeff'",
		"'80000000-0000-0000-0000-000000000000'", "'7fffffff-ffff-ffff-ffff-ffffffffffff'", "'00000000-0000-0000-0000-000000000001'", "'01000000-0000-0000-0000-000000000000'"))

	rep := func(s string, n int) string { return fmt.Sprintf("repeat(%s, %d)", q(s), n) }
	long := v(rep("x", 4001), rep("é", 8001), rep("日本", 50000), rep("😀", 40000), rep("abcdefghij", 300000))
	add("nvarchar(40)", "VARCHAR", 0, textVals(), v(rep("x", 40), rep("é", 40), rep("😀", 20)), rejected("length", rep("x", 41), rep("😀", 21), rep("x", 5000)))
	add("nvarchar(4000)", "VARCHAR", 0, textVals(), v(rep("x", 4000), rep("日", 4000), rep("😀", 2000)), rejected("length", rep("x", 4001), rep("😀", 2001)))
	add("nvarchar(max)", "VARCHAR", 0, textVals(), long)
	add("nchar(10)", "VARCHAR", 0, textVals()[:11], v(rep("x", 10), rep("😀", 5)), rejected("length", rep("x", 11), rep("😀", 6)))

	// char and varchar: a single-byte code page two ways, another single-byte
	// one, two double-byte ones, a UTF-8 collation, and the old SQL collation
	// of code page 1252 with its own sort id.
	for _, c := range []struct {
		collation string
		wide      string // a character that takes two or more bytes in the code page, if it has one
		modes     []string
	}{
		{"Latin1_General_CI_AS", "", []string{"nvarchar", "native"}},
		{"SQL_Latin1_General_CP1_CI_AS", "", []string{"nvarchar"}},
		{"Cyrillic_General_CI_AS", "", []string{"nvarchar"}},
		{"Thai_CI_AS", "", []string{"nvarchar"}},
		{"Japanese_CI_AS", "日", []string{"nvarchar"}},
		{"Chinese_PRC_CI_AS", "日", []string{"nvarchar"}},
		{"Latin1_General_100_CI_AS_SC_UTF8", "é", []string{"nvarchar", "nvarchar-all"}},
	} {
		with := func(typ string, vals ...[]tval) {
			cases = append(cases, tcase{col: typ + " COLLATE " + c.collation, duck: "VARCHAR", vals: join(vals...), modes: c.modes})
		}
		var wide40, wideMax []tval
		if c.wide != "" {
			// Within the bound in characters, over it in bytes: the check counts characters.
			wide40 = v(rep(c.wide, 20), rep(c.wide, 21), rep(c.wide, 40))
			wideMax = v(rep(c.wide, 4000), rep(c.wide, 4001), rep(c.wide, 8000))
		}
		with("varchar(40)", textVals(), v(rep("x", 40)), wide40, rejected("length", rep("x", 41), rep("x", 5000)))
		with("char(10)", textVals()[:11], v(rep("x", 10)), rejected("length", rep("x", 11)))
		with("varchar(8000)", textVals()[:11], v(rep("x", 4000), rep("x", 4001), rep("x", 8000)), wideMax, rejected("length", rep("x", 8001)))
		with("varchar(max)", textVals(), long)
	}

	blob := func(hex string) string { return "from_hex('" + hex + "')" }
	add("binary(8)", "BLOB", 1, v(blob(""), blob("00"), blob("FF00AB"), blob("0102030405060708"), blob("0000000000000000")), rejected("length", blob("010203040506070809")))
	add("varbinary(16)", "BLOB", 1, v(blob(""), blob("00"), blob("FF00AB"), blob("000102030405060708090A0B0C0D0E0F")), rejected("length", blob("000102030405060708090A0B0C0D0E0F10")))
	add("varbinary(8000)", "BLOB", 1, v(blob(""), blob("00"), "repeat('x', 8000)::BLOB"), rejected("length", "repeat('x', 8001)::BLOB"))
	add("varbinary(max)", "BLOB", 1, v(blob(""), blob("00"), blob("FF00AB"), "repeat('x', 8001)::BLOB", "repeat('abcdefghij', 300000)::BLOB"))
	return cases
}

var text = regexp.MustCompile(`^n?(var)?char`)

var bounded = regexp.MustCompile(`^(nchar|nvarchar|char|varchar|binary|varbinary)\((\d+)\)`)

func short(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + fmt.Sprintf("… (%d characters)", len(r))
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return short(strings.Join(strings.Fields(err.Error()), " "), 300)
}

// typeCheck runs every case, nullable and NOT NULL, in each of its wire
// modes; writes every cell to out as JSON lines; and prints the summary.
func typeCheck(ctx context.Context, duck, ms *sql.DB, host, port, user, password, database, out, only, skip string) {
	cases := typeCases()
	type run struct {
		c       tcase
		notNull bool
		mode    string
		n       int
		vals    []tval
		err     [2]map[int]string // per id: encoder, extension
	}
	var runs []*run
	for _, c := range cases {
		if only != "" && !strings.Contains(c.col, only) {
			continue
		}
		if skip != "" && strings.Contains(c.col, skip) {
			continue
		}
		modes := c.modes
		if modes == nil {
			modes = []string{"nvarchar"}
		}
		for _, mode := range modes {
			for _, notNull := range []bool{false, true} {
				r := &run{c: c, notNull: notNull, mode: mode, n: len(runs), vals: append([]tval(nil), c.vals...)}
				null := tval{sql: "NULL"}
				if notNull {
					null.checked = "null"
				}
				r.vals = append(r.vals, null)
				r.err = [2]map[int]string{{}, {}}
				runs = append(runs, r)
			}
		}
	}
	_, err := duck.Exec("SET TimeZone = 'UTC'")
	check(err)
	exec(ms, "IF SCHEMA_ID('scoot_spike') IS NULL EXEC('CREATE SCHEMA scoot_spike')")
	name := func(r *run, path string) string { return fmt.Sprintf("scoot_spike.t%d_%s", r.n, path) }
	staged := map[*run]map[int]string{}
	for _, r := range runs {
		null := "NULL"
		if r.notNull {
			null = "NOT NULL"
		}
		for _, path := range []string{"enc", "ext"} {
			exec(ms, "DROP TABLE IF EXISTS "+name(r, path))
			exec(ms, fmt.Sprintf("CREATE TABLE %s (id int NOT NULL, v %s %s)", name(r, path), r.c.col, null))
		}
		_, err := duck.Exec(fmt.Sprintf("CREATE TABLE tc%d (id INTEGER, v %s)", r.n, r.c.duck))
		check(err)
		staged[r] = map[int]string{}
		for id, val := range r.vals {
			if _, err := duck.Exec(fmt.Sprintf("INSERT INTO tc%d VALUES (%d, CAST(%s AS %s))", r.n, id, val.sql, r.c.duck)); err != nil {
				staged[r][id] = "DuckDB cannot hold it: " + errText(err)
				continue
			}
			// The check's own length tests (internal/definition/check.go),
			// so every over-length value is marked whoever wrote the list.
			if m := bounded.FindStringSubmatch(r.c.col); m != nil && val.checked == "" {
				pred := fmt.Sprintf("length(v) > %s", m[2])
				switch m[1] {
				case "nchar", "nvarchar":
					pred = fmt.Sprintf(`length(v) + length(regexp_replace(v, '[^\x{10000}-\x{10FFFF}]', '', 'g')) > %s`, m[2])
				case "binary", "varbinary":
					pred = fmt.Sprintf("octet_length(v) > %s", m[2])
				}
				var over bool
				check(duck.QueryRow(fmt.Sprintf("SELECT COALESCE(%s, false) FROM tc%d WHERE id = %d", pred, r.n, id)).Scan(&over))
				if over {
					r.vals[id].checked = "length"
				}
			}
			var s sql.NullString
			check(duck.QueryRow(fmt.Sprintf("SELECT CAST(v AS VARCHAR) FROM tc%d WHERE id = %d", r.n, id)).Scan(&s))
			staged[r][id] = "NULL"
			if s.Valid {
				staged[r][id] = short(s.String, 60)
			}
		}
	}
	for _, s := range []string{
		"LOAD mssql", "SET GLOBAL mssql_insert_bcp_threshold = 1", "SET GLOBAL mssql_query_timeout = 0",
		fmt.Sprintf("CREATE OR REPLACE SECRET ms (TYPE mssql, host '%s', port %s, database '%s', user '%s', password '%s', trust_server_certificate true)", host, port, database, user, strings.ReplaceAll(password, "'", "''")),
		"ATTACH '' AS ms (TYPE mssql, SECRET ms)",
	} {
		_, err := duck.Exec(s)
		check(err)
	}

	// load sends the rows with the given ids by one path, as one copy.
	load := func(r *run, path string, ids []int) error {
		list := make([]string, len(ids))
		for i, id := range ids {
			list[i] = fmt.Sprint(id)
		}
		query := fmt.Sprintf("SELECT id, v FROM tc%d WHERE id IN (%s) ORDER BY id", r.n, strings.Join(list, ", "))
		if path == "enc" {
			table, wireMode = name(r, "enc"), r.mode
			return loadEnc(ctx, duck, ms, []string{"id", "v"}, query, true, true)
		}
		// As scoot's BulkInsert: the extension will not send one row by its
		// bulk path, so a single row is written twice and one deleted.
		if len(ids) == 1 {
			query = "SELECT q.* FROM (" + query + ") AS q, range(2)"
		}
		_, err := duck.Exec(fmt.Sprintf("INSERT INTO ms.scoot_spike.t%d_ext (id, v) %s", r.n, query))
		if err == nil && len(ids) == 1 {
			_, err = ms.Exec(fmt.Sprintf("DELETE TOP (1) FROM %s WHERE id = %d", name(r, "ext"), ids[0]))
		}
		return err
	}

	f, err := os.Create(out)
	check(err)
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	var cells []cell
	for _, r := range runs {
		var clean, alone []int
		for id, val := range r.vals {
			switch {
			case strings.HasPrefix(staged[r][id], "DuckDB cannot"):
			case val.checked != "":
				alone = append(alone, id)
			default:
				clean = append(clean, id)
			}
		}
		for pi, path := range []string{"enc", "ext"} {
			// The values the check lets through go as one copy; if that
			// fails, and for the others, a copy a value.
			if len(clean) > 0 {
				if err := load(r, path, clean); err != nil {
					exec(ms, "TRUNCATE TABLE "+name(r, path))
					for _, id := range clean {
						if err := load(r, path, []int{id}); err != nil {
							r.err[pi][id] = errText(err)
						}
					}
				}
			}
			for _, id := range alone {
				if err := load(r, path, []int{id}); err != nil {
					r.err[pi][id] = errText(err)
				}
			}
		}
		landed := func(path string) (map[int][2]string, map[int]int) {
			hex := "CASE WHEN v IS NULL THEN 'NULL' WHEN DATALENGTH(v) <= 64 THEN CONVERT(varchar(200), CAST(v AS varbinary(64)), 2) " +
				"ELSE CAST(DATALENGTH(v) AS varchar(20)) + ' bytes, sha256 ' + CONVERT(varchar(64), HASHBYTES('SHA2_256', CAST(v AS varbinary(max))), 2) END"
			rows, err := ms.Query(fmt.Sprintf("SELECT id, %s, ISNULL(CONVERT(nvarchar(80), v, %d), N'NULL') FROM %s", hex, r.c.style, name(r, path)))
			check(err)
			defer rows.Close()
			got, count := map[int][2]string{}, map[int]int{}
			for rows.Next() {
				var id int
				var h, s string
				check(rows.Scan(&id, &h, &s))
				got[id] = [2]string{h, s}
				count[id]++
			}
			check(rows.Err())
			return got, count
		}
		encGot, encCount := landed("enc")
		extGot, extCount := landed("ext")
		for id, val := range r.vals {
			c := cell{Case: r.c.col, NotNull: r.notNull, Mode: r.mode, ID: id, Sent: short(val.sql, 80), Staged: staged[r][id], Checked: val.checked,
				Enc: "nothing", Ext: "nothing", EncErr: r.err[0][id], ExtErr: r.err[1][id]}
			if g, ok := encGot[id]; ok {
				c.Enc, c.EncShow = g[0], g[1]
			}
			if g, ok := extGot[id]; ok {
				c.Ext, c.ExtShow = g[0], g[1]
			}
			_, e := encGot[id]
			_, x := extGot[id]
			switch {
			case strings.HasPrefix(c.Staged, "DuckDB cannot"):
				c.Verdict = "not stageable"
			case encCount[id] > 1 || extCount[id] > 1:
				c.Verdict = "DUPLICATED"
			case e && x && c.Enc == c.Ext:
				c.Verdict = "same"
			case e && x:
				c.Verdict = "DIFFERENT"
			case !e && !x:
				c.Verdict = "both refused"
			case e:
				c.Verdict = "ONLY THE ENCODER LANDED IT"
			default:
				c.Verdict = "ONLY THE EXTENSION LANDED IT"
			}
			if (c.Verdict == "both refused") != (c.EncErr != "" && c.ExtErr != "") && c.Verdict != "not stageable" && c.Verdict != "ONLY THE ENCODER LANDED IT" && c.Verdict != "ONLY THE EXTENSION LANDED IT" {
				c.Verdict += " (an error and a landed row disagree)"
			}
			if text.MatchString(r.c.col) && c.Verdict == "same" && c.Staged != "NULL" && !strings.Contains(c.Staged, "…") && !strings.Contains(c.Staged, "\x00") &&
				strings.TrimRight(c.ExtShow, " ") != strings.TrimRight(c.Staged, " ") {
				c.Lossy = true
			}
			cells = append(cells, c)
			check(enc.Encode(c))
		}
		exec(ms, "DROP TABLE IF EXISTS "+name(r, "enc"))
		exec(ms, "DROP TABLE IF EXISTS "+name(r, "ext"))
	}

	// The summary: a line a case, then every cell that is not simply the same.
	type key struct {
		col, mode string
		notNull   bool
	}
	counts := map[key]map[string]int{}
	var order []key
	for _, c := range cells {
		k := key{c.Case, c.Mode, c.NotNull}
		if counts[k] == nil {
			counts[k] = map[string]int{}
			order = append(order, k)
		}
		counts[k][c.Verdict]++
		counts[k]["cells"]++
	}
	total := map[string]int{}
	fmt.Println("| target column | wire | NOT NULL | cells | same | both refused | other |")
	fmt.Println("|---|---|---|---|---|---|---|")
	for _, k := range order {
		n := counts[k]
		var other []string
		for verdict, count := range n {
			total[verdict] += count
			if verdict != "cells" && verdict != "same" && verdict != "both refused" {
				other = append(other, fmt.Sprintf("%d %s", count, verdict))
			}
		}
		sort.Strings(other)
		fmt.Printf("| `%s` | %s | %v | %d | %d | %d | %s |\n", k.col, k.mode, k.notNull, n["cells"], n["same"], n["both refused"], strings.Join(other, ", "))
	}
	fmt.Printf("\ntotals: %v\n\n", total)
	fmt.Println("| target column | wire | NOT NULL | sent | check rejects today | verdict | encoder | extension |")
	fmt.Println("|---|---|---|---|---|---|---|---|")
	for _, c := range cells {
		if c.Verdict == "same" && c.Checked == "" && !c.Lossy {
			continue
		}
		if c.Lossy {
			c.Verdict += ", not the text sent"
		}
		side := func(landed, show, err string) string {
			if err != "" {
				if landed != "nothing" {
					return "`" + landed + "` AND error: " + short(err, 160)
				}
				return "error: " + short(err, 160)
			}
			return "`" + landed + "` (`" + short(show, 40) + "`)"
		}
		fmt.Printf("| `%s` | %s | %v | `%s` | %s | %s | %s | %s |\n", c.Case, c.Mode, c.NotNull, strings.ReplaceAll(c.Staged, "|", "\\|"), c.Checked, c.Verdict,
			strings.ReplaceAll(side(c.Enc, c.EncShow, c.EncErr), "|", "\\|"), strings.ReplaceAll(side(c.Ext, c.ExtShow, c.ExtErr), "|", "\\|"))
	}
}
