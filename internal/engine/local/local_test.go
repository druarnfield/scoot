package local_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
)

func env(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func extensionDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv(engine.EnvExtensionDir)
	if dir == "" {
		t.Skipf("%s is not set; `make test` sets it", engine.EnvExtensionDir)
	}
	return dir
}

func TestTheConstructorLoadsNothing(t *testing.T) {
	// A directory with no extension in it: constructing must not notice.
	if local.New(engine.Options{LookupEnv: env(map[string]string{engine.EnvExtensionDir: t.TempDir()})}) == nil {
		t.Fatal("New returned nil")
	}
	if local.New(engine.Options{}) == nil {
		t.Fatal("New returned nil for the zero options")
	}
}

func TestVersionsReportsTheEngineDuckDBAndEveryLockedExtension(t *testing.T) {
	opts := engine.Options{LookupEnv: env(map[string]string{engine.EnvExtensionDir: extensionDir(t)})}
	got, err := local.Versions(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	// The versions of the step 1 spec, section 1; the test binary is unstamped.
	want := engine.Versions{
		Engine: "dev",
		DuckDB: "v2.0.1",
		Extensions: []engine.ExtensionVersion{
			{Name: "mssql", Version: "v0.3.0"},
			{Name: "oracle_scanner", Version: "0.9.0"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Versions() = %+v, want %+v", got, want)
	}
}

func TestVersionsFailsWhenMssqlCannotBeLoaded(t *testing.T) {
	extensionDir(t)
	opts := engine.Options{LookupEnv: env(map[string]string{engine.EnvExtensionDir: t.TempDir()})}
	_, err := local.Versions(context.Background(), opts)
	var e *engine.Error
	if !errors.As(err, &e) || e.Code != engine.CodeExtensionUnavailable {
		t.Fatalf("error = %v, want extension_unavailable", err)
	}
	if !strings.Contains(e.Message, "mssql") {
		t.Errorf("message %q does not name mssql", e.Message)
	}
}
