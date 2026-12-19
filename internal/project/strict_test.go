package project_test

import (
	"strings"
	"testing"
)

const pipelinePath = "pipelines/finance/fact_activity.yaml"

// pipeline is the valid project with one pipeline file replaced.
func pipeline(content string) files {
	return validProject().with(files{pipelinePath: content})
}

func TestUnknownDuplicateAndWrongTypedKeysAreAllReportedAtOnce(t *testing.T) {
	loaded := load(t, pipeline(`source: oracle_prod
table: FIN.ACTIVITY
target: stg.fact_activity
strategy: full
strategey: append
table: FIN.OTHER
protected: yes
tags: nightly
columns: [a, b]
`))
	wantProblems(t, loaded,
		pipelinePath+`:5: unknown key "strategey"`,
		pipelinePath+`:6: duplicate key "table"…line 2`,
		pipelinePath+`:7: protected: expected true or false, found "yes"`,
		pipelinePath+`:8: tags: expected a list, found "nightly"`,
		pipelinePath+`:9: columns: expected a mapping of names, found a list`,
	)
	if p := loaded.Problems[2]; p.Column != 12 {
		t.Errorf("the problem with protected is at column %d, want 12 (the value)", p.Column)
	}
	if p := loaded.Problems[0]; p.Column != 1 {
		t.Errorf("the unknown key is at column %d, want 1 (the key)", p.Column)
	}
}

func TestProblemsInSeveralFilesComeInFileOrder(t *testing.T) {
	f := validProject()
	f = f.replace(t, "scoot_project.yaml", "name: finance_dw", "nam: finance_dw")
	f = f.replace(t, "sources/erp.yaml", "database: erp", "databse: erp")
	f = f.replace(t, pipelinePath, "protected: false", "protected: 0")
	wantProblems(t, load(t, f),
		`scoot_project.yaml:1: unknown key "nam"`,
		`scoot_project.yaml:1: missing required key "name"`,
		`sources/erp.yaml:1: missing required key "database"`,
		`sources/erp.yaml:3: unknown key "databse"`,
		pipelinePath+`:7: protected: expected true or false, found "0"`,
	)
}

func TestAMissingRequiredKeyInANestedMappingIsReportedAtItsName(t *testing.T) {
	f := validProject().replace(t, "scoot_project.yaml", "    database: analytics\n", "")
	wantProblems(t, load(t, f), `scoot_project.yaml:16: prod: missing required key "database"`)
}

func TestPlainYAMLOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		want    []string
	}{
		"an anchor and an alias": {
			"source: &src oracle_prod\ntable: *src\ntarget: stg.t\nstrategy: full\n",
			[]string{pipelinePath + ":1: anchors are not supported", pipelinePath + ":2: aliases are not supported"},
		},
		"a merge key": {
			"source: oracle_prod\ntable: T\ntarget: stg.t\n<<: {strategy: full}\nstrategy: full\n",
			[]string{pipelinePath + ":4: merge keys are not supported"},
		},
		"a custom tag": {
			"source: oracle_prod\ntable: !upper t\ntarget: stg.t\nstrategy: full\n",
			[]string{pipelinePath + ":2: tags are not supported…!upper"},
		},
		"a standard tag": {
			"source: oracle_prod\ntable: !!str 12\ntarget: stg.t\nstrategy: full\n",
			[]string{pipelinePath + ":2: tags are not supported"},
		},
		"two documents": {
			"source: oracle_prod\ntable: T\ntarget: stg.t\nstrategy: full\n---\nsource: oracle_prod\n",
			[]string{pipelinePath + ":5: more than one YAML document"},
		},
		"broken YAML": {
			"source: oracle_prod\ntags: [a\ntable: T\n",
			[]string{pipelinePath + ":3: invalid YAML"},
		},
		"an empty file": {
			"# nothing yet\n",
			[]string{pipelinePath + ":1: the file is empty"},
		},
		"a list at the top": {
			"- source: oracle_prod\n",
			[]string{pipelinePath + ":1: expected a mapping of keys at the top of the file, found a list"},
		},
		"not UTF-8": {
			"source: oracle_prod\ntable: caf\xe9\ntarget: stg.t\nstrategy: full\n",
			[]string{pipelinePath + ":1: not valid UTF-8"},
		},
		"a key that is not a string": {
			"source: oracle_prod\ntable: T\ntarget: stg.t\nstrategy: full\n[a, b]: c\n",
			[]string{pipelinePath + ":5: a key must be a plain string"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			wantProblems(t, load(t, pipeline(tc.content)), tc.want...)
		})
	}
}

func TestCRLFLineEndingsAreAccepted(t *testing.T) {
	f := validProject()
	for path, content := range f {
		f[path] = strings.ReplaceAll(content, "\n", "\r\n")
	}
	loaded := load(t, f)
	wantProblems(t, loaded)
	if got := loaded.Project.Pipelines[1].File.Target; got != "stg.fact_activity" {
		t.Errorf("target = %q, want it without the carriage return", got)
	}
}

func TestAYmlFileIsAProblemThatNamesTheFix(t *testing.T) {
	f := validProject().with(files{
		"sources/legacy.yml":         "type: oracle\n",
		"pipelines/sales/orders.yml": "source: erp\n",
		"pipelines/README.md":        "notes\n",
		"sources/.gitkeep":           "",
	})
	f["sources/.hidden.yml"] = "x"
	wantProblems(t, load(t, f),
		"sources/legacy.yml:1: rename it to sources/legacy.yaml",
		"pipelines/sales/orders.yml:1: rename it to pipelines/sales/orders.yaml",
	)
}

func TestSourcesAreFlat(t *testing.T) {
	f := validProject().with(files{"sources/oracle/finance.yaml": "type: oracle\n"})
	wantProblems(t, load(t, f), "sources/oracle/finance.yaml:1: move it to sources/finance.yaml")
}

func TestScalarsAreReadByTheFieldsDeclaredType(t *testing.T) {
	// A string field keeps what YAML alone would read as a boolean, a
	// number or a date.
	for _, written := range []string{"no", "012", "2024-01-01", "true", "1.50", "0x1F", "null_", `"null"`} {
		f := validProject().replace(t, "sources/erp.yaml", "user: scoot_reader", "user: "+written)
		loaded := load(t, f)
		wantProblems(t, loaded)
		if got := loaded.Project.Sources[0].SQLServer.User.Literal; got != strings.Trim(written, `"`) {
			t.Errorf("user: %s was read as %q", written, got)
		}
	}

	f := validProject().replace(t, "scoot_project.yaml", "engine: 0.3.0", "engine: 1.10")
	if got := load(t, f).Project.File.Engine; got != "1.10" {
		t.Errorf("engine: 1.10 was read as %q", got)
	}

	// A string field is not nothing.
	for _, written := range []string{"", "~", "null"} {
		f := validProject().replace(t, "sources/erp.yaml", "user: scoot_reader", "user: "+written)
		wantProblems(t, load(t, f), "sources/erp.yaml:4: user: expected a string or {env: NAME}, found nothing")
	}
}

func TestBooleansAreOnlyTrueAndFalse(t *testing.T) {
	for _, written := range []string{"yes", "no", "on", "True", "TRUE", "1", `"true"`, "y", "~"} {
		f := validProject().replace(t, pipelinePath, "protected: false", "protected: "+written)
		wantProblems(t, load(t, f), pipelinePath+":7: protected: expected true or false")

		f = validProject().replace(t, "sources/erp.yaml", "trust_server_certificate: true", "trust_server_certificate: "+written)
		wantProblems(t, load(t, f), "sources/erp.yaml:6: trust_server_certificate: expected true or false")
	}
	for _, written := range []string{"true", "false"} {
		f := validProject().replace(t, pipelinePath, "protected: false", "protected: "+written)
		wantProblems(t, load(t, f))
	}
}

func TestWholeNumbersAreWrittenPlainly(t *testing.T) {
	for _, written := range []string{"0x599", "1433.0", "1_433", `"1433"`, "01433", "1e3", "port"} {
		f := validProject().replace(t, "scoot_project.yaml", "port: 1433", "port: "+written)
		wantProblems(t, load(t, f), "scoot_project.yaml:7: port: expected a whole number")

		f = validProject().replace(t, "scoot_project.yaml", "load_connections: 8", "load_connections: "+written)
		wantProblems(t, load(t, f), "scoot_project.yaml:15: load_connections: expected a whole number")
	}
}
