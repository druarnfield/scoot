package main

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type place struct {
	column
	col    int    // 0 when it is not read from a column of the sheet
	header string // as found
	fixed  string // the value of a cell above the table
	from   string // said in the preview
}

type line struct {
	row    int
	what   string // read, heading, header, blank, dropped, end, below
	why    string
	values []string // read: as loaded. Otherwise the cells, for the preview
}

type result struct {
	file, sheet    string
	headerRow      int
	headerRows     int
	places         []place
	lines          []line
	rows           [][]string
	unread         []string // headed columns the declaration does not name
	problems       []string
	notes          []string
	bounds, titles string
}

func addr(c, r int) string { s, _ := excelize.CoordinatesToCellName(c, r); return s }
func letter(c int) string  { s, _ := excelize.ColumnNumberToName(c); return s }
func squash(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\u00a0", " ")), " ")
}

// like is Excel's own wildcards: * any run, ? one character, ~ before either
// for the character itself. Case and runs of spaces do not count.
func like(pattern, s string) bool {
	var b strings.Builder
	p := []rune(squash(pattern))
	for i := 0; i < len(p); i++ {
		switch {
		case p[i] == '~' && i+1 < len(p):
			i++
			b.WriteString(regexp.QuoteMeta(string(p[i])))
		case p[i] == '*':
			b.WriteString(".*")
		case p[i] == '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(p[i])))
		}
	}
	return regexp.MustCompile("(?is)^" + b.String() + "$").MatchString(squash(s))
}

// ruleName is the column name a header gives by itself: lower case, with
// spaces, - and / as _. Any other sign stays, so "Net Sales (£)" is not net_sales.
func ruleName(h string) string {
	h = strings.NewReplacer(" / ", "_", " ", "_", "-", "_", "/", "_").Replace(strings.ToLower(squash(h)))
	for strings.Contains(h, "__") {
		h = strings.ReplaceAll(h, "__", "_")
	}
	return h
}

func (c column) fromSheet() bool { return c.HeadingIn == "" && c.RightOf == "" }
func (c column) matches(h string) bool {
	if h == "" {
		return false
	}
	if len(c.Header) == 0 {
		return ruleName(h) == c.Name
	}
	return slices.ContainsFunc(c.Header, func(p string) bool { return like(p, h) })
}
func (c column) wants() string {
	if len(c.Header) == 0 {
		return fmt.Sprintf("%q", strings.ReplaceAll(c.Name, "_", " "))
	}
	q := []string{}
	for _, h := range c.Header {
		q = append(q, fmt.Sprintf("%q", h))
	}
	return strings.Join(q, " or ")
}

// headers joins the rows of a header from r. In every row but the last a blank
// cell takes the text to its left, as a cell merged across shows it, so no list
// of merged cells is needed.
func (g *grid) headers(r, n int) map[int]string {
	width := 0
	for i := r; i < r+n && i <= len(g.shown); i++ {
		width = max(width, min(g.c2, len(g.shown[i-1])))
	}
	out, carry := map[int]string{}, make([]string, n)
	for c := g.c1; c <= width; c++ {
		own, parts := false, []string{}
		for i := 0; i < n; i++ {
			v := squash(g.show(r+i, c))
			if v != "" {
				own = true
				carry[i] = v
				for j := i + 1; j < n; j++ {
					carry[j] = ""
				}
			} else if i < n-1 {
				v = carry[i]
			}
			if v != "" {
				parts = append(parts, v)
			}
		}
		// Merged down: only its top cell has text, so what it took from the left goes.
		if own {
			if top := squash(g.show(r, c)); top != "" && n > 1 {
				only := true
				for i := 1; i < n; i++ {
					only = only && squash(g.show(r+i, c)) == ""
				}
				if only {
					parts = []string{top}
				}
			}
			out[c] = strings.Join(parts, " / ")
		}
	}
	return out
}

func read(p *pipeline, file string) ([]*result, error) {
	password := ""
	if e := p.Excel.Password.Env; e != "" {
		if password = os.Getenv(e); password == "" {
			return nil, fmt.Errorf("the environment variable %s, for the workbook's password, is not set", e)
		}
	}
	f, b, err := openBook(file, password)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sheets, bounds, err := sheetsOf(f, p.Excel)
	if err != nil {
		return nil, err
	}
	var out []*result
	for _, s := range sheets {
		g, err := readGrid(f, b, s)
		if err != nil {
			return nil, err
		}
		if bounds != "" {
			if err := g.bound(bounds); err != nil {
				return nil, err
			}
		}
		r := readSheet(p, g)
		var rows []string
		for _, l := range r.lines {
			if v, _ := f.GetRowVisible(s, l.row); l.what == "read" && !v {
				rows = append(rows, strconv.Itoa(l.row))
			}
		}
		if len(rows) > 0 {
			r.notes = append(r.notes, fmt.Sprintf("Hidden in Excel, and read all the same: rows %s", strings.Join(rows, ", ")))
		}
		var cols []string
		for _, pl := range r.places {
			if pl.col > 0 {
				if v, _ := f.GetColVisible(s, letter(pl.col)); !v {
					cols = append(cols, pl.Name)
				}
			}
		}
		if len(cols) > 0 {
			r.notes = append(r.notes, "Hidden in Excel, and read all the same: column "+strings.Join(cols, ", "))
		}
		out = append(out, r)
	}
	return out, nil
}

func sheetsOf(f *excelize.File, e excel) (sheets []string, bounds string, err error) {
	bounds = e.Range
	list := f.GetSheetList()
	switch {
	case e.ExcelTable != "":
		var names []string
		for _, s := range list {
			ts, _ := f.GetTables(s)
			for _, t := range ts {
				names = append(names, t.Name)
				if strings.EqualFold(t.Name, e.ExcelTable) {
					// excelize does not say whether the last row is a totals row; the walk drops it.
					return []string{s}, t.Range, nil
				}
			}
		}
		return nil, "", fmt.Errorf("no Excel table is called %s. The workbook has: %s", e.ExcelTable, strings.Join(names, ", "))
	case e.NamedRange != "":
		var names []string
		for _, n := range f.GetDefinedName() {
			names = append(names, n.Name)
			if strings.EqualFold(n.Name, e.NamedRange) {
				s, ref, _ := strings.Cut(n.RefersTo, "!")
				return []string{strings.Trim(strings.TrimPrefix(s, "="), "'")}, ref, nil
			}
		}
		return nil, "", fmt.Errorf("no range is named %s. The workbook has: %s", e.NamedRange, strings.Join(names, ", "))
	}
	want := append(slices.Clone(e.Sheet), e.Sheets...)
	if len(want) == 0 && len(list) == 1 {
		return list, bounds, nil
	}
	for _, s := range list {
		seen, _ := f.GetSheetVisible(s)
		if slices.ContainsFunc(want, func(w string) bool {
			return squash(w) == squash(s) || seen && like(w, s) // a pattern passes over a hidden sheet
		}) {
			sheets = append(sheets, s)
		}
	}
	all := `"` + strings.Join(list, `", "`) + `"`
	switch {
	case len(want) == 0:
		return nil, "", fmt.Errorf("say which sheet to read. The workbook has: %s", all)
	case len(sheets) == 0:
		return nil, "", fmt.Errorf("no sheet is called %s. The workbook has: %s", strings.Join(want, " or "), all)
	case len(sheets) > 1 && len(e.Sheets) == 0:
		return nil, "", fmt.Errorf(`%d sheets match, "%s". Write sheets: in place of sheet: to read them all`, len(sheets), strings.Join(sheets, `", "`))
	}
	return sheets, bounds, nil
}

func readSheet(p *pipeline, g *grid) *result {
	e := p.Excel
	res := &result{sheet: g.sheet, headerRows: e.HeaderRows, bounds: g.boundsLabel}
	fail := func(f string, a ...any) { res.problems = append(res.problems, fmt.Sprintf(f, a...)) }

	// Where the header is: the first row, or rows, holding every column that must be there.
	need := func(c column) bool { return c.fromSheet() && !c.Optional && !(c.Column != "" && len(c.Header) == 0) }
	best, bestN, total, first := 0, 0, 0, math.MaxInt-e.HeaderRows
	for _, c := range p.Columns {
		if need(c) {
			total++
		}
	}
	last := min(g.r2, len(g.shown))
	for r := g.r1; r <= last; r++ {
		hs, n := g.headers(r, e.HeaderRows), 0
		for _, c := range p.Columns {
			if need(c) {
				for _, h := range hs {
					if c.matches(h) {
						n++
						break
					}
				}
			}
		}
		// Of windows that all hold the columns, the last: with two header rows, the
		// blank or title row above the header and its first row would do as well.
		if n > bestN || n == bestN && n == total {
			best, bestN = r, n
		}
		if bestN == total && r >= first+e.HeaderRows-1 {
			break
		}
		if n == total && first == math.MaxInt-e.HeaderRows {
			first = r
		}
	}
	if best == 0 {
		fail("no row holds any of the column headers. If the header is there, check header_rows (now %d)", e.HeaderRows)
		return res
	}
	res.headerRow = best
	hs := g.headers(best, e.HeaderRows)
	order := []int{}
	for c := range hs {
		order = append(order, c)
	}
	slices.Sort(order)

	taken := map[int]bool{}
	for _, c := range p.Columns {
		pl := place{column: c}
		switch {
		case c.HeadingIn != "":
			pl.from = "the heading above, in " + c.HeadingIn
		case c.RightOf != "":
			for r := 1; r < best && pl.from == ""; r++ {
				for i := g.c1; r <= len(g.shown) && i <= len(g.shown[r-1]); i++ {
					if like(c.RightOf, g.show(r, i)) {
						for j := i + 1; j <= len(g.shown[r-1]) && pl.fixed == ""; j++ {
							pl.fixed, pl.from = g.show(r, j), fmt.Sprintf("cell %s, right of %q", addr(j, r), c.RightOf)
						}
						break
					}
				}
			}
			if pl.from == "" {
				fail("%s: no cell above the table reads %q with a value to its right", c.Name, c.RightOf)
			}
		case c.Column != "":
			n, _ := excelize.ColumnNameToNumber(c.Column)
			pl.col, pl.header = n, hs[n]
			if len(c.Header) > 0 && !c.matches(hs[n]) {
				fail("%s: column %s should be headed %s, and is headed %q", c.Name, c.Column, c.wants(), hs[n])
			} else if len(c.Header) == 0 && hs[n] != "" {
				fail("%s: column %s was declared with no header, and is now headed %q", c.Name, c.Column, hs[n])
			}
		default:
			var found []int
			for _, i := range order {
				if c.matches(hs[i]) {
					found = append(found, i)
				}
			}
			switch {
			case len(found) == 1:
				pl.col, pl.header = found[0], hs[found[0]]
			case len(found) > 1:
				at := []string{}
				for _, i := range found {
					at = append(at, letter(i))
				}
				fail("%s: columns %s are all headed %s. Say which with column: %s, or narrow it with range:", c.Name, strings.Join(at, " and "), c.wants(), at[0])
			case c.Optional:
				pl.from = "not in this file, loaded as null"
			default:
				has := []string{}
				for _, i := range order {
					if !slices.ContainsFunc(p.Columns, func(o column) bool { return o.matches(hs[i]) }) {
						has = append(has, fmt.Sprintf("%s %q", letter(i), hs[i]))
					}
				}
				s := "Every header there is another column's"
				if len(has) > 0 {
					s = "Headers no column claims: " + strings.Join(has, ", ")
				}
				fail("%s: no column is headed %s. The nearest header is on row %d, with %d of %d columns found. %s", c.Name, c.wants(), best, bestN, total, s)
			}
		}
		if pl.col > 0 {
			taken[pl.col] = true
			pl.from = letter(pl.col) + "  " + pl.header
			if pl.header == "" {
				pl.from = letter(pl.col) + "  (no header)"
			}
		}
		res.places = append(res.places, pl)
	}
	for _, i := range order {
		if taken[i] {
			continue
		}
		res.unread = append(res.unread, fmt.Sprintf("%s %q", letter(i), hs[i]))
	}
	if len(res.problems) > 0 {
		return res
	}
	g.walk(p, res)
	return res
}

var excelErrors = []string{"#DIV/0!", "#N/A", "#NAME?", "#NULL!", "#NUM!", "#REF!", "#VALUE!"}

func (g *grid) walk(p *pipeline, res *result) {
	e := p.Excel
	fail := func(f string, a ...any) { res.problems = append(res.problems, fmt.Sprintf(f, a...)) }
	index := map[string]int{}
	for i, pl := range res.places {
		index[pl.Name] = i
	}
	for _, n := range e.EveryRowHas {
		if _, ok := index[n]; !ok {
			fail("%s is not one of the columns", n)
			return
		}
	}
	cell := func(name string, r int) string { return g.show(r, res.places[index[name]].col) }
	missing := func(names []string, r int) string {
		var m []string
		for _, n := range names {
			if cell(n, r) == "" {
				m = append(m, n)
			}
		}
		return strings.Join(m, " or ")
	}
	filled := func(r int) (cols []int, cells []string) {
		for _, pl := range res.places {
			if v := g.show(r, pl.col); pl.col > 0 && v != "" {
				cols, cells = append(cols, pl.col), append(cells, v)
			}
		}
		return
	}
	heading := map[string]string{}
	isHeading := func(r int) (string, bool) {
		cols, cells := filled(r)
		for _, pl := range res.places {
			if pl.HeadingIn != "" && len(cols) == 1 && cols[0] == res.places[index[pl.HeadingIn]].col && (pl.Like == "" || like(pl.Like, cells[0])) {
				heading[pl.Name] = cells[0]
				return cells[0], true
			}
		}
		return "", false
	}
	add := func(r int, what, why string, v []string) { res.lines = append(res.lines, line{r, what, why, v}) }

	// A heading may stand above the first header, as on a sheet of blocks.
	for r := res.headerRow - 1; r >= g.r1; r-- {
		if h, ok := isHeading(r); ok {
			add(r, "heading", h, nil)
			break
		}
	}
	add(res.headerRow, "header", "", nil)

	fills, ended := map[string]string{}, e.EndsAt == ""
	last := min(g.r2, len(g.shown))
rows:
	for r := res.headerRow + e.HeaderRows; r <= last; r++ {
		cols, cells := filled(r)
		if e.EndsAt != "" && slices.ContainsFunc(cells, func(v string) bool { return like(e.EndsAt, v) }) {
			ended = true
			add(r, "end", fmt.Sprintf("the table ends at %q", e.EndsAt), cells)
			if last > r {
				add(r+1, "below", fmt.Sprintf("rows %d to %d are below the end", r+1, last), nil)
			}
			break
		}
		if len(cols) == 0 && e.EndsAtBlank && len(res.rows) > 0 {
			add(r, "end", "the table ends at the first blank row", nil)
			if last > r {
				add(r+1, "below", fmt.Sprintf("rows %d to %d are below the end", r+1, last), nil)
			}
			break
		}
		if len(cols) == 0 {
			why := ""
			for c := g.c1; r <= len(g.shown) && c <= min(g.c2, len(g.shown[r-1])); c++ {
				if v := g.show(r, c); v != "" {
					why = fmt.Sprintf("nothing in the columns read, but %s is %q", addr(c, r), v)
				}
			}
			add(r, "blank", why, nil)
			continue
		}
		for i := 0; i < e.HeaderRows; i++ {
			same := true
			for k, c := range cols {
				same = same && squash(g.show(res.headerRow+i, c)) == squash(cells[k])
			}
			if same {
				add(r, "header", "repeated", nil)
				continue rows
			}
		}
		if h, ok := isHeading(r); ok {
			add(r, "heading", h, nil)
			continue
		}
		for _, d := range e.DropRows {
			hit, why := len(d.in) > 0, []string{}
			if d.any != "" {
				hit = slices.ContainsFunc(cells, func(v string) bool { return like(d.any, v) })
				why = append(why, fmt.Sprintf("%q", d.any))
			}
			for n, pat := range d.in {
				if _, ok := index[n]; !ok {
					fail("drop_rows: %s is not one of the columns", n)
					return
				}
				hit = hit && like(pat, cell(n, r))
				why = append(why, fmt.Sprintf("%s is %q", n, pat))
			}
			if hit {
				add(r, "dropped", strings.Join(why, " and "), cells)
				continue rows
			}
		}
		if m := missing(e.EveryRowHas, r); m != "" {
			add(r, "FAILS", "no "+m, cells)
			fail("row %d has no %s: %s. If it is not a row of data, add it to drop_rows", r, m, clip(strings.Join(cells, " | "), 60))
			continue
		}
		for _, n := range e.EveryRowHas {
			if squash(cell(n, r)) == squash(res.places[index[n]].header) {
				add(r, "FAILS", "part of the header again", cells)
				fail("row %d repeats the header, but not the same one as row %d", r, res.headerRow)
				continue rows
			}
		}
		row, before := make([]string, len(res.places)), len(res.problems)
		for i, pl := range res.places {
			switch {
			case pl.HeadingIn != "":
				row[i] = heading[pl.Name]
				continue
			case pl.fixed != "":
				row[i] = pl.fixed
				continue
			case pl.col == 0:
				continue
			}
			if at := addr(pl.col, r); slices.Contains(g.unsaved, at) {
				fail("%s (%s) is a formula with no saved value. Open the workbook in Excel and save it", at, pl.Name)
				continue
			}
			raw, shown := g.store(r, pl.col), g.show(r, pl.col)
			if pl.FillDown {
				if shown != "" {
					// A new value further left clears those to its right.
					for _, o := range res.places {
						if o.col > pl.col {
							delete(fills, o.Name)
						}
					}
					fills[pl.Name] = shown
				}
				row[i] = fills[pl.Name]
				continue
			}
			v, bad := convert(pl.column, raw, shown, words(e.NullWords), g.date1904)
			if bad != "" {
				fail("%s (%s): %s", addr(pl.col, r), pl.Name, bad)
				v = "!" + shown
			}
			row[i] = v
		}
		if len(res.problems) > before {
			add(r, "FAILS", "a cell above does not fit", row)
			continue
		}
		res.rows = append(res.rows, row)
		add(r, "read", "", row)
	}
	if !ended {
		fail("no cell reads %q, where the table was to end", e.EndsAt)
	}
	// A heading with no rows under it is a footnote or a title, and is said to be.
	used := false
	for i := len(res.lines) - 1; i >= 0; i-- {
		switch l := &res.lines[i]; {
		case l.what == "read":
			used = true
		case l.what == "heading" && !used:
			l.what, l.why = "dropped", "a heading with no rows under it:  "+l.why
		case l.what == "heading":
			used = false
		}
	}
	if len(res.lines) > 0 && res.lines[0].row < res.headerRow && res.lines[0].what == "dropped" {
		res.lines = res.lines[1:]
	}
	if len(res.rows) == 0 && len(res.problems) == 0 {
		res.notes = append(res.notes, "No row was read.")
	}
}

func clip(s string, n int) string {
	r := []rune(squash(s))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}

func convert(c column, raw, shown string, nulls []string, d1904 bool) (string, string) {
	if raw == "" {
		return "", ""
	}
	for _, w := range append(words(c.NullWords), nulls...) {
		if strings.EqualFold(w, raw) || strings.EqualFold(w, shown) {
			return "", ""
		}
	}
	if slices.Contains(excelErrors, raw) {
		return "", fmt.Sprintf("the cell is the error %s. To load it as null, add \"%s\" to null_words", raw, raw)
	}
	n, notNumber := strconv.ParseFloat(raw, 64)
	switch c.Type {
	case "text":
		return shown, "" // as shown, so 10442 shown as 0010442 keeps its noughts
	case "number":
		if notNumber != nil {
			s := strings.NewReplacer(",", "", "£", "", "$", "", "€", "", " ", "").Replace(raw)
			neg := strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") || strings.HasSuffix(s, "-")
			var err error
			if n, err = strconv.ParseFloat(strings.Trim(s, "()-"), 64); err != nil || strings.HasPrefix(s, "-") && neg {
				return "", fmt.Sprintf("%q is not a number", raw)
			}
			if neg || strings.HasPrefix(s, "-") {
				n = -n
			}
		}
		return number(n), ""
	case "hours":
		if notNumber != nil {
			return "", fmt.Sprintf("%q is not a length of time", raw)
		}
		return number(n * 24), ""
	case "yes_no":
		switch strings.ToLower(raw) {
		case "1", "yes", "y", "true":
			return "true", ""
		case "0", "no", "n", "false":
			return "false", ""
		}
		return "", fmt.Sprintf("%q is neither yes nor no", raw)
	}
	var t time.Time
	if notNumber == nil {
		t, _ = excelize.ExcelDateToTime(n, d1904)
		t = t.Round(time.Second)
	} else {
		ok := false
		for _, f := range c.Formats {
			if v, err := time.Parse(layout(f), raw); err == nil {
				t, ok = v, true
				break
			}
		}
		if !ok {
			if len(c.Formats) == 0 {
				return "", fmt.Sprintf("%q is text, not a date. If dates are typed as text here, add formats:, such as d/m/yyyy", raw)
			}
			return "", fmt.Sprintf("%q is not a date in any of the formats: %s", raw, strings.Join(c.Formats, ", "))
		}
	}
	if c.Type == "datetime" {
		return t.Format("2006-01-02 15:04:05"), ""
	}
	if t.Hour()+t.Minute()+t.Second() > 0 {
		return "", fmt.Sprintf("%s has a time of day. Make the column datetime to keep it", shown)
	}
	return t.Format("2006-01-02"), ""
}

func number(n float64) string {
	if math.Abs(n) < 1e9 {
		n = math.Round(n*1e6) / 1e6
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// layout turns Excel's own date words into Go's.
func layout(f string) string {
	return strings.NewReplacer("hh:mm:ss", "15:04:05", "yyyy", "2006", "mmm", "Jan", "mm", "1", "m", "1", "dd", "2", "d", "2").Replace(f)
}
