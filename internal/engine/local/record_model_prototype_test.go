//go:build scoot_stagepoints

package local_test

// PROTOTYPE (#250): throwaway. A source column under a watermark changes
// type between two runs of an append pipeline, end to end.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
)

func TestPrototypeRecordModelWatermarkType(t *testing.T) {
	var mu sync.Mutex
	rows := map[int]string{}
	t.Cleanup(func() {
		out := "# A watermark whose source column changes type between two runs (append)\n\nReal pipeline runs of the #252 prototype. Each source holds a few values and one run loads them. The column is altered, nothing is added, and a second run follows: right is to load nothing. Two rows are added, one a hair above the newest old value and one well above it, and a third run follows: right is to load both.\n\n| from | to | target pinned to | newest value before | after the change | recorded | second run, wants 0 | third run, wants 2 |\n|---|---|---|---|---|---|---|---|\n"
		for i := range len(rows) {
			out += rows[i]
		}
		t.Log("\n" + out)
		if dir := os.Getenv("SCOOT_PROTOTYPE_OUT"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, "05-watermark-type-changes.md"), []byte(out), 0o644); err != nil {
				t.Error(err)
			}
		}
	})
	at := []string{"2026-12-20 10:00:00.000", "2026-12-20 10:00:00.003", "2026-12-20 10:00:00.007"}
	days := []string{"2026-12-19", "2026-12-20"}
	fine := []string{"2026-12-20 10:00:00.1234567", "2026-12-20 10:00:00.1235555"}
	for i, c := range []struct {
		from, to    string
		values      []string
		hair, above string
		pin         string // the type a column override gives the target
	}{
		{"int", "bigint", []string{"1", "2"}, "3", "9", "decimal(18,6)"},
		{"int", "decimal(12,2)", []string{"1", "2"}, "2.01", "9", "decimal(18,6)"},
		{"decimal(10,2)", "decimal(12,4)", []string{"1.25", "2.25"}, "2.2501", "9", "decimal(18,6)"},
		{"decimal(10,4)", "decimal(10,2)", []string{"1.2549", "2.2551"}, "2.27", "9", "decimal(18,6)"},
		{"date", "datetime2(3)", days, "2026-12-20 00:00:00.001", "2026-12-25", "datetime2(6)"},
		{"datetime2(3)", "date", at, "2026-12-21", "2026-12-25", "datetime2(6)"},
		{"smalldatetime", "datetime2(7)", []string{"2026-12-20 10:01"}, "2026-12-20 10:01:00.0000001", "2026-12-25", "datetime2(6)"},
		{"datetime", "datetime2(3)", at, "2026-12-20 10:00:00.008", "2026-12-25", "datetime2(6)"},
		{"datetime", "datetime2(6)", at, "2026-12-20 10:00:00.006700", "2026-12-25", "datetime2(6)"},
		{"datetime", "datetime2(7)", at, "2026-12-20 10:00:00.0066700", "2026-12-25", "datetime2(6)"},
		{"datetime2(3)", "datetime", at, "2026-12-20 10:00:00.010", "2026-12-25", "datetime2(6)"},
		{"datetime2(7)", "datetime2(3)", fine, "2026-12-20 10:00:00.125", "2026-12-25", "datetime2(6)"},
		{"datetime2(3)", "datetime2(7)", at, "2026-12-20 10:00:00.0070001", "2026-12-25", "datetime2(6)"},
		{"int", "bigint", []string{"1", "2"}, "3", "9", ""},
		{"datetime", "datetime2(7)", at, "2026-12-20 10:00:00.0066700", "2026-12-25", ""},
	} {
		pinned, override := c.pin, ""
		if c.pin == "" {
			pinned = "nothing"
		} else {
			override = "columns:\n  v: {type: \"" + c.pin + "\"}\n"
		}
		name := strings.NewReplacer("(", "-", ")", "", ",", "-").Replace("05-" + c.from + "-to-" + c.to + "-pinned-" + pinned)
		t.Run(name, func(t *testing.T) {
			d := newDemo(t, c.from+" becomes "+c.to)
			d.exec("CREATE TABLE {s}.src (v " + c.from + " NOT NULL)")
			for _, v := range c.values {
				d.exec("INSERT INTO {s}.src VALUES ('" + v + "')")
			}
			d.pipeline("p", "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: append\nwatermark: v\n"+override)
			newest := func(typ string) string {
				expr := "CAST(MAX(v) AS varchar(40))"
				if strings.Contains(typ, "date") {
					expr = "CONVERT(varchar(40), CAST(MAX(v) AS datetime2(7)), 121)"
				}
				return mssql.String(d.f.Query("SELECT " + expr + " AS v FROM " + d.f.Table("src"))[0][0])
			}
			say := func() string {
				p := d.run()
				if p.Error != nil {
					return "stops: `" + string(p.Error.Code) + "`"
				}
				return fmt.Sprint(*p.RowsInserted)
			}
			d.run()
			before := newest(c.from)
			doc := mssql.String(d.f.Query("SELECT JSON_VALUE(document, '$.value') AS v FROM _scoot.load_state WHERE project = N'" + d.f.Project + "'")[0][0])
			d.exec("ALTER TABLE {s}.src ALTER COLUMN v " + c.to + " NOT NULL")
			after := newest(c.to)
			second := say()
			d.exec("INSERT INTO {s}.src VALUES ('" + c.hair + "'), ('" + c.above + "')")
			third := say()
			mu.Lock()
			defer mu.Unlock()
			rows[i] = fmt.Sprintf("| %s | %s | %s | `%s` | `%s` | `%s` | %s | %s |\n", c.from, c.to, pinned, before, after, doc, second, third)
		})
	}
}
