// PROTOTYPE (#347), throwaway: how an author declares a messy Excel read, and
// sees what scoot would read. See README.md.
package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var roots = []string{"../messy-workbooks/workbooks", "extra", "unseen", "example"}

func find(pattern string) (files, locks []string) {
	for _, r := range roots {
		f, l := matching(r, pattern)
		files, locks = append(files, f...), append(locks, l...)
	}
	return
}

func main() {
	a := os.Args[1:]
	table := slices.Contains(a, "-table")
	a = slices.DeleteFunc(a, func(s string) bool { return s == "-table" })
	switch {
	case len(a) >= 2 && a[0] == "suggest":
		h := hints{}
		for i := 2; i+1 < len(a); i += 2 {
			switch a[i] {
			case "--sheet":
				h.sheet = a[i+1]
			case "--header":
				h.header = a[i+1]
			case "--range":
				h.rng = a[i+1]
			}
		}
		text, err := suggest(a[1], h)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Print(text)
	case len(a) == 1 && a[0] == "score":
		score()
	case len(a) == 2 && a[0] == "preview":
		ps, _ := filepath.Glob("pipelines/" + a[1] + ".yaml")
		for _, f := range ps {
			preview(os.Stdout, f, table)
		}
		if len(ps) == 0 {
			fmt.Println("no such pipeline; see pipelines/")
		}
	case len(a) == 3 && a[0] == "preview":
		name := a[1]
		if !strings.Contains(name, "/") {
			name = "pipelines/" + name + ".yaml"
		}
		preview(os.Stdout, name, table, a[2])
	case len(a) == 2 && a[0] == "look":
		look(a[1])
	case len(a) == 1 && a[0] == "check":
		check()
	case len(a) == 1 && a[0] == "gallery":
		gallery()
	case len(a) == 1 && a[0] == "extra":
		extra()
	default:
		fmt.Println(`go run . preview <pipeline> [-table]   what scoot would read; -table shows the table alone
go run . preview <pipeline> <file>     the same over one file
go run . suggest <workbook> [--sheet S] [--range B:E] [--header 3:4]   a first draft of the declaration
go run . score                         every draft against the table expected
go run . look <workbook>               the sheets and their first rows, before anything is declared
go run . check                         every pipeline against the table expected of it
go run . gallery                       writes GALLERY.md`)
	}
}

func preview(w io.Writer, file string, table bool, only ...string) {
	p, err := load(file)
	if err != nil {
		fmt.Fprintln(w, err)
		return
	}
	files, locks := find(p.Files)
	if len(only) > 0 {
		files, locks = only, nil
	}
	if len(files) == 0 {
		fmt.Fprintf(w, "No file matches %s.\n", p.Files)
	}
	for i, f := range files {
		if i > 0 {
			fmt.Fprintln(w)
		}
		rs, err := read(p, f)
		if err != nil {
			fmt.Fprintf(w, "%s\n  FAILS  %v.\n", filepath.Base(f), err)
			continue
		}
		for j, r := range rs {
			if j > 0 {
				fmt.Fprintln(w)
			}
			r.file = filepath.Base(f)
			r.print(w, table)
		}
	}
	for _, l := range locks {
		fmt.Fprintf(w, "\n%s\n  passed over: the lock file Excel keeps while the workbook is open.\n", filepath.Base(l))
	}
}

func look(name string) {
	files, _ := find(name)
	for _, file := range files {
		f, b, err := openBook(file, os.Getenv("PAYROLL_PASSWORD"))
		if err != nil {
			fmt.Printf("%s: %v\n", name, err)
			continue
		}
		fmt.Println(filepath.Base(file))
		for _, s := range f.GetSheetList() {
			g, _ := readGrid(f, b, s)
			hidden := ""
			if v, _ := f.GetSheetVisible(s); !v {
				hidden = ", hidden"
			}
			fmt.Printf("\n  sheet %q, %d rows%s\n", s, len(g.shown), hidden)
			for r := 1; r <= min(len(g.shown), 12); r++ {
				cs := []string{}
				for c := range g.shown[r-1] {
					if v := g.show(r, c+1); v != "" && len(cs) < 7 {
						cs = append(cs, letter(c+1)+" "+clip(v, 18))
					}
				}
				fmt.Printf("  %4d  %s\n", r, strings.Join(cs, "   "))
			}
		}
	}
}

func check() {
	bad := 0
	ps, _ := filepath.Glob("pipelines/*.yaml")
	for _, f := range ps {
		p, err := load(f)
		if err != nil {
			fmt.Println("NO LOAD ", err)
			bad++
			continue
		}
		files, _ := find(p.Files)
		for _, file := range files {
			stem := strings.TrimSuffix(file, filepath.Ext(file))
			want, table := "", strings.TrimSuffix(strings.TrimPrefix(p.Name, "strict-"), "-strict")
			for _, s := range []string{stem + ".expected.csv", stem + "." + table + ".expected.csv"} {
				if _, err := os.Stat(s); err == nil {
					want = s
				}
			}
			rs, err := read(p, file)
			var probs []string
			var got [][]string
			if err != nil {
				probs = []string{err.Error()}
			}
			var names []string
			for _, r := range rs {
				probs = append(probs, r.problems...)
				got = append(got, r.rows...)
				names = names[:0]
				for _, pl := range r.places {
					names = append(names, pl.Name)
				}
			}
			label := fmt.Sprintf("%-24s %s", p.Name, filepath.Base(file))
			switch {
			case want == "":
				if len(probs) == 0 {
					fmt.Println("NO FAIL ", label, len(got), "rows")
					bad++
				} else {
					fmt.Println("fails   ", label, "—", strings.Join(probs, " // "))
				}
			case len(probs) > 0:
				fmt.Println("DIFFERS ", label, probs)
				bad++
			default:
				h, _ := os.Open(want)
				exp, _ := csv.NewReader(h).ReadAll()
				d := diff(exp, append([][]string{names}, got...))
				if d != "" {
					bad++
					fmt.Println("DIFFERS ", label, d)
				} else {
					fmt.Println("same    ", label, len(got), "rows,", len(names), "columns")
				}
			}
		}
	}
	fmt.Println(bad, "not as expected")
}

func diff(want, got [][]string) string {
	if len(want) != len(got) {
		return fmt.Sprintf("%d rows wanted, %d read", len(want)-1, len(got)-1)
	}
	for i := range want {
		for j := range want[i] {
			if j >= len(got[i]) {
				return "fewer columns"
			}
			a, b := want[i][j], got[i][j]
			if x, err := strconv.ParseFloat(a, 64); err == nil && !strings.HasPrefix(a, "0") {
				a = number(x)
			}
			if a != b && a+" 00:00:00" != b {
				return fmt.Sprintf("row %d %s: wanted %q, read %q", i, want[0][j], a, b)
			}
		}
	}
	return ""
}
