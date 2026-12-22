package cutover

import (
	"fmt"
)

// state says what an allowed difference is worth to a comparison. A cutover
// moves its own from pending to inForce; the next change moves them on to
// landed, since both of its images then hold the new behaviour.
type state string

const (
	// pending: the cutover has not come. Both sides must show the old
	// behaviour.
	pending state = "pending"
	// inForce: this is the cutover. Before must show the old behaviour and
	// after the new one: a difference that does not appear fails as well.
	inForce state = "in force"
	// landed: the cutover is behind both images. Both must show the new
	// behaviour.
	landed state = "landed"
)

// exception is an allowed difference of the spec (#209, section 1) on one
// pipeline of the fixed set. It says exactly what each side does, so it is
// not a tolerance: anything else on that pipeline fails.
type exception struct {
	name  string
	state state
	// was and becomes are how the pipeline run ends without the difference
	// and with it. Their change summaries are not read.
	was, becomes ended
	// numbered says becomes has an error number, whichever it is.
	numbered bool
	// columns and rows are the target with the difference, as T-SQL: a
	// column list and a VALUES list. They are empty when the new behaviour
	// leaves no target.
	columns, rows string
}

// verdict compares what the two images made of one pipeline.
type verdict struct {
	on server
	// before and after are the two targets, written for a statement.
	before, after string
	// scratch is a name for the table that holds an exception's rows.
	scratch string
}

// differences is what the pipeline fails for: nil when it passes. expects is
// how the fixed set says the pipeline run ends today; it keeps a broken
// fixture, on which both sides fail alike, from passing.
func (v verdict) differences(before, after ended, expects ended, x *exception) []string {
	if x == nil {
		return append(v.is("before", before, expects), v.same(before, after)...)
	}
	switch x.state {
	case pending:
		return append(v.was(before, x), v.same(before, after)...)
	case landed:
		return append(v.becomes(after, x), v.same(before, after)...)
	}
	out := append(v.was(before, x), v.becomes(after, x)...)
	if len(v.same(before, after)) == 0 {
		out = append(out, fmt.Sprintf("exception %q is in force and the two sides do not differ", x.name))
	}
	return out
}

// same is the three pass bars.
func (v verdict) same(before, after ended) []string {
	out := append(endDifferences(before, after), definitionDifferences(v.on, v.before, v.after)...)
	if len(out) == 0 {
		// Rows are compared between two tables of one definition only.
		out = rowDifferences(v.on, v.before, v.after)
	}
	return out
}

// is checks how a side ended against what is said of it.
func (v verdict) is(side string, got, want ended) []string {
	if got.Outcome != want.Outcome || got.Code != want.Code {
		return []string{fmt.Sprintf("%s: %s, where the fixed set says %s", side, got, want)}
	}
	return nil
}

// was checks the before side shows the behaviour from before the exception.
func (v verdict) was(before ended, x *exception) []string {
	out := v.is("before", before, x.was)
	if x.numbered && before.Number != nil {
		out = append(out, fmt.Sprintf("before: sql_error_number %s, where exception %q says null", before.number(), x.name))
	}
	return out
}

// becomes checks the after side shows exactly the exception's new behaviour.
func (v verdict) becomes(after ended, x *exception) []string {
	if out := v.is("after", after, x.becomes); out != nil {
		return out
	}
	if x.numbered && after.Number == nil {
		return []string{fmt.Sprintf("after: sql_error_number null, where exception %q says it is filled", x.name)}
	}
	if x.columns == "" {
		return nil
	}
	v.on.Exec("CREATE TABLE " + v.scratch + " (" + x.columns + ")")
	defer v.on.Exec("DROP TABLE " + v.scratch)
	v.on.Exec("INSERT INTO " + v.scratch + " VALUES " + x.rows)
	out := definitionDifferences(v.on, v.scratch, v.after)
	if out == nil {
		out = rowDifferences(v.on, v.scratch, v.after)
	}
	for i := range out {
		out[i] = fmt.Sprintf("after, against what exception %q says (its \"before\"): %s", x.name, out[i])
	}
	return out
}
