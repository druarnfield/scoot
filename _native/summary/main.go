// Tables of a run of _native/measure.ps1 (#578), from its results.jsonl and
// machine.json, as Markdown.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

type read struct {
	Arm       string  `json:"arm"`
	Kind      string  `json:"kind"`
	Statement string  `json:"statement"`
	Round     int     `json:"round"`
	Rows      int64   `json:"rows"`
	Columns   int     `json:"columns"`
	FirstRow  float64 `json:"first_row_s"`
	Total     float64 `json:"total_s"`
	User      float64 `json:"cpu_user_s"`
	Kernel    float64 `json:"cpu_kernel_s"`
	PeakWS    float64 `json:"peak_working_set"`
	Commit    float64 `json:"peak_commit"`
	Server    float64 `json:"server_cpu_s"`
	Digest    string  `json:"digest"`
	Wire      float64 `json:"wire_bytes"`
	Runtime   string  `json:"runtime"`
	Version   string  `json:"server_version"`
}

var names = map[string]string{
	"0.3.2 landed": "scoot 0.3.2, text, landed", "xpress landed": "scoot, compressed text, landed", "sx-xpress landed": "scoot, compressed binary, landed",
	"sx-xpress dropped": "scoot, compressed binary, rows dropped", "msolap-ado": "the native provider through ADO, typed blocks, rows dropped", "msolap-net48": "the native provider through OLE DB from .NET, rows dropped (it sends MDX twice)", "msolap-net8": "the native provider, .NET 8, rows dropped",
}
var order = []string{"0.3.2 landed", "xpress landed", "sx-xpress landed", "sx-xpress dropped", "msolap-ado", "msolap-net48", "msolap-net8"}

func spread(v []float64, format string) string {
	if len(v) == 0 {
		return ""
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s) == 1 {
		return fmt.Sprintf(format, s[0])
	}
	return fmt.Sprintf(format+" ("+format+" to "+format+")", s[len(s)/2], s[0], s[len(s)-1])
}

func main() {
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	by := map[string][]read{}
	var statements []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var r read
		if json.Unmarshal([]byte(strings.TrimPrefix(sc.Text(), "\ufeff")), &r) != nil {
			continue
		}
		if !seen[r.Statement] {
			seen[r.Statement] = true
			statements = append(statements, r.Statement)
		}
		by[r.Statement+"\x00"+r.Arm+"\x00"+r.Kind] = append(by[r.Statement+"\x00"+r.Arm+"\x00"+r.Kind], r)
	}
	if len(os.Args) > 2 {
		if b, err := os.ReadFile(os.Args[2]); err == nil {
			var m map[string]any
			if json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &m) == nil {
				fmt.Printf("Run %v, %v: %v, %v cores, %v GB; commit %v. %v\n\n", m["run"], m["mode"], m["processor"], m["cores"], m["memory_gb"], m["commit"], m["provider"])
			}
		}
	}
	pick := func(rs []read, f func(read) float64) []float64 {
		var out []float64
		for _, r := range rs {
			out = append(out, f(r))
		}
		return out
	}
	fmt.Println("| statement | rows | arm | reads | time, middle (least to most) | over 0.3.2 landed, by round | first row | reader's CPU | peak working set | peak commit | server's CPU |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|---|")
	for _, st := range statements {
		for _, kind := range []string{"counted", "memory"} {
			base := map[int]float64{}
			for _, r := range by[st+"\x000.3.2 landed\x00"+kind] {
				base[r.Round] = r.Total
			}
			for _, arm := range order {
				rs := by[st+"\x00"+arm+"\x00"+kind]
				if len(rs) == 0 {
					continue
				}
				var ratios []float64
				for _, r := range rs {
					if b := base[r.Round]; b > 0 && arm != "0.3.2 landed" {
						ratios = append(ratios, r.Total/b)
					}
				}
				label := st
				if kind == "memory" {
					label += " (once)"
				}
				fmt.Printf("| %s | %d | %s | %d | %s s | %s | %s s | %s s | %s MiB | %s MiB | %s s |\n", label, rs[0].Rows, names[arm], len(rs),
					spread(pick(rs, func(r read) float64 { return r.Total }), "%.2f"), spread(ratios, "%.2f"),
					spread(pick(rs, func(r read) float64 { return r.FirstRow }), "%.2f"), spread(pick(rs, func(r read) float64 { return r.User + r.Kernel }), "%.2f"),
					spread(pick(rs, func(r read) float64 { return r.PeakWS / (1 << 20) }), "%.0f"), spread(pick(rs, func(r read) float64 { return r.Commit / (1 << 20) }), "%.0f"),
					spread(pick(rs, func(r read) float64 { return r.Server }), "%.2f"))
			}
		}
	}
	fmt.Println("\n## What the provider sends with a statement, tried on scoot: three reads after one not counted, rows dropped")
	fmt.Println()
	fmt.Println("| statement | arm | property | time, middle (least to most) | server's CPU | received by scoot's sockets | rows |")
	fmt.Println("|---|---|---|---|---|---|---|")
	var kinds []string
	seenKind := map[string]bool{}
	for key := range by {
		if k := strings.Split(key, "\x00")[2]; strings.HasPrefix(k, "property: ") && !seenKind[k] {
			seenKind[k] = true
			kinds = append(kinds, k)
		}
	}
	sort.Strings(kinds)
	for _, st := range statements {
		for _, arm := range []string{"xpress dropped", "sx-xpress dropped"} {
			for _, k := range kinds {
				var rs []read
				for _, r := range by[st+"\x00"+arm+"\x00"+k] {
					if r.Round > 0 {
						rs = append(rs, r)
					}
				}
				if len(rs) == 0 {
					continue
				}
				fmt.Printf("| %s | %s | %s | %s s | %s s | %.0f | %d |\n", st, arm, strings.TrimPrefix(k, "property: "), spread(pick(rs, func(r read) float64 { return r.Total }), "%.2f"),
					spread(pick(rs, func(r read) float64 { return r.Server }), "%.2f"), rs[0].Wire, rs[0].Rows)
			}
		}
	}
	fmt.Println("\nThe rows landed, by the read that is not counted (DuckDB's digest of the extract table, which does not depend on the rows' order):")
	fmt.Println()
	for _, st := range statements {
		var parts []string
		for _, arm := range order {
			for _, r := range by[st+"\x00"+arm+"\x00first"] {
				if r.Digest != "" {
					parts = append(parts, names[arm]+": "+r.Digest)
				}
			}
		}
		if len(parts) > 0 {
			fmt.Printf("- %s: %s\n", st, strings.Join(parts, "; "))
		}
	}
}
