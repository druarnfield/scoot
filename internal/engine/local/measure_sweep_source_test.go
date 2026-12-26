package local_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
	sourcepkg "github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// What a sweep asks of a source, measured by itself: the read of the key and
// the watermark column of every row, and the ordinary read with ranges beside
// it, each with other indexes there and from a table and a query. Run by hand
// through `make measure-merge MEASURE=SourceOfASweep`.

// asked is one read a sweep makes of its source.
type asked struct {
	name string
	// only are the columns of a key read; empty for the ordinary read.
	only []string
	// ranges is how many ranges are read beside the ordinary read, and per
	// the rows in each.
	ranges, per int
}

// rows is how many rows the read returns, of a source of so many.
func (a asked) rows(of int) int {
	if len(a.only) > 0 {
		return of
	}
	return of/1000 + a.ranges*a.per
}

// also are the ranges, spread evenly over the rows below the ordinary read.
func (a asked) also(rows int) []sourcepkg.Range {
	also := make([]sourcepkg.Range, a.ranges)
	for i := range also {
		first := (2*i + 1) * (rows - rows/1000) / (2*a.ranges + 1)
		at := func(place int) string {
			return firstOrder(rows).Add(time.Duration(place) * orderEvery).Format(sourcepkg.WatermarkTime)
		}
		also[i] = sourcepkg.Range{Low: at(first), High: at(first + a.per - 1)}
	}
	return also
}

// keyReads are the reads of every key, by each kind of key.
func keyReads() []asked {
	return []asked{
		{name: "every key, whole numbers", only: []string{"ORDER_ID", "CHANGED_AT"}},
		{name: "every key, text", only: []string{"ORDER_CODE", "CHANGED_AT"}},
	}
}

// rangedReads are the ordinary read by itself and with ranges: as many rows in
// one range as in many, to tell what the number of ranges costs from what the
// rows do. other is a number of ranges besides the 200 a sweep has at most. A range holds two rows at least: of one with both ends alike Oracle
// makes a single comparison, which cost it a fraction of a range's two.
func rangedReads(rows, other int) []asked {
	of := []asked{{name: "the last 0.1%"}}
	for _, r := range []struct{ thousandths, ranges int }{{1, 1}, {10, 1}, {1, 200}, {10, 200}, {1, other}} {
		per := max(2, rows/1000*r.thousandths/r.ranges)
		of = append(of, asked{name: "and " + percent(r.thousandths) + " in " + numtext.Count(int64(r.ranges), "range"), ranges: r.ranges, per: per})
	}
	return of
}

// sweptSource is a source of the orders to ask, and how to change its index,
// empty its memory and see how it read.
type sweptSource struct {
	project *project.Source
	table   string
	// passing is a query of every row of the table, as it is, and filtered one
	// that has a filter all rows pass, on a column no index holds.
	passing, filtered string
	index             func(columns string)
	ready             func()
	plan              func(a asked) string
	// other is the number of ranges to try besides 200.
	other int
}

// TestMeasureMergeSourceOfASweepOnSQLServer asks a SQL Server source.
func TestMeasureMergeSourceOfASweepOnSQLServer(t *testing.T) {
	rows, rounds := measured(t)
	d := testdb.NewDatabase(t)
	roomy(t, d, rows)
	orders(t, d, rows)
	sweptReads(t, rows, rounds, sweptSource{
		project: sqlServerOrders(d), table: "dbo.orders", other: 1000,
		// A query must cast a code-page string itself.
		passing:  sqlServerOrdersQuery,
		filtered: sqlServerOrdersQuery + " WHERE o.quantity > 0",
		index:    indexSQLServer(t, d), ready: func() { cold(t, d) },
		plan: func(a asked) string {
			if len(a.only) > 0 {
				return planKept(t, d, "%[[]order_%], [[]changed_at] FROM%orders%")
			}
			return planKept(t, d, "%WHERE [[]changed_at]%>=%")
		},
	})
}

const sqlServerOrdersQuery = `SELECT o.order_id, CAST(o.order_code AS nvarchar(20)) AS order_code, o.customer_id, o.order_date, CAST(o.status AS nvarchar(10)) AS status,
	o.quantity, o.amount, o.discount, CAST(o.note AS nvarchar(60)) AS note, o.created_at, o.changed_at, o.changed_or_null, o.version_id, CAST(o.version_code AS nvarchar(20)) AS version_code
FROM dbo.orders AS o`

// TestMeasureMergeSourceOfASweepOnOracle asks an Oracle source.
func TestMeasureMergeSourceOfASweepOnOracle(t *testing.T) {
	rows, rounds := measured(t)
	o := testdb.NewOracle(t)
	object, src := oracleOrders(t, o, rows)
	query := "SELECT o.* FROM " + object + " o"
	sweptReads(t, rows, rounds, sweptSource{
		// Fewer than 200, not more: 1,000 took it a minute at 300,000 rows,
		// and without an index that time grows with the rows.
		other:   50,
		project: src, table: object, passing: query, filtered: query + " WHERE o.QUANTITY > 0",
		index: indexOracle(o, object), ready: func() {
			o.Admin("ALTER SYSTEM FLUSH BUFFER_CACHE")
			// The ranges of each sweep are others, so Oracle has never seen
			// its statement before.
			o.Admin("ALTER SYSTEM FLUSH SHARED_POOL")
		},
		plan: func(a asked) string {
			pattern := `%` + o.Name("ORDERS") + `%WHERE "CHANGED_AT" >=%`
			if len(a.only) > 0 {
				pattern = `SELECT "` + a.only[0] + `", "CHANGED_AT" FROM%` + o.Name("ORDERS") + `%`
			}
			t.Logf("%s: %s", a.name, spentByOracle(o, pattern))
			return planKeptByOracle(o, pattern)
		},
	})
}

// sweptReads measures every read, index by index and from the table and the
// queries.
func sweptReads(t *testing.T, rows, rounds int, src sweptSource) {
	t.Helper()
	lines := ""
	defer func() {
		t.Logf("what a sweep asks of a source of %d rows, %d rounds, in seconds:\n| Read | Index | From | Rows | Extract | How |\n|---|---|---|---|---|---|\n%s", rows, rounds, lines)
	}()
	table, passing, filtered := extract.Query{Object: src.table}, extract.Query{Statement: src.passing, Startable: true}, extract.Query{Statement: src.filtered, Startable: true}
	names := map[string]string{src.table: "the table", src.passing: "a query of the table", src.filtered: "a query with a filter"}
	keys, ranged := keyReads(), rangedReads(rows, src.other)
	for _, with := range []struct {
		index string
		reads []asked
		from  []extract.Query
	}{
		{"", append(slices.Clone(keys), ranged...), []extract.Query{table}},
		{"CHANGED_AT", append(slices.Clone(keys), ranged...), []extract.Query{table, passing}},
		{"CHANGED_AT", keys, []extract.Query{filtered}},
		{"CHANGED_AT, ORDER_ID", keys[:1], []extract.Query{table, passing, filtered}},
		{"CHANGED_AT, ORDER_CODE", append(slices.Clone(keys[1:]), ranged...), []extract.Query{table}},
		{"CHANGED_AT, ORDER_CODE", keys[1:], []extract.Query{passing, filtered}},
	} {
		if with.index != "" {
			src.index(with.index)
		}
		for _, from := range with.from {
			for _, a := range with.reads {
				var took []time.Duration
				var how []string
				for round := range rounds + 1 {
					src.ready()
					d, n := read(t, src.project, reading{query: from, column: "CHANGED_AT", at: from0(rows), only: a.only, also: a.also(rows)})
					if want := int64(a.rows(rows)); n != want {
						t.Fatalf("%s: read %d rows, want %d", a.name, n, want)
					}
					if counted(round, rounds) {
						took, how = append(took, d), append(how, src.plan(a))
					}
				}
				on := "none"
				if with.index != "" {
					on = "(" + strings.ToLower(with.index) + ")"
				}
				line := fmt.Sprintf("| %s | %s | %s | %d | %s | %s |", a.name, on, names[from.Object+from.Statement], a.rows(rows), spread(took), eachPlan(how))
				t.Log(line)
				lines += line + "\n"
			}
		}
		if with.index != "" {
			src.index("")
		}
	}
}

// from0 is where the ordinary read of the measured sources starts.
func from0(rows int) time.Time { return from(rows, 1) }

// indexSQLServer makes the index of the columns given on the orders, or drops
// the one there.
func indexSQLServer(t *testing.T, d *testdb.OwnDatabase) func(columns string) {
	return func(columns string) {
		statement := "DROP INDEX ix_measured ON dbo.orders"
		if columns != "" {
			statement = "CREATE INDEX ix_measured ON dbo.orders (" + columns + ")"
		}
		if _, err := d.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
}

// indexOracle is the same in Oracle.
func indexOracle(o *testdb.OracleFixture, object string) func(columns string) {
	name := testdb.OracleSchema + "." + o.Name("IX")
	return func(columns string) {
		if columns == "" {
			o.Admin("DROP INDEX " + name)
			return
		}
		o.Admin("CREATE INDEX " + name + " ON " + object + " (" + columns + ")")
	}
}

// planKeptByOracle is how Oracle read for the last statement LIKE the pattern, a
// step after the other, and a step taken many times over written once. A run
// first asks for the columns alone, WHERE 1 = 0, around the same text.
func planKeptByOracle(o *testdb.OracleFixture, pattern string) string {
	steps := o.Query(fmt.Sprintf(`SELECT OPERATION || ' ' || OPTIONS || ' ' || OBJECT_NAME FROM V$SQL_PLAN
			WHERE (SQL_ID, CHILD_NUMBER) IN (SELECT SQL_ID, CHILD_NUMBER FROM (SELECT SQL_ID, CHILD_NUMBER FROM V$SQL
				WHERE SQL_FULLTEXT LIKE '%s' AND SQL_TEXT NOT LIKE '%%V$SQL%%' AND SQL_FULLTEXT NOT LIKE '%%WHERE 1 = 0' ORDER BY LAST_ACTIVE_TIME DESC) WHERE ROWNUM = 1) ORDER BY ID`, pattern))
	var how []string
	for _, step := range steps {
		how = append(how, strings.Join(strings.Fields(strings.ReplaceAll(fmt.Sprint(step[0]), o.Name(""), "")), " "))
	}
	return folded(how)
}

// spentByOracle is what the last statement LIKE the pattern took of Oracle's
// time in all, and how much of it went on making its plan.
func spentByOracle(o *testdb.OracleFixture, pattern string) string {
	rows := o.Query(fmt.Sprintf(`SELECT 'Oracle spent ' || TO_CHAR(ELAPSED_TIME / 1e6, 'FM99990.00') || ' s, of them ' || TO_CHAR(AVG_HARD_PARSE_TIME / 1e6, 'FM99990.00') || ' s to make the plan'
		FROM (SELECT ELAPSED_TIME, AVG_HARD_PARSE_TIME FROM V$SQLSTATS WHERE SQL_FULLTEXT LIKE '%s' AND SQL_TEXT NOT LIKE '%%V$SQL%%' AND SQL_FULLTEXT NOT LIKE '%%WHERE 1 = 0' ORDER BY LAST_ACTIVE_TIME DESC) WHERE ROWNUM = 1`, pattern))
	if len(rows) == 0 {
		return "Oracle kept nothing of the statement"
	}
	return fmt.Sprint(rows[0][0])
}

// folded is a plan's steps on one line, a step that comes again counted where
// it came first.
func folded(steps []string) string {
	times := map[string]int{}
	var order []string
	for _, step := range steps {
		if times[step]++; times[step] == 1 {
			order = append(order, step)
		}
	}
	for i, step := range order {
		if times[step] > 1 {
			order[i] = fmt.Sprintf("%s (%d times)", step, times[step])
		}
	}
	return strings.Join(order, " < ")
}

func TestAPlanSaysOnceWhatItDoesManyTimes(t *testing.T) {
	t.Parallel()
	if got, want := folded([]string{"OR", "SEEK a", "SEEK a", "SEEK a", "SCAN b"}), "OR < SEEK a (3 times) < SCAN b"; got != want {
		t.Errorf("the plan reads %q, want %q", got, want)
	}
	if got := folded(nil); got != "" {
		t.Errorf("no plan reads %q", got)
	}
}

// The ranges lie apart, below the ordinary read, and hold the rows they say.
func TestTheRangesOfAMeasuredReadLieApart(t *testing.T) {
	t.Parallel()
	const rows = 10_000
	for _, a := range rangedReads(rows, 1000) {
		last := ""
		for i, r := range a.also(rows) {
			if r.Low <= last || r.High < r.Low {
				t.Fatalf("%s: range %d is %+v, after one that ends at %s", a.name, i, r, last)
			}
			last = r.High
		}
		if start := from0(rows).Format(sourcepkg.WatermarkTime); last >= start {
			t.Errorf("%s: the last range ends at %s, and the ordinary read starts at %s", a.name, last, start)
		}
	}
}
