package local_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A clustered index put on the target by hand as a constraint's is dropped by
// dropping the constraint, which is the statement the message gives. Run as
// printed, it lets the next run load, and that run builds the declared index
// (#498).
func TestACollationChangedInAConstraintsIndexIsPutRightAsTheMessagePrints(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'south', 20)")
	dir := projectOf(t, f, matchingPipeline(f, matching["merge"].declared+"clustered_index: [region]\n"))
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	dst := f.Table("dst")
	f.Exec("DROP INDEX scoot_clustered ON " + dst)
	f.Exec("ALTER TABLE " + dst + " ALTER COLUMN region nvarchar(8) COLLATE Latin1_General_BIN2 NULL")
	f.Exec("ALTER TABLE " + dst + " ADD CONSTRAINT by_hand UNIQUE CLUSTERED (region)")
	restate(f, "(1, N'north', 11), (3, N'west', 30)")

	statements := wayOut(t, stopped(t, f, dir, engine.BlockCollationChanged))
	if len(statements) != 2 || !strings.Contains(statements[0], "DROP CONSTRAINT [by_hand]") {
		t.Fatalf("the message gives %q, want the constraint dropped and the column altered", statements)
	}
	for _, statement := range statements {
		f.Exec(statement)
	}
	again, _, err := runIn(t, f, dir)
	succeeded(t, again, err)
	if got, want := held(f, "dst"), []string{"1 north 11", "2 south 20", "3 west 30"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the way out the target holds %q, want %q", got, want)
	}
}
