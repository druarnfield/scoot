// Command schemas writes the JSON Schema of each project file kind, generated
// from the Go types that decode it, into the directory given as its one
// argument (default: schemas). `make schemas` runs it.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/druarnfield/scoot/internal/project"
)

func main() {
	dir := "schemas"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(err)
	}
	for _, kind := range project.SchemaKinds {
		data, err := project.Schema(kind)
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(filepath.Join(dir, kind+".schema.json"), data, 0o644); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
