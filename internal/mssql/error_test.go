package mssql

import (
	"errors"
	"testing"
)

// The texts are what the extension returned on the dev server.
func TestAnErrorCarriesTheSQLServerNumberAndTheRawText(t *testing.T) {
	cases := []struct {
		name, text string
		number     int
		raw        string
	}{
		{
			"a statement with no rows",
			"Invalid Input Error: MSSQL execution error: SQL Server error 8134: Divide by zero error encountered.",
			8134, "Invalid Input Error: MSSQL execution error: SQL Server error 8134: Divide by zero error encountered.",
		},
		{
			"a statement with rows, with DuckDB's caret lines",
			"Invalid Input Error: SQL Server error [208, severity 16]: Invalid object name 'tempdb.dbo.x'.\n\nLINE 1: SELECT * FROM mssql_scan('env', 'SELECT 1')\n                      ^^^^^",
			208, "Invalid Input Error: SQL Server error [208, severity 16]: Invalid object name 'tempdb.dbo.x'.",
		},
		{
			"a write through the attached catalog",
			"IO Error: INSERT failed at statement 0 (rows 0-2): [2628] String or binary data would be truncated in table 'tempdb.dbo.x', column 'name'. Truncated value: 'xxxxxxxxxx'.; rolled back, the 0 row(s) from the batches before it included",
			2628, "",
		},
		{
			"a timeout has no number",
			"Invalid Input Error: MSSQL execution error: Query timeout",
			0, "Invalid Input Error: MSSQL execution error: Query timeout",
		},
		{
			"an aborted transaction has no number",
			"TransactionContext Error: Current transaction is aborted (please ROLLBACK)",
			0, "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cause := errors.New(c.text)
			got := parse(cause)
			if got.Number != c.number {
				t.Errorf("Number = %d, want %d", got.Number, c.number)
			}
			if c.raw != "" && got.Text != c.raw {
				t.Errorf("Text = %q, want %q", got.Text, c.raw)
			}
			if !errors.Is(got, cause) {
				t.Error("the error does not wrap its cause")
			}
		})
	}
	if asError(nil) != nil {
		t.Error("no error became an error")
	}
}
