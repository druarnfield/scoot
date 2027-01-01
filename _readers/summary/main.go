// Writes the tables of the network timing (#550) from what measure.ps1
// wrote: go run ./_readers/summary results.jsonl machine.json values.jsonl
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

type read struct {
	Arm, Kind, Statement, Mode string
	Round, Turn                int
	Rows                       int64
	Columns                    int
	OutBytes                   int64   `json:"out_bytes"`
	FirstRow                   float64 `json:"first_row_s"`
	Fetch                      float64 `json:"fetch_s"`
	Total                      float64 `json:"total_s"`
	Wire                       int64   `json:"wire_bytes"`
	Sent                       int64   `json:"sent_bytes"`
	PeakRate                   int64   `json:"peak_bytes_a_second"`
	AdapterReceived            int64   `json:"adapter_received"`
	AdapterSent                int64   `json:"adapter_sent"`
	CPUUser                    float64 `json:"cpu_user_s"`
	CPUKernel                  float64 `json:"cpu_kernel_s"`
	PeakWS                     uint64  `json:"peak_working_set"`
	ServerCPU                  float64 `json:"server_cpu_s"`
	Provider                   string
	ServerVersion              string `json:"server_version"`
	DuckDB                     string
	OS                         string
	Commit, Build              string
	Procs                      int `json:"gomaxprocs"`
}

const mib = 1 << 20

var arms = []string{"0.3.2", "decode", "xpress", "xpress-copies", "reference"}

func middle(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(v))
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func span(v []float64, format string) string {
	if len(v) == 0 {
		return ""
	}
	return fmt.Sprintf(format+" ("+format+" to "+format+")", middle(v), slices.Min(v), slices.Max(v))
}

func pick(rs []read, f func(read) float64) []float64 {
	out := make([]float64, len(rs))
	for i, r := range rs {
		out[i] = f(r)
	}
	return out
}

// lines reads a file of one JSON value a line, as PowerShell writes one.
func lines[T any](path string) []T {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []T
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if line == "" {
			continue
		}
		var v T
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			fmt.Fprintln(os.Stderr, path+":", err)
			os.Exit(1)
		}
		out = append(out, v)
	}
	return out
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: summary results.jsonl machine.json values.jsonl")
		os.Exit(2)
	}
	reads := lines[read](os.Args[1])
	var machine struct {
		Mode, Processor, Provider, Database string
		Rows, Rounds, Cores                 int
		Memory                              int `json:"memory_gb"`
		Remote                              bool
		Adapters                            []string
		IdleReceived                        int64   `json:"idle_received_a_minute"`
		RTT                                 float64 `json:"connect_rtt_ms"`
		RTTMin                              float64 `json:"connect_rtt_min_ms"`
	}
	if m := lines[json.RawMessage](os.Args[2]); len(m) > 0 {
		_ = json.Unmarshal(m[0], &machine)
	}
	var statements []string
	var versions read
	for _, r := range reads {
		if !slices.Contains(statements, r.Statement) {
			statements = append(statements, r.Statement)
		}
		if r.Provider != "" {
			versions.Provider, versions.ServerVersion = r.Provider, r.ServerVersion
		}
		if r.DuckDB != "" {
			versions.DuckDB, versions.Procs, versions.OS = r.DuckDB, r.Procs, r.OS
		}
	}
	of := func(statement, arm, kind string) []read {
		var out []read
		for _, r := range reads {
			if r.Statement == statement && r.Arm == arm && r.Kind == kind && (kind != "counted" && !strings.HasPrefix(kind, "at ") || r.Round >= 1) {
				out = append(out, r)
			}
		}
		slices.SortFunc(out, func(a, b read) int { return a.Round - b.Round })
		return out
	}
	total := func(r read) float64 { return r.Total }

	p := fmt.Printf
	where := "the server is this machine (`localhost`)"
	if machine.Remote {
		where = fmt.Sprintf("the server is another machine; a TCP connect to it takes %.2f ms (least %.2f)", machine.RTT, machine.RTTMin)
	}
	p("## SSAS readers, %s, %s\n\n", machine.Mode, versions.OS)
	p("%s, %d cores, %d GB; %s. Database `%s`; the fact table has %d rows. SSAS %s; MSOLAP %s; DuckDB %s; scoot's GOMAXPROCS %d. Adapters: %s; idle, they received %d bytes in a minute.\n\n",
		machine.Processor, machine.Cores, machine.Memory, where, machine.Database, machine.Rows, versions.ServerVersion, versions.Provider, versions.DuckDB, versions.Procs,
		strings.Join(machine.Adapters, "; "), machine.IdleReceived)

	builds := map[string]string{}
	for _, r := range reads {
		if r.Build != "" {
			builds[r.Build] = r.Commit
		}
	}
	p("Built from: the 0.3.2 arm %s; the other arms %s.\n\n", builds["0.3.2"], builds["decode"])

	p("### The values\n\n| statement | rows | scoot's four arms give the same text | the reference against scoot's 0.3.2 |\n|---|---|---|---|\n")
	for _, v := range lines[struct {
		Statement string
		Rows      int64
		Agree     bool `json:"arms_agree"`
		Reference *struct {
			Rows        [2]int64
			Same        bool
			SameRows    bool   `json:"same_rows_in_any_order"`
			CellsDiffer int64  `json:"cells_that_differ"`
			First       string `json:"first_difference"`
			AsNumber    int64  `json:"cells_equal_as_numbers"`
			AsTime      int64  `json:"cells_equal_as_times"`
		}
	}](os.Args[3]) {
		ref := "not read"
		if r := v.Reference; r != nil {
			switch {
			case r.Same:
				ref = fmt.Sprintf("every cell agrees, in order (%d as numbers, %d as times, the others as text)", r.AsNumber, r.AsTime)
			case r.SameRows:
				ref = "the same rows, in another order"
			default:
				ref = fmt.Sprintf("DIFFER: %d rows against %d, %d cells; first %s", r.Rows[0], r.Rows[1], r.CellsDiffer, strings.ReplaceAll(r.First, "|", "\\|"))
			}
		}
		agree := "yes"
		if !v.Agree {
			agree = "NO"
		}
		p("| %s | %d | %s | %s |\n", v.Statement, v.Rows, agree, ref)
	}

	p("\n### The time to land the rows\n\nFrom opening the connection to the last row landed (scoot: the extract table filled; the reference: its file synced). The middle of the counted rounds, least to most. The ratio is each arm's time over the 0.3.2 arm's in the same round.\n\n")
	p("| statement | rows | arm | time | over 0.3.2, by round | received, by its sockets | received, by the adapters | the most in a second | CPU | peak working set | server's CPU |\n|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range statements {
		base := of(s, "0.3.2", "counted")
		for _, arm := range arms {
			rs := of(s, arm, "counted")
			if len(rs) == 0 {
				continue
			}
			ratio := ""
			if arm != "0.3.2" && arm != "reference" && len(rs) == len(base) {
				ratios := make([]float64, len(rs))
				for i := range rs {
					ratios[i] = rs[i].Total / base[i].Total
				}
				ratio = span(ratios, "%.2f")
			} else if arm == "reference" && len(base) > 0 {
				ratio = fmt.Sprintf("%.2f of the middles", middle(pick(rs, total))/middle(pick(base, total)))
			}
			m := func(f func(read) float64) float64 { return middle(pick(rs, f)) }
			sockets := "not counted"
			if arm != "reference" {
				sockets = fmt.Sprintf("%.1f MiB", m(func(r read) float64 { return float64(r.Wire) })/mib)
			}
			p("| %s | %d | %s | %s s | %s | %s | %.1f MiB | %.0f Mbit | %.2f s | %.0f MiB | %.2f s |\n", s, rs[0].Rows, arm, span(pick(rs, total), "%.2f"), ratio, sockets,
				m(func(r read) float64 { return float64(r.AdapterReceived) })/mib, m(func(r read) float64 { return float64(r.PeakRate) })*8/1e6,
				m(func(r read) float64 { return r.CPUUser + r.CPUKernel }), m(func(r read) float64 { return float64(r.PeakWS) })/mib, m(func(r read) float64 { return r.ServerCPU }))
		}
	}

	p("\n### Reads outside the ratio\n\nOne read each, or the middle of two where a rate was held.\n\n| statement | arm | read | time | until the first row | received, by its sockets | by the adapters | CPU | server's CPU |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range statements {
		var kinds []string
		for _, r := range reads {
			if r.Statement == s && r.Kind != "counted" && r.Kind != "first" && r.Kind != "values, as text" && !slices.Contains(kinds, r.Kind) {
				kinds = append(kinds, r.Kind)
			}
		}
		for _, kind := range kinds {
			for _, arm := range arms {
				rs := of(s, arm, kind)
				if len(rs) == 0 {
					continue
				}
				m := func(f func(read) float64) float64 { return middle(pick(rs, f)) }
				p("| %s | %s | %s | %.2f s | %.2f s | %.1f MiB | %.1f MiB | %.2f s | %.2f s |\n", s, arm, kind, m(total), m(func(r read) float64 { return r.FirstRow }),
					m(func(r read) float64 { return float64(r.Wire) })/mib, m(func(r read) float64 { return float64(r.AdapterReceived) })/mib,
					m(func(r read) float64 { return r.CPUUser + r.CPUKernel }), m(func(r read) float64 { return r.ServerCPU }))
			}
		}
	}

	p("\n### Every counted read\n\n| statement | round | arm | turn | time | received | CPU | server's CPU |\n|---|---|---|---|---|---|---|---|\n")
	for _, s := range statements {
		for _, arm := range arms {
			for _, r := range of(s, arm, "counted") {
				p("| %s | %d | %s | %d | %.2f s | %.1f MiB | %.2f s | %.2f s |\n", s, r.Round, arm, r.Turn, r.Total, float64(max(r.Wire, r.AdapterReceived))/mib, r.CPUUser+r.CPUKernel, r.ServerCPU)
			}
		}
	}
}
