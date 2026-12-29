package suggest

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Column is one column of a draft.
type Column struct {
	Name, Type string
	// Keys are the entry's other keys, each as it is written: header: "Net
	// Sales (£)", fill_down: true.
	Keys []string
	// Note is what the person checking should know of the guess.
	Note string
	// col is its column on the sheet, 0 for one that is no cell of its row.
	col      int
	fillDown bool
}

// monthly is a month and a year in a header, which the next file changes.
var monthly = regexp.MustCompile(`(?i)\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*[ -]+(20\d\d)\b`)

// columns drafts a column for each header, and for each column with no
// header that holds something on at least half the rows of data.
func (t *table) columns() {
	end := t.cols[len(t.cols)-1]
	if first := t.g.columns(t.data[0]); len(first) > 0 {
		end = max(end, first[len(first)-1])
	}
	firstFull := 0
	for _, col := range t.cols {
		if firstFull == 0 && t.full(col) {
			firstFull = col
		}
	}
	// Two headers of one key are one name to a run.
	times := map[string]int{}
	for _, head := range t.heads {
		times[t.book.HeaderKey(head)]++
	}
	for col := t.cols[0]; col <= end; col++ {
		head, headed := t.heads[col]
		fill := t.fill(col)
		if !headed && fill*2 < len(t.data) {
			if fill > 0 {
				t.note("Column %s holds something on %d of the %d rows of data and has no header: it is left out.", letters(col), fill, len(t.data))
			}
			continue
		}
		c := Column{col: col}
		var keys []string
		switch {
		case !headed:
			c.Name, c.Note = "column_"+strings.ToLower(letters(col)), "no header: give it a name"
			keys = append(keys, "column: "+letters(col))
		default:
			keys, c.Name, c.Note = t.named(head, col, times[t.book.HeaderKey(head)] > 1)
		}
		c.Name = t.unused(c.Name)
		if headed && c.Name != plain(head) && len(keys) == 0 {
			keys = append(keys, "header: "+quote(escaped(head)))
		}
		guess := t.typeOf(col)
		c.Type = guess.typ
		c.Keys = append(keys, guess.keys...)
		if guess.note != "" {
			c.Note = strings.TrimPrefix(c.Note+"; "+guess.note, "; ")
		}
		switch {
		case fill == 0:
			c.Note = strings.TrimPrefix(c.Note+"; empty in this file", "; ")
		case col < firstFull && fill < len(t.data) && t.g.show(t.data[0], col) != "" && strings.HasPrefix(c.Type, "nvarchar"):
			c.fillDown = true
			c.Keys = append(c.Keys, "fill_down: true")
			c.Note = strings.TrimPrefix(c.Note+"; blank cells take the value above: check that is meant", "; ")
		}
		if col == t.headCol {
			t.section(c.Name)
		}
		t.draft.Columns = append(t.draft.Columns, c)
	}
}

// named gives a headed column its name, and the keys that find it where its
// name alone does not.
func (t *table) named(head string, col int, twice bool) (keys []string, name, note string) {
	name, header := plain(head), escaped(head)
	if month := monthly.FindString(head); month != "" {
		if short := plain(strings.Replace(head, month, "", 1)); short != "" {
			name = short
		}
		header = strings.Replace(header, month, "* 20??", 1)
		note = "* 20?? is " + month + " in this file"
	}
	if name == "" {
		name = "column_" + strings.ToLower(letters(col))
	}
	if header != head || t.book.HeaderKey(head) != t.book.HeaderKey(name) {
		keys = append(keys, "header: "+quote(header))
	}
	if twice {
		if len(keys) == 0 {
			keys = append(keys, "header: "+quote(header))
		}
		keys = append(keys, "column: "+letters(col))
		note = "another column has this header: check which is which"
	}
	return keys, name, note
}

// section drafts the column that takes the section headings.
func (t *table) section(in string) {
	longest := 0
	for _, heading := range t.headings {
		longest = max(longest, len([]rune(heading)))
	}
	keys := []string{"heading_in: " + quote(in)}
	if t.headLike != "" {
		keys = append(keys, "like: "+quote(t.headLike))
	}
	t.draft.Columns = append(t.draft.Columns, Column{
		Name: t.unused("section"), Type: textType(longest * 2), Keys: keys,
		Note: "from headings such as " + strconv.Quote(clip(t.headings[0])) + ": give it a name",
	})
}

// typed is the type guessed for a column, with the keys its values need.
type typed struct {
	typ, note string
	keys      []string
}

// nullish are the words that stand for no value.
var nullish = []string{"-", "–", "n/a", "na", "tbc", "tba", "null", "none", "nil", "?"}

var (
	digitsOnly = regexp.MustCompile(`^\d+$`)
	grouped    = regexp.MustCompile(`\d,\d{3}`)
)

// tally is what a column's values look like, counted.
type tally struct {
	n map[string]int
	// odd are the first cells of words in a column that is not of words.
	odd []string
	// forms are the ways dates are written as text; dayFirst and monthFirst
	// say a date was seen that can only be read that way, and unsure is one
	// that could be either.
	forms                []string
	dayFirst, monthFirst bool
	unsure               string
	// whole says every number is whole, and most is the largest of them.
	whole   bool
	most    float64
	longest int
	marks   map[string]bool
	zero    string
}

// typeOf guesses a column's type from its values on the rows of data: the
// kind three quarters of them are, or text.
func (t *table) typeOf(col int) typed {
	y := &tally{n: map[string]int{}, whole: true, marks: map[string]bool{}}
	for _, row := range t.data {
		if cell := t.g.at(row, col); cell != nil && strings.TrimSpace(cell.Shown) != "" || cell != nil && cell.Kind == NoSavedValue {
			y.count(cell, letters(col)+strconv.Itoa(row), &t.nulls)
		}
	}
	return y.typed()
}

func (y *tally) count(cell *Cell, at string, nulls *[]string) {
	raw, shown := strings.TrimSpace(cell.Stored), strings.TrimSpace(cell.Shown)
	low := strings.ToLower(raw)
	y.longest = max(y.longest, len([]rune(shown)))
	switch {
	case cell.Kind == Error || cell.Kind == Text && slices.Contains(nullish, low):
		if !slices.Contains(*nulls, raw) {
			*nulls = append(*nulls, raw)
		}
	case cell.Kind == Boolean || cell.Kind == Text && slices.Contains([]string{"yes", "no", "y", "n", "true", "false"}, low):
		y.n["yes_no"]++
	case cell.Kind == NoSavedValue:
		y.n["words"]++
		y.odd = append(y.odd, at+" is a formula with no saved value")
	case cell.Kind == ISODate:
		y.date(strings.Contains(raw, "T") && !strings.Contains(raw, "T00:00:00"))
	case cell.Kind == Number:
		y.number(cell, raw, shown, at)
	case dateish.MatchString(raw):
		y.written(raw)
	case digitsOnly.MatchString(raw) && strings.HasPrefix(raw, "0") && len(raw) > 1:
		y.n["text"] += 2 // a code: it keeps its leading noughts
	case digitsOnly.MatchString(raw):
		y.n["digits"]++
		y.n["number"]++
		y.size(raw)
	case numeric.MatchString(raw):
		y.n["number"]++
		y.marked(raw)
	default:
		y.n["words"]++
		if len(y.odd) < 3 {
			y.odd = append(y.odd, at+" "+strconv.Quote(clip(raw)))
		}
	}
}

func (y *tally) date(withTime bool) {
	if withTime {
		y.n["datetime"]++
	} else {
		y.n["date"]++
	}
}

// number counts a stored number: a date or a time by its format, a code by
// its leading noughts or its length, and a number otherwise.
func (y *tally) number(cell *Cell, raw, shown, at string) {
	value, err := strconv.ParseFloat(raw, 64)
	switch {
	case err != nil:
		y.n["words"]++
	case cell.DateFormat && elapsed.MatchString(shown):
		y.n["hours"]++
	case cell.DateFormat && value == 0:
		y.zero = at
	case cell.DateFormat:
		y.date(value != math.Trunc(value))
	case strings.HasPrefix(shown, "0") && len(shown) > 1 && !strings.ContainsAny(shown, ".:"), len(strings.TrimLeft(raw, "-")) > 11 && !strings.ContainsAny(raw, ".eE"):
		y.n["text"] += 2 // a code: leading noughts, or longer than any quantity
	default:
		y.n["number"]++
		y.whole = y.whole && value == math.Trunc(value)
		y.most = max(y.most, math.Abs(value))
	}
}

// size takes a number written as digits into the column's largest.
func (y *tally) size(digits string) {
	if value, err := strconv.ParseFloat(digits, 64); err == nil {
		y.most = max(y.most, value)
	}
}

// marked notes how a number written as text is written: its thousands mark,
// its brackets, its trailing minus, its symbol and its percent sign.
func (y *tally) marked(raw string) {
	inner := strings.Trim(raw, "()-£$€% ")
	y.marks["thousands"] = y.marks["thousands"] || grouped.MatchString(inner)
	y.marks["brackets"] = y.marks["brackets"] || strings.HasPrefix(raw, "(") && strings.HasSuffix(raw, ")")
	y.marks["trailing_minus"] = y.marks["trailing_minus"] || strings.HasSuffix(raw, "-")
	y.marks["percent"] = y.marks["percent"] || strings.Contains(raw, "%")
	for _, symbol := range []string{"£", "$", "€"} {
		y.marks[symbol] = y.marks[symbol] || strings.Contains(raw, symbol)
	}
	y.whole = y.whole && !strings.Contains(strings.ReplaceAll(inner, ",", ""), ".") && !strings.Contains(raw, "%")
	y.size(strings.ReplaceAll(inner, ",", ""))
}

// The ways a date is written as text that the draft knows, each with its
// format in the letters of FORMAT().
var written = []struct {
	form   *regexp.Regexp
	format string
}{
	{regexp.MustCompile(`^\d{4}-\d{1,2}-\d{1,2}`), ""}, // ISO text, which needs no format
	{regexp.MustCompile(`^\d{1,2}/\d{1,2}/\d{4}`), "d/M/yyyy"},
	{regexp.MustCompile(`^\d{1,2}/\d{1,2}/\d{2}\b`), "d/M/yy"},
	{regexp.MustCompile(`^\d{1,2}-\d{1,2}-\d{4}`), "d-M-yyyy"},
	{regexp.MustCompile(`^\d{1,2} [A-Za-z]{3} \d{4}`), "d MMM yyyy"},
	{regexp.MustCompile(`^\d{1,2}-[A-Za-z]{3}-\d{4}`), "d-MMM-yyyy"},
	{regexp.MustCompile(`^\d{1,2}-[A-Za-z]{3}-\d{2}\b`), "d-MMM-yy"},
	{regexp.MustCompile(`^\d{1,2} [A-Za-z]{4,9} \d{4}`), "d MMMM yyyy"},
}

// written counts a date written as text, and keeps the format that reads
// it.
func (y *tally) written(raw string) {
	day, clock := raw, ""
	if at := strings.LastIndex(raw, " "); at > 0 && strings.Contains(raw[at:], ":") {
		day, clock = raw[:at], raw[at+1:]
	}
	y.date(clock != "" && strings.Trim(clock, "0:") != "")
	format, known := "", false
	for _, w := range written {
		if w.form.MatchString(day) {
			format, known = w.format, true
			break
		}
	}
	switch {
	case !known:
		y.odd = append(y.odd, strconv.Quote(clip(raw))+" is a date written a way the draft has no format for")
		return
	case format == "":
		return
	case clock != "" && strings.Count(clock, ":") == 2:
		format += " H:mm:ss"
	case clock != "":
		format += " H:mm"
	}
	if parts := strings.FieldsFunc(day, func(r rune) bool { return r == '/' || r == '-' }); len(parts) == 3 && strings.HasPrefix(format, "d/M") || len(parts) == 3 && strings.HasPrefix(format, "d-M-") {
		first, _ := strconv.Atoi(parts[0])
		second, _ := strconv.Atoi(parts[1])
		y.dayFirst, y.monthFirst = y.dayFirst || first > 12, y.monthFirst || second > 12
		if first <= 12 && second <= 12 && first != second {
			y.unsure = raw
		}
	}
	if !slices.Contains(y.forms, format) {
		y.forms = append(y.forms, format)
	}
}

// typed settles the column's type: the kind most of its values are, where
// that is three quarters of them, and text otherwise.
func (y *tally) typed() typed {
	n := y.n
	if n["datetime"] > 0 {
		n["datetime"], n["date"] = n["datetime"]+n["date"], 0
	}
	if n["digits"] > 0 && n["digits"] == n["number"] {
		n["text"] += 2 * n["number"] // digits typed as text throughout: a code
		n["number"] = 0
	}
	delete(n, "digits")
	total, best := 0, "text"
	for _, kind := range []string{"number", "date", "datetime", "yes_no", "hours", "text", "words"} {
		total += n[kind]
		if kind != "words" && kind != "text" && n[kind] > n[best] {
			best = kind
		}
	}
	dates := best == "date" || best == "datetime"
	if best == "text" || float64(n[best]) < 0.75*float64(total) && !(dates && n["words"] == 0) {
		return typed{typ: textType(y.longest + y.longest/2)}
	}
	out := typed{}
	if len(y.odd) > 0 {
		out.note = "does not fit: " + strings.Join(y.odd, ", ")
	}
	switch best {
	case "number":
		out.typ, out.keys = y.numberType(), y.numberKeys()
	case "yes_no":
		out.typ = "bit"
	case "hours":
		out.typ, out.keys = "float", []string{"duration: hours"}
	default:
		out.typ = map[string]string{"date": "date", "datetime": "datetime2(0)"}[best]
		y.dated(&out)
	}
	return out
}

func (y *tally) numberType() string {
	switch {
	case !y.whole:
		return "float"
	case y.most > math.MaxInt32:
		return "bigint"
	}
	return "int"
}

func (y *tally) numberKeys() []string {
	var keys []string
	if y.marks["thousands"] {
		keys = append(keys, `thousands_mark: ","`)
	}
	var negative, symbols []string
	for _, how := range []string{"brackets", "trailing_minus"} {
		if y.marks[how] {
			negative = append(negative, how)
		}
	}
	for _, symbol := range []string{"£", "$", "€"} {
		if y.marks[symbol] {
			symbols = append(symbols, strconv.Quote(symbol))
		}
	}
	if len(negative) > 0 {
		keys = append(keys, "negative: ["+strings.Join(negative, ", ")+"]")
	}
	if len(symbols) > 0 {
		keys = append(keys, "symbols: ["+strings.Join(symbols, ", ")+"]")
	}
	if y.marks["percent"] {
		keys = append(keys, "percent: true")
	}
	return keys
}

// dated gives a date column the formats its texts are written in, and says
// where a date could be read two ways.
func (y *tally) dated(out *typed) {
	forms := slices.Clone(y.forms)
	for i, form := range forms {
		if y.monthFirst && !y.dayFirst {
			forms[i] = strings.Replace(strings.Replace(form, "d/M", "M/d", 1), "d-M-", "M-d-", 1)
		}
	}
	if len(forms) > 0 {
		out.keys = append(out.keys, "formats: ["+quoteAll(forms)+"]")
	}
	var notes []string
	if out.note != "" {
		notes = append(notes, out.note)
	}
	switch {
	case y.dayFirst && y.monthFirst:
		notes = append(notes, "some dates are day first and some month first: no one format reads them")
	case y.unsure != "" && !y.dayFirst && !y.monthFirst:
		notes = append(notes, fmt.Sprintf("%s could be day first or month first, and day first is guessed: check", y.unsure))
	}
	if y.zero != "" {
		notes = append(notes, y.zero+" holds 0 under a date format, which is no date")
	}
	out.note = strings.Join(notes, "; ")
}
