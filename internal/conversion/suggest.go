package conversion

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The key that would have made a value fit, found by trying it: the value is
// converted again under a changed declaration, and a key is named only when
// it then fits. It is worked out for the few misfits a report shows, never
// for every value.

// key is the key or keys that would have made a misfit fit, or nothing.
func (c *Column) key(m *Misfit) string {
	if !m.tried {
		m.tried, m.Key = true, c.suggest(m)
	}
	return m.Key
}

// fitsWith converts the value again under the column's declaration as change
// alters it, and says whether it then fits.
func (c *Column) fitsWith(m *Misfit, change func(*Spec)) bool {
	return c.with(change).takes(m, c.notNull)
}

// with is the column's declaration as change alters it, or nil where that is
// no declaration.
func (c *Column) with(change func(*Spec)) *Column {
	spec := Spec{Type: c.typ.String(), NotNull: c.notNull, Keys: c.keys}
	spec.Negative, spec.Symbols, spec.Formats = slices.Clone(spec.Negative), slices.Clone(spec.Symbols), slices.Clone(spec.Formats)
	for _, w := range c.nulls {
		spec.Block.NullWords = append(spec.Block.NullWords, string(w))
	}
	change(&spec)
	try, err := NewColumn(spec)
	if err != nil {
		return nil
	}
	return try
}

// takes says whether the misfit's value fits the column, which may be nil.
func (c *Column) takes(m *Misfit, notNull bool) bool {
	if c == nil {
		return false
	}
	c.NextBatch()
	w := c.addText([]byte(m.raw), m.spaced)
	return w == fits || (w == isNull || w == isNullWord) && !notNull
}

// nullLike are texts a file often writes where it has no value.
var nullLike = []string{"-", "--", "–", "—", "?", "n/a", "na", "null", "nil", "none", "nan", "tbc", "tbd", "#n/a", "#ref!", "#value!", "#div/0!", "#name?", "#num!", "#null!"}

func (c *Column) suggest(m *Misfit) string {
	switch m.why {
	case whyAbsent, whyEmpty, whyNullWord, whyTooLong, whyTwoReadings, whyNotUUID:
		return ""
	}
	text := strings.Trim(m.raw, spaces)
	switch m.kind {
	case Text:
	case Error:
		// An error cell fails in every column unless its text is a null word.
		return "null_words: " + quotedList(text)
	default:
		// A stored value is not text: no key of how text is written reads it.
		return ""
	}
	if slices.Contains(nullLike, strings.ToLower(text)) {
		if c.fitsWith(m, func(s *Spec) { s.Block.NullWords = append(s.Block.NullWords, text) }) {
			return "null_words: " + quotedList(text)
		}
	}
	switch c.fam {
	case famDate, famStamp, famTime:
		return c.formatKey(m)
	case famBit:
		return fmt.Sprintf("yes and no, with %s in one of them", strconv.Quote(text))
	case famInt, famDecimal, famFloat:
		if c.durUnit == 0 {
			return c.numberKey(m, text)
		}
	}
	return ""
}

// numberKey finds what a number's text needs: first what its pieces show,
// then the marks that make its digits a number.
func (c *Column) numberKey(m *Misfit, text string) string {
	if strings.Contains(text, ":") {
		var units []string
		for _, unit := range []string{"hours", "minutes", "seconds", "days"} {
			if c.fitsWith(m, func(s *Spec) { s.Keys = Keys{Duration: unit} }) {
				units = append(units, "duration: "+unit)
			}
		}
		return strings.Join(units, " or ")
	}
	var needs []string
	var changes []func(*Spec)
	need := func(key string, change func(*Spec)) {
		needs, changes = append(needs, key), append(changes, change)
	}
	core := text
	var symbols []string
	for range 2 { // one at either end
		if sym := c.undeclaredSymbol(core); sym != "" {
			symbols = append(symbols, sym)
			core = strings.Replace(core, sym, "", 1)
		}
	}
	if len(symbols) > 0 {
		need("symbols: "+quotedList(symbols...), func(s *Spec) { s.Symbols = append(s.Symbols, symbols...) })
	}
	if strings.Contains(core, "(") && !c.num.brackets {
		need("negative: ["+Brackets+"]", func(s *Spec) { s.Negative = append(s.Negative, Brackets) })
	}
	if len(core) > 1 && strings.HasSuffix(strings.TrimRight(core, "%)"+spaces), "-") && !c.num.trailing {
		need("negative: ["+TrailingMinus+"]", func(s *Spec) { s.Negative = append(s.Negative, TrailingMinus) })
	}
	if strings.Contains(core, "%") && !c.num.percent {
		need("percent: true", func(s *Spec) { s.Percent = true })
	}

	type marks struct{ decimal, thousands string }
	now := marks{c.keys.DecimalMark, c.keys.ThousandsMark}
	var present []string
	for _, mark := range []string{",", ".", " ", "\u00a0", "\u202f", "'", "’"} {
		if strings.Contains(core, mark) {
			present = append(present, mark)
		}
	}
	var one, both []marks
	for _, mark := range present {
		one = append(one, marks{now.decimal, mark})
		if mark == "," || mark == "." {
			one = append(one, marks{mark, now.thousands})
			for _, t := range present {
				both = append(both, marks{mark, t})
			}
		}
	}
	// The fewest keys first: the marks as they are, then one changed, then
	// both.
	for _, tries := range [][]marks{{now}, one, both} {
		var keys []string
		for _, try := range tries {
			if !c.fitsWith(m, func(s *Spec) {
				for _, change := range changes {
					change(s)
				}
				s.DecimalMark, s.ThousandsMark = try.decimal, try.thousands
			}) {
				continue
			}
			all := slices.Clone(needs)
			if !sameMark(try.thousands, now.thousands) {
				shown := try.thousands
				if isSpaceMark(shown) {
					shown = " "
				}
				all = append(all, "thousands_mark: "+strconv.Quote(shown))
			}
			if try.decimal != now.decimal {
				all = append(all, "decimal_mark: "+strconv.Quote(try.decimal))
			}
			if key := strings.Join(all, " and "); key != "" && !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
		if len(keys) > 0 {
			return strings.Join(keys, " or ")
		}
	}
	return ""
}

// undeclaredSymbol is a currency sign or up to three letters at one end of a
// number's text, inside its sign or its brackets, that is no declared symbol.
func (c *Column) undeclaredSymbol(text string) string {
	text = strings.Trim(text, "+-()%"+spaces)
	symbol := func(r rune) bool { return unicode.Is(unicode.Sc, r) || unicode.IsLetter(r) }
	head := text[:len(text)-len(strings.TrimLeftFunc(text, symbol))]
	tail := text[len(strings.TrimRightFunc(text, symbol)):]
	for _, s := range []string{head, tail} {
		if n := utf8.RuneCountInString(s); n > 0 && n <= 3 && s != text && !slices.Contains(c.keys.Symbols, s) {
			return s
		}
	}
	return ""
}

// The formats tried on a date or a time that did not fit.
var (
	dateFormats = []string{"d/M/yyyy", "M/d/yyyy", "d-M-yyyy", "M-d-yyyy", "d.M.yyyy", "yyyy/M/d", "yyyy-M-d", "yyyy.M.d",
		"d/M/yy", "M/d/yy", "d-M-yy", "d.M.yy", "d MMM yyyy", "d-MMM-yyyy", "d MMM yy", "d-MMM-yy", "d MMMM yyyy",
		"MMM d, yyyy", "MMMM d, yyyy", "yyyyMMdd"}
	timeFormats = []string{"H:mm", "H:mm:ss", "h:mm tt", "h:mm:ss tt", "h:mmtt", "HHmm", "HHmmss"}
)

// formatTry is a column's declaration with one more format.
type formatTry struct {
	format string
	column *Column
}

// formatKey finds the formats that read a date or a time. Where two read it,
// both are named: which is right is the author's to say.
func (c *Column) formatKey(m *Misfit) string {
	if c.tries == nil {
		// Made once: a preview words every value of a column whose dates are
		// all written another way.
		formats := timeFormats
		if c.fam != famTime {
			formats = slices.Clone(dateFormats)
			for _, d := range dateFormats {
				for _, t := range timeFormats {
					formats = append(formats, d+" "+t)
				}
			}
		}
		for _, f := range formats {
			c.tries = append(c.tries, formatTry{f, c.with(func(s *Spec) { s.Formats = append(s.Formats, f) })})
		}
	}
	var keys []string
	for _, try := range c.tries {
		if try.column.takes(m, c.notNull) {
			keys = append(keys, "formats: "+quotedList(try.format))
		}
	}
	return strings.Join(keys, " or ")
}
