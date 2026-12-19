package local_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
)

func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for path, content := range files {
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

const projectFile = `name: finance_dw
engine: 9.9.9
default_environment: dev
environments:
  dev:
    host: {env: SCOOT_DEV_HOST}
    database: analytics_dev
    user: {env: SCOOT_DEV_USER}
    password: {env: SCOOT_DEV_PASSWORD}
`

// Validate needs no extension directory, no variable and no database: the
// engine here has none of them.
func validate(t *testing.T, dir string) (engine.ValidateResult, error) {
	t.Helper()
	var eng engine.Engine = local.New(engine.Options{})
	return eng.Validate(context.Background(), engine.ValidateRequest{ProjectDir: dir})
}

func TestValidateAValidProject(t *testing.T) {
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    projectFile,
		"sources/erp.yaml":      "type: sqlserver\nhost: erp01\ndatabase: erp\nuser: reader\npassword: {env: ERP_PASSWORD}\n",
		"pipelines/orders.yaml": "source: erp\ntable: dbo.orders\ntarget: stg.orders\nstrategy: full\n",
	})
	got, err := validate(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	// The test binary is a dev build, so `engine: 9.9.9` is not compared.
	gotJSON, _ := json.Marshal(got)
	want := `{"valid":true,` +
		`"files":["scoot_project.yaml","sources/erp.yaml","pipelines/orders.yaml"],` +
		`"env_vars":["ERP_PASSWORD","SCOOT_DEV_HOST","SCOOT_DEV_PASSWORD","SCOOT_DEV_USER"],` +
		`"problems":[]}`
	if string(gotJSON) != want {
		t.Errorf("result:\n %s\nwant:\n %s", gotJSON, want)
	}
}

func TestValidateReportsEveryProblemInEveryFile(t *testing.T) {
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":    projectFile + "    password: again\n",
		"sources/erp.yaml":      "type: sqlserver\nhost: erp01\ndatabase: erp\nuser: reader\npassword: literal-password\n",
		"pipelines/orders.yaml": "source: crm\ntable: dbo.orders\ntarget: orders\nstrategy: full\n",
	})
	got, err := validate(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Valid {
		t.Error("valid = true")
	}
	var at []string
	for _, p := range got.Problems {
		at = append(at, p.Path)
	}
	want := []string{"scoot_project.yaml", "sources/erp.yaml", "pipelines/orders.yaml", "pipelines/orders.yaml"}
	if len(at) != len(want) {
		t.Fatalf("problems = %+v, want one in each of %v", got.Problems, want)
	}
	for i := range want {
		if at[i] != want[i] || got.Problems[i].Line == 0 || got.Problems[i].Column == 0 || got.Problems[i].Message == "" {
			t.Errorf("problem %d = %+v, want it in %s with a line, a column and a message", i, got.Problems[i], want[i])
		}
	}
}

func TestValidateWithNoProjectIsAnEngineError(t *testing.T) {
	_, err := validate(t, t.TempDir())
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeNoProject {
		t.Fatalf("error = %v, want no_project", err)
	}
}

func TestValidateReturnsTheContextsErrorWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := local.New(engine.Options{}).Validate(ctx, engine.ValidateRequest{ProjectDir: t.TempDir()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
