package project_test

import (
	"errors"
	"reflect"
	"slices"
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
		Host: "db.internal", Port: 14330, Database: "analytics_dev", Authentication: "password", User: "loader", Password: "s3cret-value",
		TrustServerCertificate: true, Encrypt: "mandatory",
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
		Host: "sql01", Port: 1433, Database: "analytics", Authentication: "password", User: "loader", Password: "another-secret",
		HostNameInCertificate: "sql01.example.internal", Encrypt: "mandatory", CreateSchemas: false, LockWaitSeconds: 5, LoadConnections: 2,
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
	want := project.ResolvedSQLServerSource{Host: "erp01", Port: 1433, Database: "erp", Authentication: "password", User: "reader", Password: "pw-of-erp", Encrypt: "mandatory"}
	if got != want {
		t.Errorf("resolved:\n got %+v\nwant %+v", got, want)
	}
}

func TestSecretEnvVarsAreEveryVariableAPasswordKeyRefersTo(t *testing.T) {
	p := loadValid(t, files{
		"scoot_project.yaml":  resolveProject,
		"sources/erp.yaml":    "type: sqlserver\nhost: {env: ERP_HOST}\ndatabase: erp\nuser: {env: ERP_USER}\npassword: {env: ERP_PASSWORD}\n",
		"sources/ledger.yaml": "type: oracle\nhost: ora01\nservice_name: LEDGER\nuser: reader\npassword: {env: LEDGER_PASSWORD}\n",
		"sources/same.yaml":   "type: sqlserver\nhost: erp02\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n",
	})
	// Every environment's and every source's, whichever is chosen or used;
	// no other key's.
	want := []string{"DEV_PASSWORD", "ERP_PASSWORD", "LEDGER_PASSWORD", "PROD_PASSWORD"}
	if got := p.SecretEnvVars(); !reflect.DeepEqual(got, want) {
		t.Errorf("SecretEnvVars = %v, want %v", got, want)
	}
}

const oracleSource = "type: oracle\nhost: ora01\nservice_name: LEDGER\nuser: reader\npassword: {env: PW}\n"

func TestAnOracleSourceResolvesItsEncryptionKeys(t *testing.T) {
	plain := project.ResolvedOracleSource{Host: "ora01", Port: 1521, ServiceName: "LEDGER", User: "reader", Password: "pw-of-ledger",
		NativeEncryption: "accepted", DataIntegrity: "accepted"}
	with := func(change func(*project.ResolvedOracleSource)) project.ResolvedOracleSource {
		out := plain
		change(&out)
		return out
	}
	for name, c := range map[string]struct {
		keys string
		vars map[string]string
		want project.ResolvedOracleSource
	}{
		"none": {"", nil, plain},
		"literals": {"tcps: true\nwallet: /etc/wallet\nnative_encryption: rejected\ndata_integrity: required\n", nil, with(func(s *project.ResolvedOracleSource) {
			s.TCPS, s.Wallet, s.NativeEncryption, s.DataIntegrity = true, "/etc/wallet", "rejected", "required"
		})},
		"references": {"tcps: {env: T}\ntrust_server_certificate: {env: C}\nnative_encryption: {env: N}\ndata_integrity: {env: D}\n",
			map[string]string{"T": "true", "C": "true", "N": "requested", "D": "rejected"}, with(func(s *project.ResolvedOracleSource) {
				s.TCPS, s.TrustServerCertificate, s.NativeEncryption, s.DataIntegrity = true, true, "requested", "rejected"
			})},
		"a wallet by reference": {"tcps: true\nwallet: {env: W}\n", map[string]string{"W": "/run/wallet"}, with(func(s *project.ResolvedOracleSource) {
			s.TCPS, s.Wallet = true, "/run/wallet"
		})},
	} {
		t.Run(name, func(t *testing.T) {
			src := loadValid(t, files{"scoot_project.yaml": resolveProject, "sources/ledger.yaml": oracleSource + c.keys}).Source("ledger")
			vars := map[string]string{"PW": "pw-of-ledger"}
			names := []string{"PW"}
			for k, v := range c.vars {
				vars[k] = v
				names = append(names, k)
			}
			slices.Sort(names)
			if got := src.EnvVars(); !reflect.DeepEqual(got, names) {
				t.Errorf("EnvVars = %v, want %v", got, names)
			}
			got, problems := src.Oracle.ResolveAt(src.Path, lookup(vars))
			if len(problems) != 0 {
				t.Fatalf("problems: %+v", problems)
			}
			if got != c.want {
				t.Errorf("resolved:\n got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

// What validate left to the run is refused when the values are read, in the
// same words.
func TestOracleEncryptionKeysAreRefusedOnceResolved(t *testing.T) {
	for name, c := range map[string]struct {
		keys string
		vars map[string]string
		want string
	}{
		"trust, tcps turns out false":  {"tcps: {env: T}\ntrust_server_certificate: true\n", map[string]string{"T": "false"}, "trust_server_certificate: it has no effect without tcps: true"},
		"wallet, tcps turns out false": {"tcps: {env: T}\nwallet: /w\n", map[string]string{"T": "false"}, "wallet: it has no effect without tcps: true"},
		"trust turns out true":         {"tcps: true\ntrust_server_certificate: {env: C}\nwallet: /w\n", map[string]string{"C": "true"}, "wallet: it has no effect with trust_server_certificate: true"},
		"not a level":                  {"native_encryption: {env: N}\n", map[string]string{"N": "sometimes"}, "native_encryption: the variable N does not hold one of accepted, rejected, requested, required"},
	} {
		t.Run(name, func(t *testing.T) {
			src := loadValid(t, files{"scoot_project.yaml": resolveProject, "sources/ledger.yaml": oracleSource + c.keys}).Source("ledger")
			c.vars["PW"] = "pw"
			problems := src.ResolveProblems(lookup(c.vars))
			if len(problems) != 1 || !strings.Contains(problems[0].Message, c.want) || problems[0].Line < 6 || problems[0].Path != "sources/ledger.yaml" {
				t.Fatalf("problems = %+v, want one saying %q", problems, c.want)
			}
			if strings.Contains(problems[0].Message, "sometimes") {
				t.Errorf("the problem shows the variable's value: %s", problems[0].Message)
			}
		})
	}
}

// SQL Server's encryption keys are read alike on an environment and on a
// source, and refused in validate's words where validate left them to the
// run.
func TestSQLServerEncryptionKeysResolve(t *testing.T) {
	type keys struct {
		trust                                                     bool
		hostName, encrypt, certificate, serverCertificate, tlsMin string
	}
	for name, c := range map[string]struct {
		lines []string
		vars  map[string]string
		want  keys
		// refused is part of the one problem there must be.
		refused string
	}{
		"none":     {want: keys{encrypt: "mandatory"}},
		"literals": {lines: []string{"encrypt: strict", "certificate: /c/ca.pem", "host_name_in_certificate: h", "tls_min: 1.3"}, want: keys{hostName: "h", encrypt: "strict", certificate: "/c/ca.pem", tlsMin: "1.3"}},
		"references": {lines: []string{"encrypt: {env: E}", "server_certificate: {env: S}", "tls_min: {env: M}"}, vars: map[string]string{"E": "optional", "S": "/c/server.der", "M": "1.0"},
			want: keys{encrypt: "optional", serverCertificate: "/c/server.der", tlsMin: "1.0"}},
		// Such a path is found at connect (ADR 0017).
		"a path of another ending by reference": {lines: []string{"certificate: {env: C}"}, vars: map[string]string{"C": "/c/ca.crt"}, want: keys{encrypt: "mandatory", certificate: "/c/ca.crt"}},

		"not an encrypt":                 {lines: []string{"encrypt: {env: E}"}, vars: map[string]string{"E": "false"}, refused: "encrypt: the variable E does not hold one of mandatory, optional, disable, strict"},
		"not a tls_min":                  {lines: []string{"tls_min: {env: M}"}, vars: map[string]string{"M": "TLSv1.2"}, refused: "tls_min: the variable M does not hold one of 1.0, 1.1, 1.2, 1.3"},
		"encrypt turns out disable":      {lines: []string{"encrypt: {env: E}", "tls_min: 1.2"}, vars: map[string]string{"E": "disable"}, refused: "tls_min: it has no effect with encrypt: disable"},
		"encrypt turns out strict":       {lines: []string{"encrypt: {env: E}", "trust_server_certificate: true"}, vars: map[string]string{"E": "strict"}, refused: "trust_server_certificate: it has no effect with encrypt: strict"},
		"trust turns out true":           {lines: []string{"trust_server_certificate: {env: T}", "certificate: /c/ca.pem"}, vars: map[string]string{"T": "true"}, refused: "certificate: it has no effect with trust_server_certificate: true"},
		"trust turns out true on a pin":  {lines: []string{"trust_server_certificate: {env: T}", "server_certificate: /c/s.pem"}, vars: map[string]string{"T": "true"}, refused: "trust_server_certificate: it has no effect with server_certificate"},
		"trust turns out true on a name": {lines: []string{"trust_server_certificate: {env: T}", "host_name_in_certificate: h"}, vars: map[string]string{"T": "true"}, refused: "host_name_in_certificate: it has no effect with trust_server_certificate true"},
		"disable, with trust and a name": {lines: []string{"encrypt: {env: E}", "trust_server_certificate: {env: T}"}, vars: map[string]string{"E": "disable", "T": "true"}, refused: "trust_server_certificate: it has no effect with encrypt: disable"},
	} {
		t.Run(name, func(t *testing.T) {
			projectFile, source := resolveProject, "type: sqlserver\nhost: erp01\ndatabase: erp\nuser: reader\npassword: {env: PW}\n"
			projectFile += "  keyed:\n    host: h\n    database: d\n    user: u\n    password: {env: PW}\n"
			for _, line := range c.lines {
				projectFile += "    " + line + "\n"
				source += line + "\n"
			}
			p := loadValid(t, files{"scoot_project.yaml": projectFile, "sources/erp.yaml": source})
			vars, names := map[string]string{"PW": "pw"}, []string{"PW"}
			for k, v := range c.vars {
				vars[k] = v
				names = append(names, k)
			}
			slices.Sort(names)
			_, env, _ := p.Environment("keyed")
			src := p.Source("erp")
			fromEnv, envProblems := env.Resolve(lookup(vars))
			fromSource, sourceProblems := src.SQLServer.Resolve(lookup(vars))
			for what, got := range map[string]struct {
				keys     keys
				names    []string
				problems []engine.Problem
			}{
				"environment": {keys{fromEnv.TrustServerCertificate, fromEnv.HostNameInCertificate, fromEnv.Encrypt, fromEnv.Certificate, fromEnv.ServerCertificate, fromEnv.TLSMin}, env.EnvVars(), envProblems},
				"source":      {keys{fromSource.TrustServerCertificate, fromSource.HostNameInCertificate, fromSource.Encrypt, fromSource.Certificate, fromSource.ServerCertificate, fromSource.TLSMin}, src.EnvVars(), sourceProblems},
			} {
				if !reflect.DeepEqual(got.names, names) {
					t.Errorf("%s: EnvVars = %v, want %v", what, got.names, names)
				}
				switch {
				case c.refused != "":
					if len(got.problems) != 1 || !strings.Contains(got.problems[0].Message, c.refused) {
						t.Errorf("%s: problems %+v, want one: %s", what, got.problems, c.refused)
					}
				case len(got.problems) != 0 || got.keys != c.want:
					t.Errorf("%s: resolved %+v, problems %+v; want %+v", what, got.keys, got.problems, c.want)
				}
			}
		})
	}
}
