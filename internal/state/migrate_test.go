package state_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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
	if _, err := state.Migrate(ctx, tx, time.Minute); err != nil {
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
		"invoked_by", "started_at", "finished_at", "outcome", "reread", "sweep",
	},
	"pipeline_runs": {
		"run_id", "pipeline", "target", "strategy", "group_by", "discarded", "started_at", "finished_at",
		"outcome", "skip_reason", "extract_ms", "check_ms", "load_ms", "apply_ms", "rows_extracted", "rows_inserted",
		"rows_deleted", "groups_replaced", "definition_change", "error_code", "error_number", "error_message",
		"declaration_fingerprint", "source", "source_kind", "source_object", "total_rows",
		"read_from", "read_to", "read_reason", "late_rows", "furthest_late",
		"sweep_compared", "sweep_missing", "sweep_different", "sweep_not_at_source", "sweep_ranges", "sweep_ms",
		"file_pattern", "files_listed", "files_matched", "files_read", "files_left_out", "rows_dropped", "files_changed", "files_group_read_again", "files_settling", "files_reread",
	},
	"targets": {
		"project", "target", "pipeline", "strategy", "group_by", "created_run_id", "last_success_run_id",
		"created_at", "last_success_at", "merge_key",
	},
	"definition_history": {"project", "target", "entry", "format", "document", "run_id", "recorded_at"},
	"load_state":         {"project", "target", "kind", "format", "document", "pipeline", "run_id", "written_at"},
	// The file sources spec, section 23.
	"loaded_files": {
		"project", "target", "file_name", "size_bytes", "modified_at", "etag", "sha256", "rows_loaded",
		"loaded_at", "run_id", "pipeline", "accepted", "accepted_by",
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
	if err != nil || mssql.Int(rows[0][0]) != int64(len(stateTables)) {
		t.Errorf("tables in _scoot: %v, %v; want exactly %d", rows, err, len(stateTables))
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

// stateShape describes the state schema a line at a time: each column, each
// column of each index, and each constraint.
func stateShape(t *testing.T, srv *testdb.OwnDatabase) []string {
	t.Helper()
	rows, err := srv.Query(context.Background(), `WITH state_table AS (SELECT object_id, name FROM sys.tables WHERE schema_id = SCHEMA_ID(N'_scoot'))
SELECT CONCAT(N'column ', t.name, N' ', ROW_NUMBER() OVER (PARTITION BY t.name ORDER BY c.column_id), N' ', c.name, N' ', TYPE_NAME(c.user_type_id),
	N' ', c.max_length, N' ', c.precision, N' ', c.scale, N' nullable=', c.is_nullable, N' identity=', c.is_identity, N' computed=', c.is_computed, N' ', c.collation_name) COLLATE DATABASE_DEFAULT AS line
FROM state_table AS t JOIN sys.columns AS c ON c.object_id = t.object_id
UNION ALL
SELECT CONCAT(N'index ', t.name, N' ', i.name, N' ', i.type_desc, N' unique=', i.is_unique, N' key=', i.is_primary_key,
	N' ', ic.key_ordinal, N' ', COL_NAME(ic.object_id, ic.column_id), N' descending=', ic.is_descending_key, N' included=', ic.is_included_column, N' ', i.filter_definition) COLLATE DATABASE_DEFAULT
FROM state_table AS t JOIN sys.indexes AS i ON i.object_id = t.object_id
	LEFT JOIN sys.index_columns AS ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id
UNION ALL
SELECT CONCAT(N'constraint ', t.name, N' ', o.name, N' ', o.type_desc, N' ', OBJECT_DEFINITION(o.object_id)) COLLATE DATABASE_DEFAULT
FROM state_table AS t JOIN sys.objects AS o ON o.parent_object_id = t.object_id`)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, row := range rows {
		lines = append(lines, mssql.String(row[0]))
	}
	return lines
}

// Whatever release an environment comes from, its state schema ends as one
// made today: columns in the same order, the same keys, indexes and
// constraints under the same names.
func TestAMigratedStateSchemaIsTheSameAsANewOne(t *testing.T) {
	t.Parallel()
	fresh := testdb.NewDatabase(t)
	if err := migrate(t, fresh); err != nil {
		t.Fatal(err)
	}
	want := stateShape(t, fresh)
	if len(want) == 0 {
		t.Fatal("a new state schema has no columns")
	}
	for _, release := range testdb.SavedReleases() {
		t.Run(release, func(t *testing.T) {
			r := testdb.RestoreRecords(t, release)
			if err := migrate(t, r.OwnDatabase); err != nil {
				t.Fatal(err)
			}
			got := stateShape(t, r.OwnDatabase)
			for _, line := range got {
				if !slices.Contains(want, line) {
					t.Errorf("only the migrated state schema has: %s", line)
				}
			}
			for _, line := range want {
				if !slices.Contains(got, line) {
					t.Errorf("only a new state schema has: %s", line)
				}
			}
		})
	}
}
