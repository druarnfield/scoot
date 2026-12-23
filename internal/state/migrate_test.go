package state_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

func migrate(t *testing.T, srv *testdb.OwnDatabase) error {
	t.Helper()
	ctx := context.Background()
	tx, err := srv.Server().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := state.Migrate(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func columns(t *testing.T, srv *testdb.OwnDatabase, table string) []string {
	t.Helper()
	rows, err := srv.Query(context.Background(),
		"SELECT name FROM sys.columns WHERE object_id = OBJECT_ID(N'_scoot."+table+"') ORDER BY column_id")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, row := range rows {
		names = append(names, mssql.String(row[0]))
	}
	return names
}

// The columns are those of the step 1 spec, section 10.
var stateTables = map[string][]string{
	"schema_version": {"version"},
	"runs": {
		"run_id", "project", "environment", "engine_version", "selectors", "excludes", "full_refresh", "run_key",
		"invoked_by", "started_at", "finished_at", "outcome",
	},
	"pipeline_runs": {
		"run_id", "pipeline", "project", "target", "strategy", "group_by", "discarded", "started_at", "finished_at",
		"outcome", "skip_reason", "extract_ms", "check_ms", "load_ms", "apply_ms", "rows_extracted", "rows_inserted",
		"rows_deleted", "groups_replaced", "definition_change", "error_code", "error_number", "error_message",
	},
	"targets": {
		"project", "target", "pipeline", "strategy", "group_by", "created_run_id", "last_success_run_id",
		"created_at", "last_success_at",
	},
}

func TestMigrateCreatesTheStateSchemaWhenItIsMissing(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx := context.Background()

	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	for table, want := range stateTables {
		if got := columns(t, srv, table); !reflect.DeepEqual(got, want) {
			t.Errorf("_scoot.%s columns:\n got %v\nwant %v", table, got, want)
		}
	}
	rows, err := srv.Query(ctx, "SELECT COUNT(*) FROM sys.tables WHERE schema_id = SCHEMA_ID(N'_scoot')")
	if err != nil || mssql.Int(rows[0][0]) != 4 {
		t.Errorf("tables in _scoot: %v, %v; want exactly 4", rows, err)
	}
	rows, err = srv.Query(ctx, "SELECT version FROM _scoot.schema_version")
	if err != nil || len(rows) != 1 || mssql.Int(rows[0][0]) != state.Version {
		t.Errorf("schema_version: %v, %v; want one row holding %d", rows, err, state.Version)
	}

	// A second run finds nothing to do.
	if err := migrate(t, srv); err != nil {
		t.Errorf("migrating a current schema: %v", err)
	}
}

func TestMigrateTreatsAnEmptyStateSchemaAsMissing(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	if _, err := srv.Exec(context.Background(), "EXEC(N'CREATE SCHEMA _scoot')"); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	if got := columns(t, srv, "targets"); len(got) == 0 {
		t.Error("the tables were not created in the schema made ahead of time")
	}
}

func TestMigrateRefusesAStateSchemaNewerThanTheEngine(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx := context.Background()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Exec(ctx, "UPDATE _scoot.schema_version SET version = 999"); err != nil {
		t.Fatal(err)
	}
	err := migrate(t, srv)
	var engErr *engine.Error
	if !errors.As(err, &engErr) || engErr.Code != engine.CodeStateSchemaNewer {
		t.Fatalf("error = %v, want state_schema_newer", err)
	}
	if !strings.Contains(engErr.Message, "999") {
		t.Errorf("the message does not name the schema's version: %s", engErr.Message)
	}
}
