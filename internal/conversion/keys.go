package conversion

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Keys are what a column's own entry declares of how its values are written
// (ADR 0026). A key the column's type cannot take is a problem.
//
// A list that is nil was not given. One that is given and empty replaces the
// format block's with nothing.
type Keys struct {
	// DecimalMark is the one character between a number's whole part and
	// its fraction; a point when neither the column nor the block gives one.
	DecimalMark string
	// ThousandsMark is the one character between a number's groups of three
	// digits; none when neither gives one.
	ThousandsMark string
	// Negative holds the ways a number is written negative besides a
	// leading minus: brackets, trailing_minus.
	Negative []string
	// Symbols are texts removed from either end of a number, one from each.
	Symbols []string
	// Percent takes 15% as 0.15.
	Percent bool
	// Duration reads h:mm or h:mm:ss into a number of hours, minutes,
	// seconds or days.
	Duration string
	// Formats are the ways a date or a time is written besides ISO text, in
	// the letters of T-SQL's FORMAT().
	Formats []string
	// NoSerials is serials: false: no stored number in a date or time
	// column of a workbook is a date serial.
	NoSerials bool
	// Yes and No are the words of a bit column, which replace the whole
	// fixed set and are given together.
	Yes, No []string
	// ShortDate is how a text column shows a cell under the system's short
	// date, the built-in number formats 14 and 22 (ADR 0029): a date in the
	// letters of T-SQL's FORMAT().
	ShortDate string
}

// Block are the keys given once in the format's block (csv: or excel:) for
// every column of the pipeline. A column's own key replaces the block's and
// does not add to it, and a key the column's type does not take is passed
// over.
type Block struct {
	DecimalMark, ThousandsMark string
	Negative, Symbols, Formats []string
	// ShortDate is the short date of every text column that gives none.
	ShortDate string
	// NullWords are the texts that are NULL in every column, matched before
	// anything else, trimmed and whatever the case.
	NullWords []string
}

// The values of negative and of duration.
const (
	Brackets      = "brackets"
	TrailingMinus = "trailing_minus"
)

// durations are the units of duration, each in microseconds.
var durations = map[string]int64{"seconds": 1_000_000, "minutes": 60_000_000, "hours": 3_600_000_000, "days": dayMicros}

// Problem is one fault of a column's declaration, as validate reports it.
type Problem struct {
	// Key is the key at fault, and Item the place of the entry at fault in
	// its list, or -1 when it is not one entry's.
	Key  string
	Item int
	// Message says what is wrong, and starts with the key.
	Message string
}

func (p Problem) Error() string { return p.Message }

// problems gathers the faults of a declaration.
type problems []Problem

func (p *problems) add(key string, item int, format string, args ...any) {
	*p = append(*p, Problem{Key: key, Item: item, Message: key + ": " + fmt.Sprintf(format, args...)})
}

// markProblem says why text cannot be a mark, or nothing when it can.
func markProblem(mark string, thousands bool) string {
	switch {
	case mark == "":
		return "a mark is one character, and this is empty"
	case utf8.RuneCountInString(mark) != 1:
		return fmt.Sprintf("a mark is one character, and %q is %d", mark, utf8.RuneCountInString(mark))
	case strings.ContainsAny(mark, "0123456789+-()%eE"):
		return fmt.Sprintf("%q is part of a number however it is written, and cannot be a mark", mark)
	case !thousands && strings.Trim(mark, spaces) == "":
		return "a space cannot be the decimal mark"
	}
	return ""
}

// sameMark says two marks are one: a space as the thousands mark is every
// space an author cannot tell from it.
func sameMark(a, b string) bool {
	return a == b || isSpaceMark(a) && isSpaceMark(b)
}

func isSpaceMark(mark string) bool { return mark == " " || mark == "\u00a0" || mark == "\u202f" }

// checkNumberKeys checks the marks, the ways of writing a negative and the
// symbols, a column's or a block's.
func (p *problems) checkNumberKeys(decimal, thousands string, hasDecimal, hasThousands bool, negative, symbols []string) {
	if hasDecimal {
		if why := markProblem(decimal, false); why != "" {
			p.add("decimal_mark", -1, "%s", why)
		}
	}
	if hasThousands {
		if why := markProblem(thousands, true); why != "" {
			p.add("thousands_mark", -1, "%s", why)
		}
	}
	for i, n := range negative {
		if n != Brackets && n != TrailingMinus {
			p.add("negative", i, "%q is not a way to write a negative number; it is %s or %s", n, Brackets, TrailingMinus)
		}
	}
	for i, s := range symbols {
		sym := strings.Trim(s, spaces)
		switch {
		case sym == "%":
			p.add("symbols", i, "%q is not a symbol to remove: it divides the number by 100, which is percent: true", s)
		case sym == "":
			p.add("symbols", i, "a symbol cannot be empty")
		case strings.ContainsAny(sym, "0123456789+-()%"):
			p.add("symbols", i, "%q holds a digit, a sign, a bracket or a percent sign, which are part of the number", s)
		}
	}
}

// BlockProblems are the faults of a format block's keys, whatever the
// columns.
func BlockProblems(b Block) []Problem {
	var p problems
	p.checkNumberKeys(b.DecimalMark, b.ThousandsMark, b.DecimalMark != "", b.ThousandsMark != "", b.Negative, b.Symbols)
	decimal := b.DecimalMark
	if decimal == "" {
		decimal = "."
	}
	if b.ThousandsMark != "" && sameMark(b.ThousandsMark, decimal) {
		p.add("thousands_mark", -1, "%q is the decimal mark too; declare a decimal_mark that is not", b.ThousandsMark)
	}
	p.symbolsAgainstMarks(b.Symbols, decimal, b.ThousandsMark)
	for i, f := range b.Formats {
		if _, err := parseFormat(f); err != nil {
			p.add("formats", i, "%v", err)
		}
	}
	if b.ShortDate != "" {
		if _, err := parseShortDate(b.ShortDate); err != nil {
			p.add("short_date", -1, "%v", err)
		}
	}
	for i, w := range b.NullWords {
		if strings.Trim(w, spaces) == "" {
			p.add("null_words", i, "a null word cannot be empty text: an empty value is already NULL")
		}
	}
	return p
}

func (p *problems) symbolsAgainstMarks(symbols []string, decimal, thousands string) {
	for i, s := range symbols {
		if sym := strings.Trim(s, spaces); sym != "" && (sym == decimal || sym == thousands) {
			p.add("symbols", i, "%q is a mark of the number, and cannot be removed as a symbol", s)
		}
	}
}

// Problems are the faults of a column's own keys, given its type and the
// format block's keys: a key its type cannot take, a value that is not one,
// and keys that contradict each other. It is empty for a type that is not
// one, which NewColumn refuses.
func Problems(spec Spec) []Problem {
	c, err := typed(spec.Type)
	if err != nil {
		return nil
	}
	var p problems
	number := c.fam == famInt || c.fam == famDecimal || c.fam == famFloat
	moment := c.fam == famDate || c.fam == famStamp || c.fam == famTime
	p.misplaced(c, spec.Keys, number, moment)
	switch {
	case number && spec.Duration != "":
		p.duration(spec.Keys)
	case number:
		p.number(spec)
	case moment:
		p.formats(c, spec.Formats)
	case c.fam == famBit:
		p.yesNo(spec.Keys)
	case c.fam == famText && spec.ShortDate != "":
		if _, err := parseShortDate(spec.ShortDate); err != nil {
			p.add("short_date", -1, "%v", err)
		}
	}
	return p
}

// given is a key and whether a declaration gives it.
type given struct {
	key string
	is  bool
}

// numberKeys are the keys only a number takes, without duration.
func numberKeys(k Keys) []given {
	return []given{
		{"decimal_mark", k.DecimalMark != ""}, {"thousands_mark", k.ThousandsMark != ""}, {"negative", k.Negative != nil},
		{"symbols", k.Symbols != nil}, {"percent", k.Percent},
	}
}

// misplaced reports each key the column's type cannot take.
func (p *problems) misplaced(c *Column, k Keys, number, moment bool) {
	var keys []given
	only := func(family string) {
		for _, g := range keys {
			if g.is {
				p.add(g.key, -1, "only %s takes %s, and %s is not one", family, g.key, c.typ)
			}
		}
	}
	if !number {
		keys = append(numberKeys(k), given{"duration", k.Duration != ""})
		only("a number")
	}
	if !moment {
		keys = []given{{"formats", k.Formats != nil}, {"serials", k.NoSerials}}
		only("a date or a time")
	}
	if c.fam != famBit {
		keys = []given{{"yes", k.Yes != nil}, {"no", k.No != nil}}
		only("a bit column")
	}
	if c.fam != famText && k.ShortDate != "" {
		takes := ""
		if moment {
			takes = ": a date column takes the cell whatever its format"
		}
		p.add("short_date", -1, "only a text column takes short_date, and %s is not one%s", c.typ, takes)
	}
}

// duration checks the keys of a number column that reads a duration.
func (p *problems) duration(k Keys) {
	if _, ok := durations[k.Duration]; !ok {
		p.add("duration", -1, "%q is not a unit; it is hours, minutes, seconds or days", k.Duration)
	}
	keys := numberKeys(k)
	// percent first, as a message lists them.
	for _, g := range append(keys[4:], keys[:4]...) {
		if g.is {
			p.add(g.key, -1, "a column with duration reads h:mm or h:mm:ss and no number, so it takes no %s", g.key)
		}
	}
}

// number checks the keys of a number column, its own against the block's.
func (p *problems) number(spec Spec) {
	k := spec.Keys
	p.checkNumberKeys(k.DecimalMark, k.ThousandsMark, k.DecimalMark != "", k.ThousandsMark != "", k.Negative, k.Symbols)
	r := resolve(spec)
	switch {
	case r.ThousandsMark == "" || !sameMark(r.ThousandsMark, r.DecimalMark):
	case k.ThousandsMark != "":
		p.add("thousands_mark", -1, "%q is the decimal mark too; declare a decimal_mark that is not", k.ThousandsMark)
	case k.DecimalMark != "":
		p.add("decimal_mark", -1, "%q is the thousands mark too, which the block gives; declare a thousands_mark that is not", k.DecimalMark)
	}
	if k.Symbols != nil {
		p.symbolsAgainstMarks(k.Symbols, r.DecimalMark, r.ThousandsMark)
	}
}

// formats checks the formats of a date or time column.
func (p *problems) formats(c *Column, formats []string) {
	for i, written := range formats {
		f, err := parseFormat(written)
		switch {
		case err != nil:
			p.add("formats", i, "%v", err)
		case c.fam == famTime && f.hasDate:
			p.add("formats", i, "%q holds a date, which a time column does not take", written)
		case c.fam != famTime && !f.hasDate:
			p.add("formats", i, "%q holds no date, and a format for %s holds a day, a month and a year", written, c.typ)
		}
	}
}

// yesNo checks the lists of a bit column.
func (p *problems) yesNo(k Keys) {
	switch {
	case k.Yes == nil && k.No == nil:
		return
	case k.No == nil:
		p.add("yes", -1, "yes and no replace the whole set of words together, so yes needs no beside it")
		return
	case k.Yes == nil:
		p.add("no", -1, "yes and no replace the whole set of words together, so no needs yes beside it")
		return
	}
	var yes [][]byte
	for i, list := range [][]string{k.Yes, k.No} {
		key := []string{"yes", "no"}[i]
		if len(list) == 0 {
			p.add(key, -1, "at least one word is needed")
		}
		for j, w := range list {
			word := bytes.Trim([]byte(w), spaces)
			switch {
			case len(word) == 0:
				p.add(key, j, "a word cannot be empty")
			case i == 0:
				yes = append(yes, word)
			case matches(yes, word):
				p.add(key, j, "%q is a word of yes too, whatever its case", w)
			}
		}
	}
}

// resolved is a column's keys with the block's where the column gives none.
func resolve(spec Spec) Keys {
	k := spec.Keys
	if k.DecimalMark == "" {
		k.DecimalMark = spec.Block.DecimalMark
	}
	if k.DecimalMark == "" {
		k.DecimalMark = "."
	}
	if k.ThousandsMark == "" {
		k.ThousandsMark = spec.Block.ThousandsMark
	}
	if k.Negative == nil {
		k.Negative = spec.Block.Negative
	}
	if k.Symbols == nil {
		k.Symbols = spec.Block.Symbols
	}
	return k
}

// declare applies a checked declaration's keys to its column.
func (c *Column) declare(spec Spec) error {
	for _, found := range [][]Problem{Problems(spec), BlockProblems(spec.Block)} {
		if len(found) > 0 {
			return found[0]
		}
	}
	c.notNull = spec.NotNull
	for _, w := range spec.Block.NullWords {
		c.nulls = append(c.nulls, bytes.Trim([]byte(w), spaces))
	}
	c.keys = Keys{}
	switch c.fam {
	case famInt, famDecimal, famFloat:
		if unit := durations[spec.Duration]; unit != 0 {
			c.durUnit, c.keys.Duration = unit, spec.Duration
			break
		}
		k := resolve(spec)
		c.keys = Keys{DecimalMark: k.DecimalMark, ThousandsMark: k.ThousandsMark, Negative: k.Negative, Symbols: k.Symbols, Percent: k.Percent}
		c.num = numberRules{decimal: []byte(k.DecimalMark), thousands: []byte(k.ThousandsMark), percent: k.Percent}
		c.num.spaced = isSpaceMark(k.ThousandsMark)
		c.num.brackets, c.num.trailing = slices.Contains(k.Negative, Brackets), slices.Contains(k.Negative, TrailingMinus)
		for _, s := range k.Symbols {
			c.num.symbols = append(c.num.symbols, bytes.Trim([]byte(s), spaces))
		}
		// The longest first, so US$ is taken before $.
		slices.SortStableFunc(c.num.symbols, func(a, b []byte) int { return len(b) - len(a) })
		c.num.keyed = k.DecimalMark != "." || k.ThousandsMark != "" || len(k.Negative) > 0 || len(k.Symbols) > 0 || k.Percent
	case famDate, famStamp, famTime:
		c.noSerials, c.keys.NoSerials = spec.NoSerials, spec.NoSerials
		written, own := spec.Formats, spec.Formats != nil
		if !own {
			written = spec.Block.Formats
		}
		for _, w := range written {
			f, _ := parseFormat(w) // checked
			// One of the block's that this column's type cannot take is
			// passed over.
			if f.hasDate != (c.fam == famTime) {
				c.formats = append(c.formats, f)
				c.keys.Formats = append(c.keys.Formats, w)
			}
		}
	case famBit:
		c.yes, c.no = yesWords, noWords
		if spec.Yes != nil {
			c.yes, c.no = words(spec.Yes), words(spec.No)
			c.keys.Yes, c.keys.No = spec.Yes, spec.No
		}
	case famText:
		if c.keys.ShortDate = spec.ShortDate; c.keys.ShortDate == "" {
			c.keys.ShortDate = spec.Block.ShortDate
		}
		if c.keys.ShortDate != "" {
			c.shortDate, _ = parseShortDate(c.keys.ShortDate) // checked
		}
	}
	return nil
}

func words(list []string) [][]byte {
	out := make([][]byte, len(list))
	for i, w := range list {
		out[i] = bytes.Trim([]byte(w), spaces)
	}
	return out
}

// quoted is a list as a pipeline file writes it: ["a", "b"].
func quotedList(list ...string) string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(out, ", ") + "]"
}
