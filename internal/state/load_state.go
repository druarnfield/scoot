package state

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
)

// The kinds of load state held as documents in _scoot.load_state. The
// strategy, the grouping columns and the merge key are load state too, and
// are columns of _scoot.targets.
const kindWatermark = "watermark"

// ReadLoadState reads the load state a target has: its recorded watermark, nil
// when it has none. A record this engine cannot read is no error of the
// environment: damage says which and why, and the watermark is nil. That is a
// record of a kind it does not know, as well as a known one in a format it
// does not know or whose document is not of its format. It writes nothing.
func ReadLoadState(ctx context.Context, r mssql.Executor, project, target string) (w *source.Watermark, damage string, err error) {
	read, err := readLoadState(ctx, r, loadStateOf(project, target))
	if err != nil || read.Watermark == nil {
		return nil, read.Damage, err
	}
	return &read.Watermark.Watermark, "", nil
}

// Loaded is what is recorded about how a target's rows were loaded.
type Loaded struct {
	// Key is the merge key; nil when the last successful pipeline run into the
	// target was no merge, or there is none.
	Key []string
	// Watermark is nil when none is recorded and when the record is damaged.
	Watermark *RecordedWatermark
	// Files is the record beside the list of loaded files; nil when the
	// target has no list, and when the record is damaged.
	Files *FilesSource
	// List sums up the list of loaded files; only ReadLoaded fills it, where
	// Files is there.
	List *LoadedSummary
	// Damage says which record cannot be read and why; empty when all can.
	Damage string
	// Held is true when a transaction holds one of the records and has not
	// committed it. Nothing else is then filled.
	Held bool
}

// RecordedWatermark is a target's watermark with what wrote it.
type RecordedWatermark struct {
	source.Watermark
	RunID string
	// WrittenAt is by SQL Server's clock, in UTC.
	WrittenAt time.Time
}

// ReadLoaded reads what is recorded about how a target's rows were loaded,
// for status, which waits for no run: a record that another transaction holds
// is not waited for, and Held says so. Where reads take no locks
// (READ_COMMITTED_SNAPSHOT) it reads what that transaction found. It writes
// nothing.
// ReadAllLoadState reads every kind of load state a target has, as
// ReadLoadState reads its watermark: a record this engine cannot read is
// Damage, and nothing else is then filled. It writes nothing.
func ReadAllLoadState(ctx context.Context, r mssql.Executor, project, target string) (Loaded, error) {
	return readLoadState(ctx, r, loadStateOf(project, target))
}

func ReadLoaded(ctx context.Context, r mssql.Executor, project, target string) (Loaded, error) {
	read, err := readLoadState(ctx, r, loadStateOf(project, target, "NOWAIT"))
	var recorded *Target
	if err == nil {
		recorded, err = readTarget(ctx, r, project, target, " WITH (FORCESEEK, NOWAIT)")
	}
	if err == nil && read.Files != nil {
		read.List, err = summarizeLoadedFiles(ctx, r, project, target)
	}
	if mssql.LockTimedOut(err) {
		return Loaded{Held: true}, nil
	}
	if err != nil {
		return Loaded{}, err
	}
	if recorded != nil {
		read.Key = recorded.Key
	}
	return read, nil
}

func readLoadState(ctx context.Context, r mssql.Executor, from string) (Loaded, error) {
	rows, err := r.Query(ctx, "SELECT kind, format, document, run_id, written_at FROM "+from+" ORDER BY kind")
	if err != nil {
		return Loaded{}, err
	}
	var out Loaded
	var damaged []string
	for _, row := range rows {
		kind := mssql.String(row[0])
		if kind == kindLoadedFiles {
			read, unreadable := ReadFilesSource(mssql.Int(row[1]), mssql.String(row[2]))
			if unreadable != nil {
				damaged = append(damaged, "the record of its loaded files cannot be read: "+unreadable.Error())
				continue
			}
			out.Files = &read
			continue
		}
		if kind != kindWatermark {
			damaged = append(damaged, fmt.Sprintf("it has a record of the kind %q, which this engine does not know", kind))
			continue
		}
		read, unreadable := source.ReadWatermark(mssql.Int(row[1]), mssql.String(row[2]))
		if unreadable != nil {
			damaged = append(damaged, "its watermark cannot be read: "+unreadable.Error())
			continue
		}
		out.Watermark = &RecordedWatermark{Watermark: read, RunID: strings.TrimSpace(mssql.String(row[3])), WrittenAt: mssql.Time(row[4])}
	}
	if damaged != nil {
		return Loaded{Damage: strings.Join(damaged, "; ")}, nil
	}
	return out, nil
}

// ReplaceLoadState leaves a target with only the load state a successful
// pipeline run vouches for: the watermark, or none when it is nil, and the
// record beside the list of loaded files, or none when it is nil. Whatever
// else is recorded for the target goes, whatever its kind. It is run inside
// the control transaction, under the target's lock and after HoldVersion.
func ReplaceLoadState(ctx context.Context, r mssql.Executor, project, target, pipeline, runID string, w *source.Watermark, files *FilesSource) error {
	// A DELETE takes no FORCESEEK: the key's index is named, which is then
	// sought in.
	if _, err := r.Exec(ctx, fmt.Sprintf("DELETE s FROM _scoot.load_state AS s WITH (INDEX (pk_scoot_load_state)) WHERE s.project = %s AND s.target = %s",
		lit(project), lit(strings.ToLower(target)))); err != nil {
		return err
	}
	if w != nil {
		document, err := w.Document()
		if err != nil {
			return err
		}
		if err := writeLoadState(ctx, r, project, target, pipeline, runID, kindWatermark, source.WatermarkFormat, document); err != nil {
			return err
		}
	}
	if files != nil {
		return StartLoadedFiles(ctx, r, project, target, pipeline, runID, *files)
	}
	return nil
}

// StartLoadedFiles writes the record beside a target's list of loaded files,
// which has none: from then on the target has a list. It is run as
// RecordLoadedFiles is, and runID is empty as there.
func StartLoadedFiles(ctx context.Context, r mssql.Executor, project, target, pipeline, runID string, files FilesSource) error {
	document, err := files.Document()
	if err != nil {
		return err
	}
	return writeLoadState(ctx, r, project, target, pipeline, runID, kindLoadedFiles, FilesSourceFormat, document)
}

// ReplaceFilesSource writes the record beside a target's list of loaded files
// in place of the one that is there, and leaves the target's other load state
// alone. It is run as RecordLoadedFiles is.
func ReplaceFilesSource(ctx context.Context, r mssql.Executor, project, target, pipeline, runID string, files FilesSource) error {
	if _, err := r.Exec(ctx, fmt.Sprintf("DELETE s FROM _scoot.load_state AS s WITH (INDEX (pk_scoot_load_state)) WHERE s.project = %s AND s.target = %s AND s.kind = %s",
		lit(project), lit(strings.ToLower(target)), lit(kindLoadedFiles))); err != nil {
		return err
	}
	return StartLoadedFiles(ctx, r, project, target, pipeline, runID, files)
}

func writeLoadState(ctx context.Context, r mssql.Executor, project, target, pipeline, runID, kind string, format int, document string) error {
	_, err := r.Exec(ctx, fmt.Sprintf(`INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at)
VALUES (%s, %s, %s, %d, %s, %s, %s, SYSUTCDATETIME())`,
		lit(project), lit(strings.ToLower(target)), lit(kind), format, lit(document), lit(pipeline), nullable(runID)))
	return err
}

// loadStateOf is the FROM and WHERE of a target's load state, always found
// through the key, for the reason definitionHistoryOf gives. More hints go
// with that one.
func loadStateOf(project, target string, hints ...string) string {
	return fmt.Sprintf("_scoot.load_state WITH (%s) WHERE project = %s AND target = %s",
		strings.Join(append([]string{"FORCESEEK"}, hints...), ", "), lit(project), lit(strings.ToLower(target)))
}
