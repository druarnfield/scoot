package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

const width = 118

func (r *result) print(w io.Writer, table bool) {
	p := func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) }
	p("%s, sheet %q", r.file, r.sheet)
	if len(r.problems) > 0 {
		p("  FAILS, and nothing is loaded:")
		for i, s := range r.problems {
			if i == 20 {
				p("  - and %d more", len(r.problems)-20)
				break
			}
			p("  - %s.", s)
		}
		if len(r.lines) == 0 {
			return
		}
		p("")
	}
	at := fmt.Sprintf("row %d", r.headerRow)
	if r.headerRows > 1 {
		at = fmt.Sprintf("rows %d to %d", r.headerRow, r.headerRow+r.headerRows-1)
	}
	if r.bounds != "" {
		at += ", within " + r.bounds
	}
	p("  %s read. The header is on %s.", count(len(r.rows), "row"), at)
	p("")
	p("  COLUMNS")
	nw := 0
	for _, pl := range r.places {
		nw = max(nw, len(pl.Name))
	}
	for i, pl := range r.places {
		eg := ""
		for _, row := range r.rows {
			if row[i] != "" {
				eg = row[i]
				break
			}
		}
		if pl.FillDown {
			pl.from += ", filled down"
		}
		p("  %-*s  %-8s  %-44s  %s", nw, pl.Name, pl.Type, clip(pl.from, 44), clip(eg, 28))
	}
	if len(r.unread) > 0 {
		p("  Not read: %s", strings.Join(r.unread, ", "))
	}
	for _, n := range r.notes {
		p("  %s.", strings.TrimSuffix(n, "."))
	}
	p("")
	if table {
		r.table(w)
		r.dropped(w)
		return
	}
	run := 0
	for i, l := range r.lines {
		if l.what != "read" {
			run = 0
		}
		text := ""
		switch l.what {
		case "read":
			run++
			left := 0
			for _, m := range r.lines[i:] {
				if m.what != "read" {
					break
				}
				left++
			}
			if run == 4 && left > 1 {
				p("   ...            %d more rows read", left)
			}
			if run > 3 && !(run == 4 && left == 1) {
				continue
			}
			text = join(l.values)
		case "heading":
			text = l.why
		case "blank":
			if i > 0 && r.lines[i-1].what == "blank" {
				continue
			}
			end := i
			for end+1 < len(r.lines) && r.lines[end+1].what == "blank" {
				end++
			}
			if text = l.why; end > i {
				text = strings.TrimSpace(fmt.Sprintf("to row %d  %s", r.lines[end].row, text))
			}
		case "header", "below":
			text = l.why
		default:
			text = l.why
			if len(l.values) > 0 {
				text += ":  " + join(l.values)
			}
		}
		p("%s", strings.TrimRight(fmt.Sprintf("  %4d  %-8s  %s", l.row, l.what, clip(text, width-18)), " "))
	}
}

func join(v []string) string {
	out := []string{}
	for _, s := range v {
		out = append(out, clip(s, 20))
	}
	return strings.Join(out, " | ")
}

func (r *result) table(w io.Writer) {
	n, ws, used := 0, []int{}, 6
	for i, pl := range r.places {
		cw := len(pl.Name)
		for _, row := range r.rows[:min(8, len(r.rows))] {
			cw = max(cw, utf8.RuneCountInString(clip(row[i], 22)))
		}
		if used+cw+2 > width {
			break
		}
		ws, used, n = append(ws, cw), used+cw+2, n+1
	}
	head := "   row"
	for i := range n {
		head += fmt.Sprintf("  %-*s", ws[i], r.places[i].Name)
	}
	if n < len(r.places) {
		head += fmt.Sprintf("  +%d", len(r.places)-n)
	}
	fmt.Fprintln(w, head)
	k := 0
	for _, l := range r.lines {
		if l.what != "read" {
			continue
		}
		if k++; k > 8 {
			fmt.Fprintf(w, "   ...  %d more\n", len(r.rows)-8)
			break
		}
		s := fmt.Sprintf("  %4d", l.row)
		for i := range n {
			s += fmt.Sprintf("  %-*s", ws[i], clip(l.values[i], 22))
		}
		fmt.Fprintln(w, strings.TrimRight(s, " "))
	}
}

func (r *result) dropped(w io.Writer) {
	fmt.Fprintln(w, "\n  ROWS NOT READ")
	var order []string
	rows, eg := map[string][]string{}, map[string]string{}
	for _, l := range r.lines {
		if l.what == "read" || l.what == "header" && l.why == "" {
			continue
		}
		k := l.what
		if l.what == "dropped" || l.what == "blank" && l.why != "" || l.what == "end" {
			k, _, _ = strings.Cut(l.why, ":  ")
		}
		if !slices.Contains(order, k) {
			order = append(order, k)
			eg[k] = join(l.values)
			if _, rest, ok := strings.Cut(l.why, ":  "); ok {
				eg[k] = rest
			} else if l.what == "heading" {
				eg[k] = l.why
			}
		}
		rows[k] = append(rows[k], fmt.Sprint(l.row))
	}
	for _, k := range order {
		fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("  %-32s  rows %-28s  %s", k, clip(strings.Join(rows[k], ", "), 28), clip(eg[k], 46)), " "))
	}
}

func count(n int, s string) string {
	if n != 1 {
		s += "s"
	}
	return fmt.Sprintf("%d %s", n, s)
}
