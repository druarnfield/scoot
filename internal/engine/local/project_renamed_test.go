package local_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A project given another name starts with no records (docs/reference/
// project-file.md, "The project's name"): a target it created under the old
// name is not known to it as scoot's own, so plan and run stop with
// target_not_managed and the target stays as it was.
func TestARenamedProjectDoesNotTouchTheTargetItsOldNameCreated(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'south', 20)")
	dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	objectID := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')"))

	file := filepath.Join(dir, "scoot_project.yaml")
	written, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	renamed := strings.Replace(string(written), "name: "+f.Project+"\n", "name: "+f.Project+"_renamed\n", 1)
	if renamed == string(written) {
		t.Fatalf("the project file has no name to change:\n%s", written)
	}
	if err := os.WriteFile(file, []byte(renamed), 0o600); err != nil {
		t.Fatal(err)
	}
	restate(f, "(3, N'west', 30)")

	stopped(t, f, dir, engine.BlockTargetNotManaged)
	if got, want := held(f, "dst"), []string{"1 north 10", "2 south 20"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the target holds %q, want it as it was, %q", got, want)
	}
	if now := mssql.Int(one(t, f, "SELECT OBJECT_ID(N'"+f.Table("dst")+"')")); now != objectID {
		t.Errorf("the target is another table than before: object %d, was %d", now, objectID)
	}
}
