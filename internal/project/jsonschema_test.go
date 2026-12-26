package project_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/druarnfield/scoot/internal/project"
)

// committed reads a schema file from the repository's schemas directory.
func committed(t *testing.T, kind string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "schemas", kind+".schema.json"))
	if err != nil {
		t.Fatalf("%v\nrun `make schemas` to generate it", err)
	}
	return data
}

func TestCommittedSchemasMatchTheDecodingTypes(t *testing.T) {
	if len(project.SchemaKinds) != 3 {
		t.Fatalf("want a schema for the project, source and pipeline file kinds, got %v", project.SchemaKinds)
	}
	for _, kind := range project.SchemaKinds {
		want, err := project.Schema(kind)
		if err != nil {
			t.Fatal(err)
		}
		if got := committed(t, kind); string(got) != string(want) {
			t.Errorf("schemas/%s.schema.json has drifted from the Go types; run `make schemas` and commit the result", kind)
		}
	}
}

// check validates YAML text against the committed schema of a file kind and
// returns what is wrong, one string per problem.
func check(t *testing.T, kind, doc string) []string {
	t.Helper()
	var schema, value any
	if err := json.Unmarshal(committed(t, kind), &schema); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(doc), &value); err != nil {
		t.Fatal(err)
	}
	v := &validator{root: schema.(map[string]any)}
	v.validate(schema.(map[string]any), value, "")
	return v.errs
}

func wantValid(t *testing.T, kind, doc string) {
	t.Helper()
	if errs := check(t, kind, doc); len(errs) > 0 {
		t.Errorf("%s file should be valid, got %v\n%s", kind, errs, doc)
	}
}

func wantInvalid(t *testing.T, kind, doc, mention string) {
	t.Helper()
	errs := check(t, kind, doc)
	if len(errs) == 0 {
		t.Errorf("%s file should be rejected\n%s", kind, doc)
	} else if !strings.Contains(strings.Join(errs, "\n"), mention) {
		t.Errorf("errors %v should mention %q", errs, mention)
	}
}

func TestTheSpecExamplesValidateAgainstTheSchemas(t *testing.T) {
	proj := validProject()
	for path, content := range proj {
		switch {
		case path == "scoot_project.yaml":
			wantValid(t, "project", content)
		case strings.HasPrefix(path, "sources/"):
			wantValid(t, "source", content)
		case strings.HasPrefix(path, "pipelines/"):
			wantValid(t, "pipeline", content)
		}
	}
	wantValid(t, "pipeline", `source: oracle_prod
table: FIN.ACTIVITY
target: stg.fact_activity
strategy: group_replace
group_by: [MONTH_START, REGION]
tags: [nightly, finance]
protected: false
allow_empty: false
clustered_index: [MONTH_START, REGION]
columns:
  ACCOUNT_ID: {type: int, nullable: false}
  NOTES:      {type: nvarchar(max)}
`)
}

func TestSchemasRejectUnknownKeysAtEveryLevel(t *testing.T) {
	wantInvalid(t, "project", "name: a\nengine: 1.0.0\ndefault_environment: dev\nextra: 1\nenvironments:\n  dev: {host: h, database: d, user: u, password: {env: P}}\n", "extra")
	wantInvalid(t, "project", "name: a\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev: {host: h, database: d, user: u, password: {env: P}, encrypt: false}\n", "encrypt")
	wantInvalid(t, "source", "type: oracle\nhost: h\nservice_name: s\nuser: u\npassword: {env: P}\ndatabase: d\n", "database")
	wantInvalid(t, "source", "type: sqlserver\nhost: h\ndatabase: d\nuser: u\npassword: {env: P}\nservice_name: s\n", "service_name")
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: full\nstrategey: full\n", "strategey")
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: full\ncolumns:\n  X: {type: int, size: 3}\n", "size")
}

func TestTheProjectSchemaHasTheRetentionPeriod(t *testing.T) {
	project := func(days string) string {
		return "name: a\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev: {host: h, database: d, user: u, password: {env: P}, retention_days: " + days + "}\n"
	}
	wantValid(t, "project", project("7"))
	for _, days := range []string{"6", "7.5", `"30"`, "{env: DAYS}"} {
		wantInvalid(t, "project", project(days), "retention_days")
	}
}

func TestSchemasExpressRequiredKeys(t *testing.T) {
	wantInvalid(t, "project", "name: a\nengine: 1.0.0\nenvironments:\n  dev: {host: h, database: d, user: u, password: {env: P}}\n", "default_environment")
	wantInvalid(t, "project", "name: a\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev: {host: h, user: u, password: {env: P}}\n", "database")
	wantInvalid(t, "source", "type: oracle\nhost: h\nuser: u\npassword: {env: P}\n", "service_name")
	wantInvalid(t, "pipeline", "table: A.B\ntarget: a.b\nstrategy: full\n", "source")
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\n", "strategy")
	wantInvalid(t, "pipeline", "source: s\ntarget: a.b\nstrategy: full\n", "table")
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\nquery: select 1\ntarget: a.b\nstrategy: full\n", "table")
}

func TestSchemasExpressEnumerations(t *testing.T) {
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: upsert\n", "upsert")
	wantInvalid(t, "source", "type: mysql\nhost: h\n", "mysql")
	wantValid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: append\n")
	wantValid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: merge\nkey: [order_id, line]\n")
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: merge\nkey: order_id\n", "key")
	wantValid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\n")
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: merge\nkey: [order_id]\nwatermark: [changed_at]\n", "watermark")
	wantValid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\nduplicate_keys: newest\n")
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: merge\nkey: [order_id]\nduplicate_keys: oldest\n", "duplicate_keys")
	overlap := func(written string) string {
		return "source: s\ntable: A.B\ntarget: a.b\nstrategy: merge\nkey: [order_id]\nwatermark: changed_at\noverlap: " + written + "\n"
	}
	for _, written := range []string{"2 hours", "1 day", "90 minutes", "1", "100", "999999", "999999 days"} {
		wantValid(t, "pipeline", overlap(written))
	}
	for _, written := range []string{"0", "-5", "1.5", "1000000", "0 hours", "1.5 hours", "2 weeks", "1000000 days", "[2 hours]"} {
		wantInvalid(t, "pipeline", overlap(written), "overlap")
	}
	wantInvalid(t, "pipeline", "source: s\ntable: A.B\ntarget: a.b\nstrategy: full\ndepends_on: [x]\n", "depends_on")
	wantInvalid(t, "pipeline", "source: Bad-Name\ntable: A.B\ntarget: a.b\nstrategy: full\n", "source")
}

func TestSchemasExpressTheEnvReference(t *testing.T) {
	proj := func(host string) string {
		return "name: a\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev: {host: " + host + ", database: d, user: u, password: {env: P}}\n"
	}
	wantValid(t, "project", proj("{env: HOST}"))
	wantValid(t, "project", proj("sql01"))
	wantInvalid(t, "project", proj("{env: 1BAD}"), "env")
	wantInvalid(t, "project", proj("{name: HOST}"), "host")
	wantInvalid(t, "project", proj("{env: HOST, extra: 1}"), "host")
	// A port is a number or a reference.
	wantValid(t, "project", "name: a\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev: {host: h, port: {env: PORT}, database: d, user: u, password: {env: P}}\n")
	wantInvalid(t, "project", "name: a\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev: {host: h, port: abc, database: d, user: u, password: {env: P}}\n", "port")
	// A password is only ever a reference.
	wantInvalid(t, "project", "name: a\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev: {host: h, database: d, user: u, password: hunter2}\n", "password")
	wantInvalid(t, "source", "type: oracle\nhost: h\nservice_name: s\nuser: u\npassword: hunter2\n", "password")
}

func TestTheSourceSchemaDescribesAnSSASSource(t *testing.T) {
	const required = "type: ssas\nhost: h\ndatabase: d\nuser: 'CORP\\reader'\npassword: {env: P}\n"
	wantValid(t, "source", cubeSource)
	wantValid(t, "source", required)
	wantValid(t, "source", required+"port: 2383\n")
	wantInvalid(t, "source", required+"port: 2383\ninstance: FINANCE\n", "instance")
	wantInvalid(t, "source", required+"domain: CORP\n", "domain")
	wantInvalid(t, "source", required+"time_limit_minutes: 0\n", "time_limit_minutes")
	wantInvalid(t, "source", required+"chunk_connections: 0\n", "chunk_connections")
	wantInvalid(t, "source", "type: ssas\nhost: h\ndatabase: d\nuser: u\npassword: hunter2\n", "password")
	wantInvalid(t, "source", "type: ssas\nhost: h\nuser: u\npassword: {env: P}\n", "database")
}

func TestThePipelineSchemaDescribesAnSSASPipeline(t *testing.T) {
	const statement = "source: cube\ntarget: stg.sales\nstrategy: full\nquery_file: sales.dax\n"
	for _, keys := range []string{
		"",
		"language: dax\n",
		"chunks: {type: date, values: ['2026-01-01', '2026-02-01']}\n",
		"chunks: {type: integer, values: [202601, 202602]}\n",
		"chunks: {query: EVALUATE X}\n",
		"chunks: {query_file: months.dax}\n",
		"rename: {'Sales[Month]': month}\ntime_limit_minutes: 45\n",
	} {
		wantValid(t, "pipeline", statement+keys)
	}
	wantValid(t, "pipeline", "source: cube\ntarget: stg.sales\nstrategy: full\nquery_file: sales.mdx\n")
	for keys, mention := range map[string]string{
		"language: sql\n":                               "sql",
		"chunks: {}\n":                                  "chunks",
		"chunks: {values: [1]}\n":                       "type",
		"chunks: {type: date}\n":                        "chunks",
		"chunks: {type: date, query: EVALUATE X}\n":     "values",
		"chunks: {type: number, values: [1]}\n":         "number",
		"chunks: {type: integer, values: []}\n":         "values",
		"chunks: {type: text, values: [a, null]}\n":     "values",
		"chunks: {type: text, values: [a], query: X}\n": "chunks",
		"chunks: {query: X, query_file: months.dax}\n":  "chunks",
		"chunks: {query_file: months.sql}\n":            "query_file",
		"chunks: {query: X, size: 3}\n":                 "size",
		"rename: {a: 1}\n":                              "rename",
		"rename: {a: ''}\n":                             "rename",
		"time_limit_minutes: 0\n":                       "time_limit_minutes",
	} {
		wantInvalid(t, "pipeline", statement+keys, mention)
	}
	wantInvalid(t, "pipeline", "source: cube\ntarget: stg.sales\nstrategy: full\nquery_file: sales.txt\n", "query_file")
}

// validator checks a value against the subset of JSON Schema the generated
// schemas use.
type validator struct {
	root map[string]any
	errs []string
}

func (v *validator) fail(path, format string, args ...any) {
	v.errs = append(v.errs, fmt.Sprintf("%s: %s", path, fmt.Sprintf(format, args...)))
}

func (v *validator) validate(schema map[string]any, value any, path string) {
	if ref, ok := schema["$ref"].(string); ok {
		name := strings.TrimPrefix(ref, "#/$defs/")
		v.validate(v.root["$defs"].(map[string]any)[name].(map[string]any), value, path)
		return
	}
	if c, ok := schema["const"]; ok && !reflect.DeepEqual(c, normalise(value)) {
		v.fail(path, "must be %v, found %v", c, value)
	}
	if enum, ok := schema["enum"].([]any); ok {
		found := false
		for _, e := range enum {
			found = found || reflect.DeepEqual(e, normalise(value))
		}
		if !found {
			v.fail(path, "%v is not one of %v", value, enum)
		}
	}
	if typ, ok := schema["type"].(string); ok && !isType(typ, value) {
		v.fail(path, "must be %s, found %v", typ, value)
		return
	}
	if alts, ok := schema["oneOf"].([]any); ok {
		matches := 0
		for _, alt := range alts {
			sub := &validator{root: v.root}
			sub.validate(alt.(map[string]any), value, path)
			if len(sub.errs) == 0 {
				matches++
			}
		}
		if matches != 1 {
			v.fail(path, "matches %d of the alternatives, want exactly one (%v)", matches, value)
			// Say why, so a failure names the key at fault.
			for _, alt := range alts {
				sub := &validator{root: v.root}
				sub.validate(alt.(map[string]any), value, path)
				v.errs = append(v.errs, sub.errs...)
			}
		}
	}
	if not, ok := schema["not"].(map[string]any); ok {
		sub := &validator{root: v.root}
		sub.validate(not, value, path)
		if len(sub.errs) == 0 {
			v.fail(path, "must not match %v", not)
		}
	}
	switch x := value.(type) {
	case int:
		if m, ok := schema["minimum"].(float64); ok && float64(x) < m {
			v.fail(path, "less than %v", m)
		}
		if m, ok := schema["maximum"].(float64); ok && float64(x) > m {
			v.fail(path, "more than %v", m)
		}
	case string:
		if m, ok := schema["minLength"].(float64); ok && float64(len([]rune(x))) < m {
			v.fail(path, "shorter than %v", m)
		}
		if p, ok := schema["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(x) {
			v.fail(path, "%q does not match %s", x, p)
		}
		if m, ok := schema["maxLength"].(float64); ok && float64(len([]rune(x))) > m {
			v.fail(path, "longer than %v", m)
		}
	case []any:
		if m, ok := schema["maxItems"].(float64); ok && float64(len(x)) > m {
			v.fail(path, "more than %v items", m)
		}
		if m, ok := schema["minItems"].(float64); ok && float64(len(x)) < m {
			v.fail(path, "fewer than %v items", m)
		}
		if items, ok := schema["items"].(map[string]any); ok {
			for i, item := range x {
				v.validate(items, item, fmt.Sprintf("%s[%d]", path, i))
			}
		}
	case map[string]any:
		props, _ := schema["properties"].(map[string]any)
		for key, val := range x {
			sub := path + "." + key
			if p, ok := props[key].(map[string]any); ok {
				v.validate(p, val, sub)
				continue
			}
			switch ap := schema["additionalProperties"].(type) {
			case bool:
				if !ap {
					v.fail(sub, "unknown key %q", key)
				}
			case map[string]any:
				v.validate(ap, val, sub)
			}
		}
		if req, ok := schema["required"].([]any); ok {
			for _, r := range req {
				if _, ok := x[r.(string)]; !ok {
					v.fail(path, "missing required key %q", r)
				}
			}
		}
		if dependent, ok := schema["dependentRequired"].(map[string]any); ok {
			for key, needs := range dependent {
				if _, given := x[key]; !given {
					continue
				}
				for _, need := range needs.([]any) {
					if _, ok := x[need.(string)]; !ok {
						v.fail(path, "%q needs %q", key, need)
					}
				}
			}
		}
		if m, ok := schema["minProperties"].(float64); ok && float64(len(x)) < m {
			v.fail(path, "fewer than %v keys", m)
		}
	}
}

func normalise(value any) any {
	if i, ok := value.(int); ok {
		return float64(i)
	}
	return value
}

func isType(typ string, value any) bool {
	switch typ {
	case "string":
		_, ok := value.(string)
		return ok
	case "integer":
		switch n := value.(type) {
		case int:
			return true
		case float64:
			return n == math.Trunc(n)
		}
		return false
	case "number":
		switch value.(type) {
		case int, int64, float64:
			return true
		}
		return false
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "object":
		_, ok := value.(map[string]any)
		return ok
	}
	return false
}

// The XMLA trace is switched on by an environment variable only (spec #123,
// section 13): no schema offers a key for it.
func TestNoSchemaOffersAKeyForTheXMLATrace(t *testing.T) {
	for _, kind := range project.SchemaKinds {
		if got := strings.ToLower(string(committed(t, kind))); strings.Contains(got, "trace") {
			t.Errorf("schemas/%s.schema.json mentions a trace", kind)
		}
	}
}

func TestTheSourceSchemaHasOraclesEncryptionKeys(t *testing.T) {
	const oracle = "type: oracle\nhost: h\nservice_name: s\nuser: u\npassword: {env: P}\n"
	wantValid(t, "source", oracle+"tcps: true\nwallet: /w\nnative_encryption: required\ndata_integrity: rejected\n")
	wantValid(t, "source", oracle+"tcps: {env: T}\ntrust_server_certificate: {env: C}\nwallet: {env: W}\nnative_encryption: {env: N}\ndata_integrity: {env: D}\n")
	wantInvalid(t, "source", oracle+"native_encryption: sometimes\n", "native_encryption")
	wantInvalid(t, "source", oracle+"data_integrity: true\n", "data_integrity")
	wantInvalid(t, "source", oracle+"tcps: 1\n", "tcps")
}

func TestTheSchemasHaveSQLServersEncryptionKeys(t *testing.T) {
	for kind, file := range map[string]struct{ head, indent string }{
		"source":  {"type: sqlserver\nhost: h\ndatabase: d\nuser: u\npassword: {env: P}\n", ""},
		"project": {"name: n\nengine: 1.0.0\ndefault_environment: dev\nenvironments:\n  dev:\n    host: h\n    database: d\n    user: u\n    password: {env: P}\n", "    "},
	} {
		with := func(keys ...string) string {
			out := file.head
			for _, key := range keys {
				out += file.indent + key + "\n"
			}
			return out
		}
		for _, encrypt := range []string{"mandatory", "optional", "disable", "strict", "{env: E}"} {
			wantValid(t, kind, with("encrypt: "+encrypt))
		}
		// A version may be written plain, which YAML reads as a number.
		for _, version := range []string{"1.0", "1.1", "1.2", "1.3", `"1.0"`, `"1.2"`, "{env: V}"} {
			wantValid(t, kind, with("tls_min: "+version))
		}
		wantValid(t, kind, with("certificate: /c/ca.pem", "host_name_in_certificate: h"))
		wantValid(t, kind, with("server_certificate: C:\\certs\\server.DER"))
		wantValid(t, kind, with("certificate: {env: C}", "server_certificate: {env: S}"))
		wantInvalid(t, kind, with("encrypt: true"), "encrypt")
		wantInvalid(t, kind, with("encrypt: sometimes"), "encrypt")
		wantInvalid(t, kind, with("tls_min: 1.4"), "tls_min")
		wantInvalid(t, kind, with("certificate: /c/ca.crt"), "certificate")
		wantInvalid(t, kind, with("server_certificate: /c/server"), "server_certificate")
	}
}
