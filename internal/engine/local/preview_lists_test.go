package local_test

// The documents of scoot preview and scoot suggest hold no list that is
// null (ADR 0007, "lists are never null"; the fix pass of spec #394).

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
)

// nilLists are the lists of a document that are nil, each by its path.
func nilLists(v reflect.Value, path string) []string {
	var out []string
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			out = append(out, nilLists(v.Elem(), path)...)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
			out = append(out, nilLists(v.Field(i), path+"."+name)...)
		}
	case reflect.Slice:
		if v.IsNil() {
			return []string{path}
		}
		for i := range v.Len() {
			// One of each kind of row is enough to name.
			out = append(out, nilLists(v.Index(i), path+"[]")...)
		}
	}
	seen := map[string]bool{}
	var once []string
	for _, at := range out {
		if !seen[at] {
			seen[at] = true
			once = append(once, at)
		}
	}
	return once
}

func TestNoListOfAPreviewOrASuggestDocumentIsNull(t *testing.T) {
	t.Parallel()
	check := func(t *testing.T, what string, document any) {
		t.Helper()
		if found := nilLists(reflect.ValueOf(document), ""); len(found) > 0 {
			t.Errorf("%s has lists that are null: %s", what, strings.Join(found, ", "))
		}
		// As it is printed, too.
		printed, err := json.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		for _, list := range []string{"sheets", "values", "columns", "not_loaded", "problems", "rows"} {
			if strings.Contains(string(printed), `"`+list+`":null`) {
				t.Errorf("%s prints %q as null", what, list)
			}
		}
	}

	csv := newPreviewed(t, "files: orders-*.csv\nformat: csv\ncolumns:\n  id: int\n  note: nvarchar(10)\n")
	csv.put(t, "orders-1.csv", "id,note\n1,a\n2,b\n")
	check(t, "the preview of a CSV file", csv.shown(t, engine.PreviewRequest{MaxRecords: 1}))

	// A file a run would fail on, of a format previewed by its columns.
	parquet := newPreviewed(t, "files: orders-*.parquet\nformat: parquet\n")
	parquet.put(t, "orders-1.parquet", "not a Parquet file")
	r := parquet.shown(t, engine.PreviewRequest{})
	if len(r.Problems) == 0 {
		t.Errorf("the preview of a file that is no Parquet file has no problem: %+v", r)
	}
	check(t, "the preview of a Parquet file that cannot be read", r)

	// A workbook: rows of data shown and past those shown, and every other
	// kind of row.
	book := newPreviewed(t, shopSales)
	book.put(t, "in/north/sales-2026.xlsx", string(salesBook().Bytes()))
	check(t, "the preview of a workbook", book.shown(t, engine.PreviewRequest{MaxRecords: 1}))

	undeclared := newPreviewed(t, "files: in/*/sales-*.xlsx\nformat: excel\n")
	undeclared.put(t, "in/north/sales-2026.xlsx", string(salesBook().Bytes()))
	check(t, "the preview of a workbook nothing is declared of", undeclared.shown(t, engine.PreviewRequest{MaxRecords: 2}))

	unread := newPreviewed(t, shopSales)
	unread.put(t, "in/north/sales-2026.xlsx", "<html><body>Sign in</body></html>")
	r = unread.shown(t, engine.PreviewRequest{})
	if len(r.Problems) == 0 {
		t.Errorf("the preview of a file that is no workbook has no problem: %+v", r)
	}
	check(t, "the preview of a workbook that cannot be read", r)

	dir := t.TempDir()
	writeIn(t, dir, map[string]string{"branch-sales-11.xlsx": novemberSales()})
	drafted, err := suggester(nil).Suggest(context.Background(), engine.SuggestRequest{Of: filepath.Join(dir, "branch-sales-11.xlsx"), MaxRecords: 1})
	if err != nil {
		t.Fatal(err)
	}
	check(t, "the document of scoot suggest", drafted)
}
