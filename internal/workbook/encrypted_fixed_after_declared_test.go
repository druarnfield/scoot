package workbook

// A declared password that does not open a workbook is followed by Excel's
// fixed password before the read fails (the fix pass of spec #394, the
// owner's ruling): a file set under one declared password may hold a
// workbook that Excel encrypted to open without a prompt.

import (
	"strings"
	"testing"
)

func TestADeclaredPasswordThatDoesNotOpenAWorkbookIsFollowedByExcelsFixedPassword(t *testing.T) {
	const declared = "Quay-Street-19" // made up
	pkg := pack(t, base(), packing{})
	for name, file := range map[string][]byte{
		"agile": makeAgile(pkg, "VelvetSweatshop", quickAgile), "standard": makeStandard(pkg, "VelvetSweatshop", 128),
	} {
		if got, err := readWith("locked.xlsx", file, Options{Password: declared}); err != nil || got != baseRead {
			t.Errorf("%s, under the fixed password with another declared: read\n  %s (%v)\nwant\n  %s", name, got, err, baseRead)
		}
	}
	// A workbook neither opens still fails as one the declared password
	// does not open, and names no password.
	for name, file := range map[string][]byte{
		"agile": makeAgile(pkg, payrollPassword, quickAgile), "standard": makeStandard(pkg, payrollPassword, 128),
	} {
		_, err := readWith("locked.xlsx", file, Options{Password: declared})
		wantError(t, err, ErrWrongPassword)
		if err != nil && (strings.Contains(err.Error(), declared) || strings.Contains(err.Error(), "Velvet")) {
			t.Errorf("%s: the failure names a password: %v", name, err)
		}
	}
}
