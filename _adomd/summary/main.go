// Tables of a run of _adomd/measure.ps1 (#573), from its results.jsonl and
// machine.json, as Markdown.
//
//	go run ./_adomd/summary results.jsonl machine.json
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
	Mode      string  `json:"mode"`
	Statement string  `json:"statement"`
	Round     int     `json:"round"`
	Setting   string  `json:"setting"`
	Runtime   string  `json:"runtime"`
	Driver    string  `json:"driver"`
	Rows      int64   `json:"rows"`
	Columns   int     `json:"columns"`
	Connect   float64 `json:"connect_s"`
	FirstRow  float64 `json:"first_row_s"`
	Total     float64 `json:"total_s"`
	Again     float64 `json:"again_total_s"`
	Around    float64 `json:"around_s"`
	User      float64 `json:"cpu_user_s"`
	Kernel    float64 `json:"cpu_kernel_s"`
	PeakWS    float64 `json:"peak_working_set"`
	Server    float64 `json:"server_cpu_s"`
	Wire      int64   `json:"wire_bytes"`
	Sent      int64   `json:"sent_bytes"`
	ToClient  int64   `json:"relay_to_client"`
	ToServer  int64   `json:"relay_to_server"`
	Conns     int     `json:"relay_connections"`
	Seen      string  `json:"messages_seen"`
	Types     string  `json:"types"`
	Commit    string  `json:"commit"`
}

var armNames = map[string]string{
	"0.3.2": "scoot 0.3.2, text", "xpress": "scoot, compressed text", "sx": "scoot, binary", "sx-xpress": "scoot, compressed binary",
	"adomd-net8": "ADOMD.NET on .NET 8", "adomd-net48": "ADOMD.NET on .NET Framework",
}
var armOrder = []string{"adomd-net8", "adomd-net48", "0.3.2", "xpress", "sx", "sx-xpress"}

func middle(v []float64) (mid, least, most float64) {
	if len(v) == 0 {
		return 0, 0, 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2], s[0], s[len(s)-1]
}

func spread(v []float64, format string) string {
	if len(v) == 0 {
		return ""
	}
	mid, least, most := middle(v)
	if len(v) == 1 {
		return fmt.Sprintf(format, mid)
	}
	return fmt.Sprintf(format+" ("+format+" to "+format+")", mid, least, most)
}

func mib(n int64) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
}

func pick[T any](reads []read, f func(read) T) []T {
	var out []T
	for _, r := range reads {
		out = append(out, f(r))
	}
	return out
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: summary results.jsonl [machine.json]")
		os.Exit(2)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var reads []read
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := strings.TrimPrefix(sc.Text(), "\ufeff")
		if strings.TrimSpace(line) == "" {
			continue
		}
		var r read
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			fmt.Fprintln(os.Stderr, "a line is not JSON:", err)
			os.Exit(1)
		}
		reads = append(reads, r)
	}
	if len(os.Args) > 2 {
		if b, err := os.ReadFile(os.Args[2]); err == nil {
			var m map[string]any
			if json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &m) == nil {
				fmt.Printf("Run %v, %v: %v, %v cores, %v GB; commit %v.\n\n", m["run"], m["mode"], m["processor"], m["cores"], m["memory_gb"], m["commit"])
			}
		}
	}
	runtimes := map[string]string{}
	var statements []string
	by := map[string][]read{} // statement, arm, kind
	for _, r := range reads {
		if r.Runtime != "" {
			runtimes[r.Arm] = r.Runtime + "; " + r.Driver
		}
		if _, ok := by[r.Statement]; !ok {
			by[r.Statement] = nil
			statements = append(statements, r.Statement)
		}
		key := r.Statement + "\x00" + r.Arm + "\x00" + r.Kind
		by[key] = append(by[key], r)
	}
	for _, arm := range []string{"adomd-net8", "adomd-net48"} {
		if runtimes[arm] != "" {
			fmt.Printf("- %s: %s\n", armNames[arm], runtimes[arm])
		}
	}
	fmt.Println()
	get := func(statement, arm, kind string) []read { return by[statement+"\x00"+arm+"\x00"+kind] }

	fmt.Println("## The counted rounds: a process a read, rows dropped")
	fmt.Println()
	fmt.Println("| statement | rows × columns | arm | time, middle (least to most) | over the driver on .NET 8, by round | over scoot 0.3.2, by round | first row | reader's CPU | peak working set | server's CPU | received |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|---|")
	for _, st := range statements {
		base := map[string]map[int]float64{}
		for _, arm := range []string{"adomd-net8", "0.3.2"} {
			base[arm] = map[int]float64{}
			for _, r := range get(st, arm, "counted") {
				base[arm][r.Round] = r.Total
			}
		}
		for _, arm := range armOrder {
			counted := get(st, arm, "counted")
			if len(counted) == 0 {
				continue
			}
			over := func(of string) string {
				if arm == of {
					return ""
				}
				var ratios []float64
				for _, r := range counted {
					if b := base[of][r.Round]; b > 0 {
						ratios = append(ratios, r.Total/b)
					}
				}
				return spread(ratios, "%.2f")
			}
			received := ""
			if relayed := get(st, arm, "through the relay"); len(relayed) > 0 {
				received = mib(relayed[0].ToClient)
			}
			fmt.Printf("| %s | %d × %d | %s | %s s | %s | %s | %s s | %s s | %s | %s s | %s |\n", st, counted[0].Rows, counted[0].Columns, armNames[arm],
				spread(pick(counted, func(r read) float64 { return r.Total }), "%.2f"), over("adomd-net8"), over("0.3.2"),
				fmt.Sprintf("%.2f", middleOf(pick(counted, func(r read) float64 { return r.FirstRow }))),
				spread(pick(counted, func(r read) float64 { return r.User + r.Kernel }), "%.2f"),
				fmt.Sprintf("%.0f MiB", middleOf(pick(counted, func(r read) float64 { return r.PeakWS / (1 << 20) }))),
				spread(pick(counted, func(r read) float64 { return r.Server }), "%.2f"), received)
		}
	}

	fmt.Println()
	fmt.Println("## Through the relay, which counts: one read an arm")
	fmt.Println()
	fmt.Println("| statement | arm | to the client | to the server | connections | scoot's own count, received and sent | time through the relay | time direct, middle |")
	fmt.Println("|---|---|---|---|---|---|---|---|")
	for _, st := range statements {
		for _, arm := range armOrder {
			for _, r := range get(st, arm, "through the relay") {
				own := ""
				if r.Wire > 0 {
					own = fmt.Sprintf("%d and %d", r.Wire, r.Sent)
				}
				fmt.Printf("| %s | %s | %d | %d | %d | %s | %.2f s | %.2f s |\n", st, armNames[arm], r.ToClient, r.ToServer, r.Conns, own, r.Total,
					middleOf(pick(get(st, arm, "counted"), func(r read) float64 { return r.Total })))
			}
		}
	}

	fmt.Println()
	fmt.Println("## The driver's own settings, on .NET 8, beside the rounds")
	fmt.Println()
	fmt.Println("| statement | setting | reads | time, middle (least to most) | server's CPU | reader's CPU |")
	fmt.Println("|---|---|---|---|---|---|")
	for _, st := range statements {
		row := func(name string, rs []read) {
			if len(rs) == 0 {
				return
			}
			fmt.Printf("| %s | %s | %d | %s s | %s s | %s s |\n", st, name, len(rs), spread(pick(rs, func(r read) float64 { return r.Total }), "%.2f"),
				spread(pick(rs, func(r read) float64 { return r.Server }), "%.2f"), spread(pick(rs, func(r read) float64 { return r.User + r.Kernel }), "%.2f"))
		}
		row("as it comes (the counted rounds)", get(st, "adomd-net8", "counted"))
		bySetting := map[string][]read{}
		var order []string
		for _, r := range get(st, "adomd-net8", "setting") {
			if _, ok := bySetting[r.Setting]; !ok {
				order = append(order, r.Setting)
			}
			bySetting[r.Setting] = append(bySetting[r.Setting], r)
		}
		for _, s := range order {
			row("`"+s+"`", bySetting[s])
		}
	}

	fmt.Println()
	fmt.Println("## What a fresh process costs the driver")
	fmt.Println()
	fmt.Println("| statement | arm | first read in the process | second read in the same process | around the process, less its own clock (middle of the counted) |")
	fmt.Println("|---|---|---|---|---|")
	for _, st := range statements {
		for _, arm := range armOrder {
			outside := middleOf(pick(get(st, arm, "counted"), func(r read) float64 { return r.Around - r.Total }))
			twice := get(st, arm, "twice in a process")
			if len(twice) == 0 {
				if len(get(st, arm, "counted")) > 0 {
					fmt.Printf("| %s | %s | | | %.2f s |\n", st, armNames[arm], outside)
				}
				continue
			}
			fmt.Printf("| %s | %s | %.2f s | %.2f s | %.2f s |\n", st, armNames[arm], twice[0].Total, twice[0].Again, outside)
		}
	}

	fmt.Println()
	fmt.Println("## What printing an undeclared cell costs the binary reader: compressed binary, three reads each after one not counted, turn about")
	fmt.Println()
	fmt.Println("| statement | not printed | printed | printed over not, by round | reader's CPU, not printed and printed |")
	fmt.Println("|---|---|---|---|---|")
	for _, st := range statements {
		var plain, printed, ratio, cpuPlain, cpuPrinted []float64
		at := map[int]float64{}
		for _, r := range get(st, "sx-xpress", "undeclared cells: not printed") {
			if r.Round > 0 {
				plain, cpuPlain = append(plain, r.Total), append(cpuPlain, r.User+r.Kernel)
				at[r.Round] = r.Total
			}
		}
		for _, r := range get(st, "sx-xpress", "undeclared cells: printed") {
			if r.Round > 0 {
				printed, cpuPrinted = append(printed, r.Total), append(cpuPrinted, r.User+r.Kernel)
				if at[r.Round] > 0 {
					ratio = append(ratio, r.Total/at[r.Round])
				}
			}
		}
		if len(printed) > 0 {
			fmt.Printf("| %s | %s s | %s s | %s | %.2f s and %.2f s |\n", st, spread(plain, "%.2f"), spread(printed, "%.2f"), spread(ratio, "%.2f"), middleOf(cpuPlain), middleOf(cpuPrinted))
		}
	}

	var props []string
	seen := map[string]bool{}
	for _, r := range reads {
		if strings.HasPrefix(r.Kind, "property: ") && !seen[r.Kind] {
			seen[r.Kind] = true
			props = append(props, r.Kind)
		}
	}
	if len(props) > 0 {
		fmt.Println()
		fmt.Println("## Properties scoot does not send today: three reads after one not counted")
		fmt.Println()
		fmt.Println("| statement | arm | property | time, middle (least to most) | server's CPU | received by scoot's sockets | rows |")
		fmt.Println("|---|---|---|---|---|---|---|")
		for _, st := range statements {
			for _, arm := range []string{"xpress", "sx-xpress"} {
				for _, p := range props {
					var rs []read
					for _, r := range get(st, arm, p) {
						if r.Round > 0 {
							rs = append(rs, r)
						}
					}
					if len(rs) == 0 {
						continue
					}
					fmt.Printf("| %s | %s | %s | %s s | %s s | %d | %d |\n", st, armNames[arm], strings.TrimPrefix(p, "property: "),
						spread(pick(rs, func(r read) float64 { return r.Total }), "%.2f"), spread(pick(rs, func(r read) float64 { return r.Server }), "%.2f"), rs[0].Wire, rs[0].Rows)
				}
			}
		}
	}

	fmt.Println()
	fmt.Println("## The types the driver handed over, by count of cells (first read)")
	fmt.Println()
	for _, st := range statements {
		for _, arm := range []string{"adomd-net8", "adomd-net48"} {
			if rs := get(st, arm, "first"); len(rs) > 0 {
				fmt.Printf("- %s, %s: %s\n", st, armNames[arm], rs[0].Types)
			}
		}
	}
}

func middleOf(v []float64) float64 {
	mid, _, _ := middle(v)
	return mid
}
