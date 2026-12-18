package project_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
)

const resolveProject = `name: finance_dw
engine: 9.9.9
default_environment: dev
environments:
  dev:
    host: {env: DEV_HOST}
    port: {env: DEV_PORT}
    database: analytics_dev
    user: {env: DEV_USER}
    password: {env: DEV_PASSWORD}
    trust_server_certificate: {env: DEV_TRUST}
  prod:
    host: sql01
    database: analytics
    user: loader
    password: {env: PROD_PASSWORD}
    host_name_in_certificate: sql01.example.internal
    create_schemas: false
    lock_wait_seconds: 5
    load_connections: 2
`

func loadValid(t *testing.T, f files) *project.Project {
	t.Helper()
	loaded, err := project.Load(write(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Problems) != 0 {
		t.Fatalf("the project has problems: %+v", loaded.Problems)
	}
	return loaded.Project
}

func lookup(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func TestTheEnvironmentIsTheNamedOneOrTheDefault(t *testing.T) {
	p := loadValid(t, files{"scoot_project.yaml": resolveProject})

	if name, env, err := p.Environment(""); err != nil || name != "dev" || env == nil {
		t.Errorf(`Environment("") = %q, %v; want dev`, name, err)
	}
	if name, _, err := p.Environment("prod"); err != nil || name != "prod" {
		t.Errorf(`Environment("prod") = %q, %v`, name, err)
	}
	_, _, err := p.Environment("staging")
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeUnknownEnvironment {
		t.Fatalf("an unknown environment gave %v, want unknown_environment", err)
	}
	for _, want := range []string{"staging", "dev", "prod"} {
		if !strings.Contains(engErr.Message, want) {
			t.Errorf("the message does not name %s: %s", want, engErr.Message)
		}
	}
}

func TestAnEnvironmentResolvesItsReferencesByEachFieldsType(t *testing.T) {
	p := loadValid(t, files{"scoot_project.yaml": resolveProject})
	_, dev, _ := p.Environment("dev")

	if got, want := dev.EnvVars(), []string{"DEV_HOST", "DEV_PASSWORD", "DEV_PORT", "DEV_TRUST", "DEV_USER"}; !reflect.DeepEqual(got, want) {
		t.Errorf("EnvVars = %v, want %v", got, want)
	}

	got, problems := dev.Resolve(lookup(map[string]string{
		"DEV_HOST": "db.internal", "DEV_PORT": "14330", "DEV_USER": "loader", "DEV_PASSWORD": "s3cret-value", "DEV_TRUST": "true",
	}))
	if len(problems) != 0 {
		t.Fatalf("problems: %+v", problems)
	}
	want := project.ResolvedEnvironment{
		Host: "db.internal", Port: 14330, Database: "analytics_dev", User: "loader", Password: "s3cret-value",
		TrustServerCertificate: true,
		// The defaults of the step 1 spec, section 2.
		CreateSchemas: true, LockWaitSeconds: 60, LoadConnections: 8,
	}
	if got != want {
		t.Errorf("resolved:\n got %+v\nwant %+v", got, want)
	}

	// A literal is used as written, and the file's own settings beat the
	// defaults.
	_, prod, _ := p.Environment("prod")
	got, problems = prod.Resolve(lookup(map[string]string{"PROD_PASSWORD": "another-secret"}))
	if len(problems) != 0 {
		t.Fatalf("problems: %+v", problems)
	}
	want = project.ResolvedEnvironment{
		Host: "sql01", Port: 1433, Database: "analytics", User: "loader", Password: "another-secret",
		HostNameInCertificate: "sql01.example.internal", CreateSchemas: false, LockWaitSeconds: 5, LoadConnections: 2,
	}
	if got != want {
		t.Errorf("resolved:\n got %+v\nwant %+v", got, want)
	}
}

func TestAVariableOfTheWrongTypeIsAProblemThatDoesNotShowItsValue(t *testing.T) {
	p := loadValid(t, files{"scoot_project.yaml": resolveProject})
	_, dev, _ := p.Environment("dev")
	_, problems := dev.Resolve(lookup(map[string]string{
		"DEV_HOST": "db", "DEV_PORT": "fourteen-thirty-three", "DEV_USER": "u", "DEV_PASSWORD": "p", "DEV_TRUST": "yes",
	}))
	if len(problems) != 2 {
		t.Fatalf("%d problems, want 2: %+v", len(problems), problems)
	}
	if problems[0].Line != 7 || !strings.Contains(problems[0].Message, "DEV_PORT") || !strings.Contains(problems[0].Message, "whole number") {
		t.Errorf("port problem: %+v", problems[0])
	}
	if problems[1].Line != 11 || !strings.Contains(problems[1].Message, "DEV_TRUST") || !strings.Contains(problems[1].Message, "true or false") {
		t.Errorf("trust problem: %+v", problems[1])
	}
	for _, p := range problems {
		if strings.Contains(p.Message, "fourteen") || strings.Contains(p.Message, "yes") {
			t.Errorf("the problem shows the variable's value: %s", p.Message)
		}
	}
}

func TestTrustingTheCertificateAndNamingItsHostIsRejectedOnceResolved(t *testing.T) {
	p := loadValid(t, files{"scoot_project.yaml": strings.Replace(resolveProject,
		"    trust_server_certificate: {env: DEV_TRUST}\n",
		"    trust_server_certificate: {env: DEV_TRUST}\n    host_name_in_certificate: sql.example\n", 1)})
	_, dev, _ := p.Environment("dev")
	_, problems := dev.Resolve(lookup(map[string]string{
		"DEV_HOST": "db", "DEV_PORT": "1433", "DEV_USER": "u", "DEV_PASSWORD": "p", "DEV_TRUST": "true",
	}))
	if len(problems) != 1 || !strings.Contains(problems[0].Message, "host_name_in_certificate") {
		t.Fatalf("problems: %+v", problems)
	}
}

func TestMissingEnvVarsCountsAnEmptyVariableAsUnset(t *testing.T) {
	got := project.MissingEnvVars(lookup(map[string]string{"A": "x", "B": "", "D": "y"}), []string{"D", "C", "B", "A", "C"})
	if want := []string{"B", "C"}; !reflect.DeepEqual(got, want) {
		t.Errorf("missing = %v, want %v", got, want)
	}
}

func TestASQLServerSourceResolves(t *testing.T) {
	p := loadValid(t, files{
		"scoot_project.yaml": resolveProject,
		"sources/erp.yaml":   "type: sqlserver\nhost: {env: ERP_HOST}\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n",
	})
	src := p.Source("erp")
	if src == nil {
		t.Fatal("no source erp")
	}
	if got, want := src.EnvVars(), []string{"ERP_HOST", "ERP_PASSWORD"}; !reflect.DeepEqual(got, want) {
		t.Errorf("EnvVars = %v, want %v", got, want)
	}
	got, problems := src.SQLServer.Resolve(lookup(map[string]string{"ERP_HOST": "erp01", "ERP_PASSWORD": "pw-of-erp"}))
	if len(problems) != 0 {
		t.Fatalf("problems: %+v", problems)
	}
	want := project.ResolvedSQLServerSource{Host: "erp01", Port: 1433, Database: "erp", User: "reader", Password: "pw-of-erp"}
	if got != want {
		t.Errorf("resolved:\n got %+v\nwant %+v", got, want)
	}
}

func TestPasswordEnvVarsAreEveryVariableAPasswordKeyRefersTo(t *testing.T) {
	p := loadValid(t, files{
		"scoot_project.yaml":  resolveProject,
		"sources/erp.yaml":    "type: sqlserver\nhost: {env: ERP_HOST}\ndatabase: erp\nuser: {env: ERP_USER}\npassword: {env: ERP_PASSWORD}\n",
		"sources/ledger.yaml": "type: oracle\nhost: ora01\nservice_name: LEDGER\nuser: reader\npassword: {env: LEDGER_PASSWORD}\n",
		"sources/same.yaml":   "type: sqlserver\nhost: erp02\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n",
	})
	// Every environment's and every source's, whichever is chosen or used;
	// no other key's.
	want := []string{"DEV_PASSWORD", "ERP_PASSWORD", "LEDGER_PASSWORD", "PROD_PASSWORD"}
	if got := p.PasswordEnvVars(); !reflect.DeepEqual(got, want) {
		t.Errorf("PasswordEnvVars = %v, want %v", got, want)
	}
}
