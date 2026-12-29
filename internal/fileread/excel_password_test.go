package fileread_test

// An encrypted workbook in a read (file sources spec #394, section 11; ADR
// 0027): it opens with the password the pipeline declares, and each way it
// does not open has its own sentence, with no password in it.

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/fileread"
)

const payrollPassword = "Harbour-Lane-26" // made up, as the generator's is

func payrollRead(t *testing.T, workbook, password string) fileread.Read {
	t.Helper()
	path := filepath.Join(messyDir, workbook)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fileread.Read{
		Format: "excel", Files: []fileread.DataFile{{Name: workbook, Path: path, Size: info.Size()}},
		Excel:   fileread.ExcelKeys{Password: password, EveryRowHas: []string{"emp_no"}, DropRows: []string{"Total"}},
		Columns: []fileread.Column{col("emp_no", "nvarchar(10)", none), col("net", "float", none)},
	}
}

func TestAnEncryptedWorkbookThatDoesNotOpenSaysWhichWayAndNeverThePassword(t *testing.T) {
	db := duckDB(t)
	const wrong = "Quay-Street-19" // made up
	for i, workbook := range []string{"payroll-2026-10-protected.xlsx", "payroll-2026-10-protected-agile.xlsx"} {
		for _, c := range []struct{ name, password, want string }{
			{"no password declared", "",
				"the data file " + workbook + ` could not be read: the workbook "` + workbook + `": the workbook is encrypted, and no password is declared for it: excel.password declares one, as {env: NAME}`},
			{"the declared password does not open it", wrong,
				"the data file " + workbook + ` could not be read: the workbook "` + workbook + `": the workbook is encrypted, and the declared password does not open it: the value of excel.password's variable is used as it is, and a line break or a space at its end is part of it`},
		} {
			_, err := payrollRead(t, workbook, c.password).Into(context.Background(), db, "refused")
			if err == nil || !strings.HasSuffix(err.Error(), c.want) {
				t.Errorf("%s, %s: failed with\n  %v\nwant\n  %s", workbook, c.name, err, c.want)
			}
			if err != nil && (strings.Contains(err.Error(), wrong) || strings.Contains(err.Error(), payrollPassword)) {
				t.Errorf("%s, %s: the failure holds a password: %v", workbook, c.name, err)
			}
		}
		rows, err := payrollRead(t, workbook, payrollPassword).Into(context.Background(), db, "payroll_"+strconv.Itoa(i))
		if err != nil || rows != 5 {
			t.Errorf("%s with its password: %d rows, %v", workbook, rows, err)
		}
	}
}

// The decrypted workbook is held in memory: a read leaves no file behind
// it, in the workbook's folder or in the temp folder.
func TestAnEncryptedWorkbookIsNeverWrittenToDiskDecrypted(t *testing.T) {
	db := duckDB(t)
	folder, temp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	const workbook = "payroll-2026-10-protected-agile.xlsx"
	data, err := os.ReadFile(filepath.Join(messyDir, workbook))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, workbook)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	r := payrollRead(t, workbook, payrollPassword)
	r.Files[0].Path = path
	if rows, err := r.Into(context.Background(), db, "payroll_in_memory"); err != nil || rows != 5 {
		t.Fatalf("%d rows, %v", rows, err)
	}
	for _, dir := range []string{folder, temp} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.Name() != workbook {
				t.Errorf("the read left %s in %s", e.Name(), dir)
			}
		}
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(data) {
		t.Errorf("the workbook's file was changed (%v)", err)
	}
}
