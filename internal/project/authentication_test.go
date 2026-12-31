package project_test

// The `authentication` key of an environment and of a SQL Server source
// (issue #506; GLOSSARY: Windows authentication; ADR 0028, amendment of 30
// December 2026): what validate refuses of it, which variables it makes
// needed, and what it resolves to.

import (
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

const (
	erpPath = "sources/erp.yaml"
	// erpWindows is a SQL Server source under Windows authentication.
	erpWindows = "type: sqlserver\nhost: erp01\ndatabase: erp\nauthentication: windows\n"
	// erpByReference is one whose authentication a variable holds.
	erpByReference = "type: sqlserver\nhost: erp01\ndatabase: erp\nauthentication: {env: ERP_AUTH}\nuser: {env: ERP_USER}\npassword: {env: ERP_PASSWORD}\n"
)

// prodKeys is the keys of the environment prod in validProject, which start
// at line 17 of the project file.
const prodKeys = "    host: sql01.example.internal\n    database: analytics\n    user: {env: SCOOT_PROD_USER}\n    password: {env: SCOOT_PROD_PASSWORD}\n"

// prod is the valid project with the keys of its environment prod replaced.
func prod(t *testing.T, keys ...string) files {
	t.Helper()
	text := ""
	for _, key := range keys {
		text += "    " + key + "\n"
	}
	return validProject().replace(t, project.ProjectFileName, prodKeys, text)
}

func TestTheAuthenticationOfASQLServerSource(t *testing.T) {
	const account = "which logs in as the Windows account scoot runs as; remove one of the two"
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"windows, with no user and no password": {erpWindows, nil},
		"password, written out":                 {"type: sqlserver\nhost: erp01\ndatabase: erp\nauthentication: password\nuser: reader\npassword: {env: P}\n", nil},
		"a reference, with a user and password": {erpByReference, nil},

		"windows and a user": {erpWindows + "user: reader\n",
			[]string{":5: user: it cannot be combined with authentication: windows, " + account}},
		"windows and a password": {erpWindows + "password: {env: P}\n",
			[]string{":5: password: it cannot be combined with authentication: windows, " + account}},
		"windows and both": {erpWindows + "user: {env: U}\npassword: {env: P}\n",
			[]string{":5: user: it cannot be combined with authentication: windows", ":6: password: it cannot be combined with authentication: windows"}},

		"no authentication and no user": {"type: sqlserver\nhost: erp01\ndatabase: erp\npassword: {env: P}\n",
			[]string{`:1: missing required key "user"`}},
		"no authentication and no password": {"type: sqlserver\nhost: erp01\ndatabase: erp\nuser: reader\n",
			[]string{`:1: missing required key "password"`}},
		"password and neither": {"type: sqlserver\nhost: erp01\ndatabase: erp\nauthentication: password\n",
			[]string{`:1: missing required key "user"`, `:1: missing required key "password"`}},
		"a reference and no user": {strings.Replace(erpByReference, "user: {env: ERP_USER}\n", "", 1),
			[]string{`:1: missing required key "user"…authentication is the variable ERP_AUTH, which may hold password`}},
		"a reference and no password": {strings.Replace(erpByReference, "password: {env: ERP_PASSWORD}\n", "", 1),
			[]string{`:1: missing required key "password"…authentication is the variable ERP_AUTH, which may hold password`}},

		"another value":   {"type: sqlserver\nhost: erp01\ndatabase: erp\nauthentication: kerberos\nuser: reader\npassword: {env: P}\n", []string{`:4: authentication: "kerberos" is not one of password, windows`}},
		"another's case":  {"type: sqlserver\nhost: erp01\ndatabase: erp\nauthentication: Windows\nuser: reader\npassword: {env: P}\n", []string{`:4: authentication: "Windows" is not one of password, windows`}},
		"an empty value":  {"type: sqlserver\nhost: erp01\ndatabase: erp\nauthentication: \"\"\nuser: reader\npassword: {env: P}\n", []string{`:4: authentication: "" is not one of password, windows`}},
		"a literal still": {"type: sqlserver\nhost: erp01\ndatabase: erp\nauthentication: password\nuser: reader\npassword: hunter2hunter2\n", []string{":6: password: a literal password is refused"}},
	} {
		t.Run(name, func(t *testing.T) {
			want := make([]string, len(tc.want))
			for i, w := range tc.want {
				want[i] = erpPath + w
			}
			wantProblems(t, load(t, validProject().with(files{erpPath: tc.source})), want...)
		})
	}
}

func TestTheAuthenticationOfAnEnvironment(t *testing.T) {
	const at = project.ProjectFileName
	for name, tc := range map[string]struct {
		keys []string
		want []string
	}{
		"windows, with no user and no password": {[]string{"host: sql01", "database: analytics", "authentication: windows"}, nil},
		"a reference, with a user and password": {[]string{"host: sql01", "database: analytics", "authentication: {env: PROD_AUTH}", "user: {env: U}", "password: {env: P}"}, nil},

		"windows and a user": {[]string{"host: sql01", "database: analytics", "authentication: windows", "user: loader"},
			[]string{at + ":20: user: it cannot be combined with authentication: windows, which logs in as the Windows account scoot runs as; remove one of the two"}},
		"windows and a password": {[]string{"host: sql01", "database: analytics", "authentication: windows", "password: {env: P}"},
			[]string{at + ":20: password: it cannot be combined with authentication: windows"}},
		"no authentication and no user": {[]string{"host: sql01", "database: analytics", "password: {env: P}"},
			[]string{at + `:16: prod: missing required key "user"`}},
		"a reference and no password": {[]string{"host: sql01", "database: analytics", "authentication: {env: PROD_AUTH}", "user: loader"},
			[]string{at + `:16: prod: missing required key "password"…authentication is the variable PROD_AUTH, which may hold password`}},
		"another value": {[]string{"host: sql01", "database: analytics", "authentication: sspi", "user: loader", "password: {env: P}"},
			[]string{at + `:19: authentication: "sspi" is not one of password, windows`}},
	} {
		t.Run(name, func(t *testing.T) {
			wantProblems(t, load(t, prod(t, tc.keys...)), tc.want...)
		})
	}
}

// Only a SQL Server has the key.
func TestNoOtherSourceHasAuthentication(t *testing.T) {
	oracle := validProject()["sources/oracle_prod.yaml"] + "authentication: windows\n"
	wantProblems(t, load(t, validProject().with(files{"sources/oracle_prod.yaml": oracle})), `sources/oracle_prod.yaml:7: unknown key "authentication"`)
}

// A user and a password beside a reference are needed only when the variable
// holds `password`.
func TestTheVariablesAuthenticationMakesNeeded(t *testing.T) {
	p := loadValid(t, prod(t, "host: sql01", "database: analytics", "authentication: {env: PROD_AUTH}", "user: {env: PROD_USER}", "password: {env: PROD_PASSWORD}").
		with(files{erpPath: erpByReference}))
	_, env, err := p.Environment("prod")
	if err != nil {
		t.Fatal(err)
	}
	src := p.Source("erp")

	for name, tc := range map[string]struct {
		vars                map[string]string
		wantEnv, wantSource []string
	}{
		"windows": {map[string]string{"PROD_AUTH": "windows", "ERP_AUTH": "windows"},
			[]string{"PROD_AUTH"}, []string{"ERP_AUTH"}},
		"password": {map[string]string{"PROD_AUTH": "password", "ERP_AUTH": "password"},
			[]string{"PROD_AUTH", "PROD_PASSWORD", "PROD_USER"}, []string{"ERP_AUTH", "ERP_PASSWORD", "ERP_USER"}},
		// Unset, the variable is the one to name; so is one that holds
		// neither word, which Resolve reports.
		"unset": {nil, []string{"PROD_AUTH"}, []string{"ERP_AUTH"}},
		"neither word": {map[string]string{"PROD_AUTH": "kerberos", "ERP_AUTH": "kerberos"},
			[]string{"PROD_AUTH"}, []string{"ERP_AUTH"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := env.NeededEnvVars(lookup(tc.vars)); !slices.Equal(got, tc.wantEnv) {
				t.Errorf("the environment needs %v, want %v", got, tc.wantEnv)
			}
			if got := src.NeededEnvVars(lookup(tc.vars)); !slices.Equal(got, tc.wantSource) {
				t.Errorf("the source needs %v, want %v", got, tc.wantSource)
			}
		})
	}
	// Every variable referred to is still listed, whatever one holds.
	if got, want := env.EnvVars(), []string{"PROD_AUTH", "PROD_PASSWORD", "PROD_USER"}; !slices.Equal(got, want) {
		t.Errorf("the environment refers to %v, want %v", got, want)
	}
	if got, want := src.EnvVars(), []string{"ERP_AUTH", "ERP_PASSWORD", "ERP_USER"}; !slices.Equal(got, want) {
		t.Errorf("the source refers to %v, want %v", got, want)
	}
}

// With no reference for authentication, what is needed is what is referred
// to, as before the key.
func TestWithoutAReferenceEveryVariableIsNeeded(t *testing.T) {
	p := loadValid(t, validProject())
	_, env, _ := p.Environment("prod")
	none := lookup(nil)
	if got, want := env.NeededEnvVars(none), env.EnvVars(); !slices.Equal(got, want) || len(got) != 2 {
		t.Errorf("the environment needs %v, want %v", got, want)
	}
	for _, src := range p.Sources {
		if got, want := src.NeededEnvVars(none), src.EnvVars(); !slices.Equal(got, want) {
			t.Errorf("the source %s needs %v, want %v", src.Name, got, want)
		}
	}
}

func TestAuthenticationResolves(t *testing.T) {
	p := loadValid(t, prod(t, "host: sql01", "database: analytics", "authentication: {env: PROD_AUTH}", "user: {env: PROD_USER}", "password: {env: PROD_PASSWORD}").
		with(files{erpPath: erpByReference}))
	_, env, _ := p.Environment("prod")
	src := p.Source("erp").SQLServer

	t.Run("a variable that holds windows leaves the user and the password unread", func(t *testing.T) {
		vars := lookup(map[string]string{"PROD_AUTH": "windows", "ERP_AUTH": "windows", "PROD_USER": "loader", "PROD_PASSWORD": "a password", "ERP_USER": "reader", "ERP_PASSWORD": "another"})
		gotEnv, problems := env.Resolve(vars)
		if len(problems) != 0 || gotEnv.Authentication != project.AuthenticationWindows || gotEnv.User != "" || gotEnv.Password != "" {
			t.Errorf("the environment: authentication %q, user %q, password %q, problems %v", gotEnv.Authentication, gotEnv.User, gotEnv.Password, problems)
		}
		gotSource, problems := src.Resolve(vars)
		if len(problems) != 0 || gotSource.Authentication != project.AuthenticationWindows || gotSource.User != "" || gotSource.Password != "" {
			t.Errorf("the source: authentication %q, user %q, password %q, problems %v", gotSource.Authentication, gotSource.User, gotSource.Password, problems)
		}
	})
	t.Run("a variable that holds password reads them", func(t *testing.T) {
		vars := lookup(map[string]string{"PROD_AUTH": "password", "ERP_AUTH": "password", "PROD_USER": "loader", "PROD_PASSWORD": "a password", "ERP_USER": "reader", "ERP_PASSWORD": "another"})
		gotEnv, problems := env.Resolve(vars)
		if len(problems) != 0 || gotEnv.Authentication != project.AuthenticationPassword || gotEnv.User != "loader" || gotEnv.Password != "a password" {
			t.Errorf("the environment: authentication %q, user %q, problems %v", gotEnv.Authentication, gotEnv.User, problems)
		}
		gotSource, problems := src.Resolve(vars)
		if len(problems) != 0 || gotSource.Authentication != project.AuthenticationPassword || gotSource.User != "reader" || gotSource.Password != "another" {
			t.Errorf("the source: authentication %q, user %q, problems %v", gotSource.Authentication, gotSource.User, problems)
		}
	})
	t.Run("a variable that holds neither word is a problem that names it", func(t *testing.T) {
		vars := lookup(map[string]string{"PROD_AUTH": "Windows", "ERP_AUTH": "sspi"})
		_, problems := env.Resolve(vars)
		if len(problems) != 1 || problems[0].Message != "authentication: the variable PROD_AUTH does not hold one of password, windows" || problems[0].Line != 19 {
			t.Errorf("the environment's problems: %+v", problems)
		}
		_, problems = src.ResolveAt(erpPath, vars)
		if len(problems) != 1 || problems[0].Message != "authentication: the variable ERP_AUTH does not hold one of password, windows" || problems[0].Path != erpPath || problems[0].Line != 4 {
			t.Errorf("the source's problems: %+v", problems)
		}
	})
}

// The key absent is `password`, and so is the literal.
func TestAuthenticationDefaultsToPassword(t *testing.T) {
	p := loadValid(t, validProject().with(files{"sources/hr.yaml": erpWindows}))
	_, env, _ := p.Environment("prod")
	got, _ := env.Resolve(lookup(map[string]string{"SCOOT_PROD_USER": "loader", "SCOOT_PROD_PASSWORD": "a password"}))
	if got.Authentication != project.AuthenticationPassword || got.User != "loader" {
		t.Errorf("the environment: authentication %q, user %q; want password and loader", got.Authentication, got.User)
	}
	hr, problems := p.Source("hr").SQLServer.Resolve(lookup(nil))
	if len(problems) != 0 || hr.Authentication != project.AuthenticationWindows {
		t.Errorf("the source under windows: authentication %q, problems %v", hr.Authentication, problems)
	}
}

// The published schemas say what validate does of the literal: windows
// refuses a user and a password, and anything else needs both.
func TestTheSchemasHaveAuthentication(t *testing.T) {
	environment := func(keys string) string {
		return "name: a\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev: {host: h, database: d" + keys + "}\n"
	}
	source := func(keys string) string { return "type: sqlserver\nhost: h\ndatabase: d\n" + keys }

	wantValid(t, "project", environment(", authentication: windows"))
	wantValid(t, "project", environment(", authentication: password, user: u, password: {env: P}"))
	wantValid(t, "project", environment(", authentication: {env: A}, user: u, password: {env: P}"))
	wantValid(t, "project", environment(", user: u, password: {env: P}"))
	wantInvalid(t, "project", environment(", authentication: windows, user: u"), "user")
	wantInvalid(t, "project", environment(", authentication: windows, password: {env: P}"), "password")
	wantInvalid(t, "project", environment(", password: {env: P}"), "user")
	wantInvalid(t, "project", environment(", user: u"), "password")
	wantInvalid(t, "project", environment(", authentication: {env: A}, user: u"), "password")
	wantInvalid(t, "project", environment(", authentication: kerberos, user: u, password: {env: P}"), "kerberos")

	wantValid(t, "source", source("authentication: windows\n"))
	wantValid(t, "source", source("authentication: password\nuser: u\npassword: {env: P}\n"))
	wantValid(t, "source", source("authentication: {env: A}\nuser: u\npassword: {env: P}\n"))
	wantValid(t, "source", source("user: u\npassword: {env: P}\n"))
	wantInvalid(t, "source", source("authentication: windows\nuser: u\n"), "user")
	wantInvalid(t, "source", source("authentication: windows\npassword: {env: P}\n"), "password")
	wantInvalid(t, "source", source("password: {env: P}\n"), "user")
	wantInvalid(t, "source", source("authentication: {env: A}\nuser: u\n"), "password")
	wantInvalid(t, "source", source("authentication: sspi\nuser: u\npassword: {env: P}\n"), "sspi")

	// No other source takes the key.
	wantInvalid(t, "source", "type: oracle\nhost: h\nservice_name: s\nuser: u\npassword: {env: P}\nauthentication: windows\n", "authentication")
}
