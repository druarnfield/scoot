package local_test

import (
	"context"
	"reflect"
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

func TestTheConstructorOpensNothing(t *testing.T) {
	if local.New(engine.Options{LookupEnv: env(map[string]string{})}) == nil {
		t.Fatal("New returned nil")
	}
	if local.New(engine.Options{}) == nil {
		t.Fatal("New returned nil for the zero options")
	}
}

// The versions are the engine's and DuckDB's, and no other: scoot loads no
// extension and reports no driver's version.
func TestVersionsReportsTheEngineAndDuckDB(t *testing.T) {
	got, err := local.Versions(context.Background(), engine.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// The DuckDB version of the step 1 spec, section 1; the test binary is
	// unstamped.
	if want := (engine.Versions{Engine: "dev", DuckDB: "v2.0.1"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Versions() = %+v, want %+v", got, want)
	}
}
