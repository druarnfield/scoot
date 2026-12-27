package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// PROTOTYPE. A draft for a person to check: every guess is made here, once, and
// is written down. Nothing here is used when a pipeline runs.

type hints struct{ sheet, rng, header string } // header: 3, or 3:4

type draftCol struct {
	name, typ, header, note string
	col                     int
	letter, fill            bool
	formats, nulls          []string
	extra                   string // heading_in, right_of
}

var (
	numeric  = regexp.MustCompile(`^[-(£$€]*[\d][\d,. ]*[%)-]*$`)
	dateish  = regexp.MustCompile(`^(\d{1,4}[/-]\d{1,2}[/-]\d{1,4}|\d{1,2}[ -][A-Za-z]{3,9}([ -]\d{2,4})?)( \d{1,2}:\d\d(:\d\d)?)?$`)
	duration = regexp.MustCompile(`^\d+:\d\d(:\d\d)?$`)
	totalish = regexp.MustCompile(`(?i)^(grand |sub-?|sub )?totals?\b`)
	refs     = regexp.MustCompile(`\$?[A-Z]{1,3}(\$?)(\d+)`)
	monthly  = regexp.MustCompile(`(?i)\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*[ -]+(20\d\d)\b`)
	nullish  = []string{"-", "n/a", "na", "tbc", "tba", "null", "none", "nil", "?"}
)

var unit = regexp.MustCompile(`^[£$€]0+$`) // £000 in a header

func looksText(s string) bool {
	return s != "" && (unit.MatchString(s) || !numeric.MatchString(s) && !dateish.MatchString(s))
}

// findHeader scores each window of one to three rows of text by how many
// different names it gives, less one for each row more than the first.
func (g *grid) findHeader() (row, depth, score int) {
	for r := g.r1; r <= min(g.r2, len(g.shown)); r++ {
	depth:
		for n := 1; n <= 3; n++ {
			for i := r; i < r+n; i++ {
				any := false
				for c := g.c1; i <= len(g.shown) && c <= min(g.c2, len(g.shown[i-1])); c++ {
					v := g.show(i, c)
					any = any || v != ""
					if v != "" && !looksText(v) {
						break depth
					}
				}
				if !any {
					break depth
				}
			}
			hs, names, below := g.headers(r, n), map[string]bool{}, false
			for c, h := range hs {
				names[h] = true
				for i := r + n; i < r+n+3; i++ {
					below = below || g.show(i, c) != "" && !looksText(g.show(i, c))
				}
			}
			if s := len(names) - (n - 1); below && len(names) > 1 && (s > score || s == score && n < depth) {
				row, depth, score = r, n, s
			}
		}
	}
	return
}

func plain(h string) string {
	h = strings.ReplaceAll(squash(h), "%", " pct ")
	var parts []string
	for _, w := range regexp.MustCompile(`[^\pL\pN]+`).Split(strings.ToLower(h), -1) {
		if w != "" && w != "000" {
			parts = append(parts, w)
		}
	}
	return strings.Join(parts, "_")
}

func quote(s string) string {
	if s == "" || strings.ContainsAny(s, `:#*&!|>'"%@{}[],`+"`") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "?") || slices.Contains([]string{"null", "yes", "no", "true", "false", "~"}, strings.ToLower(s)) || numeric.MatchString(s) {
		return strconv.Quote(s)
	}
	return s
}

func quoteAll(ss []string) string {
	q := []string{}
	for _, s := range ss {
		q = append(q, quote(s))
	}
	return strings.Join(q, ", ")
}

func suggest(pattern string, h hints) (string, error) {
	files, _ := find(pattern)
	if len(files) == 0 {
		return "", fmt.Errorf("no file matches %s", pattern)
	}
	file := files[len(files)-1]
	f, b, err := openBook(file, os.Getenv("PAYROLL_PASSWORD"))
	if err != nil {
		return "", fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	defer f.Close()
	raw, _ := os.ReadFile(file)
	locked := raw[0] == 0xD0

	// The sheet: the one asked for, else the one whose header has the most names.
	type cand struct {
		g             *grid
		row, n, score int
	}
	var cs []cand
	for _, s := range f.GetSheetList() {
		if v, _ := f.GetSheetVisible(s); h.sheet == "" && !v || h.sheet != "" && !like(h.sheet, s) {
			continue
		}
		g, err := readGrid(f, b, s)
		if err != nil {
			return "", err
		}
		if h.rng != "" {
			if err := g.bound(h.rng); err != nil {
				return "", err
			}
		}
		if h.header != "" {
			from, to := 0, 0
			if n, _ := fmt.Sscanf(h.header, "%d:%d", &from, &to); n == 1 {
				to = from
			}
			cs = append(cs, cand{g, from, to - from + 1, 1})
		} else if r, n, sc := g.findHeader(); sc > 0 {
			cs = append(cs, cand{g, r, n, sc})
		}
	}
	if len(cs) == 0 {
		return "", fmt.Errorf("found no row that looks like a header. If there is one, say where: --header 3, or --header 3:4 for two rows")
	}
	best := cs[0]
	for _, c := range cs {
		if c.score > best.score {
			best = c
		}
	}
	g, row, depth := best.g, best.row, best.n
	hs := g.headers(row, depth)

	var top []string // comments at the head
	var ex []string  // lines under excel:
	addEx := func(f string, a ...any) { ex = append(ex, "  "+fmt.Sprintf(f, a...)) }

	// Sheets alike in name and header are read together.
	var alike, others []string
	for _, c := range cs {
		if fmt.Sprint(c.g.headers(c.row, c.n)) == fmt.Sprint(hs) {
			alike = append(alike, c.g.sheet)
		} else {
			others = append(others, c.g.sheet)
		}
	}
	tables, _ := f.GetTables(g.sheet)
	named := ""
	for _, n := range f.GetDefinedName() {
		s, ref, _ := strings.Cut(n.RefersTo, "!")
		if t := (&grid{}); strings.Trim(s, "'") == g.sheet && n.Scope == "Workbook" && !strings.HasPrefix(n.Name, "_") && t.bound(ref) == nil && t.r1 == row {
			named = n.Name
			g.bound(ref)
		}
	}
	switch prefix := commonPrefix(alike); {
	case len(tables) > 0 && h.rng == "":
		addEx("excel_table: %s", tables[0].Name)
		g.bound(tables[0].Range)
	case named != "" && h.rng == "":
		addEx("named_range: %s", named)
	case len(alike) > 1 && len(prefix) > 2:
		addEx("sheets: %s", quote(prefix+"*"))
		top = append(top, fmt.Sprintf("%d sheets have the same header and are read together: %s.", len(alike), strings.Join(alike, ", ")))
	case len(f.GetSheetList()) > 1:
		addEx("sheet: %s", quote(g.sheet))
	}
	if len(others) > 0 && h.sheet == "" {
		top = append(top, fmt.Sprintf("Other sheets look like tables too: %s. For one of those, give --sheet.", strings.Join(others, ", ")))
	}
	if h.rng != "" {
		addEx("range: %s", h.rng)
	}
	if locked {
		addEx("password: {env: WORKBOOK_PASSWORD}  # name the variable that holds it")
	}
	if depth > 1 {
		addEx("header_rows: %d", depth)
	}

	// What each row under the header is.
	last := min(g.r2, len(g.shown))
	var cols []int
	for c := range hs {
		cols = append(cols, c)
	}
	slices.Sort(cols)
	first, end := cols[0], cols[len(cols)-1]
	for i := 1; i < len(cols); i++ {
		if cols[i] > cols[i-1]+1 {
			blank := true
			for r := row; r <= last; r++ {
				blank = blank && g.show(r, cols[i-1]+1) == ""
			}
			if blank && h.rng == "" {
				top = append(top, fmt.Sprintf("Column %s is empty. If there is a table on each side of it, give --range, such as %s:%s.", letter(cols[i-1]+1), letter(cols[0]), letter(cols[i-1])))
			}
		}
	}
	filled := func(r int) (at []int) {
		for c := first; c <= end; c++ {
			if g.show(r, c) != "" {
				at = append(at, c)
			}
		}
		return
	}
	var data, summary []int
	second := false
	single := map[int][]int{} // rows with one cell filled, by its column
	repeats := func(r int) bool {
		for i := range depth {
			same := true
			for _, c := range filled(r) {
				same = same && g.show(r, c) == g.show(row+i, c)
			}
			if same {
				return true
			}
		}
		return false
	}
	derived := func(r int) bool {
		for c := first; c <= end; c++ {
			if fm := g.formulas[addr(c, r)]; strings.Contains(fm, "SUBTOTAL(") {
				return true
			}
			for _, m := range refs.FindAllStringSubmatch(g.formulas[addr(c, r)], -1) {
				if n, _ := strconv.Atoi(m[2]); m[1] == "" && n != r {
					return true
				}
			}
		}
		return false
	}
	isTotal := func(r int) bool {
		for _, c := range filled(r) {
			if v := g.show(r, c); looksText(v) {
				return totalish.MatchString(v) && len(filled(r)) < len(cols)
			}
		}
		return false
	}
	// A row of text where the rows above hold numbers starts another table.
	for r := row + depth + 1; r <= last; r++ {
		at, n := filled(r), 0
		for _, c := range at {
			if !looksText(g.show(r, c)) {
				n = -99
			} else if v := g.show(row+depth, c); v != "" && !looksText(v) {
				n++
			}
		}
		if n >= 2 && !repeats(r) {
			from := r
			for from > row+depth && len(filled(from-1)) > 0 {
				from--
			}
			bottom, right := last, at[len(at)-1]
			top = append(top, fmt.Sprintf("Another table seems to start on row %d. For that one, give --range %s:%s.", r, addr(at[0], from), addr(right, bottom)))
			last = from - 1
			second = true
			break
		}
	}
	var der []int
	for r := row + depth; r <= last; r++ {
		if len(filled(r)) > 0 && derived(r) {
			der = append(der, r)
		}
	}
	for r := row + depth; r <= last; r++ {
		at := filled(r)
		switch {
		case len(at) == 0 || repeats(r):
		case isTotal(r) || slices.Contains(der, r) && len(der) < (last-row)/2:
			summary = append(summary, r)
		case len(at) == 1:
			single[at[0]] = append(single[at[0]], r)
		default:
			data = append(data, r)
		}
	}
	if len(data) == 0 {
		return "", fmt.Errorf("sheet %q: a header on row %d, and no rows of data under it. Try --sheet or --range", g.sheet, row)
	}
	lastData := data[len(data)-1]

	// Headings: one cell alone, in one column, with data after it.
	headCol, heads := 0, []string{}
	for c, rs := range single {
		var with []string
		for i, r := range rs {
			next := last + 1
			if i+1 < len(rs) {
				next = rs[i+1]
			}
			if slices.ContainsFunc(data, func(d int) bool { return d > r && d < next }) {
				with = append(with, g.show(r, c))
			}
		}
		if len(with) > len(heads) {
			headCol, heads = c, with
		}
	}
	if len(heads) > 0 && row > 1 && len(filled(row-1)) == 1 && filled(row - 1)[0] == headCol {
		heads = append([]string{g.show(row-1, headCol)}, heads...)
	}
	if len(heads) < 2 {
		headCol = 0
	}

	headLike := ""
	if p := commonPrefix(heads); headCol > 0 && len(p) > 2 {
		headLike = p + "*"
	}

	// Labels above the table with a value beside them.
	var out []draftCol
	for r := 1; r < row; r++ {
		for c := g.c1; c <= min(g.c2, len(g.shown[r-1])); c++ {
			if v := g.show(r, c); strings.HasSuffix(v, ":") && g.show(r, c+1) != "" {
				out = append(out, draftCol{name: plain(v), typ: "text", extra: "right_of: " + strconv.Quote(v)})
			}
		}
	}

	fill := func(c int) int {
		n := 0
		for _, r := range data {
			if g.show(r, c) != "" {
				n++
			}
		}
		return n
	}
	full := func(c int) bool { return fill(c) == len(data) }
	firstFull := 0
	for _, c := range cols {
		if full(c) && firstFull == 0 {
			firstFull = c
		}
	}
	d1904 := g.date1904
	uses := map[string]int{}
	seenHeader := map[string]int{}
	for _, c := range cols {
		seenHeader[strings.ToLower(hs[c])]++
	}
	var bookNulls []string
	var stray []string
	for c := first; c <= max(end, len(g.shown[data[0]-1])+3) && c <= g.c2; c++ {
		hd, headed := hs[c]
		if !headed && fill(c)*2 < len(data) {
			if fill(c) > 0 {
				stray = append(stray, fmt.Sprintf("%s has text in %d rows and no header, and is left out.", letter(c), fill(c)))
			}
			continue
		}
		if at := addr(c, data[0]); headed && totalish.MatchString(hd) && g.formulas[at] != "" {
			stray = append(stray, fmt.Sprintf("%s %q is worked out from the other columns, and is left out.", letter(c), hd))
			continue
		}
		k := draftCol{col: c, header: hd}
		if !headed {
			k.name, k.letter, k.note = "column_"+strings.ToLower(letter(c)), true, "no header: give it a name"
		} else {
			k.name = plain(hd)
			if m := monthly.FindString(hd); m != "" {
				if short := plain(strings.Replace(hd, m, "", 1)); short != "" {
					k.name = short
				}
				k.header = strings.Replace(hd, m, "* 20??", 1)
				k.note = "* 20?? is " + m + " in this file"
			}
			k.letter = seenHeader[strings.ToLower(hd)] > 1
			if k.letter {
				k.note = "another column has this header: check which is which"
			}
			if ruleName(k.header) == k.name && !k.letter {
				k.header = ""
			}
		}
		if uses[k.name]++; uses[k.name] > 1 {
			k.name = fmt.Sprintf("%s_%d", k.name, uses[k.name])
			if k.header == "" {
				k.header = hd
			}
		}
		g.guessType(&k, data, d1904, &bookNulls)
		if fill(c) == 0 {
			k.note = "empty in this file"
		}
		if c < firstFull && !full(c) && fill(c) > 0 && g.show(data[0], c) != "" && k.typ == "text" {
			k.fill = true
			k.note = "blanks take the value above: check that is meant"
		}
		if c == headCol {
			like := ""
			if headLike != "" {
				like = ", like: " + quote(headLike)
			}
			out = append(out, draftCol{name: "section", typ: "text", extra: "heading_in: " + k.name + like, note: "from headings such as " + strconv.Quote(clip(heads[0], 30))})
		}
		out = append(out, k)
	}

	for _, c := range cs {
		if c.g == g || !slices.Contains(alike, c.g.sheet) {
			continue
		}
		for r := c.row + c.n; r <= len(c.g.raw); r++ {
			for _, col := range cols {
				if v := c.g.store(r, col); (slices.Contains(excelErrors, v) || slices.Contains(nullish, strings.ToLower(v))) && !slices.Contains(bookNulls, v) {
					bookNulls = append(bookNulls, v)
				}
			}
		}
	}

	// The columns every row has: always filled, those a total leaves blank first.
	var keys []draftCol
	for _, want := range []bool{true, false} {
		for _, k := range out {
			if k.col == 0 || k.fill || !full(k.col) || slices.ContainsFunc(keys, func(o draftCol) bool { return o.col == k.col }) || len(keys) >= 1 {
				continue
			}
			inSummary := slices.ContainsFunc(summary, func(r int) bool { return g.show(r, k.col) != "" })
			if (inSummary || len(summary) == 0) != want && (want == true || len(keys) == 0) {
				keys = append(keys, k)
			}
		}
	}
	// A heading looks like a row with only its own column, so both must be there.
	if headCol > 0 && len(keys) == 1 {
		for _, k := range out {
			if k.col > headCol && full(k.col) && k.col != keys[0].col {
				keys = append(keys, k)
				break
			}
		}
	}
	slices.SortFunc(keys, func(a, b draftCol) int { return a.col - b.col })
	var kn []string
	for _, k := range keys {
		kn = append(kn, k.name)
	}
	if len(kn) == 0 {
		addEx("every_row_has: []  # no column is filled on every row: choose one")
	} else {
		addEx("every_row_has: [%s]  # filled on every row of this file: check it always will be", strings.Join(kn, ", "))
	}

	// Rows to drop, by the first text in each total row; and where it ends.
	var labels []string
	unlabelled := false
	for _, r := range summary {
		l := ""
		for _, c := range filled(r) {
			if v := g.show(r, c); l == "" && looksText(v) && !slices.Contains(excelErrors, v) {
				l = v
			}
		}
		if l == "" {
			unlabelled = true
		} else if !slices.Contains(labels, l) {
			labels = append(labels, l)
		}
	}
	starts := 0
	for _, l := range labels {
		if strings.HasPrefix(l, "Total ") {
			starts++
		}
	}
	if starts > 1 {
		labels = append([]string{"Total *"}, slices.DeleteFunc(labels, func(l string) bool { return strings.HasPrefix(l, "Total ") })...)
	}
	gap, loose := false, ""
	for r := data[0]; r < lastData; r++ {
		gap = gap || len(filled(r)) == 0
	}
	for r := lastData + 1; r <= last; r++ {
		if at := filled(r); len(at) == 1 && (at[0] != headCol || headLike != "" && !like(headLike, g.show(r, at[0]))) && !slices.Contains(summary, r) && loose == "" {
			loose = g.show(r, at[0])
		}
	}
	// The last total, where it stands once below the data, is the better end.
	if n := len(labels); n > 0 && (loose != "" || second) {
		l, times := labels[n-1], 0
		for _, r := range summary {
			for _, c := range filled(r) {
				if like(l, g.show(r, c)) {
					times++
					if r < lastData {
						times = 99
					}
				}
			}
		}
		if times == 1 {
			loose, labels, gap = l, labels[:n-1], true
		}
	}
	if len(labels) > 0 {
		addEx("drop_rows: [%s]", quoteAll(labels))
	}
	switch {
	case (loose != "" || unlabelled) && !gap && lastData < last && len(filled(lastData+1)) == 0:
		addEx("ends_at_blank_row: true")
	case loose != "":
		addEx("ends_at: %s", quote(loose))
	}
	if len(bookNulls) > 0 {
		addEx("null_words: [%s]  # these load as null: check that is meant", quoteAll(bookNulls))
	}

	name := regexp.MustCompile(`20\d\d(-\d\d)?|week-\d+`).ReplaceAllString(filepath.Base(file), "*")
	var y strings.Builder
	fmt.Fprintf(&y, "# A draft from %s, sheet %q. Check it with scoot preview.\n", filepath.Base(file), g.sheet)
	for _, t := range append(top, stray...) {
		fmt.Fprintf(&y, "# %s\n", t)
	}
	fmt.Fprintf(&y, "source: \nfiles: %s\nexcel:\n%s\ncolumns:\n", quote(name), strings.Join(ex, "\n"))
	for _, k := range out {
		y.WriteString("  " + k.name + ": ")
		var at []string
		if k.typ != "text" {
			at = append(at, "type: "+k.typ)
		}
		if k.extra != "" {
			at = append(at, k.extra)
		}
		if k.header != "" {
			at = append(at, "header: "+quote(k.header))
		}
		if k.letter {
			at = append(at, "column: "+letter(k.col))
		}
		if k.fill {
			at = append(at, "fill_down: true")
		}
		if len(k.formats) > 0 {
			at = append(at, "formats: ["+strings.Join(k.formats, ", ")+"]")
		}
		if len(k.nulls) > 0 {
			at = append(at, "null_words: ["+quoteAll(k.nulls)+"]")
		}
		if len(at) == 0 || len(at) == 1 && k.typ != "text" {
			y.WriteString(k.typ)
		} else {
			y.WriteString("{" + strings.Join(at, ", ") + "}")
		}
		if k.note != "" {
			y.WriteString("  # " + k.note)
		}
		y.WriteString("\n")
	}
	y.WriteString("target: \nstrategy: \n")
	// The draft is tried on the other files its pattern picks.
	if p, err := parse([]byte(y.String()), name); err == nil && !locked {
		more, _ := find(name)
		tried := 0
		for _, o := range more {
			if o == file || filepath.Dir(o) != filepath.Dir(file) || tried == 5 {
				continue
			}
			tried++
			rs, err := read(p, o)
			said := "reads"
			if err != nil {
				said = err.Error()
			}
			for _, r := range rs {
				if len(r.problems) > 0 {
					said = strings.Join(r.problems, "\n#     ")
				}
			}
			fmt.Fprintf(&y, "# Tried on %s: %s\n", filepath.Base(o), said)
		}
	}
	return y.String(), nil
}

func (g *grid) guessType(k *draftCol, data []int, d1904 bool, nulls *[]string) {
	n := map[string]int{}
	forms := map[string]bool{}
	var odd []string
	unsure, dayFirst, monthFirst := "", false, false
	for _, r := range data {
		raw, shown := g.store(r, k.col), g.show(r, k.col)
		if raw == "" {
			continue
		}
		num, err := strconv.ParseFloat(raw, 64)
		low := strings.ToLower(raw)
		switch {
		case slices.Contains(excelErrors, raw) || slices.Contains(nullish, low):
			if !slices.Contains(*nulls, raw) {
				*nulls = append(*nulls, raw)
			}
		case shown == "TRUE" || shown == "FALSE" || slices.Contains([]string{"yes", "no", "y", "n"}, low):
			n["yes_no"]++
		case err == nil && dateish.MatchString(shown) && raw != shown:
			if num == 0 {
				k.nulls = []string{"0"}
			} else if num != float64(int(num)) {
				n["datetime"]++
			} else {
				n["date"]++
			}
		case err != nil && dateish.MatchString(raw):
			f := dateForm(raw)
			forms[f] = true
			if strings.Contains(f, "hh") {
				n["datetime"]++
			} else {
				n["date"]++
			}
			if p := strings.Split(raw, "/"); f == "d/m/yyyy" && len(p) == 3 {
				a, _ := strconv.Atoi(p[0])
				b, _ := strconv.Atoi(p[1])
				unsure, dayFirst, monthFirst = raw, dayFirst || a > 12, monthFirst || b > 12
			}
		case err == nil && duration.MatchString(shown):
			n["hours"]++
		case strings.HasPrefix(shown, "0") && len(shown) > 1 && !strings.ContainsAny(shown, ".:"), len(strings.TrimLeft(raw, "-")) > 11 && !strings.Contains(raw, "."):
			n["text"] += 2 // a code: leading noughts, or longer than any quantity
		case err == nil && g.asText[addr(k.col, r)] && !strings.ContainsAny(raw, ".-"):
			n["digits"]++
			n["number"]++
		case numeric.MatchString(raw) && strings.ContainsAny(raw, "0123456789"):
			n["number"]++
		default:
			n["words"]++
			odd = append(odd, fmt.Sprintf("%s %q", addr(k.col, r), clip(raw, 16)))
		}
	}
	if n["datetime"] > 0 {
		n["datetime"], n["date"] = n["datetime"]+n["date"], 0
	}
	if n["digits"] > 0 && n["digits"] == n["number"] {
		n["text"] += 2 * n["number"] // digits typed as text throughout: a code
		n["number"] = 0
	}
	delete(n, "digits")
	total, best := 0, "text"
	for t, v := range n {
		total += v
		if t != "words" && v > n[best] {
			best = t
		}
	}
	k.typ = "text"
	if best != "text" && float64(n[best]) >= 0.75*float64(total) || (best == "date" || best == "datetime") && n["words"] == 0 {
		k.typ = best
		if len(odd) > 0 {
			k.note = "does not fit: " + strings.Join(odd, ", ")
		}
	}
	if k.typ == "date" || k.typ == "datetime" {
		for _, f := range []string{"d/m/yyyy", "yyyy-mm-dd hh:mm:ss", "yyyy-mm-dd", "d mmm yyyy"} {
			if forms[f] {
				if f == "d/m/yyyy" && monthFirst {
					f = "m/d/yyyy"
				}
				k.formats = append(k.formats, f)
			}
		}
		switch {
		case dayFirst && monthFirst:
			k.note = "some dates are day first and some month first: no one format reads them"
		case unsure != "" && !dayFirst && !monthFirst:
			k.note = unsure + " could be day first or month first: check"
		}
	} else {
		k.nulls = nil
	}
}

func dateForm(s string) string {
	switch {
	case strings.Contains(s, ":"):
		return "yyyy-mm-dd hh:mm:ss"
	case len(s) > 4 && s[4] == '-':
		return "yyyy-mm-dd"
	case strings.Contains(s, "/"):
		return "d/m/yyyy"
	}
	return "d mmm yyyy"
}

func commonPrefix(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	p := ss[0]
	for _, s := range ss {
		for !strings.HasPrefix(s, p) {
			p = p[:len(p)-1]
		}
	}
	return strings.TrimRight(p, "0123456789")
}

// score drafts each workbook from the least that can be given, and compares
// the rows the draft reads with the table expected. Names are not compared.
func score() {
	for _, t := range []struct {
		file, want string
		h          hints
	}{
		{"finance-pack-2026-10.xlsx", "finance-pack-2026-10", hints{}},
		{"depot-roster-2026-11.xlsx", "depot-roster-2026-11", hints{}},
		{"department-budgets-2027.xlsm", "department-budgets-2027", hints{}},
		{"order-export-touched.xlsx", "order-export-touched", hints{}},
		{"regional-sales-2026-09.xlsx", "regional-sales-2026-09", hints{}},
		{"regional-sales-2026-10.xlsx", "regional-sales-2026-10", hints{}},
		{"regional-sales-2026-11.xlsx", "regional-sales-2026-11", hints{}},
		{"stock-count-2026-10.xlsx", "stock-count-2026-10", hints{}},
		{"operations-dashboard-week-45.xlsx", "operations-dashboard-week-45.depots", hints{rng: "B:E"}},
		{"operations-dashboard-week-45.xlsx", "operations-dashboard-week-45.incidents", hints{rng: "G:J"}},
		{"operations-dashboard-week-45.xlsx", "operations-dashboard-week-45.carriers", hints{rng: "B13:D28"}},
		{"price-list-1904.xlsx", "price-list-1904.price-list", hints{}},
		{"price-list-1904.xlsx", "price-list-1904.freight-rates", hints{sheet: "Rates"}},
		{"payroll-2026-10-protected-agile.xlsx", "payroll-2026-10-protected-agile", hints{}},
	} {
		label := fmt.Sprintf("%-42s %-12s", t.want, strings.TrimSpace(t.h.sheet+" "+t.h.rng))
		y, err := suggest(t.file, t.h)
		if err != nil {
			fmt.Println(label, "NO DRAFT", err)
			continue
		}
		p, err := parse([]byte(strings.ReplaceAll(y, "WORKBOOK_PASSWORD", "PAYROLL_PASSWORD")), t.want)
		if err != nil {
			fmt.Println(label, "BAD YAML", err)
			continue
		}
		rs, err := read(p, roots[0]+"/"+t.file)
		var got [][]string
		var probs, names []string
		if err != nil {
			probs = append(probs, err.Error())
		}
		for _, r := range rs {
			probs, got = append(probs, r.problems...), append(got, r.rows...)
			names = nil
			for _, pl := range r.places {
				names = append(names, pl.Name)
			}
		}
		if len(probs) > 0 {
			fmt.Println(label, "FAILS  ", clip(strings.Join(probs, " // "), 200))
			continue
		}
		h, _ := os.Open(roots[0] + "/" + t.want + ".expected.csv")
		exp, _ := csv.NewReader(h).ReadAll()
		matched, miss := 0, []string{}
		for j, name := range exp[0] {
			ok := false
			for k := range names {
				a, b := [][]string{{name}}, [][]string{{name}}
				for _, e := range exp[1:] {
					a = append(a, []string{e[j]})
				}
				for _, e := range got {
					b = append(b, []string{e[k]})
				}
				ok = ok || diff(a, b) == ""
			}
			if ok {
				matched++
			} else {
				miss = append(miss, name)
			}
		}
		fmt.Printf("%s %d of %d rows, %d of %d columns right %v, %d drafted\n", label, len(got), len(exp)-1, matched, len(exp[0]), miss, len(names))
	}
}

var _ = excelize.Options{}
