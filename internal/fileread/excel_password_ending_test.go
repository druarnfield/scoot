package fileread_test

// A password is used to the byte, and one that came from a variable often
// ends in a line break (the fix pass of spec #394, entry 19 of the owner's
// rulings): the failure of a password that does not open a workbook says so,
// and holds no part of the value.

import (
	"context"
	"strings"
	"testing"
)

func TestAPasswordThatDoesNotOpenAWorkbookSaysAnEndingLineBreakOrSpaceCounts(t *testing.T) {
	db := duckDB(t)
	const workbook = "payroll-2026-10-protected-agile.xlsx"
	const says = "the workbook is encrypted, and the declared password does not open it: the value of excel.password's variable is used as it is, and a line break or a space at its end is part of it"
	// The workbook's own password, as a secret mounted from a file gives it.
	for name, password := range map[string]string{"a line break at the end": payrollPassword + "\n", "a space at the end": payrollPassword + " ", "another password": "Quay-Street-19"} {
		_, err := payrollRead(t, workbook, password).Into(context.Background(), db, "refused")
		if err == nil || !strings.HasSuffix(err.Error(), says) {
			t.Errorf("%s: failed with\n  %v\nwant it to end\n  %s", name, err, says)
		}
		if err != nil && (strings.Contains(err.Error(), payrollPassword) || strings.Contains(err.Error(), "Quay")) {
			t.Errorf("%s: the failure holds the password: %v", name, err)
		}
	}
}
