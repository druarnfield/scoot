package local_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A clustered constraint put by hand on the target of a pipeline that
// declares no clustered index is not made again by any run: the message says
// that the table stays a heap, and after its statements the next run leaves
// it one.
func TestACollationChangedInAnIndexThePipelineDoesNotDeclareLeavesAHeap(t *testing.T) {
	t.Parallel()
	for name, c := range matching {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			sales(f, "(1, N'north', 10), (2, N'south', 20)")
			dir := projectOf(t, f, matchingPipeline(f, c.declared))
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			dst := f.Table("dst")
			f.Exec("ALTER TABLE " + dst + " ALTER COLUMN region nvarchar(8) COLLATE Latin1_General_BIN2 NULL")
			f.Exec("ALTER TABLE " + dst + " ADD CONSTRAINT by_hand UNIQUE CLUSTERED (region)")

			message := stopped(t, f, dir, engine.BlockCollationChanged)
			if !strings.HasSuffix(message, "; the next run leaves the table a heap, because the pipeline declares no clustered index") {
				t.Errorf("the message does not end by saying that the table stays a heap: %s", message)
			}
			for _, statement := range wayOut(t, message) {
				f.Exec(statement)
			}
			again, _, err := runIn(t, f, dir)
			succeeded(t, again, err)
			if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM sys.indexes WHERE type = 0 AND object_id = OBJECT_ID(N'"+dst+"')")); n != 1 {
				t.Error("the target is no heap after the next run")
			}
		})
	}
}
