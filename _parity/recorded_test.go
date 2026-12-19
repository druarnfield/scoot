package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readAs are the readings a recording's text, date and boolean measures need.
const readAs = `-- read [Measures].[p_str] as text
-- read [Measures].[p_empty] as text
-- read [Measures].[p_date] as date
-- read [Measures].[p_bool] as text
-- read [Measures].[mixed] as text
-- read [Measures].[Mixed] as text
SELECT 1`

// Replies recorded from real servers, read by both. Those that end in an
// error have nothing to compare.
func TestRecordedRepliesOfRealServersPass(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("../internal/xmla/testdata/*.xml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no recordings: %v", err)
	}
	for _, file := range files {
		document, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(file), ".xml")
		if strings.HasSuffix(name, "-error") || strings.HasSuffix(name, "-syntax") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.query("sales/q.mdx", readAs, string(document), string(document))
			if code, _ := h.run(); code != 0 {
				t.Errorf("exit %d, want 0", code)
			}
		})
	}
}
