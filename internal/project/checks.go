package project

import "strings"

// PROTOTYPE (#262): declared checks.

// checkKeys are the keys that say what a declared check tests.
var checkKeys = []string{"min_rows", "unique", "not_null", "usual_rows"}

func (c check) declaredChecks(file *PipelineFile) {
	for _, d := range file.Checks {
		if !c.exactlyOne(&d.Fields, "checks: ", checkKeys) {
			continue
		}
		for key, n := range map[string]int{"min_rows": d.MinRows, "usual_rows": d.UsualRows} {
			if d.Has(key) && n < 1 {
				c.add(d.At(key), "%s: must be at least 1, found %d", key, n)
			}
		}
		for key, columns := range map[string][]string{"unique": d.Unique, "not_null": d.NotNull} {
			if d.Has(key) && len(columns) == 0 {
				c.add(d.At(key), "%s: at least one column is needed", key)
			}
			seen := map[string]bool{}
			for i, column := range columns {
				if folded := strings.ToLower(column); column == "" || seen[folded] {
					c.add(d.ItemAt(key, i), "%s: %q is empty or listed twice; columns match ignoring case", key, column)
				} else {
					seen[folded] = true
				}
			}
		}
		stops := d.OnFailure != OnFailureWarn
		if d.Has("on_failure") && d.OnFailure != OnFailureStop && d.OnFailure != OnFailureWarn {
			c.add(d.At("on_failure"), "on_failure: %q is not %s or %s", d.OnFailure, OnFailureStop, OnFailureWarn)
		}
		if d.Has("usual_rows") && d.Has("on_failure") && stops {
			c.add(d.At("on_failure"), "on_failure: usual_rows compares with past runs, which only ever warns; take on_failure out, or declare min_rows to stop a run")
		}
		if d.Has("min_rows") && stops && file.AllowEmpty {
			c.add(d.At("min_rows"), "min_rows: the pipeline also says allow_empty: true, and an empty extract cannot be both; take one out, or give the check on_failure: warn")
		}
	}
}
