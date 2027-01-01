// Writes the tables of the measurement of the two SSAS readers (#548) from
// the lines measure.ps1 wrote: go run ./_readers/summary results.jsonl machine.json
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
	Reader, Variant, Statement, Mode string
	Round, Turn                      int
	Rows                             int64
	Columns                          int
	OutBytes                         int64   `json:"out_bytes"`
	Connect                          float64 `json:"connect_s"`
	FirstRow                         float64 `json:"first_row_s"`
	Fetch                            float64 `json:"fetch_s"`
	Write                            float64 `json:"write_s"`
	Total                            float64 `json:"total_s"`
	Around                           float64 `json:"around_s"`
	Wire                             int64   `json:"wire_bytes"`
	CPUUser                          float64 `json:"cpu_user_s"`
	CPUKernel                        float64 `json:"cpu_kernel_s"`
	PeakWS                           uint64  `json:"peak_working_set"`
	PeakCommit                       uint64  `json:"peak_commit"`
	IORead                           uint64  `json:"io_read_bytes"`
	IOWrite                          uint64  `json:"io_write_bytes"`
	IOOther                          uint64  `json:"io_other_bytes"`
	ServerCPU                        float64 `json:"server_cpu_s"`
	Provider, DuckDB                 string
	ServerVersion                    string `json:"server_version"`
	Procs                            int    `json:"gomaxprocs"`
}

const mib = 1 << 20

func middle(v []float64) float64 {
	s := slices.Sorted(slices.Values(v))
	return s[len(s)/2]
}

func span(v []float64, format string) string {
	return fmt.Sprintf(format+" ("+format+" to "+format+")", middle(v), slices.Min(v), slices.Max(v))
}

func pick(reads []read, f func(read) float64) []float64 {
	out := make([]float64, len(reads))
	for i, r := range reads {
		out[i] = f(r)
	}
	return out
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: summary results.jsonl machine.json")
		os.Exit(2)
	}
	var machine struct {
		Mode, Processor, Provider string
		Rows, Rounds, Cores       int
		Memory                    int `json:"memory_gb"`
	}
	if b, err := os.ReadFile(os.Args[2]); err == nil {
		// PowerShell writes a byte order mark.
		_ = json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &machine)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var reads []read
	var statements []string
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if line == "" {
			continue
		}
		var r read
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		reads = append(reads, r)
		if !slices.Contains(statements, r.Statement) {
			statements = append(statements, r.Statement)
		}
	}
	counted := func(statement, reader string) []read {
		var out []read
		for _, r := range reads {
			if r.Statement == statement && r.Reader == reader && r.Round >= 1 && r.Turn >= 1 {
				out = append(out, r)
			}
		}
		slices.SortFunc(out, func(a, b read) int { return a.Round - b.Round })
		return out
	}
	var versions read
	for _, r := range reads {
		if r.Provider != "" {
			versions.Provider, versions.ServerVersion = r.Provider, r.ServerVersion
		}
		if r.DuckDB != "" {
			versions.DuckDB, versions.Procs = r.DuckDB, r.Procs
		}
	}

	p := fmt.Printf
	p("## SSAS readers, %s\n\n", machine.Mode)
	p("%s, %d cores, %d GB. The fact table has %d rows. %d counted rounds a statement, turn about, after one read by each side that is not counted. SSAS %s; MSOLAP %s (the file's version %s); DuckDB %s; scoot's GOMAXPROCS %d.\n\n",
		machine.Processor, machine.Cores, machine.Memory, machine.Rows, machine.Rounds, versions.ServerVersion, versions.Provider, machine.Provider, versions.DuckDB, versions.Procs)

	p("### The time to land the rows\n\nFrom opening the connection to the last row landed: the reference's tab-separated file synced, scoot's extract table filled. Middle of the rounds (least to most).\n\n")
	p("| statement | rows | columns | as text | reference | scoot | scoot over reference, by round |\n|---|---|---|---|---|---|---|\n")
	for _, s := range statements {
		ref, sc := counted(s, "reference"), counted(s, "scoot")
		if len(ref) == 0 || len(ref) != len(sc) {
			p("| %s | not read by both in every round | | | | | |\n", s)
			continue
		}
		ratios := make([]float64, len(ref))
		for i := range ref {
			ratios[i] = sc[i].Total / ref[i].Total
		}
		p("| %s | %d | %d | %.0f MiB | %s | %s | %s |\n", s, ref[0].Rows, ref[0].Columns, float64(ref[0].OutBytes)/mib,
			span(pick(ref, func(r read) float64 { return r.Total }), "%.2f")+" s", span(pick(sc, func(r read) float64 { return r.Total }), "%.2f")+" s", span(ratios, "%.2f"))
	}

	p("\n### Each side, the middle of its rounds\n\nThe text is the reference's file, for both. CPU is the reading process's, user and kernel. The server's CPU is what `msmdsrv` used over the read.\n\n")
	p("| statement | side | rows/s | MB/s of text | until the first row | CPU | of it kernel | peak working set | peak commit | server's CPU | bytes received |\n|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range statements {
		ref := counted(s, "reference")
		if len(ref) == 0 {
			continue
		}
		for _, side := range []string{"reference", "scoot"} {
			rs := counted(s, side)
			if len(rs) == 0 {
				continue
			}
			total := middle(pick(rs, func(r read) float64 { return r.Total }))
			wire := "not counted"
			if side == "scoot" {
				wire = fmt.Sprintf("%.0f MiB", middle(pick(rs, func(r read) float64 { return float64(r.Wire) }))/mib)
			}
			p("| %s | %s | %.0f | %.1f | %.2f s | %.2f s | %.2f s | %.0f MiB | %.0f MiB | %.2f s | %s |\n", s, side,
				float64(rs[0].Rows)/total, float64(ref[0].OutBytes)/1e6/total,
				middle(pick(rs, func(r read) float64 { return r.FirstRow })),
				middle(pick(rs, func(r read) float64 { return r.CPUUser + r.CPUKernel })),
				middle(pick(rs, func(r read) float64 { return r.CPUKernel })),
				middle(pick(rs, func(r read) float64 { return float64(r.PeakWS) }))/mib,
				middle(pick(rs, func(r read) float64 { return float64(r.PeakCommit) }))/mib,
				middle(pick(rs, func(r read) float64 { return r.ServerCPU })), wire)
		}
	}

	p("\n### Where the time goes\n\nThe first line of each side is the middle of its counted rounds; the others are one read each, outside the ratio. I/O is what Windows counted for the process: read, written, other.\n\n")
	p("| statement | side | read | time | until the first row | fetching text | writing | CPU | server's CPU | peak working set | bytes received | I/O read / written / other |\n|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	row := func(s, label string, rs []read) {
		if len(rs) == 0 {
			return
		}
		m := func(f func(read) float64) float64 { return middle(pick(rs, f)) }
		fetch, write, wire := "", "", ""
		if rs[0].Reader == "reference" {
			fetch, write = fmt.Sprintf("%.2f s", m(func(r read) float64 { return r.Fetch })), fmt.Sprintf("%.2f s", m(func(r read) float64 { return r.Write }))
		} else {
			wire = fmt.Sprintf("%.0f MiB", m(func(r read) float64 { return float64(r.Wire) })/mib)
		}
		p("| %s | %s | %s | %.2f s | %.2f s | %s | %s | %.2f s | %.2f s | %.0f MiB | %s | %.0f / %.0f / %.0f MiB |\n", s, rs[0].Reader, label,
			m(func(r read) float64 { return r.Total }), m(func(r read) float64 { return r.FirstRow }), fetch, write,
			m(func(r read) float64 { return r.CPUUser + r.CPUKernel }), m(func(r read) float64 { return r.ServerCPU }),
			m(func(r read) float64 { return float64(r.PeakWS) })/mib, wire,
			m(func(r read) float64 { return float64(r.IORead) })/mib, m(func(r read) float64 { return float64(r.IOWrite) })/mib, m(func(r read) float64 { return float64(r.IOOther) })/mib)
	}
	for _, s := range statements {
		row(s, "as the older tool, counted", counted(s, "reference"))
		row(s, "extract, counted", counted(s, "scoot"))
		for _, r := range reads {
			if r.Statement == s && r.Turn == 0 && r.Round == 1 {
				row(s, r.Variant, []read{r})
			}
		}
	}

	p("\n### Every counted read\n\n| statement | round | first | reference | scoot | ratio |\n|---|---|---|---|---|---|\n")
	for _, s := range statements {
		ref, sc := counted(s, "reference"), counted(s, "scoot")
		if len(ref) != len(sc) {
			continue
		}
		for i := range ref {
			first := "reference"
			if sc[i].Turn == 1 {
				first = "scoot"
			}
			p("| %s | %d | %s | %.2f s | %.2f s | %.2f |\n", s, ref[i].Round, first, ref[i].Total, sc[i].Total, sc[i].Total/ref[i].Total)
		}
	}
}
