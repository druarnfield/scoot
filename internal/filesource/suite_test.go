package filesource_test

// The local driver against the one suite of list-and-fetch cases every file
// source kind passes (issue #421).

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/drivertest"
)

func TestALocalRootPassesTheSuiteOfEveryKind(t *testing.T) {
	drivertest.Run(t, func(t *testing.T, files []drivertest.Seed) filesource.Driver {
		root := t.TempDir()
		for _, f := range files {
			path := filepath.Join(root, filepath.FromSlash(f.Name))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, f.Content, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, f.Modified, f.Modified); err != nil {
				t.Fatal(err)
			}
		}
		return filesource.Local(root)
	})
}
