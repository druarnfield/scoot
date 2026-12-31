package testdb

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// savedRecords is what each released engine left in a database, made by that
// release and never edited: a directory for each release, with the project it
// ran in project/ and, in records.sql, the T-SQL script of the database it
// left. A project with a file source holds the data files that source had in
// project/files/. SHA256SUMS holds the checksum of each file.
//
//go:embed testdata/records
var savedRecords embed.FS

const (
	recordsDir = "testdata/records"
	// recordsScript is a release's script, in the release's directory.
	recordsScript = "records.sql"
	// databasePlaceholder stands for the database's name in a script.
	databasePlaceholder = "$(database)"
	// filesPlaceholder stands in a script for the root of the project's
	// file source, as the record beside a list of loaded files holds it.
	filesPlaceholder = "$(files)"
	// savedFiles is the directory of a saved project that holds the data
	// files of its file source, as they were when the release stopped.
	savedFiles = "files"
	// batchEnd ends each batch of a script, on a line of its own, as sqlcmd
	// has it.
	batchEnd = "\nGO\n"

	// EnvRecordsDatabase is the variable a saved project reads its
	// database's name from.
	EnvRecordsDatabase = "SCOOT_TEST_RECORDS_DATABASE"
	// EnvRecordsFiles is the variable a saved project's file source reads
	// its root from.
	EnvRecordsFiles = "SCOOT_TEST_RECORDS_FILES"
)

// savedFilesModified is the modified time every data file of a saved project
// had when the release read it, which its list of loaded files holds. A
// restored file has it again, so that it is the file the release loaded and
// not one touched since.
var savedFilesModified = time.Date(2026, 12, 1, 5, 12, 40, 123456700, time.UTC)

// SavedReleases is every release whose records are saved, by its version.
func SavedReleases() []string {
	scripts, _ := fs.Glob(savedRecords, path.Join(recordsDir, "*", recordsScript))
	var releases []string
	for _, script := range scripts {
		releases = append(releases, path.Base(path.Dir(script)))
	}
	return releases
}

// SavedRecords is a database of the test's own that holds what a released
// engine left: its state schema with every row, its targets and its sources.
type SavedRecords struct {
	*OwnDatabase
	// Release is the version of the engine that made the records.
	Release string
	// ProjectDir is the test's own copy of the project that engine ran.
	ProjectDir string
	// FilesDir is the root of the project's file source: the test's own copy
	// of the data files that engine left there, each with the modified time
	// it had. It is empty for a release whose project has no file source.
	FilesDir string
}

// RestoreRecords puts the saved records of a release into a database of the
// test's own, which is dropped when the test ends. The state schema is at the
// version the release left it at: no migration has run. The record beside a
// list of loaded files names FilesDir as its root, as if the source had never
// moved.
//
// The scenario that made them is saveScenario (records_save_test.go).
func RestoreRecords(t *testing.T, release string) *SavedRecords {
	t.Helper()
	dir := path.Join(recordsDir, release)
	script, err := savedRecords.ReadFile(path.Join(dir, recordsScript))
	if err != nil {
		t.Fatalf("there are no saved records of the release %s: %v", release, err)
	}
	r := &SavedRecords{OwnDatabase: NewDatabase(t), Release: release, ProjectDir: t.TempDir()}
	project, err := fs.Sub(savedRecords, path.Join(dir, "project"))
	if err == nil {
		err = copyTree(project, r.ProjectDir)
	}
	if err != nil {
		t.Fatalf("copy the project of the release %s: %v", release, err)
	}
	if files := filepath.Join(r.ProjectDir, savedFiles); isDir(files) {
		r.FilesDir = files
		if err := asSaved(files); err != nil {
			t.Fatalf("the data files of the release %s: %v", release, err)
		}
	}
	r.restore(string(script), r.FilesDir)
	return r
}

// Env is the variables the saved project's files refer to.
func (r *SavedRecords) Env() map[string]string { return recordsEnv(r.Database(), r.FilesDir) }

// recordsEnv is those variables for a database and the root of the project's
// file source, which is empty where it has none.
func recordsEnv(database, files string) map[string]string {
	vars := serverEnv()
	vars[EnvRecordsDatabase] = database
	if files != "" {
		vars[EnvRecordsFiles] = files
	}
	return vars
}

func isDir(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

// asSaved gives every file under a directory the modified time the saved
// data files had.
func asSaved(dir string) error {
	return filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		return os.Chtimes(name, savedFilesModified, savedFilesModified)
	})
}

// inDocument is a path as a JSON document in an N'...' literal holds it.
func inDocument(dir string) string {
	var text strings.Builder
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(dir)
	return strings.ReplaceAll(strings.Trim(text.String(), "\"\n"), "'", "''")
}

// restore runs a saved script in the database. files is the root of the
// project's file source, which the script's records then name.
func (d *OwnDatabase) restore(script, files string) {
	d.t.Helper()
	script = strings.ReplaceAll(script, databasePlaceholder, d.name)
	script = strings.ReplaceAll(script, filesPlaceholder, inDocument(files))
	for _, batch := range strings.Split(script, batchEnd) {
		if strings.TrimSpace(batch) == "" {
			continue
		}
		if _, err := d.Exec(context.Background(), batch); err != nil {
			d.t.Fatalf("restore the saved records: %v\n%s", err, batch)
		}
	}
}

// copyTree writes every file of a file system under a directory.
func copyTree(from fs.FS, to string) error {
	return fs.WalkDir(from, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		into := filepath.Join(to, filepath.FromSlash(name))
		if entry.IsDir() {
			return os.MkdirAll(into, 0o755)
		}
		text, err := fs.ReadFile(from, name)
		if err != nil {
			return err
		}
		return os.WriteFile(into, text, 0o600)
	})
}
