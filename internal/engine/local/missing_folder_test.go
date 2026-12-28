package local_test

// A folder the file pattern names that is not there (file sources spec #394,
// section 5; the fix pass), tested at the engine interface. Every file is
// generated here, under made-up names.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAFolderThatIsNotThereFailsTheRunWhateverNoFilesSays(t *testing.T) {
	t.Parallel()
	for name, declared := range map[string]string{"no_files left out": "", "no_files: ok": "\nno_files: ok"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			s := newDrop(t, f, "inbox/orders-*.csv", "append"+declared)
			// The folder is mistyped: the files are in "in".
			s.put(t, "in/orders-1.csv", mondayOrders)

			entry := s.ordersPlan(t)
			if entry.Block == nil || entry.Block.Code != engine.BlockSourceMetadataFailed ||
				!strings.Contains(entry.Block.Message, "the folder inbox does not exist under the root "+s.root) {
				t.Errorf("the plan: outcome %s, block %+v; want it blocked as source_metadata_failed, naming the folder inbox and the root", entry.Outcome, entry.Block)
			}
			message := fileRunFailed(t, first(s.run(t)), engine.BlockSourceMetadataFailed)
			if !strings.Contains(message, "the folder inbox does not exist under the root "+s.root) {
				t.Errorf("the run failed with %q, want it to name the folder inbox and the root", message)
			}
		})
	}
}

// A folder that is there and holds no matching file is still what no_files
// speaks of.
func TestAFolderThatHoldsNoMatchingFileIsStillWhatNoFilesSays(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "append\nno_files: ok")
	s.put(t, "in/returns-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
}
