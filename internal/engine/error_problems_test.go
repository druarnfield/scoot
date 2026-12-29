package engine_test

// An invalid project's error says its problems (the fix pass of spec #394):
// whoever prints the error alone, as a test does, sees what is wrong and not
// only how many things are.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestAnInvalidProjectsErrorSaysItsProblems(t *testing.T) {
	problems := []engine.Problem{
		{Path: "pipelines/orders.yaml", Line: 7, Message: `excel: missing required key "every_row_has"`},
		{Path: "sources/share.yaml", Line: 2, Message: `missing required key "root"`},
	}
	err := &engine.Error{Code: engine.CodeInvalidProject, Message: "the project is not valid: 2 problems", Problems: problems}
	want := `invalid_project: the project is not valid: 2 problems: pipelines/orders.yaml:7: excel: missing required key "every_row_has"; sources/share.yaml:2: missing required key "root"`
	if err.Error() != want {
		t.Errorf("the error is\n  %s\nwant\n  %s", err.Error(), want)
	}
	// A long list is cut, and says how much of it is not shown.
	for i := range 10 {
		problems = append(problems, engine.Problem{Path: "pipelines/more.yaml", Line: i + 1, Message: "unknown key"})
	}
	err.Problems = problems
	if got := err.Error(); !strings.HasSuffix(got, "pipelines/more.yaml:3: unknown key; and 7 more") || strings.Count(got, ".yaml:") != 5 {
		t.Errorf("with 12 problems the error is\n  %s", got)
	}
	// Any other error is its code and its message.
	if got := fmt.Sprint(engine.Errorf(engine.CodeUnknownPipeline, "there is no pipeline %q", "x")); got != `unknown_pipeline: there is no pipeline "x"` {
		t.Errorf("an error with no problems is %s", got)
	}
}
