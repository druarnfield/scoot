package workbook

import (
	"errors"
	"strings"
	"testing"
)

// The text of a cell the workbook damages is in the failure, for whoever
// mends it, and not in the text of it for scoot's records.
func TestTheTextOfADamagedCellIsNotInTheTextForScootsRecords(t *testing.T) {
	const kept = "; its text is in the run's log, and is not kept in scoot's records"
	for name, c := range map[string]struct{ was, is, says, recorded string }{
		"a number":        {`<v>12.5</v>`, `<v>KX-7001</v>`, `a number cell holding "KX-7001"`, "a number cell that holds no number"},
		"a yes or no":     {`t="b"><v>1</v>`, `t="b"><v>KX-7001</v>`, `a boolean cell holding "KX-7001"`, "a boolean cell that holds neither yes nor no"},
		"a shared string": {`<v>2</v>`, `<v>KX-7001</v>`, `a shared string numbered "KX-7001"`, "a shared string with no number"},
		"an & in a text":  {`<t>Qty</t>`, `<t>&KX-7001;</t>`, "the entity &KX-7001; is not one of XML's five", "an entity that is not one of XML's five"},
	} {
		parts := base()
		if parts[sheet1] = strings.Replace(parts[sheet1], c.was, c.is, 1); !strings.Contains(parts[sheet1], "KX-7001") {
			t.Fatalf("%s: the fixture holds no %s", name, c.was)
		}
		_, err := both(t, madeUp, pack(t, parts, packing{}), Limits{})
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: the failure is %v, want it to say %s", name, err, c.says)
			continue
		}
		var text interface{ Recorded() string }
		if !errors.As(err, &text) {
			t.Errorf("%s: the failure has no text for scoot's records: %v", name, err)
		} else if got := text.Recorded(); got != c.recorded+kept {
			t.Errorf("%s: the text for scoot's records is %q, want %q", name, got, c.recorded+kept)
		}
	}
}
