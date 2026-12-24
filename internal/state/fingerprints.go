package state

// PROTOTYPE (#260): throwaway. Fingerprints as load state, in the shape #249
// settled: the settings and a format number in the target's load state row,
// and a row for each group in a typed table of its own.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
)

const KindFingerprints = "fingerprints"

// FingerprintFormat is the format this engine writes. The way of hashing is
// part of the format, so a new way is a new format. A test sets it to 2 to
// stand for a newer engine.
var FingerprintFormat int64 = 1

// Fingerprints is the document of a target's fingerprints.
type Fingerprints struct {
	Format int64 `json:"-"`
	// Columns are the columns hashed, in the order they were.
	Columns []string `json:"columns"`
	// Groups is how many rows the fingerprint table holds for the target,
	// which a reader checks; zero under full, whose one fingerprint is here.
	Groups int64 `json:"groups"`
	// TargetRows is how many rows the target held when the run committed, by
	// table metadata: a different count now says somebody else wrote to it.
	TargetRows int64 `json:"target_rows"`
	// Rows and Hash are the one fingerprint of a full target.
	Rows int64  `json:"rows,omitempty"`
	Hash string `json:"hash,omitempty"`
}

// 48 bytes and the row's overhead for each group, whatever the grouping
// columns are: the target is a hash of its key, the group a hash of its
// values.
var fingerprintsTable = []string{`CREATE TABLE _scoot.fingerprints (
	target_id binary(16) NOT NULL,
	group_key binary(16) NOT NULL,
	rows bigint NOT NULL,
	hash binary(16) NOT NULL,
	CONSTRAINT pk_scoot_fingerprints PRIMARY KEY CLUSTERED (target_id, group_key)
)`, `ALTER TABLE _scoot.pipeline_runs ADD groups_unchanged bigint NULL, rows_unchanged bigint NULL`}

// FingerprintTarget is the target's id in the fingerprint table, in hex.
func FingerprintTarget(project, targetKey string) string {
	sum := sha256.Sum256([]byte(project + "\x00" + strings.ToLower(targetKey)))
	return hex.EncodeToString(sum[:16])
}

// FingerprintStage names the table a run's new fingerprints wait in.
func FingerprintStage(id string) string { return "fingerprints_load_" + id }

// ReadFingerprints reads the target's record: nil when there is none.
func ReadFingerprints(ctx context.Context, r mssql.Executor, project, targetKey string) (f *Fingerprints, problem string, err error) {
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT format, document FROM _scoot.load_state WHERE project = %s AND target = %s AND kind = %s",
		lit(project), lit(strings.ToLower(targetKey)), lit(KindFingerprints)))
	if err != nil || len(rows) == 0 {
		return nil, "", err
	}
	f = &Fingerprints{Format: mssql.Int(rows[0][0])}
	if f.Format < 1 || f.Format > FingerprintFormat {
		return nil, fmt.Sprintf("they are in format %d and this engine reads formats up to %d", f.Format, FingerprintFormat), nil
	}
	if err := json.Unmarshal([]byte(mssql.String(rows[0][1])), f); err != nil {
		return nil, "their record cannot be read: " + err.Error(), nil
	}
	return f, "", nil
}

// ReplaceFingerprints writes the record, or with nil removes everything kept
// for the target. ReplaceLoadState has already removed the old record.
func ReplaceFingerprints(ctx context.Context, r mssql.Executor, project, targetKey, pipeline, runID string, f *Fingerprints) error {
	if f == nil {
		_, err := r.Exec(ctx, "DELETE FROM _scoot.fingerprints WHERE target_id = 0x"+FingerprintTarget(project, targetKey))
		return err
	}
	document, err := json.Marshal(f)
	if err != nil {
		return err
	}
	_, err = r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at)
VALUES (%s, %s, %s, %d, %s, %s, %s, SYSUTCDATETIME())`,
		lit(project), lit(strings.ToLower(targetKey)), lit(KindFingerprints), FingerprintFormat, lit(string(document)), lit(pipeline), lit(runID)))
	return err
}

// MakeFingerprintStage makes the empty table new fingerprints are loaded
// into, outside the control transaction, and drops a leftover one.
func MakeFingerprintStage(ctx context.Context, r mssql.Executor, id string) error {
	name := "_scoot." + sqltext.Bracket(FingerprintStage(id))
	_, err := r.Exec(ctx, "DROP TABLE IF EXISTS "+name+"; CREATE TABLE "+name+" (group_key binary(16) NOT NULL, rows bigint NOT NULL, hash binary(16) NOT NULL)")
	return err
}

// ApplyFingerprints moves the waiting fingerprints in: over the ones they
// replace, or with whole in place of everything kept for the target.
func ApplyFingerprints(ctx context.Context, r mssql.Executor, id string, whole bool) error {
	name := "_scoot." + sqltext.Bracket(FingerprintStage(id))
	remove := "DELETE FROM _scoot.fingerprints WHERE target_id = 0x" + id
	if !whole {
		remove = "DELETE f FROM _scoot.fingerprints AS f JOIN " + name + " AS s ON s.group_key = f.group_key WHERE f.target_id = 0x" + id
	}
	for _, statement := range []string{
		remove,
		"INSERT INTO _scoot.fingerprints (target_id, group_key, rows, hash) SELECT 0x" + id + ", group_key, rows, hash FROM " + name,
		"DROP TABLE " + name,
	} {
		if _, err := r.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
