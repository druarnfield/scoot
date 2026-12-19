package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
)

// doctorEngine answers Doctor with a canned result and records the request.
type doctorEngine struct {
	fakeEngine
	result  engine.DoctorResult
	err     error
	request *engine.DoctorRequest
}

func (f doctorEngine) Doctor(_ context.Context, req engine.DoctorRequest) (engine.DoctorResult, error) {
	if f.request != nil {
		*f.request = req
	}
	return f.result, f.err
}

func doctorCommand(eng doctorEngine, vars map[string]string, args ...string) result {
	var stdout, stderr bytes.Buffer
	app := cli.App{
		Stdout: &stdout, Stderr: &stderr,
		Versions: fixedVersions,
		LookupEnv: func(name string) (string, bool) {
			v, ok := vars[name]
			return v, ok
		},
		Engine: func(engine.Options) engine.Engine { return eng },
	}
	code := app.Run(context.Background(), append([]string{"doctor"}, args...))
	return result{code, stdout.String(), stderr.String()}
}

func faultyDoctor() engine.DoctorResult {
	drop := "DROP TABLE IF EXISTS [dw].[dbo].[scoot_load_orders_old]"
	return engine.DoctorResult{
		Checks: []engine.Check{
			{Check: engine.CheckEngineVersion, Subject: "engine", OK: true, Message: "engine 1.2.3, DuckDB v2.0.1, the engine the project is written for"},
			{Check: engine.CheckExtensionLoads, Subject: "mssql", OK: true, Message: "loaded version v0.3.0, the version in the lock"},
			{Check: engine.CheckEnvVarSet, Subject: "ERP_PASSWORD", OK: false, Message: "not set, or set to nothing"},
			{Check: engine.CheckEnvironmentConnects, Subject: "prod", OK: false, Message: "Connection timed out\nto dw:1433"},
		},
		Warnings: []engine.DoctorWarning{
			{Code: engine.DoctorOrphanLoadTable, Subject: "dw.dbo.scoot_load_orders_old", Message: "a load table no pipeline of this project owns", Statement: &drop},
			{Code: engine.DoctorShortPassword, Subject: "DEV_PASSWORD", Message: "its value is shorter than 6 characters, so it is not redacted"},
		},
		Summary: engine.DoctorSummary{Checks: 4, Failed: 2, Warnings: 2},
	}
}

func healthyDoctor() engine.DoctorResult {
	return engine.DoctorResult{
		Checks: []engine.Check{
			{Check: engine.CheckEngineVersion, Subject: "engine", OK: true, Message: "engine 1.2.3, DuckDB v2.0.1"},
		},
		Warnings: []engine.DoctorWarning{
			{Code: engine.DoctorTargetWithoutPipeline, Subject: "dw.dbo.old", Message: "a managed target no pipeline writes to now"},
		},
		Summary: engine.DoctorSummary{Checks: 1, Failed: 0, Warnings: 1},
	}
}

func TestDoctorPrintsOneLinePerCheckThenTheWarningsThenACountAndExitsOneOnAFailure(t *testing.T) {
	r := doctorCommand(doctorEngine{result: faultyDoctor()}, nil, "--project-dir", "/somewhere")
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 and no stderr", r.code, r.stderr)
	}
	want := "ok       engine_version engine: engine 1.2.3, DuckDB v2.0.1, the engine the project is written for\n" +
		"ok       extension_loads mssql: loaded version v0.3.0, the version in the lock\n" +
		"FAILED   env_var_set ERP_PASSWORD: not set, or set to nothing\n" +
		"FAILED   environment_connects prod: Connection timed out to dw:1433\n" +
		"warning  orphan_load_table dw.dbo.scoot_load_orders_old: a load table no pipeline of this project owns: DROP TABLE IF EXISTS [dw].[dbo].[scoot_load_orders_old]\n" +
		"warning  short_password DEV_PASSWORD: its value is shorter than 6 characters, so it is not redacted\n" +
		"4 checks, 2 failed, 2 warnings.\n"
	if r.stdout != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", r.stdout, want)
	}
}

func TestDoctorExitsZeroWhateverItWarnsOf(t *testing.T) {
	r := doctorCommand(doctorEngine{result: healthyDoctor()}, nil, "--project-dir", "/somewhere")
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 0: a warning never changes the exit code", r.code, r.stderr)
	}
	if !strings.HasSuffix(r.stdout, "\n1 check, 0 failed, 1 warning.\n") {
		t.Errorf("stdout = %q; want a singular closing count", r.stdout)
	}
}

func TestDoctorFormatJSONIsTheResultMarshalled(t *testing.T) {
	r := doctorCommand(doctorEngine{result: faultyDoctor()}, nil, "--project-dir", "/somewhere", "--format", "json")
	if r.code != 1 || r.stderr != "" {
		t.Errorf("exit %d, stderr %q; want exit 1 and no stderr", r.code, r.stderr)
	}
	want, _ := json.Marshal(faultyDoctor())
	if r.stdout != string(want)+"\n" {
		t.Errorf("stdout:\n%s\nwant:\n%s", r.stdout, want)
	}
	// The contract's field names, and null where a statement does not
	// apply.
	for _, part := range []string{
		`{"checks":[{"check":"engine_version","subject":"engine","ok":true,"message":`,
		`"warnings":[{"code":"orphan_load_table","subject":"dw.dbo.scoot_load_orders_old","message":"a load table no pipeline of this project owns","statement":"DROP TABLE IF EXISTS [dw].[dbo].[scoot_load_orders_old]"}`,
		`{"code":"short_password","subject":"DEV_PASSWORD","message":"its value is shorter than 6 characters, so it is not redacted","statement":null}`,
		`"summary":{"checks":4,"failed":2,"warnings":2}}`,
	} {
		if !strings.Contains(r.stdout, part) {
			t.Errorf("the document lacks %s:\n%s", part, r.stdout)
		}
	}
}

func TestDoctorHandsTheEngineTheProjectAndTheEnvironment(t *testing.T) {
	var got engine.DoctorRequest
	eng := doctorEngine{result: healthyDoctor(), request: &got}

	doctorCommand(eng, map[string]string{"SCOOT_ENVIRONMENT": "from_the_variable"}, "--project-dir", "/somewhere")
	if want := (engine.DoctorRequest{ProjectDir: "/somewhere", Environment: "from_the_variable"}); got != want {
		t.Errorf("request = %+v, want %+v", got, want)
	}
	doctorCommand(eng, map[string]string{"SCOOT_ENVIRONMENT": "from_the_variable"}, "--project-dir=/somewhere", "-e", "from_the_flag")
	if want := (engine.DoctorRequest{ProjectDir: "/somewhere", Environment: "from_the_flag"}); got != want {
		t.Errorf("request = %+v, want %+v", got, want)
	}
}

// With no --project-dir, the working directory is the project when it holds
// a project file; otherwise doctor runs outside a project.
func TestDoctorRunsOutsideAProjectWhenTheWorkingDirectoryHoldsNone(t *testing.T) {
	var got engine.DoctorRequest
	eng := doctorEngine{result: healthyDoctor(), request: &got}

	dir := t.TempDir()
	t.Chdir(dir)
	got = engine.DoctorRequest{ProjectDir: "unset"}
	if r := doctorCommand(eng, nil); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if got.ProjectDir != "" {
		t.Errorf("with no project file, project_dir = %q; want it empty, which means outside a project", got.ProjectDir)
	}

	if err := os.WriteFile(filepath.Join(dir, "scoot_project.yaml"), []byte("name: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doctorCommand(eng, nil)
	if got.ProjectDir != "." {
		t.Errorf("in a project, project_dir = %q; want the working directory", got.ProjectDir)
	}
}

func TestDoctorThatCannotDoItsJobExitsTwoWithNothingOnStdout(t *testing.T) {
	eng := doctorEngine{err: &engine.Error{Code: engine.CodeUnknownEnvironment, Message: "the project has no environment \"x\"", Problems: []engine.Problem{}}}
	r := doctorCommand(eng, nil, "--project-dir", "/somewhere", "--format", "json")
	if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "unknown_environment") {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 2, an empty stdout and the error on stderr", r.code, r.stdout, r.stderr)
	}
}

func TestDoctorTakesNoSelectorsAndRefusesAnUnknownFormat(t *testing.T) {
	for _, args := range [][]string{{"--select", "orders"}, {"--exclude", "orders"}, {"--format", "yaml"}, {"extra"}} {
		r := doctorCommand(doctorEngine{result: healthyDoctor()}, nil, args...)
		if r.code != 2 || r.stdout != "" {
			t.Errorf("doctor %v: exit %d, stdout %q; want a usage error", args, r.code, r.stdout)
		}
	}
}

func TestTheHelpDescribesDoctor(t *testing.T) {
	r := runWith(fakeEngine{}, "--help")
	for _, want := range []string{"scoot doctor", "a doctor check failed"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the help lacks %q", want)
		}
	}
}
