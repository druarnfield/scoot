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
	t.Skip("the owner has not said what a run does here: fail without spilling, encrypt what is spilled, or say so in the guides (reports/fixdata-ready.md, call 3). Without this line the test fails: DuckDB's temp files hold the cells' text")
	const rows, password = 400_000, "Mill-Lane-204" // made up
	b := workbooktest.New()
	sheet := b.Sheet("Payroll").Row(1, "Emp No", "Note")
	for i := range rows {
		// No two notes are alike, so the table does not shrink to nothing.
		sheet.Row(i+2, fmt.Sprintf("E-%06d", i), fmt.Sprintf("SALARY-IN-CONFIDENCE %d %x %x", i, uint64(i)*0x9E3779B97F4A7C15, uint64(i+7)*0xC2B2AE3D27D4EB4F))
	}
	folder, spill := t.TempDir(), filepath.Join(t.TempDir(), "spill")
	path := filepath.Join(folder, "payroll.xlsx")
	encrypted := workbook.EncryptForTest(b.Bytes(), password)
	if err := os.WriteFile(path, encrypted, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := duck.Open(context.Background(), duck.Options{TempDir: spill, MemoryLimit: "16MiB"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	read := fileread.Read{
		Format: "excel", Files: []fileread.DataFile{{Name: "payroll.xlsx", Path: path, Size: int64(len(encrypted))}},
		Excel:   fileread.ExcelKeys{Password: password, EveryRowHas: []string{"emp_no"}},
		Columns: []fileread.Column{{Name: "emp_no", Type: "nvarchar(10)", Nullable: true}, {Name: "note", Type: "nvarchar(120)", Nullable: true}},
	}
	n, err := read.Into(context.Background(), db, "payroll")
	if err != nil {
		// A read that fails for want of memory wrote nothing: that is one
		// of the answers.
		t.Logf("the read failed: %v", err)
	} else if n != rows {
		t.Fatalf("%d rows were read, want %d", n, rows)
	}
	written := 0
	_ = filepath.WalkDir(spill, func(at string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		held, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		written += len(held)
		if bytes.Contains(held, []byte("SALARY-IN-CONFIDENCE")) {
			t.Errorf("%s, which DuckDB wrote while the workbook was read, holds the text of its cells unencrypted", filepath.Base(at))
		}
		return nil
	})
	t.Logf("DuckDB wrote %d bytes to its temp directory", written)
}
