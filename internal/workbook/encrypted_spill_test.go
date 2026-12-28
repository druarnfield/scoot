package workbook_test

// The rows of an encrypted workbook and the disk (ADR 0027; the fix pass of
// file sources spec #394). The decrypted workbook is never written, but its
// rows go into DuckDB's extract table, and DuckDB writes a table that passes
// its memory limit to its temp directory. The workbook is generated here.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/fileread"
	"github.com/druarnfield/scoot/internal/workbook"
	"github.com/druarnfield/scoot/internal/workbook/workbooktest"
)

func TestTheRowsOfAnEncryptedWorkbookNeverReachTheTempDirectory(t *testing.T) {
	const rows, password = 400_000, "Mill-Lane-204" // made up
	b := workbooktest.New()
	sheet := b.Sheet("Payroll").Row(1, "Emp No", "Note")
	for i := range rows {
		// No two notes are alike, so the table does not shrink to nothing.
		sheet.Row(i+2, fmt.Sprintf("E-%06d", i), fmt.Sprintf("SALARY-IN-CONFIDENCE %d %x %x", i, uint64(i)*0x9E3779B97F4A7C15, uint64(i+7)*0xC2B2AE3D27D4EB4F))
	}
	folder, work := t.TempDir(), t.TempDir()
	// DuckDB's own choice of a temp directory is .tmp in the working folder.
	t.Chdir(work)
	path := filepath.Join(folder, "payroll.xlsx")
	encrypted := workbook.EncryptForTest(b.Bytes(), password)
	if err := os.WriteFile(path, encrypted, 0o600); err != nil {
		t.Fatal(err)
	}
	read := fileread.Read{
		Format: "excel", Files: []fileread.DataFile{{Name: "payroll.xlsx", Path: path, Size: int64(len(encrypted))}},
		Excel:   fileread.ExcelKeys{Password: password, EveryRowHas: []string{"emp_no"}},
		Columns: []fileread.Column{{Name: "emp_no", Type: "nvarchar(10)", Nullable: true}, {Name: "note", Type: "nvarchar(120)", Nullable: true}},
	}
	// held are the files under a folder that hold the text of a cell, and
	// how many bytes the folder's files have in all.
	held := func(folder string) (names []string, written int) {
		_ = filepath.WalkDir(folder, func(at string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || at == path {
				return nil
			}
			content, err := os.ReadFile(at)
			if err != nil {
				t.Fatal(err)
			}
			written += len(content)
			if bytes.Contains(content, []byte("SALARY-IN-CONFIDENCE")) {
				names = append(names, filepath.Base(at))
			}
			return nil
		})
		return names, written
	}

	// A DuckDB that may spill does, in the clear: this is what a pipeline
	// with no password runs on, and what shows that the test can see a
	// spill at all.
	spill := filepath.Join(t.TempDir(), "spill")
	spilling, err := duck.Open(context.Background(), duck.Options{TempDir: spill, MemoryLimit: "16MiB"})
	if err != nil {
		t.Fatal(err)
	}
	defer spilling.Close()
	if n, err := read.Into(context.Background(), spilling, "payroll"); err != nil || n != rows {
		t.Fatalf("with a temp directory: %d rows, %v; want %d", n, err, rows)
	}
	if names, _ := held(spill); len(names) == 0 {
		t.Fatal("the rows fitted in 16MiB with nothing spilled, so the test shows nothing: make the workbook larger")
	}

	// The DuckDB of a pipeline that declares excel.password has no temp
	// directory: the read fails for want of memory, and nothing is written.
	db, err := duck.Open(context.Background(), duck.Options{NoTempDir: true, TempDir: filepath.Join(work, "never"), MemoryLimit: "16MiB"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := read.Into(context.Background(), db, "payroll"); !duck.OutOfMemory(err) {
		t.Errorf("with no temp directory the read gave %v, want DuckDB's out-of-memory error: 16MiB does not hold these rows", err)
	}
	for _, folder := range []string{work, folder} {
		if names, written := held(folder); len(names) > 0 || written > 0 {
			t.Errorf("%d bytes were written under %s while the workbook was read, and these files hold the text of its cells: %v", written, folder, names)
		}
	}
	// With room for them the same DuckDB holds the rows, and still writes
	// nothing.
	if err := db.SetMemoryLimit(context.Background(), "2GiB"); err != nil {
		t.Fatal(err)
	}
	if n, err := read.Into(context.Background(), db, "payroll"); err != nil || n != rows {
		t.Errorf("with room in memory: %d rows, %v; want %d", n, err, rows)
	}
	if names, written := held(work); len(names) > 0 || written > 0 {
		t.Errorf("%d bytes were written under %s by a read that fitted in memory: %v", written, work, names)
	}
}
