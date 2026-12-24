package testdb

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// savedRecords is what each released engine left in a database, made by that
// release and never edited: a directory for each release, with the project it
// ran in project/ and, in records.sql, the T-SQL script of the database it
// left. SHA256SUMS holds the checksum of each file.
//
//go:embed testdata/records
var savedRecords embed.FS

const (
	recordsDir = "testdata/records"
	// recordsScript is a release's script, in the release's directory.
	recordsScript = "records.sql"
	// databasePlaceholder stands for the database's name in a script.
	databasePlaceholder = "$(database)"
	// batchEnd ends each batch of a script, on a line of its own, as sqlcmd
	// has it.
	batchEnd = "\nGO\n"

	// EnvRecordsDatabase is the variable a saved project reads its
	// database's name from.
	EnvRecordsDatabase = "SCOOT_TEST_RECORDS_DATABASE"
)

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
}

// RestoreRecords puts the saved records of a release into a database of the
// test's own, which is dropped when the test ends. The state schema is at the
// version the release left it at: no migration has run.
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
	r.restore(string(script))
	project, err := fs.Sub(savedRecords, path.Join(dir, "project"))
	if err == nil {
		err = copyTree(project, r.ProjectDir)
	}
	if err != nil {
		t.Fatalf("copy the project of the release %s: %v", release, err)
	}
	return r
}

// Env is the variables the saved project's files refer to.
func (r *SavedRecords) Env() map[string]string { return recordsEnv(r.Database()) }

func recordsEnv(database string) map[string]string {
	vars := serverEnv()
	vars[EnvRecordsDatabase] = database
	return vars
}

// restore runs a saved script in the database.
func (d *OwnDatabase) restore(script string) {
	d.t.Helper()
	script = strings.ReplaceAll(script, databasePlaceholder, d.name)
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
