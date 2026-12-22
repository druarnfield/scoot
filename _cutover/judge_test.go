package cutover

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAPipelineIsJudgedByTheBarsAndItsException(t *testing.T) {
	f := testdb.New(t)
	const columns = "id bigint NULL, seen datetime2(6) NULL"
	table := func(name, columns, rows string) string {
		f.Exec("CREATE TABLE " + f.Table(name) + " (" + columns + ")")
		f.Exec("INSERT INTO " + f.Table(name) + " VALUES " + rows)
		return f.Table(name)
	}
	old := table("old", columns, "(1, '1500-03-02')")
	again := table("again", columns, "(1, '1500-03-02')")
	fresh := table("fresh", columns, "(1, '1500-03-01')")
	third := table("third", columns, "(1, '1500-03-03')")
	wide := table("wide", "id bigint NULL, seen datetime2(3) NULL", "(1, '1500-03-01')")
	none := f.Table("no_such")

	loaded := ended{Outcome: "succeeded"}
	refused := ended{Outcome: "failed", Code: "extract_failed"}
	unnumbered := ended{Outcome: "failed", Code: "load_failed"}
	numbered := ended{Outcome: "failed", Code: "load_failed", Number: number(2628)}
	// A refusal that becomes a load, a load whose values change, and an
	// error number that is filled.
	loads := exception{name: "loads", was: refused, becomes: loaded, columns: columns, rows: "(1, '1500-03-01')"}
	changes := exception{name: "changes", was: loaded, becomes: loaded, columns: columns, rows: "(1, '1500-03-01')"}
	fills := exception{name: "fills", was: unnumbered, becomes: unnumbered, numbered: true}
	in := func(x exception, s state) *exception { x.state = s; return &x }

	for _, c := range []struct {
		name          string
		before, after string
		b, a, expects ended
		x             *exception
		says          string
	}{
		{"both load the same", old, again, loaded, loaded, loaded, nil, ""},
		{"a wrong value", old, fresh, loaded, loaded, loaded, nil, "seen"},
		{"a wrong type", fresh, wide, loaded, loaded, loaded, nil, "scale 3"},
		{"both refuse", none, none, refused, refused, refused, nil, ""},
		{"a refusal that became a load", none, fresh, refused, loaded, refused, nil, "before failed (extract_failed), after succeeded"},
		{"a fixture that fails on both sides", none, none, refused, refused, loaded, nil, "the fixed set says succeeded"},
		{"a refusal under another code on both sides", none, none, unnumbered, unnumbered, refused, nil, "the fixed set says failed (extract_failed)"},

		{"pending, unchanged", none, none, refused, refused, ended{}, in(loads, pending), ""},
		{"pending, already loading", none, fresh, refused, loaded, ended{}, in(loads, pending), "after succeeded"},
		{"pending, both loading", fresh, fresh, loaded, loaded, ended{}, in(loads, pending), "the fixed set says failed"},
		{"in force, as it says", none, fresh, refused, loaded, ended{}, in(loads, inForce), ""},
		{"in force, another value", none, third, refused, loaded, ended{}, in(loads, inForce), "seen"},
		{"in force, another type", none, wide, refused, loaded, ended{}, in(loads, inForce), "scale 3"},
		{"in force, no difference", none, none, refused, refused, ended{}, in(loads, inForce), "after: failed"},
		{"in force, another failure", none, none, refused, unnumbered, ended{}, in(loads, inForce), "after: failed (load_failed)"},
		{"landed", fresh, fresh, loaded, loaded, ended{}, in(loads, landed), ""},
		{"landed, and lost again", fresh, none, loaded, refused, ended{}, in(loads, landed), "after: failed"},

		{"pending, a value", old, again, loaded, loaded, ended{}, in(changes, pending), ""},
		{"in force, a value", old, fresh, loaded, loaded, ended{}, in(changes, inForce), ""},
		{"in force, a third value", old, third, loaded, loaded, ended{}, in(changes, inForce), "seen"},
		{"in force, a value that was already new", fresh, fresh, loaded, loaded, ended{}, in(changes, inForce), "do not differ"},

		{"pending, a number", none, none, unnumbered, unnumbered, ended{}, in(fills, pending), ""},
		{"pending, a number filled", none, none, unnumbered, numbered, ended{}, in(fills, pending), "sql_error_number"},
		{"in force, a number", none, none, unnumbered, numbered, ended{}, in(fills, inForce), ""},
		{"in force, no number", none, none, unnumbered, unnumbered, ended{}, in(fills, inForce), "sql_error_number"},
		{"landed, a number", none, none, numbered, numbered, ended{}, in(fills, landed), ""},
	} {
		v := verdict{on: f, before: c.before, after: c.after, scratch: f.Table("scratch")}
		got := strings.Join(v.differences(c.b, c.a, c.expects, c.x), "\n")
		if (c.says == "") != (got == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: %q, want it to say %q", c.name, got, c.says)
		}
	}
}
