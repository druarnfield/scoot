package local_test

// A matching file whose name the list of loaded files cannot hold (the
// owner's ruling on the calls of file sources spec #394, entry 17; the fix
// pass), tested at the engine interface. Every file is generated here, under
// made-up names.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAFileWhoseNameTheListCannotHoldFailsTheRunBeforeAnythingIsReadUntilItIsLeftOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file's name ends in no space and holds no byte that is not a character here")
	}
	t.Parallel()
	// Five folders of 90 characters make a name of over 450.
	deep := "in/" + strings.Repeat(strings.Repeat("d", 90)+"/", 5) + "orders-9.csv"
	for name, file := range map[string]string{"too long": deep, "ends in a space": "in/orders-9.csv ", "not valid UTF-8": "in/orders-9\xe4.csv"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			pattern := "in/**/orders-*"
			s := newDrop(t, f, pattern, "append")
			s.put(t, "in/orders-1.csv", mondayOrders)
			loaded(t, first(s.run(t)))

			s.put(t, "in/orders-2.csv", tuesdayOrders)
			path := filepath.Join(s.root, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(wednesdayOrders), 0o600); err != nil {
				t.Fatal(err)
			}
			entry := s.ordersPlan(t)
			if entry.Block == nil || entry.Block.Code != engine.BlockInvalidFileName {
				t.Fatalf("the plan: outcome %s, block %+v; want invalid_file_name", entry.Outcome, entry.Block)
			}
			message := fileRunFailed(t, first(s.run(t)), engine.BlockInvalidFileName)
			if !strings.Contains(message, "cannot be kept in the list of loaded files, so nothing is read") || !strings.Contains(message, "leave it out with except") {
				t.Errorf("the run failed with %q", message)
			}
			if got, want := s.orderNumbers(t), "A-0001 A-0002"; got != want {
				t.Errorf("the target holds %s, want %s: nothing of the file set is loaded", got, want)
			}

			// Left out, it holds nothing up.
			s.anew(t, pattern+"\nexcept: ['in/orders-9*', 'in/**/orders-9*']", "append", ordersColumns)
			loaded(t, first(s.run(t)))
			if got, want := s.orderNumbers(t), "A-0001 A-0002 A-0003"; got != want {
				t.Errorf("with the file left out the target holds %s, want %s", got, want)
			}
		})
	}
}
