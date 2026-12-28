package engine_test

// The preview document's names are the glossary's (the fix pass of spec
// #394): a value that does not fit its type is a misfit, as everywhere else,
// and a part of a sheet's name is a name part.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestThePreviewDocumentSaysMisfitAndNamePart(t *testing.T) {
	for name, value := range map[string]any{"a value of a record": engine.PreviewValue{}, "a value of a row": engine.PreviewSheetValue{}} {
		out, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"misfit":""`) || strings.Contains(string(out), "unfit") {
			t.Errorf("%s is %s, want a misfit and no unfit", name, out)
		}
	}
	if engine.PreviewFromSheetNamePart != "sheet_name_part" {
		t.Errorf("a column from a part of the sheet's name is from %q, want sheet_name_part", engine.PreviewFromSheetNamePart)
	}
}
