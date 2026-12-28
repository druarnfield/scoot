package project_test

// excel.password, the password of an encrypted workbook (file sources spec
// #394, sections 4 and 10; ADR 0027): the first secret of a pipeline file.

import (
	"slices"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const lockedSales = "  formats: [d/M/yyyy]\n  password: {env: SALES_WORKBOOK_PASSWORD}\n"

func TestAnExcelBlockTakesAWorkbooksPasswordFromAnEnvironmentVariable(t *testing.T) {
	text := replaced(t, branchSales, "  formats: [d/M/yyyy]\n", lockedSales)
	loaded := load(t, share("type: local\nroot: /mnt/sales\n", text))
	wantProblems(t, loaded)
	// validate lists its variable with the others.
	if !slices.Contains(loaded.EnvVars, "SALES_WORKBOOK_PASSWORD") {
		t.Errorf("the project's variables are %v, without the password's", loaded.EnvVars)
	}
	// The redactor covers it.
	if got := loaded.Project.SecretEnvVars(); !slices.Contains(got, "SALES_WORKBOOK_PASSWORD") {
		t.Errorf("SecretEnvVars = %v, without the password's", got)
	}
	sales := branchSalesPipeline(t, text)
	// It is a variable the pipeline needs, which doctor's env_var_set
	// checks and a run refuses unset.
	if got := sales.EnvVars(); !slices.Equal(got, []string{"SALES_WORKBOOK_PASSWORD"}) {
		t.Errorf("EnvVars = %v", got)
	}
	lookup := func(name string) (string, bool) {
		return map[string]string{"SALES_WORKBOOK_PASSWORD": "Harbour-Lane-26"}[name], name == "SALES_WORKBOOK_PASSWORD"
	}
	if got := sales.WorkbookPassword(lookup); got != "Harbour-Lane-26" {
		t.Errorf("WorkbookPassword = %q", got)
	}
	plain := branchSalesPipeline(t, branchSales)
	if got := plain.WorkbookPassword(lookup); got != "" || len(plain.EnvVars()) != 0 {
		t.Errorf("a pipeline that declares no password has %q and the variables %v", got, plain.EnvVars())
	}
	// The password says nothing of what is read from a workbook: the hash
	// of how the files are read does not move with it, and holds no trace
	// of a secret.
	if sales.ReadingSHA256() != plain.ReadingSHA256() {
		t.Error("the hash of how the files are read changes with the password's variable")
	}
}

func TestValidateRefusesAWorkbooksPasswordThatIsNoReference(t *testing.T) {
	for name, tc := range map[string]struct{ password, want string }{
		"a literal":           {"Harbour-Lane-26", ":12: password: a literal password is refused; give it as {env: NAME} and set that environment variable"},
		"an empty literal":    {`""`, ":12: password: a literal password is refused; give it as {env: NAME} and set that environment variable"},
		"a name that is none": {"{env: sales password}", ":12: password: env must name an environment variable, found \"sales password\""},
		"another mapping":     {"{file: secret.txt}", ":12: password: a mapping here must be {env: NAME}, a reference to one environment variable"},
	} {
		t.Run(name, func(t *testing.T) {
			text := replaced(t, branchSales, "  formats: [d/M/yyyy]\n", "  formats: [d/M/yyyy]\n  password: "+tc.password+"\n")
			wantProblems(t, load(t, share("type: local\nroot: /mnt/sales\n", text)), shareOrdersPath+tc.want)
		})
	}
}

// The password belongs to the excel block, so a CSV pipeline has nowhere
// to give one.
func TestAPipelineOfAnotherFormatDeclaresNoWorkbookPassword(t *testing.T) {
	var file project.PipelineFile
	if got := (&project.Pipeline{File: file}).WorkbookPassword(func(string) (string, bool) { return "x", true }); got != "" {
		t.Errorf("WorkbookPassword = %q", got)
	}
}
