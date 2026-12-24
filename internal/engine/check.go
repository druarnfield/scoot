package engine

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/numtext"
)

// PROTOTYPE (#262): the result of one declared check. It holds counts only,
// never a value from a cell.
type CheckResult struct {
	// Check is min_rows, unique, not_null or usual_rows.
	Check string `json:"check"`
	// Columns are the columns tested; empty for a test of the row count.
	Columns []string `json:"columns"`
	// OnFailure is stop or warn.
	OnFailure string       `json:"on_failure"`
	Outcome   CheckOutcome `json:"outcome"`
	// Measured is the rows of the extract (min_rows, usual_rows), the keys on
	// more than one row (unique), or the rows holding NULL (not_null).
	Measured *int64 `json:"measured"`
	// Low and High are the bounds Measured is held to; nil where there is
	// none.
	Low  *int64 `json:"low"`
	High *int64 `json:"high"`
}

// CheckOutcome is what came of a declared check.
type CheckOutcome string

const (
	CheckPassed CheckOutcome = "passed"
	CheckFailed CheckOutcome = "failed"
	// CheckNotMade: there was nothing to compare with.
	CheckNotMade CheckOutcome = "not_made"
)

// Name is the check as it was declared, without its bound: unique (order_id).
func (c CheckResult) Name() string {
	if len(c.Columns) == 0 {
		return c.Check
	}
	return c.Check + " (" + strings.Join(c.Columns, ", ") + ")"
}

// Words says what the check found, in counts.
func (c CheckResult) Words() string {
	if c.Outcome == CheckNotMade || c.Measured == nil {
		return "not compared: too few past runs, or a full refresh"
	}
	n := *c.Measured
	switch c.Check {
	case "unique":
		if n == 0 {
			return "no key is on more than one row"
		}
		return numtext.Count(n, "key") + map[bool]string{true: " is", false: " are"}[n == 1] + " on more than one row"
	case "not_null":
		if n == 0 {
			return "no row holds NULL"
		}
		return numtext.Count(n, "row") + map[bool]string{true: " holds", false: " hold"}[n == 1] + " NULL"
	case "usual_rows":
		return fmt.Sprintf("the extract has %s, and by past runs %s to %s is usual", numtext.Count(n, "row"), numtext.Grouped(*c.Low), numtext.Grouped(*c.High))
	}
	return fmt.Sprintf("the extract has %s, and at least %s asked for", numtext.Count(n, "row"), numtext.Grouped(*c.Low)+map[bool]string{true: " is", false: " are"}[*c.Low == 1])
}
