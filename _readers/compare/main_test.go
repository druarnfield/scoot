package main

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rows.tsv")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCompareReadsNumbersTimesAndBooleansAsValues(t *testing.T) {
	v, err := compare(
		write(t, "1\t0.1\t1/2/2020\tTrue\tweb\t\n2\t1E-05\t1/3/2020 4:05:06 PM\tFalse\tstore\tx\n"),
		write(t, "1\t0.1000000000000000055\t2020-01-02 00:00:00\ttrue\tweb\t\n2\t1e-05\t2020-01-03 16:05:06\tfalse\tstore\tx\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !v.Same || !v.SameRows || v.AsNumber != 2 || v.AsTime != 2 || v.AsBool != 2 {
		t.Fatalf("%+v", v)
	}
}

func TestCompareTellsADifferentValueAndADifferentOrder(t *testing.T) {
	v, _ := compare(write(t, "1\ta\n2\tb\n"), write(t, "1\ta\n2\tc\n"))
	if v.Same || v.SameRows || v.CellsDiffer != 1 || v.ByColumn[1] != 1 || v.First != `row 2, column 2: "b" against "c"` {
		t.Fatalf("%+v", v)
	}
	v, _ = compare(write(t, "1\ta\n2\tb\n"), write(t, "2\tb\n1\ta\n"))
	if v.Same || !v.SameRows {
		t.Fatalf("rows in another order: %+v", v)
	}
	v, _ = compare(write(t, "1\ta\n"), write(t, "1\ta\n1\ta\n"))
	if v.Same || v.SameRows || v.Rows != [2]int64{1, 2} {
		t.Fatalf("a row more: %+v", v)
	}
}
