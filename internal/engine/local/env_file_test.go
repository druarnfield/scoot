package local_test

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
)

// Where an env file was read, a message about a variable that is missing says
// that neither the shell nor that file sets it. Where none was read it names
// no file.
func TestAMissingVariableIsSaidToBeInNeitherTheShellNorTheEnvFile(t *testing.T) {
	const file = "proj/scoot.env"
	dir := writeProject(t, runFiles())
	s := newPreviewed(t, "files: a.xlsx\nformat: excel\nexcel:\n  password: {env: PAYROLL_PASSWORD}\n")
	ctx := context.Background()
	for name, c := range map[string]struct {
		vars map[string]string
		ask  func(engine.Engine) error
		want string
	}{
		"run, one": {
			map[string]string{"DEV_HOST": "db", "DEV_USER": "u", "DEV_PASSWORD": "p", "ERP_HOST": "erp01"},
			func(e engine.Engine) error { _, err := e.Run(ctx, engine.RunRequest{ProjectDir: dir}); return err },
			"the environment variable ERP_PASSWORD must be set and not empty",
		},
		"status, two": {
			map[string]string{"DEV_HOST": "db"},
			func(e engine.Engine) error {
				_, err := e.Status(ctx, engine.StatusRequest{ProjectDir: dir})
				return err
			},
			"the environment variables DEV_PASSWORD, DEV_USER must be set and not empty",
		},
		"preview": {
			map[string]string{"SHARE_ROOT": s.root},
			func(e engine.Engine) error {
				_, err := e.Preview(ctx, engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "orders"})
				return err
			},
			"the environment variable PAYROLL_PASSWORD must be set and not empty",
		},
		"suggest": {
			map[string]string{"SHARE_ROOT": s.root},
			func(e engine.Engine) error {
				_, err := e.Suggest(ctx, engine.SuggestRequest{ProjectDir: s.dir, Of: "orders"})
				return err
			},
			"the environment variable PAYROLL_PASSWORD must be set and not empty",
		},
	} {
		t.Run(name, func(t *testing.T) {
			without := engineError(t, c.ask(local.New(engine.Options{LookupEnv: env(c.vars)})), engine.CodeMissingEnvVar)
			if without.Message != c.want {
				t.Errorf("with no env file: %q, want %q", without.Message, c.want)
			}
			verb := "it is set"
			if strings.Contains(c.want, "variables") {
				verb = "they are set"
			}
			with := engineError(t, c.ask(local.New(engine.Options{LookupEnv: env(c.vars), EnvFile: file})), engine.CodeMissingEnvVar)
			if want := c.want + ": " + verb + " in neither the shell nor the env file " + file; with.Message != want {
				t.Errorf("with an env file: %q, want %q", with.Message, want)
			}
		})
	}
}

func TestDoctorSaysAVariableIsInNeitherTheShellNorTheEnvFile(t *testing.T) {
	dir := writeProject(t, runFiles())
	for file, want := range map[string]string{
		"":               "not set, or set to nothing",
		"proj/scoot.env": "not set, or set to nothing, in both the shell and the env file proj/scoot.env",
	} {
		result, err := local.New(engine.Options{LookupEnv: env(nil), EnvFile: file}).Doctor(context.Background(), engine.DoctorRequest{ProjectDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		if c := check(t, result, engine.CheckEnvVarSet, "DEV_PASSWORD"); c.OK || c.Message != want {
			t.Errorf("env file %q: %+v, want it to fail with %q", file, c, want)
		}
	}
}
