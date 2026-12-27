package local

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
)

// withAPipelineSecret is a project whose one pipeline declares a secret. No
// key of a pipeline file is one yet, so it is not read from a file.
func withAPipelineSecret(variable string) *project.Project {
	return &project.Project{Pipelines: []*project.Pipeline{
		{Name: "payroll", Secrets: []project.Value[string]{{Env: variable}}},
	}}
}

func variables(vars map[string]string) project.Lookup {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func TestDoctorChecksThatAPipelinesSecretIsSetAndLongEnough(t *testing.T) {
	for name, c := range map[string]struct {
		vars         map[string]string
		ok, tooShort bool
	}{
		"set":       {map[string]string{"WORKBOOK_PASSWORD": "long-enough"}, true, false},
		"too short": {map[string]string{"WORKBOOK_PASSWORD": "zq7!x"}, true, true},
		"unset":     {nil, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := &doctor{project: withAPipelineSecret("WORKBOOK_PASSWORD"), env: &project.Environment{}, lookup: variables(c.vars)}
			d.envVars()
			d.shortPasswords()
			result := d.result()
			if len(result.Checks) != 1 || result.Checks[0].Check != engine.CheckEnvVarSet || result.Checks[0].Subject != "WORKBOOK_PASSWORD" || result.Checks[0].OK != c.ok {
				t.Errorf("checks = %+v, want one env_var_set of WORKBOOK_PASSWORD, ok %v", result.Checks, c.ok)
			}
			warned := slices.ContainsFunc(result.Warnings, func(w engine.DoctorWarning) bool {
				return w.Code == engine.DoctorShortPassword && w.Subject == "WORKBOOK_PASSWORD"
			})
			if warned != c.tooShort || len(result.Warnings) > 1 {
				t.Errorf("warnings = %+v, want short_password %v", result.Warnings, c.tooShort)
			}
			if doc, _ := json.Marshal(result); strings.Contains(string(doc), "zq7!x") {
				t.Errorf("the result holds the secret's value: %s", doc)
			}
		})
	}
}

func TestAPipelinesSecretIsRedactedFromWhatACallSends(t *testing.T) {
	const secret = "workbook-secret"
	c := New(engine.Options{}).newCall()
	c.setRedactor(withAPipelineSecret("WORKBOOK_PASSWORD"), variables(map[string]string{"WORKBOOK_PASSWORD": secret}))
	if got := c.redactor().String("the password " + secret + " does not open it"); got != "the password *** does not open it" {
		t.Errorf("got %q", got)
	}
}
