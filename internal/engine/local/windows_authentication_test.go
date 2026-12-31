package local_test

// Windows authentication (issue #506; ADR 0028, amendment of 30 December
// 2026), as far as a machine that is not Windows can show it: which variables
// a run and doctor need under it, and that this binary refuses it at connect.
// The login itself is tested through scoot.exe (cmd/scoot/exe_authentication_windows_test.go).
// None of these needs a database.

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
)

// byReference is a project whose environment and whose source each take
// their authentication from a variable, with a user and a password beside it.
func byReference(t *testing.T) string {
	t.Helper()
	return writeProject(t, map[string]string{
		"scoot_project.yaml": "name: finance_dw\nengine: 9.9.9\ndefault_environment: dev\nenvironments:\n  dev:\n" +
			"    host: sql01.invalid\n    database: analytics_dev\n    authentication: {env: DEV_AUTH}\n    user: {env: DEV_USER}\n    password: {env: DEV_PASSWORD}\n",
		"sources/erp.yaml":      "type: sqlserver\nhost: erp01.invalid\ndatabase: erp\nauthentication: {env: ERP_AUTH}\nuser: {env: ERP_USER}\npassword: {env: ERP_PASSWORD}\n",
		"pipelines/orders.yaml": "source: erp\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n",
	})
}

// needsTheWindowsBinary is what this binary says of Windows authentication.
const needsTheWindowsBinary = "Windows authentication needs the Windows binary, scoot.exe; this binary is for " + runtime.GOOS

// notOnWindows skips a test of what a binary that is not for Windows does.
func notOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scoot.exe logs in under Windows authentication: cmd/scoot/exe_authentication_windows_test.go")
	}
}

func TestAnUnsetAuthenticationVariableIsNamedAndNothingStandsInForIt(t *testing.T) {
	dir := byReference(t)
	// The user and the password are set: neither word is taken from them.
	vars := map[string]string{"DEV_USER": "loader", "DEV_PASSWORD": "a-password-of-dev", "ERP_USER": "reader", "ERP_PASSWORD": "a-password-of-erp"}
	_, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir}, nil)
	if got, want := engineError(t, err, engine.CodeMissingEnvVar).Message, "the environment variables DEV_AUTH, ERP_AUTH must be set and not empty"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
	// With the environment's set, the source's is still needed.
	vars["DEV_AUTH"] = "password"
	_, _, err = runWith(t, env(vars), engine.RunRequest{ProjectDir: dir}, nil)
	if got, want := engineError(t, err, engine.CodeMissingEnvVar).Message, "the environment variable ERP_AUTH must be set and not empty"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
}

func TestAUserAndAPasswordAreNeededWhenTheVariableHoldsPassword(t *testing.T) {
	dir := byReference(t)
	vars := map[string]string{"DEV_AUTH": "password", "ERP_AUTH": "password"}
	_, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir}, nil)
	if got, want := engineError(t, err, engine.CodeMissingEnvVar).Message, "the environment variables DEV_PASSWORD, DEV_USER, ERP_PASSWORD, ERP_USER must be set and not empty"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
}

func TestAVariableThatHoldsNeitherWordIsAProblemOfTheProject(t *testing.T) {
	dir := byReference(t)
	vars := map[string]string{"DEV_AUTH": "Windows", "ERP_AUTH": "kerberos"}
	_, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir}, nil)
	message := engineError(t, err, engine.CodeInvalidProject).Error()
	for _, want := range []string{
		"authentication: the variable DEV_AUTH does not hold one of password, windows",
		"authentication: the variable ERP_AUTH does not hold one of password, windows",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("the error does not say %q: %s", want, message)
		}
	}
}

// Under windows no user and no password is needed: the run gets as far as
// connecting, which only scoot.exe can do. The source's connection is
// doctor's to show: a run stops at the environment.
func TestThisBinaryRefusesWindowsAuthenticationWhenItConnects(t *testing.T) {
	notOnWindows(t)
	dir := byReference(t)
	vars := map[string]string{"DEV_AUTH": "windows", "ERP_AUTH": "windows"}
	_, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir}, nil)
	want := "the environment dev could not be connected to: could not connect to the SQL Server at sql01.invalid:1433: " + needsTheWindowsBinary
	if got := engineError(t, err, engine.CodeEnvironmentUnreachable).Message; got != want {
		t.Errorf("message %q, want %q", got, want)
	}

}

// validate takes the key on every platform.
func TestValidateTakesWindowsAuthenticationOnEveryPlatform(t *testing.T) {
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    "name: finance_dw\nengine: 9.9.9\ndefault_environment: dev\nenvironments:\n  dev:\n    host: sql01.invalid\n    database: analytics_dev\n    authentication: windows\n",
		"sources/erp.yaml":      "type: sqlserver\nhost: erp01.invalid\ndatabase: erp\nauthentication: windows\n",
		"pipelines/orders.yaml": "source: erp\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n",
	})
	got, err := validate(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Valid || len(got.EnvVars) != 0 {
		t.Errorf("valid %t, variables %v, problems %+v; want a valid project that needs no variable", got.Valid, got.EnvVars, got.Problems)
	}
}

func TestDoctorChecksOnlyTheVariablesAuthenticationNeeds(t *testing.T) {
	notOnWindows(t)
	dir := byReference(t)
	vars := tempDirOnly(t)
	vars["DEV_AUTH"], vars["ERP_AUTH"] = "windows", "windows"
	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"DEV_AUTH", "ERP_AUTH"} {
		if c := check(t, result, engine.CheckEnvVarSet, name); !c.OK {
			t.Errorf("env_var_set of %s: %+v", name, c)
		}
	}
	// The user's and the password's are not read, so not checked.
	for _, c := range result.Checks {
		if c.Check == engine.CheckEnvVarSet && (strings.HasSuffix(c.Subject, "_USER") || strings.HasSuffix(c.Subject, "_PASSWORD")) {
			t.Errorf("doctor checked a variable Windows authentication does not read: %+v", c)
		}
	}
	// Both connections are tried, and refused by this binary.
	if c := check(t, result, engine.CheckEnvironmentConnects, "dev"); c.OK || c.Message != "could not connect to the SQL Server at sql01.invalid:1433: "+needsTheWindowsBinary {
		t.Errorf("environment_connects: %+v", c)
	}
	if c := check(t, result, engine.CheckSourceConnects, "erp"); c.OK || c.Message != "could not connect to the SQL Server at erp01.invalid:1433: "+needsTheWindowsBinary {
		t.Errorf("source_connects: %+v", c)
	}

	// Under password each is checked, as before the key.
	vars["DEV_AUTH"], vars["ERP_AUTH"] = "password", "password"
	result, err = doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"DEV_USER", "DEV_PASSWORD", "ERP_USER", "ERP_PASSWORD"} {
		if c := check(t, result, engine.CheckEnvVarSet, name); c.OK || c.Message != "not set, or set to nothing" {
			t.Errorf("env_var_set of %s: %+v", name, c)
		}
	}
	absent(t, result, engine.CheckEnvironmentConnects)
	absent(t, result, engine.CheckSourceConnects)
}

// With an env file read (issue #507), the error for the authentication's
// variable names the file too, and doctor's env_var_set does; the user's and
// the password's variables are still left out under windows.
func TestAnUnsetAuthenticationVariableIsSaidToBeInNeitherTheShellNorTheEnvFile(t *testing.T) {
	notOnWindows(t)
	dir := byReference(t)
	vars := tempDirOnly(t)
	vars["DEV_AUTH"] = "windows"
	eng := local.New(engine.Options{LookupEnv: env(vars), EnvFile: "scoot.env"})

	_, err := eng.Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	if got, want := engineError(t, err, engine.CodeMissingEnvVar).Message, "the environment variable ERP_AUTH must be set and not empty: it is set in neither the shell nor the env file scoot.env"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}

	result, err := doctorOn(t, eng, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckEnvVarSet, "ERP_AUTH"); c.OK || c.Message != "not set, or set to nothing, in both the shell and the env file scoot.env" {
		t.Errorf("env_var_set of ERP_AUTH: %+v", c)
	}
	for _, c := range result.Checks {
		if c.Check == engine.CheckEnvVarSet && (strings.HasSuffix(c.Subject, "_USER") || strings.HasSuffix(c.Subject, "_PASSWORD")) {
			t.Errorf("doctor checked a variable that is not read: %+v", c)
		}
	}
}
