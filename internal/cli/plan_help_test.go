package cli_test

import (
	"strings"
	"testing"
)

// The help says of a plan what the plan says of itself (#493): the rows of a
// values statement are source rows, and a plan reads them.
func TestTheHelpOfPlanMakesTheExceptionOfAValuesStatement(t *testing.T) {
	r := runWith(planEngine{}, "--help")
	help := strings.Join(strings.Fields(r.stdout), " ")
	if want := "it reads no source row but a values statement's, and nothing is written"; !strings.Contains(help, want) {
		t.Errorf("the help does not say of plan that %s:\n%s", want, r.stdout)
	}
	if strings.Contains(help, "no source row is read") {
		t.Errorf("the help says that no source row is read:\n%s", r.stdout)
	}
}
