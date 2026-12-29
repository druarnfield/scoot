package local_test

// scoot files accept of a matching file whose name the list of loaded files
// cannot hold (file sources spec #394, section 21): a run refuses such a name
// before it reads anything, and so does accept.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestAcceptingAFileWhoseNameTheListCannotHoldIsRefusedNamingIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file's name ends in no space and holds no byte that is not a character here")
	}
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/**/orders-*", "append")
	s.put(t, "in/orders-1.csv", mondayOrders)
	loaded(t, first(s.run(t)))
	s.put(t, "in/orders-2.csv", tuesdayOrders)
	// Five folders of 90 characters make a name of over 450.
	deep := "in/" + strings.Repeat(strings.Repeat("d", 90)+"/", 5) + "orders-9.csv"
	for _, c := range []struct{ name, file, why string }{
		{"too long", deep, `orders-9.csv" is 470 characters long, and the list holds a name of 450 at most`},
		// The list holds the name less its space already.
		{"ends in a space", "in/orders-1.csv ", `"in/orders-1.csv " ends in a space, and SQL Server does not tell it from the name without one`},
		{"not valid UTF-8", "in/orders-9\xe4.csv", `"in/orders-9\xe4.csv" is not valid UTF-8, and SQL Server would keep it under another name`},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(s.root, filepath.FromSlash(c.file))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			// Nobody may read it: a refusal that comes of hashing it would
			// say so.
			if err := os.WriteFile(path, []byte(wednesdayOrders), 0); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(path)
			for _, dryRun := range []bool{true, false} {
				_, err := s.accept(t, dryRun, "in/orders-2.csv", c.file)
				message := refusedWith(t, err, engine.CodeFilesRefused)
				for _, want := range []string{"nothing was accepted: the list of loaded files cannot hold the name of 1 file picked: ", c.why, "rename the file"} {
					if !strings.Contains(message, want) {
						t.Errorf("the refusal (dry run %t) is\n  %s\nwant it to say\n  %s", dryRun, message, want)
					}
				}
			}
			if got, want := namesOf(s.loadedFiles(t).Files), "in/orders-1.csv"; got != want {
				t.Errorf("after the refusal the list holds %s, want %s", got, want)
			}
		})
	}
}
