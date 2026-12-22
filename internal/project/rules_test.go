package project_test

import (
	"strings"
	"testing"
)

const projectPath = "scoot_project.yaml"

func TestDefaultEnvironmentIsRequiredAndNamesAnEntry(t *testing.T) {
	f := validProject().replace(t, projectPath, "default_environment: dev\n", "")
	wantProblems(t, load(t, f), projectPath+`:1: missing required key "default_environment"`)

	f = validProject().replace(t, projectPath, "default_environment: dev", "default_environment: staging")
	wantProblems(t, load(t, f), projectPath+`:3: default_environment: "staging" is not one of the environments…dev, prod`)

	// Even when there is only one environment.
	one := "name: x\nengine: 0.3.0\nenvironments:\n  dev:\n    host: h\n    database: d\n    user: u\n    password: {env: P}\n"
	wantProblems(t, load(t, validProject().with(files{projectPath: one})),
		projectPath+`:1: missing required key "default_environment"`)

	none := "name: x\nengine: 0.3.0\ndefault_environment: dev\nenvironments: {}\n"
	wantProblems(t, load(t, validProject().with(files{projectPath: none})),
		projectPath+`:3: default_environment: "dev" is not one of the environments`,
		projectPath+`:4: environments: at least one environment is needed`)
}

func TestALiteralPasswordIsRefused(t *testing.T) {
	f := validProject().replace(t, projectPath, "password: {env: SCOOT_PROD_PASSWORD}", "password: hunter2hunter2")
	f = f.replace(t, "sources/erp.yaml", "password: {env: ERP_PASSWORD}", "password: s3cret-value")
	f = f.replace(t, "sources/oracle_prod.yaml", "password: {env: ORA_PASSWORD}", `password: ""`)
	loaded := load(t, f)
	wantProblems(t, loaded,
		projectPath+":20: password: a literal password is refused…{env: NAME}",
		"sources/erp.yaml:5: password: a literal password is refused",
		"sources/oracle_prod.yaml:6: password: a literal password is refused",
	)
	for _, p := range loaded.Problems {
		if strings.Contains(p.Message, "hunter2") || strings.Contains(p.Message, "s3cret") {
			t.Errorf("the problem repeats the password: %q", p.Message)
		}
	}
}

func TestAnyConnectionValueMayReferToAnEnvironmentVariable(t *testing.T) {
	f := validProject().with(files{
		projectPath: `name: finance_dw
engine: 0.3.0
default_environment: dev
environments:
  dev:
    host: {env: H}
    port: {env: PORT}
    database: {env: DB}
    user: {env: U}
    password: {env: PW}
    trust_server_certificate: {env: TRUST}
    host_name_in_certificate: {env: CERT_NAME}
`,
		"sources/erp.yaml": `type: sqlserver
host: {env: SH}
port: {env: SPORT}
database: {env: SDB}
user: {env: SU}
password: {env: SPW}
trust_server_certificate: {env: STRUST}
host_name_in_certificate: {env: SCERT}
`,
		"sources/oracle_prod.yaml": `type: oracle
host: {env: OH}
port: {env: OPORT}
service_name: {env: OSVC}
user: {env: OU}
password: {env: OPW}
`,
	})
	loaded := load(t, f)
	wantProblems(t, loaded)
	if got := len(loaded.EnvVars); got != 19 {
		t.Errorf("%d environment variables listed, want 19: %v", got, loaded.EnvVars)
	}
	env := loaded.Project.File.Environments["dev"]
	if !env.Port.IsRef() || env.Port.Env != "PORT" || !env.TrustServerCertificate.IsRef() {
		t.Errorf("references not kept: port %+v, trust %+v", env.Port, env.TrustServerCertificate)
	}
}

func TestAReferenceIsExactlyOneEnvKeyNamingAVariable(t *testing.T) {
	for written, want := range map[string]string{
		"{env: SCOOT_DEV_HOST, default: x}": "host: a mapping here must be {env: NAME}",
		"{var: SCOOT_DEV_HOST}":             "host: a mapping here must be {env: NAME}",
		"{}":                                "host: a mapping here must be {env: NAME}",
		"{env: }":                           "host: env must name an environment variable",
		"{env: 'MY VAR'}":                   "host: env must name an environment variable",
		"{env: [A]}":                        "host: env must name an environment variable",
		"[a]":                               "host: expected a string or {env: NAME}, found a list",
	} {
		f := validProject().replace(t, projectPath, "host: {env: SCOOT_DEV_HOST}", "host: "+written)
		wantProblems(t, load(t, f), projectPath+":6: "+want)
	}

	// Only connection values take a reference.
	f := validProject().replace(t, projectPath, "create_schemas: true", "create_schemas: {env: CREATE}")
	f = f.replace(t, projectPath, "lock_wait_seconds: 60", "lock_wait_seconds: {env: WAIT}")
	loaded := load(t, f)
	wantProblems(t, loaded,
		projectPath+":13: create_schemas: expected true or false, found a mapping",
		projectPath+":14: lock_wait_seconds: expected a whole number, found a mapping",
	)
}

func TestTrustingTheCertificateAndNamingItsHostAreRejectedTogether(t *testing.T) {
	f := validProject().replace(t, projectPath, "trust_server_certificate: false", "trust_server_certificate: true")
	wantProblems(t, load(t, f), projectPath+":11: trust_server_certificate: true…host_name_in_certificate")

	f = validProject().replace(t, "sources/erp.yaml", "trust_server_certificate: true\n", "trust_server_certificate: true\nhost_name_in_certificate: erp.example.internal\n")
	wantProblems(t, load(t, f), "sources/erp.yaml:6: trust_server_certificate: true…host_name_in_certificate")

	// Left to the run when either is a reference.
	f = validProject().replace(t, projectPath, "trust_server_certificate: false", "trust_server_certificate: {env: TRUST}")
	wantProblems(t, load(t, f))
	f = validProject().replace(t, projectPath, "trust_server_certificate: false", "trust_server_certificate: true")
	f = f.replace(t, projectPath, "host_name_in_certificate: sql01.example.internal", "host_name_in_certificate: {env: CERT_NAME}")
	wantProblems(t, load(t, f))
}

func TestConnectionValuesAreInRange(t *testing.T) {
	for change, want := range map[[2]string]string{
		{"port: 1433", "port: 0"}:                          ":7: port: 0 is not a port",
		{"port: 1433", "port: 65536"}:                      ":7: port: 65536 is not a port",
		{"load_connections: 8", "load_connections: 0"}:     ":15: load_connections: at least 1",
		{"lock_wait_seconds: 60", "lock_wait_seconds: -1"}: ":14: lock_wait_seconds: 0 or more",
		{"database: analytics_dev", `database: ""`}:        ":8: database: must not be empty",
		{"host: sql01.example.internal", `host: ""`}:       ":17: host: must not be empty",
		{"name: finance_dw", `name: ""`}:                   ":1: name: must not be empty",
		{"engine: 0.3.0", `engine: ""`}:                    ":2: engine: must not be empty",
		{"  prod:\n", "  \"\":\n"}:                         ":16: an environment's name must not be empty",
	} {
		f := validProject().replace(t, projectPath, change[0], change[1])
		wantProblems(t, load(t, f), projectPath+want)
	}
	f := validProject().replace(t, "sources/oracle_prod.yaml", "port: 1521", "port: 70000")
	f = f.replace(t, "sources/oracle_prod.yaml", "service_name: FINPRD", `service_name: ""`)
	wantProblems(t, load(t, f),
		"sources/oracle_prod.yaml:3: port: 70000 is not a port",
		"sources/oracle_prod.yaml:4: service_name: must not be empty")
}

func TestASourcesTypeDecidesItsKeys(t *testing.T) {
	f := validProject().replace(t, "sources/oracle_prod.yaml", "service_name: FINPRD", "database: FINPRD")
	wantProblems(t, load(t, f),
		`sources/oracle_prod.yaml:1: missing required key "service_name"`,
		`sources/oracle_prod.yaml:4: unknown key "database"`)

	f = validProject().replace(t, "sources/erp.yaml", "database: erp", "service_name: erp")
	wantProblems(t, load(t, f),
		`sources/erp.yaml:1: missing required key "database"`,
		`sources/erp.yaml:3: unknown key "service_name"`)

	f = validProject().replace(t, "sources/erp.yaml", "type: sqlserver", "type: postgres")
	wantProblems(t, load(t, f), `sources/erp.yaml:1: type: expected oracle, sqlserver or ssas, found "postgres"`)

	f = validProject().replace(t, "sources/erp.yaml", "type: sqlserver\n", "")
	wantProblems(t, load(t, f), `sources/erp.yaml:1: missing required key "type": oracle, sqlserver or ssas`)

	// A source file that is not plain YAML is reported once.
	f = validProject().replace(t, "sources/erp.yaml", "database: erp", "database: &db erp")
	wantProblems(t, load(t, f), "sources/erp.yaml:3: anchors are not supported")
}

func TestNamesMatchThePattern(t *testing.T) {
	long := strings.Repeat("a", 65)
	f := validProject().with(files{
		"sources/Bad-Name.yaml":       "type: oracle\nhost: h\nservice_name: s\nuser: u\npassword: {env: P}\n",
		"pipelines/2fast.yaml":        "source: erp\ntable: t\ntarget: stg.two_fast\nstrategy: full\n",
		"pipelines/" + long + ".yaml": "source: erp\ntable: t\ntarget: stg.long\nstrategy: full\n",
		"pipelines/a/ok_name_64.yaml": "source: erp\ntable: t\ntarget: stg.ok\nstrategy: full\ntags: [Nightly, ok_1, 9lives]\n",
	})
	wantProblems(t, load(t, f),
		`sources/Bad-Name.yaml:1: "Bad-Name" is not a source name`,
		`pipelines/2fast.yaml:1: "2fast" is not a pipeline name`,
		`pipelines/a/ok_name_64.yaml:5: tags: "Nightly" is not a tag name`,
		`pipelines/a/ok_name_64.yaml:5: tags: "9lives" is not a tag name`,
		`pipelines/`+long+`.yaml:1: is not a pipeline name…at most 64 characters`,
	)
}

func TestPipelineNamesAreUniqueAcrossDirectories(t *testing.T) {
	f := validProject().with(files{
		"pipelines/sales/fact_activity.yaml": "source: erp\ntable: t\ntarget: stg.sales_activity\nstrategy: full\n",
	})
	wantProblems(t, load(t, f),
		`pipelines/sales/fact_activity.yaml:1: the pipeline name "fact_activity" is already taken by pipelines/finance/fact_activity.yaml`)
}

// Oracle's encryption keys (ADR 0017): a key that can have no effect is
// refused, and nothing else is. No pairing of tcps with the native keys is.
func TestOracleEncryptionKeysThatCanHaveNoEffectAreRefused(t *testing.T) {
	const path = "sources/oracle_prod.yaml"
	const noTCPS = "it has no effect without tcps: true"
	for name, c := range map[string]struct {
		keys string // from line 7 of the source file
		want []string
	}{
		"trust without tcps":              {"trust_server_certificate: true\n", []string{":7: trust_server_certificate: " + noTCPS}},
		"trust false without tcps":        {"trust_server_certificate: false\n", []string{":7: trust_server_certificate: " + noTCPS}},
		"trust with tcps false":           {"tcps: false\ntrust_server_certificate: true\n", []string{":8: trust_server_certificate: " + noTCPS}},
		"a wallet without tcps":           {"wallet: /etc/wallet\n", []string{":7: wallet: " + noTCPS}},
		"a wallet reference without tcps": {"wallet: {env: W}\n", []string{":7: wallet: " + noTCPS}},
		"trust with a wallet":             {"tcps: true\ntrust_server_certificate: true\nwallet: /etc/wallet\n", []string{":9: wallet: it has no effect with trust_server_certificate: true"}},
		"both without tcps":               {"trust_server_certificate: true\nwallet: /etc/wallet\n", []string{":7: trust_server_certificate: " + noTCPS, ":8: wallet: " + noTCPS}},
		"an empty wallet":                 {"tcps: true\nwallet: \"\"\n", []string{":8: wallet: must not be empty"}},
		"an unknown level":                {"native_encryption: on\n", []string{`:7: native_encryption: "on" is not one of accepted, rejected, requested, required`}},
		"a level in capitals":             {"data_integrity: REQUIRED\n", []string{`:7: data_integrity: "REQUIRED" is not one of accepted, rejected, requested, required`}},

		"tcps alone":                     {"tcps: true\n", nil},
		"trust with tcps":                {"tcps: true\ntrust_server_certificate: true\n", nil},
		"a wallet with tcps":             {"tcps: true\nwallet: /etc/wallet\n", nil},
		"a wallet and no trust":          {"tcps: true\ntrust_server_certificate: false\nwallet: /etc/wallet\n", nil},
		"left to the run by a reference": {"tcps: {env: T}\ntrust_server_certificate: true\n", nil},
		"left to the run by another":     {"tcps: true\ntrust_server_certificate: {env: T}\nwallet: /etc/wallet\n", nil},
		"levels by reference":            {"native_encryption: {env: N}\ndata_integrity: {env: D}\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := validProject()
			f[path] += c.keys
			want := make([]string, len(c.want))
			for i, w := range c.want {
				want[i] = path + w
			}
			wantProblems(t, load(t, f), want...)
		})
	}
	for _, tcps := range []string{"true", "false"} {
		for _, native := range []string{"accepted", "rejected", "requested", "required"} {
			for _, integrity := range []string{"accepted", "rejected", "requested", "required"} {
				f := validProject()
				f[path] += "tcps: " + tcps + "\nnative_encryption: " + native + "\ndata_integrity: " + integrity + "\n"
				wantProblems(t, load(t, f))
			}
		}
	}
}
