package oracle

import "strings"

// Error is the error for anything Oracle or the extension refused: the text
// as the extension gave it.
type Error struct {
	Text string
	// Cause is the error the text was read from.
	Cause error
}

func (e *Error) Error() string { return e.Text }

func (e *Error) Unwrap() error { return e.Cause }

// asError turns an error from DuckDB into an *Error, and keeps nil nil.
func asError(err error) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	// DuckDB follows the message with the statement and a caret line.
	if i := strings.Index(text, "\n\nLINE "); i >= 0 {
		text = text[:i]
	}
	return &Error{Text: strings.TrimSpace(text), Cause: err}
}
