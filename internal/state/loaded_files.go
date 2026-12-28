package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
)

// The list of loaded files (file sources spec #394, sections 14 and 23; ADR
// 0021): a row of _scoot.loaded_files for each data file a target's rows came
// from, and beside it a load state document of the kind loaded_files, whose
// presence tells a list with no file from a list that is missing. Both are
// written only in the control transaction, in the commit that changes the
// target. The list is never pruned: pruning deletes rows of the run record
// alone (prune.go).

const kindLoadedFiles = "loaded_files"

// FilesSourceFormat is the format a FilesSource is written in.
const FilesSourceFormat = 1

// FilesSource is the load state document beside a target's list of loaded
// files: where the files were, and how they were read.
type FilesSource struct {
	// Kind is the source's kind, and Host and Root its address down to the
	// root. A local source has no host.
	Kind, Host, Root string
	// Reading is the hash of how the files are read: 64 hexadecimal
	// characters in lower case.
	Reading string
}

// filesSourceDocument1 is format 1. Every key is always there.
type filesSourceDocument1 struct {
	Kind    *string `json:"kind"`
	Host    *string `json:"host"`
	Root    *string `json:"root"`
	Reading *string `json:"reading"`
}

// Document is the record as format 1 writes it.
func (f FilesSource) Document() (string, error) {
	document, err := json.Marshal(filesSourceDocument1{Kind: &f.Kind, Host: &f.Host, Root: &f.Root, Reading: &f.Reading})
	return string(document), err
}

// ReadFilesSource reads the document of a load state record of the kind
// loaded_files. The error says why it cannot be read, as the rest of a
// sentence about the record.
func ReadFilesSource(format int64, document string) (FilesSource, error) {
	if format != 1 {
		return FilesSource{}, fmt.Errorf("it is in format %d, which this engine does not know", format)
	}
	notJSON := func(err error) (FilesSource, error) {
		return FilesSource{}, fmt.Errorf("its document is not the JSON of format 1: %w", err)
	}
	var doc filesSourceDocument1
	decoder := json.NewDecoder(strings.NewReader(document))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return notJSON(err)
	}
	if _, more := decoder.Token(); !errors.Is(more, io.EOF) {
		return notJSON(errors.New("something follows the document"))
	}
	for _, required := range []struct {
		key   string
		there bool
	}{{"kind", doc.Kind != nil}, {"host", doc.Host != nil}, {"root", doc.Root != nil}, {"reading", doc.Reading != nil}} {
		if !required.there {
			return FilesSource{}, fmt.Errorf("its document has no %s", required.key)
		}
	}
	return FilesSource{Kind: *doc.Kind, Host: *doc.Host, Root: *doc.Root, Reading: *doc.Reading}, nil
}

// MaxFileName is the longest name of a data file the list holds, in UTF-16
// code units: the width of its column. A plan blocks a pipeline over a longer
// one before anything is read (plan.MaxFileName, which a test holds to this).
const MaxFileName = 450

// LoadedFile is one row of a target's list of loaded files.
type LoadedFile struct {
	// Name is the file's name under its source's root. It is compared
	// exactly, case included.
	Name string
	// Size, Modified and ETag are the listing when the file was read. The
	// time is in UTC and kept to 100 nanoseconds; ETag is S3's, and empty
	// on any other kind.
	Size     int64
	Modified time.Time
	ETag     string
	// SHA256 is that of the file's bytes: 64 hexadecimal characters in
	// lower case.
	SHA256 string
	// Rows are the rows the file gave the extract.
	Rows int64
	// LoadedAt is when it was loaded, by SQL Server's clock in UTC, and
	// RunID and Pipeline say by which pipeline run; RunID is empty for an
	// accepted file. They are not written from here: a row is written as
	// loaded now, by the run that writes it.
	LoadedAt time.Time
	RunID    string
	Pipeline string
	// Accepted says an operator recorded the file without scoot loading
	// it, and AcceptedBy who. AcceptedBy is not written from here: it is
	// whoever is connected.
	Accepted   bool
	AcceptedBy string
}

// ReadLoadedFiles reads a target's list of loaded files, in the order of
// their names. It writes nothing.
func ReadLoadedFiles(ctx context.Context, r mssql.Executor, project, target string) ([]LoadedFile, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT file_name, size_bytes, modified_at, etag, sha256, rows_loaded, loaded_at, run_id, pipeline, accepted, accepted_by
FROM _scoot.loaded_files WITH (FORCESEEK) WHERE project = %s AND target = %s ORDER BY file_name`, lit(project), lit(strings.ToLower(target))))
	if err != nil {
		return nil, err
	}
	out := make([]LoadedFile, len(rows))
	for i, row := range rows {
		out[i] = LoadedFile{
			Name: mssql.String(row[0]), Size: mssql.Int(row[1]), Modified: mssql.Time(row[2]), ETag: mssql.String(row[3]),
			SHA256: strings.TrimSpace(mssql.String(row[4])), Rows: mssql.Int(row[5]), LoadedAt: mssql.Time(row[6]),
			RunID: strings.TrimSpace(mssql.String(row[7])), Pipeline: mssql.String(row[8]), Accepted: mssql.Bool(row[9]), AcceptedBy: mssql.String(row[10]),
		}
	}
	return out, nil
}

// LoadedSummary is how many rows a target's list of loaded files has, how
// many of them are accepted, and of the others the one loaded last.
type LoadedSummary struct {
	Files, Accepted int64
	// Newest is nil when every file listed is accepted, or none is listed.
	// Its RunID is empty where the list names no run.
	Newest *LoadedFile
}

// summarizeLoadedFiles sums up a target's list for ReadLoaded, in one
// statement so that its counts and its newest file are of one moment. It
// waits for no run.
func summarizeLoadedFiles(ctx context.Context, r mssql.Executor, project, target string) (*LoadedSummary, error) {
	rows, err := r.Query(ctx, fmt.Sprintf(`SELECT TOP (1) COUNT_BIG(*) OVER (), SUM(CONVERT(bigint, accepted)) OVER (), accepted, file_name, loaded_at, run_id
FROM _scoot.loaded_files WITH (FORCESEEK, NOWAIT) WHERE project = %s AND target = %s
ORDER BY accepted, loaded_at DESC, file_name DESC`, lit(project), lit(strings.ToLower(target))))
	if err != nil || len(rows) == 0 {
		return &LoadedSummary{}, err
	}
	row := rows[0]
	s := &LoadedSummary{Files: mssql.Int(row[0]), Accepted: mssql.Int(row[1])}
	if !mssql.Bool(row[2]) {
		s.Newest = &LoadedFile{Name: mssql.String(row[3]), LoadedAt: mssql.Time(row[4]), RunID: strings.TrimSpace(mssql.String(row[5]))}
	}
	return s, nil
}

// FilesLoaded is what a successful pipeline run changes in a target's list
// of loaded files, or an operator who forgets or accepts files.
type FilesLoaded struct {
	// Replace says the list becomes Read alone: every other row goes. Without
	// it the rows of Read are added, each in place of a row of its name.
	Replace bool
	// Read are the data files the run read.
	Read []LoadedFile
	// Gone are the names of rows that go, and are not in Read.
	Gone []string
	// Listed are loaded files the run did not read, whose listing has moved
	// and whose bytes have not: only their size, modified time and ETag are
	// written.
	Listed []LoadedFile
}

// loadedFilesBatch is how many rows one INSERT of the list holds: a table
// value constructor takes 1,000.
const loadedFilesBatch = 500

// RecordLoadedFiles changes a target's list of loaded files. It is run inside
// the control transaction, under the target's lock and after HoldVersion.
// runID is empty when an operator changes the list and no run does.
func RecordLoadedFiles(ctx context.Context, r mssql.Executor, project, target, pipeline, runID string, f FilesLoaded) error {
	where := fmt.Sprintf("project = %s AND target = %s", lit(project), lit(strings.ToLower(target)))
	// SQL Server compares two strings as if the shorter ended in spaces,
	// under a binary collation too, so the length is compared as well.
	named := func(name string) string {
		return fmt.Sprintf("%s AND file_name = %s AND DATALENGTH(file_name) = DATALENGTH(%s)", where, lit(name), lit(name))
	}
	// A DELETE takes no FORCESEEK: the key's index is named, which is then
	// sought in.
	const remove = "DELETE f FROM _scoot.loaded_files AS f WITH (INDEX (pk_scoot_loaded_files)) WHERE "
	if f.Replace {
		if _, err := r.Exec(ctx, remove+where); err != nil {
			return err
		}
	}
	for _, name := range f.Gone {
		if _, err := r.Exec(ctx, remove+named(name)); err != nil {
			return err
		}
	}
	for _, file := range f.Listed {
		if _, err := r.Exec(ctx, fmt.Sprintf("UPDATE f SET size_bytes = %d, modified_at = %s, etag = %s FROM _scoot.loaded_files AS f WITH (INDEX (pk_scoot_loaded_files)) WHERE %s",
			file.Size, moment(file.Modified), nullable(file.ETag), named(file.Name))); err != nil {
			return err
		}
	}
	for start := 0; start < len(f.Read); start += loadedFilesBatch {
		batch := f.Read[start:min(start+loadedFilesBatch, len(f.Read))]
		values := make([]string, len(batch))
		for i, file := range batch {
			if !f.Replace {
				// A file read again under its name: the row is the new read's.
				if _, err := r.Exec(ctx, remove+named(file.Name)); err != nil {
					return err
				}
			}
			acceptedBy := "NULL"
			if file.Accepted {
				acceptedBy = invokedBy
			}
			values[i] = fmt.Sprintf("(%s, %s, %s, %d, %s, %s, %s, %d, SYSUTCDATETIME(), %s, %s, %s, %s)",
				lit(project), lit(strings.ToLower(target)), lit(file.Name), file.Size, moment(file.Modified), nullable(file.ETag),
				lit(file.SHA256), file.Rows, nullable(runID), lit(pipeline), bit(file.Accepted), acceptedBy)
		}
		if _, err := r.Exec(ctx, `INSERT INTO _scoot.loaded_files (project, target, file_name, size_bytes, modified_at, etag, sha256, rows_loaded, loaded_at, run_id, pipeline, accepted, accepted_by)
VALUES `+strings.Join(values, ",\n")); err != nil {
			return err
		}
	}
	return nil
}

// moment writes a listing's modified time, as ListingTime gives it.
func moment(t time.Time) string {
	return "CONVERT(datetime2(7), '" + source.ListingTime(t).Format("2006-01-02T15:04:05.0000000") + "', 126)"
}
