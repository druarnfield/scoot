// The values of #573 side by side: scoot's text reading, its binary reading
// and ADOMD.NET's, a cell a line, from the files _adomd/witness.ps1 wrote.
//
//	go run ./_adomd/witness <directory of *.jsonl>
//
// Two readings of a cell are the same when their keys are: the key is the
// value whatever type carries it (a double's bits, a date's ticks, a
// decimal's digits without its scale, a string's length and digest).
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

var readings = []string{"scoot-text", "scoot-binary", "adomd-net8", "adomd-net8-xml", "adomd-net48", "adomd-net48-xml"}
var titles = map[string]string{
	"scoot-text": "scoot, text", "scoot-binary": "scoot, binary", "adomd-net8": "driver, .NET 8", "adomd-net8-xml": "driver, .NET 8, `Protocol Format=XML`",
	"adomd-net48": "driver, .NET Framework", "adomd-net48-xml": "driver, .NET Framework, `Protocol Format=XML`",
}

func show(c *cell) string {
	if c == nil {
		return "(no cell)"
	}
	s := strings.TrimPrefix(c.Type, "System.")
	if c.Value != "" || c.Type == "string" || c.Type == "System.String" {
		v := c.Value
		if len([]rune(v)) > 40 {
			v = string([]rune(v)[:40]) + "…"
		}
		s += " `" + strings.NewReplacer("`", "'", "|", "\\|", "\n", "\\n", "\r", "\\r", "\t", "\\t", "\x01", "\\u0001").Replace(v) + "`"
	}
	if c.Raw != "" && !strings.Contains(c.Raw, "UTF-16 units") {
		s += " (" + strings.ReplaceAll(c.Raw, "|", "\\|") + ")"
	} else if strings.Contains(c.Raw, "UTF-16 units") {
		s += " (" + strings.SplitN(c.Raw, ":", 2)[0] + ")"
	}
	return s
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: witness <directory>")
		os.Exit(2)
	}
	files, _ := filepath.Glob(filepath.Join(os.Args[1], "*.jsonl"))
	cells := map[string]map[string]*cell{} // statement, row, col -> reading
	errors := map[string]map[string]string{}
	rows := map[string]map[string]int{}
	var order []string
	var statements []string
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
			if err := json.Unmarshal([]byte(strings.TrimPrefix(sc.Text(), "\ufeff")), &c); err != nil {
				fmt.Fprintln(os.Stderr, file, "holds a line that is not JSON:", err)
				os.Exit(1)
			}
			if errors[c.Statement] == nil {
				errors[c.Statement], rows[c.Statement] = map[string]string{}, map[string]int{}
				statements = append(statements, c.Statement)
			}
			switch {
			case c.Error != "":
				errors[c.Statement][c.Reading] = c.Error
			case c.Rows != nil:
				rows[c.Statement][c.Reading] = *c.Rows
			default:
				key := fmt.Sprintf("%s\x00%06d\x00%04d", c.Statement, *c.Row, *c.Col)
				if cells[key] == nil {
					cells[key] = map[string]*cell{}
					order = append(order, key)
				}
				// A NaN is a NaN, whatever its payload.
				if strings.HasPrefix(c.Key, "f:") && c.Value == "NaN" {
					c.Key = "f:NaN"
				}
				cells[key][c.Reading] = &c
			}
		}
		f.Close()
	}
	sort.Strings(order)
	sort.Strings(statements)

	head := "| statement | row | column |"
	rule := "|---|---|---|"
	for _, r := range readings {
		head += " " + titles[r] + " |"
		rule += "---|"
	}
	line := func(key string) string {
		parts := strings.Split(key, "\x00")
		c := cells[key]
		name := ""
		for _, r := range readings {
			if c[r] != nil {
				name = c[r].Name
				break
			}
		}
		row := strings.TrimLeft(parts[1], "0")
		if row == "" {
			row = "0"
		}
		s := fmt.Sprintf("| %s | %s | `%s` |", parts[0], row, name)
		for _, r := range readings {
			s += " " + show(c[r]) + " |"
		}
		return s
	}

	same, differ := 0, 0
	var differing []string
	pairs := map[string]int{} // how each pair of readings compares
	types := map[string]int{}
	for _, key := range order {
		c := cells[key]
		keys := map[string]bool{}
		for _, r := range readings {
			if c[r] != nil {
				keys[c[r].Key] = true
			} else if errors[strings.Split(key, "\x00")[0]][r] == "" {
				keys["(no cell)"] = true
			}
		}
		if len(keys) <= 1 {
			same++
		} else {
			differ++
			differing = append(differing, key)
		}
		for i, a := range readings {
			for _, b := range readings[i+1:] {
				if c[a] != nil && c[b] != nil && c[a].Key != c[b].Key {
					pairs[a+" against "+b]++
				}
			}
		}
		if s, d := c["scoot-binary"], c["adomd-net8"]; s != nil && d != nil {
			declared := s.Declared
			if declared == "" {
				declared = "none declared"
			}
			types[fmt.Sprintf("| `%s` | %s | %s | %s |", declared, s.Type, strings.TrimPrefix(d.Declared, "System."), strings.TrimPrefix(d.Type, "System."))]++
		}
	}
	fmt.Printf("%d statements, %d cells read by more than one reading: %d the same in every reading that has the cell, %d not.\n\n", len(statements), len(order), same, differ)

	fmt.Println("## Every cell that is not the same in every reading")
	fmt.Println()
	fmt.Println(head)
	fmt.Println(rule)
	// A column that differs down its rows is shown by its first two.
	shown := map[string]int{}
	for _, key := range differing {
		parts := strings.Split(key, "\x00")
		column := parts[0] + "\x00" + parts[2]
		if shown[column]++; shown[column] <= 2 {
			fmt.Println(line(key))
		}
	}
	for _, key := range differing {
		parts := strings.Split(key, "\x00")
		column := parts[0] + "\x00" + parts[2]
		if n := shown[column]; n > 2 {
			fmt.Printf("\nThe same difference runs down that column of %s: %d cells in all.\n", parts[0], n)
			shown[column] = 0
		}
	}
	fmt.Println()
	fmt.Println("## How many cells differ between two readings")
	fmt.Println()
	var names []string
	for k := range pairs {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Printf("- %s: %d\n", k, pairs[k])
	}
	if len(names) == 0 {
		fmt.Println("None.")
	}

	fmt.Println()
	fmt.Println("## Statements a reading could not read")
	fmt.Println()
	fmt.Println("Where every reading was refused, the server's words are given once; where only some were, each is given.")
	fmt.Println()
	fmt.Println("| statement | reading | what it said |")
	fmt.Println("|---|---|---|")
	for _, st := range statements {
		if len(errors[st]) == 0 {
			continue
		}
		clean := func(e string) string {
			return strings.NewReplacer("|", "\\|", "\x01", "\\u0001", "\n", " ").Replace(e)
		}
		if len(errors[st]) == len(readings) {
			fmt.Printf("| %s | all six | %s |\n", st, clean(errors[st]["adomd-net8"]))
			continue
		}
		for _, r := range readings {
			if e := errors[st][r]; e != "" {
				fmt.Printf("| %s | %s | %s |\n", st, titles[r], clean(e))
			} else {
				fmt.Printf("| %s | %s | read, %d rows |\n", st, titles[r], rows[st][r])
			}
		}
	}
	fmt.Println()
	fmt.Println("## Rows read, where the readings do not agree on the count")
	fmt.Println()
	for _, st := range statements {
		counts := map[int]bool{}
		for _, n := range rows[st] {
			counts[n] = true
		}
		if len(counts) > 1 {
			fmt.Printf("- %s: %v\n", st, rows[st])
		}
	}

	fmt.Println()
	fmt.Println("## The types the driver hands over, against the type the server declared and scoot's kind (.NET 8, as it comes)")
	fmt.Println()
	fmt.Println("| declared in the schema block | scoot's kind (binary reading) | the driver's field type | the value's .NET type | cells |")
	fmt.Println("|---|---|---|---|---|")
	names = names[:0]
	for k := range types {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Printf("%s %d |\n", k, types[k])
	}

	fmt.Println()
	fmt.Println("## The cases the ticket names")
	fmt.Println()
	fmt.Println(head)
	fmt.Println(rule)
	wanted := []string{"d_negzero", "p_csng", "p_ctl", "s_ctl", "p_null", "[blank]", "p_cdec", "p_cur", "c_eight", "c_third", "c_four", "c_max", "p_int", "p_dbl", "p_date", "p_bool", "p_str", "t_ms1", "t_ms789", "t_third_ms", "p_ms", "MEMBER_VALUE", "Day Name", "mix"}
	for _, key := range order {
		c := cells[key]
		var name string
		for _, r := range readings {
			if c[r] != nil {
				name = c[r].Name
			}
		}
		parts := strings.Split(key, "\x00")
		if parts[0] == "mdx-properties" && parts[1] > "000002" {
			continue
		}
		for _, w := range wanted {
			if strings.Contains(name, w) {
				fmt.Println(line(key))
				break
			}
		}
	}
}
