// Package recordproto is a PROTOTYPE (#250), throwaway, never to be merged.
// It drafts every kind of scoot's records against #248, #249, #254 and #255,
// and carries an imagined change of each through an engine upgrade. Nothing
// in scoot calls it. `make prototype-records` runs it.
package recordproto

import (
	"context"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/state"
)

// migrations: 1 is the released v0.1.0. 2 is everything the map has decided.
// 3 is imagined, only to see what an upgrade does.
var migrations = [][]string{
	state.ReleasedV1(),
	{
		// Run record (#254, #255). project duplicates runs.project.
		`ALTER TABLE _scoot.pipeline_runs DROP COLUMN project`,
		`ALTER TABLE _scoot.pipeline_runs ADD
	declaration_hash nchar(64) NULL,
	source nvarchar(128) NULL,
	source_kind nvarchar(20) NULL,
	source_object nvarchar(400) NULL,
	fresh_at datetime2(7) NULL,
	target_rows bigint NULL`,
		`CREATE INDEX ix_scoot_runs_key ON _scoot.runs (project, environment, run_key)`,
		`CREATE INDEX ix_scoot_pipeline_runs_pipeline ON _scoot.pipeline_runs (pipeline, started_at)`,
		// One row per check per pipeline run. Pruned with it.
		`CREATE TABLE _scoot.check_results (
	run_id nchar(36) NOT NULL,
	pipeline nvarchar(64) NOT NULL,
	ordinal smallint NOT NULL,
	check_kind nvarchar(40) NOT NULL,
	columns nvarchar(max) NULL,
	on_failure nvarchar(10) NOT NULL,
	outcome nvarchar(10) NOT NULL,
	measured nvarchar(50) NULL,
	bound nvarchar(50) NULL,
	CONSTRAINT pk_scoot_check_results PRIMARY KEY (run_id, pipeline, ordinal)
)`,
		// A merge key is not a grouping: a column of its own, so that
		// group_by keeps its meaning (#249, rule 7).
		`ALTER TABLE _scoot.targets ADD key_columns nvarchar(max) NULL`,
		// Load state (#248, #249): a format and a document. The id is what a
		// kind with a table of its own hangs its rows from.
		`CREATE TABLE _scoot.load_state (
	load_state_id bigint IDENTITY NOT NULL CONSTRAINT uq_scoot_load_state_id UNIQUE,
	project nvarchar(128) NOT NULL,
	target nvarchar(400) NOT NULL,
	kind nvarchar(40) NOT NULL,
	format int NOT NULL,
	document nvarchar(max) NOT NULL,
	pipeline nvarchar(64) NOT NULL,
	run_id nchar(36) NOT NULL,
	written_at datetime2(3) NOT NULL,
	CONSTRAINT pk_scoot_load_state PRIMARY KEY NONCLUSTERED (project, target, kind)
)`,
		`CREATE TABLE _scoot.fingerprints (
	load_state_id bigint NOT NULL,
	group_hash binary(16) NOT NULL,
	method smallint NOT NULL,
	group_key nvarchar(max) NOT NULL,
	row_count bigint NOT NULL,
	hash binary(16) NOT NULL,
	CONSTRAINT pk_scoot_fingerprints PRIMARY KEY CLUSTERED (load_state_id, group_hash)
)`,
		// Target record (#255): never pruned, never rewritten.
		`CREATE TABLE _scoot.definition_history (
	project nvarchar(128) NOT NULL,
	target nvarchar(400) NOT NULL,
	entry int NOT NULL,
	format int NOT NULL,
	document nvarchar(max) NOT NULL,
	run_id nchar(36) NOT NULL,
	recorded_at datetime2(3) NOT NULL,
	CONSTRAINT pk_scoot_definition_history PRIMARY KEY NONCLUSTERED (project, target, entry)
)`,
	},
	{
		// Imagined. New formats of the documents need no statement at all,
		// only the version. These are the typed kinds' changes.
		`ALTER TABLE _scoot.pipeline_runs ADD groups_unchanged bigint NULL`,
		`ALTER TABLE _scoot.check_results ADD bound_high nvarchar(50) NULL`,
	},
}

// Engine is an engine of some version: the schema it knows and the format it
// writes each kind in.
type Engine struct {
	Schema  int
	Formats map[string]int
	// Method is the fingerprint hashing method it records.
	Method int
}

var (
	Engine2 = Engine{2, map[string]int{Watermark: 1, NewestPeriod: 1, Fingerprints: 1}, 1}
	Engine3 = Engine{3, map[string]int{Watermark: 2, NewestPeriod: 2, Fingerprints: 1}, 2}
)

// MigrateTo brings the schema to a version. It takes the version row first,
// exclusively: see transcript 06 for why.
func MigrateTo(ctx context.Context, tx *mssql.Tx, to int) error {
	version, exists, err := state.ReadVersion(ctx, tx)
	if err != nil {
		return err
	}
	if exists {
		if _, err := tx.Query(ctx, "SELECT version FROM _scoot.schema_version WITH (TABLOCKX, HOLDLOCK)"); err != nil {
			return err
		}
	}
	for _, step := range migrations[version:to] {
		for _, stmt := range step {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("DELETE FROM _scoot.schema_version; INSERT INTO _scoot.schema_version (version) VALUES (%d)", to))
	return err
}

// Gate checks, inside the control transaction, that no newer engine has
// migrated the schema, and keeps one from doing so before the commit. The
// hint matters: without it a database with READ_COMMITTED_SNAPSHOT on
// takes no lock here.
func Gate(ctx context.Context, r mssql.Executor, e Engine) error {
	rows, err := r.Query(ctx, "SELECT version FROM _scoot.schema_version WITH (HOLDLOCK)")
	if err != nil {
		return err
	}
	if v := int(mssql.Int(rows[0][0])); v != e.Schema {
		return fmt.Errorf("the state schema moved to version %d while this run was going, and this engine knows version %d: nothing was changed", v, e.Schema)
	}
	return nil
}

func lit(s string) string { return sqltext.NString(s) }

func opt(s string) string {
	if s == "" {
		return "NULL"
	}
	return lit(s)
}

func lower(s string) string { return lit(strings.ToLower(s)) }
