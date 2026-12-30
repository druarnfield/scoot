package state

import (
	"context"
	"fmt"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
)

// Schema is the state schema, in the environment's default database.
const Schema = "_scoot"

// migrations are the statements that take the state schema from each version
// to the next. What a statement here may and may not do is in
// docs/maintainers/changing-the-records.md: read it before adding one.
//
// An entry whose checksum is recorded (released_test.go) is closed and never
// edited: a change is a new entry. That is done before the first release that
// holds it. Until then an entry is open, and changes are added to it; and no
// build that holds it may run against a real environment, since a state
// schema already at its version would never gain what is added afterwards.
var migrations = [][]string{
	// 1: the four tables.
	{
		`IF SCHEMA_ID(N'_scoot') IS NULL EXEC(N'CREATE SCHEMA [_scoot]')`,
		`CREATE TABLE _scoot.schema_version (version int NOT NULL)`,
		`CREATE TABLE _scoot.runs (
	run_id nchar(36) NOT NULL CONSTRAINT pk_scoot_runs PRIMARY KEY,
	project nvarchar(128) NOT NULL,
	environment nvarchar(128) NOT NULL,
	engine_version nvarchar(64) NOT NULL,
	selectors nvarchar(max) NOT NULL,
	excludes nvarchar(max) NOT NULL,
	full_refresh bit NOT NULL,
	run_key nvarchar(200) NULL,
	invoked_by nvarchar(300) NOT NULL,
	started_at datetime2(3) NOT NULL,
	finished_at datetime2(3) NULL,
	outcome nvarchar(20) NOT NULL
)`,
		`CREATE TABLE _scoot.pipeline_runs (
	run_id nchar(36) NOT NULL,
	pipeline nvarchar(64) NOT NULL,
	project nvarchar(128) NOT NULL,
	target nvarchar(400) NOT NULL,
	strategy nvarchar(20) NOT NULL,
	group_by nvarchar(max) NULL,
	discarded bit NULL,
	started_at datetime2(3) NOT NULL,
	finished_at datetime2(3) NULL,
	outcome nvarchar(20) NOT NULL,
	skip_reason nvarchar(max) NULL,
	extract_ms bigint NULL,
	check_ms bigint NULL,
	load_ms bigint NULL,
	apply_ms bigint NULL,
	rows_extracted bigint NULL,
	rows_inserted bigint NULL,
	rows_deleted bigint NULL,
	groups_replaced bigint NULL,
	definition_change nvarchar(max) NULL,
	error_code nvarchar(64) NULL,
	error_number int NULL,
	error_message nvarchar(max) NULL,
	CONSTRAINT pk_scoot_pipeline_runs PRIMARY KEY (run_id, pipeline)
)`,
		`CREATE TABLE _scoot.targets (
	project nvarchar(128) NOT NULL,
	target nvarchar(400) NOT NULL,
	pipeline nvarchar(64) NOT NULL,
	strategy nvarchar(20) NOT NULL,
	group_by nvarchar(max) NULL,
	created_run_id nchar(36) NOT NULL,
	last_success_run_id nchar(36) NOT NULL,
	created_at datetime2(3) NOT NULL,
	last_success_at datetime2(3) NOT NULL,
	CONSTRAINT pk_scoot_targets PRIMARY KEY NONCLUSTERED (project, target)
)`,
	},
	// 2: the records foundation (issue 265).
	{
		// The pipeline run's run holds the project.
		`ALTER TABLE _scoot.pipeline_runs DROP COLUMN project`,
		// What a pipeline declares as its source object may be of any
		// length, and recording it must not fail a run.
		`ALTER TABLE _scoot.pipeline_runs ADD
	declaration_fingerprint nchar(64) NULL,
	source nvarchar(128) NULL,
	source_kind nvarchar(20) NULL,
	source_object nvarchar(max) NULL,
	total_rows bigint NULL`,
		// What a document holds is a format's (internal/definition/history.go).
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
		// The indexes of the run record, each with the queries it serves.
		// What each gains and costs was measured:
		// docs/maintainers/run-record-indexes.md. They are built on one
		// processor: in parallel, a server short of memory failed to build
		// the last one on a large run record.
		//
		// The run key's check: SucceededUnder.
		`CREATE INDEX ix_scoot_runs_run_key ON _scoot.runs (project, environment, run_key) WITH (MAXDOP = 1)`,
		// status --runs: RecentRuns.
		`CREATE INDEX ix_scoot_runs_started_at ON _scoot.runs (project, environment, started_at) WITH (MAXDOP = 1)`,
		// The marking of dead runs, at the start of every run:
		// MarkDeadRunsInterrupted. Each holds only the rows still running, so
		// a run's start does not slow down as the record grows.
		`CREATE INDEX ix_scoot_runs_running ON _scoot.runs (project, environment) WHERE outcome = N'running' WITH (MAXDOP = 1)`,
		`CREATE INDEX ix_scoot_pipeline_runs_running ON _scoot.pipeline_runs (run_id, pipeline) WHERE outcome = N'running' WITH (MAXDOP = 1)`,
		// status and status --history: Latest and ReadPipelineRuns. They find
		// their pipeline runs in the index alone, which is what the two
		// included columns are for. FindPrunable reads it too, and gains
		// little.
		`CREATE INDEX ix_scoot_pipeline_runs_pipeline ON _scoot.pipeline_runs (pipeline, started_at) INCLUDE (outcome, finished_at) WITH (MAXDOP = 1)`,
	},
	// 3: merge past a watermark (issue 286).
	{
		// The key of the last successful pipeline run, when it was a merge:
		// a JSON list, as group_by is. KEY is a word of T-SQL's, so the
		// column is not called by the pipeline file's name for it.
		`ALTER TABLE _scoot.targets ADD merge_key nvarchar(max) NULL`,
		// How each target's rows were loaded, a row for each kind. What a
		// document holds is a format's (internal/source/watermark.go).
		`CREATE TABLE _scoot.load_state (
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
		// What a merge's pipeline run read: the value it started from, the
		// watermark it recorded and why it started there. They only inform:
		// no run reads them back. A value is as long as a watermark's.
		`ALTER TABLE _scoot.pipeline_runs ADD
	read_from nvarchar(max) NULL,
	read_to nvarchar(max) NULL,
	read_reason nvarchar(40) NULL`,
		// How late its rows were: how many arrived below the recorded
		// watermark, and how far below it the furthest was, in seconds for a
		// date and as the difference for a number. They too only inform.
		`ALTER TABLE _scoot.pipeline_runs ADD
	late_rows bigint NULL,
	furthest_late float NULL`,
		// Whether a reread was asked for. No engine before this column could
		// reread, so for their runs "no" is what happened and not a guess.
		`ALTER TABLE _scoot.runs ADD reread bit NOT NULL CONSTRAINT df_scoot_runs_reread DEFAULT 0`,
	},
	// 4: sweep (issue 321).
	{
		// Whether a sweep was asked for. No engine before this column could
		// sweep, so for their runs "no" is what happened and not a guess.
		`ALTER TABLE _scoot.runs ADD sweep bit NOT NULL CONSTRAINT df_scoot_runs_sweep DEFAULT 0`,
		// What the sweep of a pipeline run compared and found: the rows of the
		// source it compared, those the target lacked or held with another
		// value in the watermark column, the target's rows whose key the
		// source no longer has, the ranges it read again, and how long the key
		// read and the comparison took, which is part of extract_ms too. All
		// are empty where no comparison was made, and they only inform: no run
		// reads them back. No range and no key is kept.
		`ALTER TABLE _scoot.pipeline_runs ADD
	sweep_compared bigint NULL,
	sweep_missing bigint NULL,
	sweep_different bigint NULL,
	sweep_not_at_source bigint NULL,
	sweep_ranges int NULL,
	sweep_ms bigint NULL`,
	},
	// 5: file sources (issue 394). Open: the tickets of that spec add to it.
	{
		// What a pipeline run of a pipeline that reads data files records
		// besides: its file pattern as declared, how many names its source
		// listed, how many matched the pattern, how many the run read and how
		// many matching files it left out, and the rows its declared rules
		// dropped. All are empty for a pipeline of any other source, and no
		// engine before these columns could read a data file. Such a pipeline
		// records an empty source_object, which it has none of.
		// files_changed and files_group_read_again are those of files_read
		// that were not new: changed files, and loaded files read again with
		// their group, accepted ones among them. files_reread are those that
		// were loaded files read for a reread, which are neither.
		// files_settling are those of files_left_out that were still within
		// the settling time, or waited for one that was; the others were
		// loaded files.
		`ALTER TABLE _scoot.pipeline_runs ADD
	file_pattern nvarchar(max) NULL,
	files_listed bigint NULL,
	files_matched bigint NULL,
	files_read bigint NULL,
	files_left_out bigint NULL,
	rows_dropped bigint NULL,
	files_changed int NULL,
	files_group_read_again int NULL,
	files_settling int NULL,
	files_reread int NULL`,
		// The list of loaded files: a row for each data file a target's rows
		// came from (section 23, ADR 0021). It is load state, written in the
		// commit that changes the target and never pruned. A file's name is
		// compared exactly, case included, whatever the database's collation,
		// and is read by name from SQL: it leads the key after the target.
		// The key can be wider than an index takes (1,700 bytes): SQL Server
		// warns of it here, and refuses only a row whose project, target and
		// name together are. SQL Server compares two names that differ only
		// in spaces at the end as equal, under any collation: the key takes
		// one of them, and the second fails the run that reads it.
		// modified_at is in UTC. etag is S3's alone. run_id is empty for an
		// accepted file, which an operator recorded and no run loaded.
		`CREATE TABLE _scoot.loaded_files (
	project nvarchar(128) NOT NULL,
	target nvarchar(400) NOT NULL,
	file_name nvarchar(450) COLLATE Latin1_General_100_BIN2 NOT NULL,
	size_bytes bigint NOT NULL,
	modified_at datetime2(7) NOT NULL,
	etag nvarchar(400) NULL,
	sha256 char(64) NOT NULL,
	rows_loaded bigint NOT NULL,
	loaded_at datetime2(3) NOT NULL,
	run_id nchar(36) NULL,
	pipeline nvarchar(64) NOT NULL,
	accepted bit NOT NULL CONSTRAINT df_scoot_loaded_files_accepted DEFAULT 0,
	accepted_by nvarchar(300) NULL,
	CONSTRAINT pk_scoot_loaded_files PRIMARY KEY NONCLUSTERED (project, target, file_name)
)`,
		// The record beside that list can be made by an operator who accepts
		// files into a target that has none: no run wrote it then.
		`ALTER TABLE _scoot.load_state ALTER COLUMN run_id nchar(36) NULL`,
	},
}

// Version is the state schema version this engine reads and writes.
var Version = int64(len(migrations))

// migrateLock serialises migrations of one database's state schema.
const migrateLock = "scoot:migrate"

// migrateWait is how long a run that starts waits for another run's
// migration.
const migrateWait = time.Minute

// ReadVersion reads the state schema's version, and whether the schema
// exists: it is missing when there is no _scoot.schema_version table, so an
// empty _scoot schema made ahead of time counts as missing. A missing schema
// is at version zero. It writes nothing.
func ReadVersion(ctx context.Context, r mssql.Executor) (version int64, exists bool, err error) {
	rows, err := r.Query(ctx, "SELECT OBJECT_ID(N'_scoot.schema_version') AS id")
	if err != nil {
		return 0, false, err
	}
	if len(rows) != 1 || mssql.Null(rows[0][0]) {
		return 0, false, nil
	}
	rows, err = r.Query(ctx, "SELECT MAX(version) AS version FROM _scoot.schema_version")
	if err != nil {
		return 0, false, err
	}
	if len(rows) == 1 {
		version = mssql.Int(rows[0][0])
	}
	return version, true, nil
}

// Newer is the engine error for a state schema newer than the engine: every
// command refuses, naming both versions.
func Newer(version int64) *engine.Error {
	return engine.Errorf(engine.CodeStateSchemaNewer, "the state schema is at version %d and this engine (%s) knows version %d: run a newer engine", version, engine.Version(), Version)
}

// Older is the engine error for a state schema older than the engine, from
// a command that never writes: the next run migrates it.
func Older(version int64) *engine.Error {
	return engine.Errorf(engine.CodeStateSchemaOlder, "the state schema is at version %d and this engine (%s) needs version %d: the next run will migrate it", version, engine.Version(), Version)
}

// Migrate creates the state schema when it is missing and applies the
// missing migrations in order, under an application lock, in the transaction
// it is handed. The caller commits. A schema newer than the engine is the
// engine error state_schema_newer.
//
// It gives the version it found, 0 for a schema that was missing: one below
// Version is a schema it has created or migrated.
//
// The schema is missing when there is no _scoot.schema_version table.
//
// A schema that is current is only read, so a run that starts never waits
// for another's apply. Before anything is changed the version row is taken
// exclusively: that waits for every pipeline run in its apply, which holds
// the version (HoldVersion), and makes the next one wait. No lock is waited
// for longer than lockWait, but for the migration lock.
func Migrate(ctx context.Context, tx *mssql.Tx, lockWait time.Duration) (found int64, err error) {
	granted, err := tx.Lock(ctx, migrateLock, migrateWait)
	if err != nil {
		return 0, err
	}
	if !granted {
		return 0, &mssql.Error{Text: fmt.Sprintf("another run held the state schema's migration lock for over %s", migrateWait)}
	}
	if err := tx.SetLockTimeout(ctx, lockWait); err != nil {
		return 0, err
	}
	found, exists, err := ReadVersion(ctx, tx)
	if err != nil {
		return 0, timedOut(err, "another session was changing the state schema and was not done", lockWaited(lockWait))
	}
	if found > Version {
		return found, Newer(found)
	}
	if found == Version {
		return found, nil
	}
	if exists {
		// The version read above still stands: only a migration changes it,
		// and this one holds the migration lock.
		if _, err := tx.Query(ctx, "SELECT version FROM _scoot.schema_version WITH (TABLOCKX, HOLDLOCK)"); err != nil {
			return found, timedOut(err, "another run was changing its target and was not done", lockWaited(lockWait))
		}
	}
	for _, step := range migrations[found:] {
		for _, stmt := range step {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return found, timedOut(err, "another session was using scoot's records and was not done", lockWaited(lockWait))
			}
		}
	}
	_, err = tx.Exec(ctx, fmt.Sprintf("DELETE FROM _scoot.schema_version; INSERT INTO _scoot.schema_version (version) VALUES (%d)", Version))
	return found, err
}
