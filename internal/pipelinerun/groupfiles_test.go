package pipelinerun

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

// Which grouping columns decide the files a group replace reads (file sources
// spec #394, section 6): the name parts of the file pattern and the file's
// name, and no other.
func TestOnlyWhatTheFilesNameGivesGroupsFiles(t *testing.T) {
	const pipeline = `source: share
files: '{region}/sales-{month}.csv'
format: %s
target: stg.sales
strategy: group_replace
group_by: [%s]
excel:
  sheets: Week {week}
  every_row_has: [order_no]
columns:
  order_no: nvarchar(20)
  week: int
  month: {type: date, format: yyyy-MM}
  source_file: {from: file_name}
  source_sheet: {from: sheet_name}
  source_row: {from: row_number}
`
	for _, tc := range []struct{ groupBy, want string }{
		{"order_no", "[]"},
		{"source_sheet", "[]"},
		{"source_row", "[]"},
		// A name part of the sheet pattern is a row's, not a file's: every
		// file may hold every week.
		{"week", "[]"},
		{"Month", "[{1 date false}]"},
		{"source_file", "[{-1 nvarchar(450) true}]"},
		{"order_no, source_sheet, week, month, REGION", "[{1 date false} {0 nvarchar(450) true}]"},
	} {
		dir := t.TempDir()
		for name, content := range map[string]string{
			"scoot_project.yaml":   "name: shop\nengine_version: '>=0.0.0'\n",
			"sources/share.yaml":   "type: local\nroot: /mnt/sales\n",
			"pipelines/sales.yaml": fmt.Sprintf(pipeline, "excel", tc.groupBy),
		} {
			path := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		// What validate says of the project does not matter here: a sheet's
		// name is refused outside format: excel, and that is not yet built.
		loaded, err := project.Load(dir)
		if err != nil || loaded.Project == nil || len(loaded.Project.Pipelines) != 1 {
			t.Fatalf("the project gave no pipeline: %v", err)
		}
		if got := fmt.Sprint(groupedByName(loaded.Project.Pipelines[0])); got != tc.want {
			t.Errorf("group_by: [%s] groups files by %s, want %s", tc.groupBy, got, tc.want)
		}
	}
}
