package mssql

import (
	"regexp"
	"strconv"
	"strings"
)

// Error is the one error type for anything SQL Server or the extension
// refused. Every statement this package sends returns its failure as one.
type Error struct {
	// Number is the SQL Server error number, or zero when there is none, as
	// for a timeout or a lost connection.
	Number int
	// Text is the raw text of the failure, as the extension gave it.
	Text string
	// Cause is the error the text was read from.
	Cause error
}

func (e *Error) Error() string { return e.Text }

func (e *Error) Unwrap() error { return e.Cause }

// The extension writes a SQL Server error number in three ways: from a
// statement that returns no rows, from one that returns rows, and from a
// write through the attached catalog.
var numberForms = []*regexp.Regexp{
	regexp.MustCompile(`SQL Server error (\d+):`),
	regexp.MustCompile(`SQL Server error \[(\d+), severity \d+\]`),
	regexp.MustCompile(`(?:INSERT|BCP|COPY)[^\n]*?\[(\d+)\] `),
	regexp.MustCompile(`server error (\d+)[ ,)]`),
}

// parse turns an error from DuckDB into an *Error. It returns nil for nil.
func parse(err error) *Error {
	if err == nil {
		return nil
	}
	text := err.Error()
	// DuckDB follows the message with the statement and a caret line.
	if i := strings.Index(text, "\n\nLINE "); i >= 0 {
		text = text[:i]
	}
	text = strings.TrimSpace(text)
	e := &Error{Text: text, Cause: err}
	for _, form := range numberForms {
		if m := form.FindStringSubmatch(text); m != nil {
			e.Number, _ = strconv.Atoi(m[1])
			break
		}
	}
	return e
}

// asError keeps a nil error nil: a nil *Error in an error is not nil.
func asError(err error) error {
	if e := parse(err); e != nil {
		return e
	}
	return nil
}
