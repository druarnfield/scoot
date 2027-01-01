// The values of #578, reading against reading: scoot's text reader and its
// binary reader by bits, the same two as landed in the extract table (with
// and without #551's rulings), and Microsoft's native provider and .NET
// driver. From the cell files _native/witness.ps1 wrote.
//
//	go run ./_native/compare <directory of *.jsonl> [more directories]
//
// A cell's key is its value whatever type carries it: a double's 64 bits
// (a NaN's payload and a zero's sign with them), a date's ticks, a decimal's
// digits without its scale, a string's length and digest.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type cell struct {
	Reading   string `json:"reading"`
	Statement string `json:"statement"`
	Row       *int   `json:"row"`
	Col       *int   `json:"col"`
	Name      string `json:"name"`
	Declared  string `json:"declared"`
	Type      string `json:"type"`
	Value     string `json:"value"`
	Raw       string `json:"raw"`
	Key       string `json:"key"`
	Rows      *int   `json:"rows"`
	Error     string `json:"error"`
}

var (
	cells    = map[string]map[string]*cell{} // reading -> statement, row, col
	failures = map[string]map[string]string{}
	counts   = map[string]map[string]int{}
)

func show(c *cell) string {
	if c == nil {
		return "(no cell)"
	}
	s := strings.TrimPrefix(c.Type, "System.")
	if c.Value != "" || strings.HasSuffix(strings.ToLower(c.Type), "string") {
		v := c.Value
		if r := []rune(v); len(r) > 40 {
			v = string(r[:40]) + "…"
		}
		s += " `" + strings.NewReplacer("`", "'", "|", "\\|", "\n", "\\n", "\r", "\\r", "\t", "\\t", "\x01", "\\u0001").Replace(v) + "`"
	}
	if c.Raw != "" {
		raw := c.Raw
		if i := strings.Index(raw, "UTF-16 units:"); i >= 0 {
			raw = raw[:i+12]
		}
		s += " (" + strings.ReplaceAll(raw, "|", "\\|") + ")"
	}
	if c.Declared != "" && !strings.HasPrefix(c.Reading, "scoot-text") && !strings.HasPrefix(c.Reading, "scoot-binary") || strings.Contains(c.Reading, "landed") {
		s += " in " + strings.TrimPrefix(c.Declared, "System.")
	}
	return s
}

func place(key string) (statement, row, col string) {
	p := strings.Split(key, "\x00")
	row = strings.TrimLeft(p[1], "0")
	if row == "" {
		row = "0"
	}
	return p[0], row, strings.TrimLeft(p[2], "0")
}

// differing gives the cells two readings both have and whose keys differ,
// in order. With landed, DuckDB's column type is part of what is compared.
func differing(a, b string, landed bool) []string {
	var out []string
	for key, ca := range cells[a] {
		cb := cells[b][key]
		if cb == nil {
			continue
		}
		if ca.Key != cb.Key || landed && ca.Declared != cb.Declared {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

func both(a, b string) int {
	n := 0
	for key := range cells[a] {
		if cells[b][key] != nil {
			n++
		}
	}
	return n
}

// table prints the differing cells of several readings, a column of a
// statement shown by its first two rows.
func table(keys []string, readings ...string) {
	if len(keys) == 0 {
		fmt.Println("None.")
		return
	}
	fmt.Print("| statement | row | column |")
	for _, r := range readings {
		fmt.Print(" " + r + " |")
	}
	fmt.Print("\n|---|---|---|" + strings.Repeat("---|", len(readings)) + "\n")
	shown := map[string]int{}
	for _, key := range keys {
		statement, row, _ := place(key)
		p := strings.Split(key, "\x00")
		column := p[0] + "\x00" + p[2]
		if shown[column]++; shown[column] > 2 {
			continue
		}
		name := ""
		for _, r := range readings {
			if c := cells[r][key]; c != nil && name == "" {
				name = c.Name
			}
		}
		fmt.Printf("| %s | %s | `%s` |", statement, row, name)
		for _, r := range readings {
			fmt.Print(" " + show(cells[r][key]) + " |")
		}
		fmt.Println()
	}
	var more []string
	for column, n := range shown {
		if n > 2 {
			p := strings.Split(column, "\x00")
			more = append(more, fmt.Sprintf("%s, column %s: %d cells in all", p[0], strings.TrimLeft(p[1], "0"), n))
		}
	}
	sort.Strings(more)
	if len(more) > 0 {
		fmt.Println("\nThe same down the rows of: " + strings.Join(more, "; ") + ".")
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: compare <directory>...")
		os.Exit(2)
	}
	for _, dir := range os.Args[1:] {
		files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
		for _, file := range files {
			f, err := os.Open(file)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 1<<20), 1<<26)
			for sc.Scan() {
				var c cell
				if err := json.Unmarshal([]byte(strings.TrimPrefix(sc.Text(), "\ufeff")), &c); err != nil || c.Reading == "" {
					continue
				}
				if cells[c.Reading] == nil {
					cells[c.Reading], failures[c.Reading], counts[c.Reading] = map[string]*cell{}, map[string]string{}, map[string]int{}
				}
				switch {
				case c.Error != "":
					failures[c.Reading][c.Statement] = c.Error
				case c.Rows != nil:
					counts[c.Reading][c.Statement] = *c.Rows
				case c.Row != nil && c.Col != nil:
					cc := c
					cells[c.Reading][fmt.Sprintf("%s\x00%06d\x00%04d", c.Statement, *c.Row, *c.Col)] = &cc
				}
			}
			f.Close()
		}
	}
	var readings []string
	for r := range cells {
		readings = append(readings, r)
	}
	sort.Strings(readings)
	fmt.Println("## The readings")
	fmt.Println()
	fmt.Println("| reading | statements read | statements refused | cells |")
	fmt.Println("|---|---|---|---|")
	for _, r := range readings {
		fmt.Printf("| %s | %d | %d | %d |\n", r, len(counts[r]), len(failures[r]), len(cells[r]))
	}
	has := func(r string) bool { return len(cells[r]) > 0 }

	section := func(title, a, b string, landed bool, beside ...string) []string {
		if !has(a) || !has(b) {
			return nil
		}
		keys := differing(a, b, landed)
		fmt.Printf("\n## %s\n\n%d cells in both, %d differ.\n\n", title, both(a, b), len(keys))
		table(keys, append([]string{a, b}, beside...)...)
		return keys
	}
	bits := section("By bits: scoot's text reader against its binary reader", "scoot-text", "scoot-binary", false, "msolap-net48")
	landed := section("As landed: the extract table filled by the text reader against the one filled by the binary reader", "scoot-text-landed", "scoot-binary-landed", true)
	section("As landed, with #551's rulings switched on", "scoot-text-landed-ruled", "scoot-binary-landed-ruled", true)

	if has("scoot-text-landed") && has("scoot-binary-landed") {
		fmt.Println("\n## Where the two comparisons give different verdicts")
		fmt.Println()
		inBits, inLanded := map[string]bool{}, map[string]bool{}
		for _, k := range bits {
			inBits[k] = true
		}
		for _, k := range landed {
			inLanded[k] = true
		}
		var onlyBits, onlyLanded, unlanded []string
		for _, k := range bits {
			switch {
			case cells["scoot-text-landed"][k] == nil || cells["scoot-binary-landed"][k] == nil:
				unlanded = append(unlanded, k)
			case !inLanded[k]:
				onlyBits = append(onlyBits, k)
			}
		}
		for _, k := range landed {
			if !inBits[k] {
				onlyLanded = append(onlyLanded, k)
			}
		}
		fmt.Printf("Differ by bits and the same as landed (%d):\n\n", len(onlyBits))
		table(onlyBits, "scoot-text", "scoot-binary", "scoot-text-landed", "scoot-binary-landed")
		fmt.Printf("\nThe same by bits and differ as landed (%d):\n\n", len(onlyLanded))
		table(onlyLanded, "scoot-text", "scoot-binary", "scoot-text-landed", "scoot-binary-landed")
		fmt.Printf("\nDiffer by bits and not landed by both, so not compared as landed (%d):\n\n", len(unlanded))
		table(unlanded, "scoot-text", "scoot-binary", "scoot-text-landed", "scoot-binary-landed")
	}

	if has("msolap-net48") {
		section("The native provider against scoot's binary reader", "scoot-binary", "msolap-net48", false, "scoot-text")
		section("The native provider against scoot's text reader", "scoot-text", "msolap-net48", false, "scoot-binary")
		section("The native provider asked for `Protocol Format=XML` against as it comes", "msolap-net48", "msolap-net48-xml", false)
		section("The native provider on .NET 8 against on .NET Framework", "msolap-net48", "msolap-net8", false)
		section("The native provider against the .NET driver", "msolap-net48", "adomd-net8", false, "scoot-binary")
		section("The bytes the provider was sent, read by scoot's decoder, against what the provider handed over for them", "msolap-bytes-by-scoot", "msolap-through-relay", false)
		section("The bytes the provider was sent, read by scoot's decoder, against scoot's own binary reading", "msolap-bytes-by-scoot", "scoot-binary", false)

		fmt.Println("\n## The types the provider hands over, against the declared type and scoot's kind")
		fmt.Println()
		fmt.Println("| declared in the schema block | scoot's kind, and the binary type sent | the provider's field type | the value's .NET type | cells |")
		fmt.Println("|---|---|---|---|---|")
		types := map[string]int{}
		for key, p := range cells["msolap-net48"] {
			s := cells["scoot-binary"][key]
			if s == nil {
				continue
			}
			declared, sent := s.Declared, ""
			if declared == "" {
				declared = "none declared"
			}
			if i := strings.Index(s.Raw, "sent as "); i >= 0 {
				sent = ", " + s.Raw[i+8:]
			}
			types[fmt.Sprintf("| `%s` | %s%s | %s | %s |", declared, s.Type, sent, strings.TrimPrefix(p.Declared, "System."), strings.TrimPrefix(p.Type, "System."))]++
		}
		var lines []string
		for k, n := range types {
			lines = append(lines, fmt.Sprintf("%s %d |", k, n))
		}
		sort.Strings(lines)
		fmt.Println(strings.Join(lines, "\n"))
	}

	fmt.Println("\n## Statements a reading could not read")
	fmt.Println()
	fmt.Println("Left out where every reading was refused alike.")
	fmt.Println()
	fmt.Println("| statement | reading | what it said |")
	fmt.Println("|---|---|---|")
	statements := map[string]bool{}
	for _, r := range readings {
		for st := range failures[r] {
			statements[st] = true
		}
	}
	var names []string
	for st := range statements {
		names = append(names, st)
	}
	sort.Strings(names)
	for _, st := range names {
		read := 0
		for _, r := range readings {
			if _, ok := counts[r][st]; ok {
				read++
			}
		}
		if read == 0 {
			continue
		}
		for _, r := range readings {
			if e := failures[r][st]; e != "" {
				if len(e) > 260 {
					e = e[:260] + "…"
				}
				fmt.Printf("| %s | %s | %s |\n", st, r, strings.NewReplacer("|", "\\|", "\x01", "\\u0001", "\n", " ").Replace(e))
			} else if n, ok := counts[r][st]; ok {
				fmt.Printf("| %s | %s | read, %d rows |\n", st, r, n)
			}
		}
	}
}
