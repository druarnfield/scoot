package cli

// A command prints its JSON document through engine.Document, which holds
// that no list of it is null (ADR 0007; the documents are named and tried
// in internal/engine/document_test.go). This test fails where a command
// marshals one by another way, so a document added later is held too.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryCommandPrintsItsDocumentThroughTheEnginesPrinter(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 10 {
		t.Fatalf("%d source files found (%v)", len(files), err)
	}
	printed := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		printed += strings.Count(string(text), "engine.Document(")
		// A log line is no document: it is one event, and holds no list.
		if file == "log.go" {
			continue
		}
		for _, other := range []string{"json.Marshal(", "json.NewEncoder(", "json.MarshalIndent("} {
			if strings.Contains(string(text), other) {
				t.Errorf("internal/cli/%s calls %s...): a command prints its JSON document with engine.Document, which leaves no list null", file, other)
			}
		}
	}
	if printed < 8 {
		t.Errorf("%d documents are printed through engine.Document, and plan, preview, suggest, files, status, validate, doctor and init each print one at least", printed)
	}
}
