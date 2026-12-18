package project_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/project"
)

// files is a project directory: slash-separated path to content.
type files map[string]string

// validProject is the project of the step 1 spec, section 2, made whole: two
// sources, a pipeline in a subdirectory and one that reads a query file.
func validProject() files {
	return files{
		"scoot_project.yaml": `name: finance_dw
engine: 0.3.0
default_environment: dev
environments:
  dev:
    host: {env: SCOOT_DEV_HOST}
    port: 1433
    database: analytics_dev
    user: {env: SCOOT_DEV_USER}
    password: {env: SCOOT_DEV_PASSWORD}
    trust_server_certificate: false
    host_name_in_certificate: sql01.example.internal
    create_schemas: true
    lock_wait_seconds: 60
    load_connections: 8
  prod:
    host: sql01.example.internal
    database: analytics
    user: {env: SCOOT_PROD_USER}
    password: {env: SCOOT_PROD_PASSWORD}
`,
		"sources/oracle_prod.yaml": `type: oracle
host: ora01.example.internal
port: 1521
service_name: FINPRD
user: {env: ORA_USER}
password: {env: ORA_PASSWORD}
`,
		"sources/erp.yaml": `type: sqlserver
host: {env: ERP_HOST}
database: erp
user: scoot_reader
password: {env: ERP_PASSWORD}
trust_server_certificate: true
`,
		"pipelines/finance/fact_activity.yaml": `source: oracle_prod
table: FIN.ACTIVITY
target: stg.fact_activity
strategy: group_replace
group_by: [MONTH_START, REGION]
tags: [nightly, finance]
protected: false
clustered_index: [MONTH_START, REGION]
columns:
  ACCOUNT_ID: {type: int, nullable: false}
  NOTES:      {type: nvarchar(max)}
`,
		"pipelines/dim_customer.yaml": `source: erp
query_file: finance/customers.sql
target: warehouse.dim.customer
strategy: full
allow_empty: true
`,
		"queries/finance/customers.sql": "SELECT id, name FROM dbo.customers\n",
	}
}

// with returns a copy of the project with some files replaced; an empty
// content removes the file.
func (f files) with(changes files) files {
	out := maps.Clone(f)
	for path, content := range changes {
		if content == "" {
			delete(out, path)
		} else {
			out[path] = content
		}
	}
	return out
}

// replace returns a copy with old replaced by new in one file. It fails the
// test when old is not there, so a fixture cannot go stale silently.
func (f files) replace(t *testing.T, path, old, new string) files {
	t.Helper()
	if !strings.Contains(f[path], old) {
		t.Fatalf("%s does not contain %q", path, old)
	}
	return f.with(files{path: strings.Replace(f[path], old, new, 1)})
}

func write(t *testing.T, f files) string {
	t.Helper()
	dir := t.TempDir()
	for path, content := range f {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, f files) *project.Loaded {
	t.Helper()
	loaded, err := project.Load(write(t, f))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return loaded
}

func show(problems []engine.Problem) string {
	var b strings.Builder
	for _, p := range problems {
		fmt.Fprintf(&b, "\n  %s:%d:%d: %s", p.Path, p.Line, p.Column, p.Message)
	}
	return b.String()
}

// wantProblems checks the problems found are exactly these, in order. Each
// want is "path:line: text", matching a problem at that path and line whose
// message contains every "…"-separated piece of text.
func wantProblems(t *testing.T, loaded *project.Loaded, want ...string) {
	t.Helper()
	got := loaded.Problems
	ok := len(got) == len(want)
	for i := 0; ok && i < len(want); i++ {
		parts := strings.SplitN(want[i], ": ", 2)
		at := fmt.Sprintf("%s:%d", got[i].Path, got[i].Line)
		ok = at == parts[0]
		for _, piece := range strings.Split(parts[1], "…") {
			ok = ok && strings.Contains(got[i].Message, piece)
		}
	}
	if !ok {
		t.Errorf("problems:%s\nwant:\n  %s", show(got), strings.Join(want, "\n  "))
	}
}

func TestTheSpecsProjectIsValid(t *testing.T) {
	loaded := load(t, validProject())
	wantProblems(t, loaded)

	wantFiles := []string{
		"scoot_project.yaml",
		"sources/erp.yaml",
		"sources/oracle_prod.yaml",
		"pipelines/dim_customer.yaml",
		"pipelines/finance/fact_activity.yaml",
	}
	if !slices.Equal(loaded.Files, wantFiles) {
		t.Errorf("Files = %v, want %v", loaded.Files, wantFiles)
	}
}

func TestNamesComeFromFileBaseNames(t *testing.T) {
	p := load(t, validProject()).Project

	var sources, pipelines []string
	for _, s := range p.Sources {
		sources = append(sources, s.Name+" "+s.Type)
	}
	for _, pl := range p.Pipelines {
		pipelines = append(pipelines, pl.Name+" -> "+pl.File.Target)
	}
	if want := []string{"erp sqlserver", "oracle_prod oracle"}; !slices.Equal(sources, want) {
		t.Errorf("sources = %v, want %v", sources, want)
	}
	if want := []string{"dim_customer -> warehouse.dim.customer", "fact_activity -> stg.fact_activity"}; !slices.Equal(pipelines, want) {
		t.Errorf("pipelines = %v, want %v", pipelines, want)
	}
	if p.File.Name != "finance_dw" || p.File.DefaultEnvironment != "dev" || len(p.File.Environments) != 2 {
		t.Errorf("project file = %+v", p.File)
	}
}

func TestTheResultListsEveryReferencedEnvironmentVariable(t *testing.T) {
	loaded := load(t, validProject())
	want := []string{
		"ERP_HOST", "ERP_PASSWORD", "ORA_PASSWORD", "ORA_USER",
		"SCOOT_DEV_HOST", "SCOOT_DEV_PASSWORD", "SCOOT_DEV_USER",
		"SCOOT_PROD_PASSWORD", "SCOOT_PROD_USER",
	}
	if !slices.Equal(loaded.EnvVars, want) {
		t.Errorf("EnvVars = %v, want %v", loaded.EnvVars, want)
	}
}

func TestADirectoryWithNoProjectFileIsNoProject(t *testing.T) {
	for name, f := range map[string]files{
		"an empty directory":  {},
		"only pipelines":      validProject().with(files{"scoot_project.yaml": ""}),
		"a .yml project file": validProject().with(files{"scoot_project.yaml": "", "scoot_project.yml": "name: x\n"}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := project.Load(write(t, f))
			var engErr *engine.Error
			if !errors.As(err, &engErr) || engErr.Code != engine.CodeNoProject {
				t.Fatalf("Load error = %v, want no_project", err)
			}
			if engErr.Problems == nil {
				t.Error("Problems is nil, want an empty list")
			}
			if name == "a .yml project file" && !strings.Contains(engErr.Message, "scoot_project.yaml") {
				t.Errorf("message %q does not name the fix", engErr.Message)
			}
		})
	}
	_, err := project.Load(filepath.Join(t.TempDir(), "missing"))
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeNoProject {
		t.Fatalf("Load of a missing directory: error = %v, want no_project", err)
	}
}
