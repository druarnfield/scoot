package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// fakeEngine answers Validate with a canned result and records the request.
type fakeEngine struct {
	result  engine.ValidateResult
	err     error
	request *engine.ValidateRequest
}

func (f fakeEngine) Validate(_ context.Context, req engine.ValidateRequest) (engine.ValidateResult, error) {
	if f.request != nil {
		*f.request = req
	}
	return f.result, f.err
}

func (f fakeEngine) Run(context.Context, engine.RunRequest) (engine.RunResult, error) {
	return engine.RunResult{}, nil
}

func (f fakeEngine) Plan(context.Context, engine.PlanRequest) (engine.PlanResult, error) {
	return engine.PlanResult{}, nil
}

func (f fakeEngine) Doctor(context.Context, engine.DoctorRequest) (engine.DoctorResult, error) {
	return engine.DoctorResult{}, nil
}

func (f fakeEngine) Status(context.Context, engine.StatusRequest) (engine.StatusResult, error) {
	return engine.StatusResult{}, nil
}

func (f fakeEngine) ListFiles(context.Context, engine.FilesListRequest) (engine.FilesListResult, error) {
	return engine.FilesListResult{}, nil
}

func (f fakeEngine) ForgetFiles(context.Context, engine.FilesChangeRequest) (engine.FilesForgetResult, error) {
	return engine.FilesForgetResult{}, nil
}

func (f fakeEngine) AcceptFiles(context.Context, engine.FilesChangeRequest) (engine.FilesAcceptResult, error) {
	return engine.FilesAcceptResult{}, nil
}

func runWith(eng engine.Engine, args ...string) result {
	var stdout, stderr bytes.Buffer
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr,
		Versions: fixedVersions,
		Engine:   func(engine.Options) engine.Engine { return eng },
	}
	code := app.Run(context.Background(), args)
	return result{code, stdout.String(), stderr.String()}
}

var validResult = engine.ValidateResult{
	Valid:    true,
	Files:    []string{"scoot_project.yaml", "sources/erp.yaml", "pipelines/orders.yaml"},
	EnvVars:  []string{"ERP_PASSWORD"},
	Problems: []engine.Problem{},
}

var invalidResult = engine.ValidateResult{
	Valid:   false,
	Files:   []string{"scoot_project.yaml", "sources/erp.yaml", "pipelines/orders.yaml"},
	EnvVars: []string{},
	Problems: []engine.Problem{
		{Path: "scoot_project.yaml", Line: 9, Column: 15, Message: "password: a literal password is refused"},
		{Path: "pipelines/orders.yaml", Line: 3, Column: 9, Message: `target: "orders" is not schema.table or database.schema.table`},
	},
}

func TestValidateSaysAValidProjectIsValidAndExitsZero(t *testing.T) {
	r := runWith(fakeEngine{result: validResult}, "validate")
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0 and no stderr", r.code, r.stderr)
	}
	// Every variable the project refers to is listed, by name.
	if want := "The project is valid: 3 files checked.\nEnvironment variables referenced: ERP_PASSWORD\n"; r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	several := validResult
	several.EnvVars = []string{"DEV_HOST", "DEV_PASSWORD", "ERP_PASSWORD"}
	r = runWith(fakeEngine{result: several}, "validate")
	if want := "Environment variables referenced: DEV_HOST, DEV_PASSWORD, ERP_PASSWORD\n"; !strings.HasSuffix(r.stdout, want) {
		t.Errorf("stdout = %q, want it to end %q", r.stdout, want)
	}
}

func TestValidatePrintsOneLinePerProblemThenACountAndExitsOne(t *testing.T) {
	r := runWith(fakeEngine{result: invalidResult}, "validate")
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 and no stderr", r.code, r.stderr)
	}
	want := "scoot_project.yaml:9: password: a literal password is refused\n" +
		"pipelines/orders.yaml:3: target: \"orders\" is not schema.table or database.schema.table\n" +
		"2 problems in 3 files checked.\n" +
		"Environment variables referenced: none\n"
	if r.stdout != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", r.stdout, want)
	}

	one := invalidResult
	one.Problems = one.Problems[:1]
	one.Files = one.Files[:1]
	r = runWith(fakeEngine{result: one}, "validate")
	if !strings.Contains(r.stdout, "\n1 problem in 1 file checked.\n") {
		t.Errorf("stdout = %q, want a singular count", r.stdout)
	}
}

func TestValidateFormatJSONIsTheResultMarshalled(t *testing.T) {
	r := runWith(fakeEngine{result: invalidResult}, "validate", "--format", "json")
	want := `{"valid":false,` +
		`"files":["scoot_project.yaml","sources/erp.yaml","pipelines/orders.yaml"],` +
		`"env_vars":[],` +
		`"problems":[` +
		`{"path":"scoot_project.yaml","line":9,"column":15,"message":"password: a literal password is refused"},` +
		`{"path":"pipelines/orders.yaml","line":3,"column":9,"message":"target: \"orders\" is not schema.table or database.schema.table"}` +
		`]}` + "\n"
	if r.code != 1 || r.stdout != want || r.stderr != "" {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant exit 1 and:\n%s", r.code, r.stderr, r.stdout, want)
	}

	r = runWith(fakeEngine{result: validResult}, "validate", "--format=json")
	want = `{"valid":true,"files":["scoot_project.yaml","sources/erp.yaml","pipelines/orders.yaml"],"env_vars":["ERP_PASSWORD"],"problems":[]}` + "\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("exit %d, stdout %q; want exit 0 and %q", r.code, r.stdout, want)
	}
}

func TestValidateWithNoProjectExitsTwoWithNothingOnStdout(t *testing.T) {
	noProject := &engine.Error{Code: engine.CodeNoProject, Message: "no scoot_project.yaml in .", Problems: []engine.Problem{}}
	for _, args := range [][]string{{"validate"}, {"validate", "--format", "json"}} {
		msg := wantOneErrorLine(t, runWith(fakeEngine{err: noProject}, args...))
		if want := "no_project: no scoot_project.yaml in ."; msg != want {
			t.Errorf("%v: message = %q, want %q", args, msg, want)
		}
	}
}

func TestValidateTakesTheProjectDirectory(t *testing.T) {
	for want, args := range map[string][]string{
		".":         {"validate"},
		"/project":  {"validate", "--project-dir", "/project"},
		"some/dir":  {"validate", "--project-dir=some/dir"},
		"/other":    {"validate", "--format", "json", "--project-dir", "/other"},
		"/last/one": {"validate", "--project-dir", "/first", "--project-dir", "/last/one"},
	} {
		var got engine.ValidateRequest
		r := runWith(fakeEngine{result: validResult, request: &got}, args...)
		if r.code != 0 || got.ProjectDir != want {
			t.Errorf("%v: exit %d, project_dir %q; want exit 0 and %q", args, r.code, got.ProjectDir, want)
		}
	}
}

func TestValidateUsageErrorsExitTwo(t *testing.T) {
	for name, args := range map[string][]string{
		"an unknown flag":          {"validate", "--strict"},
		"a selector":               {"validate", "--select", "orders"},
		"an environment":           {"validate", "-e", "prod"},
		"an argument":              {"validate", "pipelines/orders.yaml"},
		"an unknown format":        {"validate", "--format", "yaml"},
		"a format with no value":   {"validate", "--format"},
		"a directory with none":    {"validate", "--project-dir"},
		"an empty directory value": {"validate", "--project-dir="},
	} {
		t.Run(name, func(t *testing.T) {
			var got engine.ValidateRequest
			msg := wantOneErrorLine(t, runWith(fakeEngine{result: validResult, request: &got}, args...))
			if !strings.Contains(msg, "--help") {
				t.Errorf("message %q does not point at the usage", msg)
			}
			if got != (engine.ValidateRequest{}) {
				t.Errorf("a usage error reached the engine: %+v", got)
			}
		})
	}
}

func TestHelpListsValidate(t *testing.T) {
	r := runWith(fakeEngine{}, "--help")
	if !strings.Contains(r.stdout, "scoot validate") || !strings.Contains(r.stdout, "--project-dir") {
		t.Errorf("usage does not describe validate:\n%s", r.stdout)
	}
}
