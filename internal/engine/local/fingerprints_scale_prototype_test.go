//go:build scoot_stagepoints

package local_test

// PROTOTYPE (#260): throwaway. `make prototype-fingerprints-scale` measures
// whole pipeline runs through the engine. One row of output for each run.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/state"
)

func TestPrototypeScale(t *testing.T) {
	groups, _ := strconv.Atoi(os.Getenv("GROUPS_"))
	if groups == 0 {
		t.Skip("set GROUPS_")
	}
	rows, _ := strconv.Atoi(os.Getenv("ROWS_"))
	index := os.Getenv("INDEX_") != ""
	d := newDemo(t, "scale")
	d.exec("CREATE TABLE {s}.src (grp int NOT NULL, id bigint NOT NULL, day date NOT NULL, amount decimal(18,4) NOT NULL, price decimal(18,4) NULL, qty int NOT NULL, code nvarchar(20) NOT NULL, name nvarchar(40) NULL, status nvarchar(10) NOT NULL, changed datetime2(3) NOT NULL)")
	d.exec(fmt.Sprintf(`INSERT INTO {s}.src WITH (TABLOCK) SELECT n %% %d, n, DATEADD(day, n %% 3000, '2018-01-01'), n * 1.2345, n %% 977, n %% 50, CONCAT(N'code ', n %% 10007), CONCAT(N'the name of row ', n), N'open', DATEADD(second, n, '2020-01-01')
FROM (SELECT TOP (%d) CAST(ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS bigint) - 1 AS n FROM sys.all_columns a CROSS JOIN sys.all_columns b CROSS JOIN sys.all_columns c) x`, groups, rows))
	file := strings.Replace(printed, "[region]", "[grp]", 1)
	if index {
		file += "clustered_index: [grp]\n"
	}
	if os.Getenv("FULL_") != "" {
		file = strings.Replace(strings.Replace(file, "group_replace", "full", 1), "group_by: [grp]\n", "", 1)
		groups = 1
	}
	shape := "heap"
	if index {
		shape = "clustered"
	}
	row := func(what string, p engine.PipelineResult) {
		if p.Error != nil {
			t.Fatal(what, p.Error)
		}
		n := func(v *int64) float64 {
			if v == nil {
				return 0
			}
			return float64(*v) / 1000
		}
		var f engine.Fingerprints
		if p.Fingerprints != nil {
			f = *p.Fingerprints
		}
		load, _ := os.ReadFile("/proc/loadavg")
		s := func(ms int64) float64 { return float64(ms) / 1000 }
		out, err := os.OpenFile(os.Getenv("OUT_"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		fmt.Fprintf(out, "| %d | %s | %s | %d | %.1f | %.2f | %.2f | %.2f | %.2f | %.2f | %.2f | %.2f | **%.1f** | %s |\n", groups, shape, what, *p.RowsInserted,
			n(p.ExtractMS), s(f.HashMS), s(f.ReadMS), s(f.CompareMS), n(p.LoadMS), s(f.WaitMS), s(f.RecordMS), s(p.HeldMS), n(p.CheckMS)+n(p.LoadMS)+n(p.ApplyMS), strings.Fields(string(load))[0])
	}
	change := func(perMille int) {
		d.exec(fmt.Sprintf("UPDATE {s}.src SET qty = qty + 1 WHERE (grp * 1000.0 / %d) < %d", groups, perMille))
	}
	d.pipeline("p", file)
	row("first run", d.run())
	row("nothing changed", d.run())
	if os.Getenv("FULL_") != "" {
		change(1000)
		row("changed (full)", d.run())
		d.pipeline("p", strings.Replace(file, "fingerprints: true\n", "", 1))
		row("no fingerprints (full)", d.run())
		return
	}
	for _, pm := range []int{10, 100, 500, 1000} {
		if only := os.Getenv("SHARES_"); only != "" && !strings.Contains(" "+only+" ", fmt.Sprintf(" %d ", pm)) {
			continue
		}
		change(pm)
		row(fmt.Sprintf("%g%% changed", float64(pm)/10), d.run())
	}
	state.FingerprintFormat = 2
	row("new hash, nothing changed", d.run())
	state.FingerprintFormat = 1
	d.pipeline("p", strings.Replace(file, "fingerprints: true\n", "", 1))
	row("no fingerprints", d.run())
}
