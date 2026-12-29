package engine_test

// The preview document's names are the glossary's (the fix pass of spec
// #394): a value that does not fit its type is a misfit, as everywhere else.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

func TestThePreviewDocumentSaysMisfitAndNamePart(t *testing.T) {
	for name, value := range map[string]any{"a value of a record": engine.PreviewValue{}} {
		out, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `"misfit":""`) || strings.Contains(string(out), "unfit") {
			t.Errorf("%s is %s, want a misfit and no unfit", name, out)
		}
	}
}
