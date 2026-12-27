// Package conv turns an Excel cell, or a CSV field's text, into a typed value
// by the rules of ADR 0026, straight into typed column storage.
// PROTOTYPE for issue #381. Throwaway code, not product code.
package conv

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"scoot-prototype/workbookreader/cell"
)

// Spec is one declared column, block-level keys already merged in. Keys that
// a csv: or excel: block may give (marks, negative, symbols, formats) are
// passed over on a column of another family; the column's own keys (percent,
// yes, no, duration) are an error there.
type Spec struct {
	Type          string // a SQL Server type as T-SQL writes it
	DecimalMark   string // "" is "."
	ThousandsMark string // "" is none
	Negative      []string
	Symbols       []string
	Percent       bool
	Formats       []string // in T-SQL's FORMAT() letters
	Yes, No       []string // replace the built-in set, given together
	Duration      string   // "hours", "minutes", "seconds" or "days"
	NullWords     []string
}

// Book is what a value needs to know of the file it is in.
type Book struct {
	Date1904 bool
	// Shown renders a number as Excel shows it.
	Shown func(raw []byte, format string) (string, error)
	// CSV says the values are fields of a CSV file: text lands with its
	// spaces, where Excel text is trimmed (ADR 0025).
	CSV bool
}

// Storage says which slice of a Column holds its values.
type Storage uint8

const (
	Int64   Storage = iota // Ints
	Int128s                // Wide
	Float64                // Floats
	Boolean                // Bools
	Text                   // Arena and Offsets
)

type family uint8

const (
	famText family = iota
	famInt
	famDecimal
	famFloat
	famDuration
	famDate
	famStamp
	famTime
	famBit
)

// Kept is how many failures a column keeps.
const Kept = 5

// Failure is one value that did not fit.
type Failure struct {
	Row    int32
	Value  string // as stored, cut at 60 characters
	Reason string
	Key    string // the key or keys that would have made it fit, or ""
}

// Column is one column's values, a slot a row, and what did not fit. A value
// that does not fit takes a NULL's slot. It is not safe for two goroutines.
type Column struct {
	// What the values are held as, by Storage:
	//   Ints    integers; decimal, numeric (precision to 18), money and
	//           smallmoney as a count of the smallest unit; date as days
	//           since 1970-01-01; time as microseconds since midnight; the
	//           datetime types as microseconds since 1970-01-01 00:00:00
	//   Wide    decimal and numeric of precision 19 to 38, smallest units
	//   Floats  float, and real already rounded to 32 bits
	//   Bools   bit
	//   Arena   text: row i is Arena[Offsets[i]:Offsets[i+1]]
	Ints    []int64
	Wide    []Int128
	Floats  []float64
	Bools   []bool
	Arena   []byte
	Offsets []int64
	Valid   []uint64 // a bit a row, lowest first; 0 is NULL

	Failed   int64     // values that did not fit, since NewColumn
	Failures []Failure // the first of them

	spec  Spec
	typ   sqlType
	book  Book
	fam   family
	store Storage
	n     int

	posMax, negMax u128 // the greatest magnitudes, integers and decimals
	scale          int
	num            numberRules
	durUnit        int64 // milliseconds in the duration's unit
	formats        []*format
	yes, no        [][]byte

	nulls      [][]byte
	nullDigits bool // a null word holds a digit
	lastFormat string
	lastDigit  bool // showsDigit(lastFormat)
	digitByFmt map[string]bool
	scratch    [64]byte
}

// NewColumn checks a declaration and makes its column.
func NewColumn(spec Spec, book Book) (*Column, error) {
	t, err := parseType(spec.Type)
	if err != nil {
		return nil, err
	}
	c := &Column{spec: spec, typ: t, book: book, Offsets: []int64{0}, digitByFmt: map[string]bool{}}
	number := true
	switch t.name {
	case "tinyint":
		c.fam, c.posMax = famInt, u128{0, math.MaxUint8}
	case "smallint":
		c.fam, c.posMax, c.negMax = famInt, u128{0, math.MaxInt16}, u128{0, 1 << 15}
	case "int":
		c.fam, c.posMax, c.negMax = famInt, u128{0, math.MaxInt32}, u128{0, 1 << 31}
	case "bigint":
		c.fam, c.posMax, c.negMax = famInt, u128{0, math.MaxInt64}, u128{0, 1 << 63}
	case "money":
		c.fam, c.scale, c.posMax, c.negMax = famDecimal, 4, u128{0, math.MaxInt64}, u128{0, 1 << 63}
	case "smallmoney":
		c.fam, c.scale, c.posMax, c.negMax = famDecimal, 4, u128{0, math.MaxInt32}, u128{0, 1 << 31}
	case "decimal", "numeric":
		c.fam, c.scale = famDecimal, t.scale
		c.posMax = wide10[t.n].minusOne()
		c.negMax = c.posMax
		if t.n > 18 {
			c.store = Int128s
		}
	case "float", "real":
		c.fam, c.store = famFloat, Float64
	case "bit":
		c.fam, c.store, number = famBit, Boolean, false
	case "date":
		c.fam, number = famDate, false
	case "datetime2", "datetime", "smalldatetime":
		c.fam, number = famStamp, false
	case "time":
		c.fam, number = famTime, false
	default:
		c.fam, c.store, number = famText, Text, false
	}

	if number {
		if c.num, err = newNumberRules(spec); err != nil {
			return nil, err
		}
	} else if spec.Percent {
		return nil, fmt.Errorf("percent: %s is not a number", t)
	}
	if spec.Duration != "" {
		unit, ok := map[string]int64{"seconds": 1000, "minutes": 60_000, "hours": 3_600_000, "days": dayMillis}[spec.Duration]
		switch {
		case !ok:
			return nil, fmt.Errorf("duration: %q is not hours, minutes, seconds or days", spec.Duration)
		case !number:
			return nil, fmt.Errorf("duration: %s is not a number", t)
		case spec.Percent:
			return nil, errors.New("duration and percent cannot both be given")
		}
		c.fam, c.durUnit = famDuration, unit
	}
	if c.fam == famDate || c.fam == famStamp || c.fam == famTime {
		for _, f := range spec.Formats {
			p, err := parseFormat(f)
			if err != nil {
				return nil, err
			}
			c.formats = append(c.formats, p)
		}
	}
	if err := c.yesNo(); err != nil {
		return nil, err
	}
	for _, w := range spec.NullWords {
		word := bytes.TrimSpace([]byte(w))
		if len(word) == 0 {
			return nil, errors.New("null_words: a null word cannot be empty")
		}
		c.nulls = append(c.nulls, word)
		c.nullDigits = c.nullDigits || bytes.ContainsAny(word, "0123456789")
	}
	return c, nil
}

func (c *Column) yesNo() error {
	if len(c.spec.Yes) == 0 && len(c.spec.No) == 0 {
		c.yes = [][]byte{[]byte("true"), []byte("yes"), []byte("y"), []byte("1")}
		c.no = [][]byte{[]byte("false"), []byte("no"), []byte("n"), []byte("0")}
		return nil
	}
	if c.fam != famBit {
		return fmt.Errorf("yes and no: %s is not bit", c.typ)
	}
	if len(c.spec.Yes) == 0 || len(c.spec.No) == 0 {
		return errors.New("yes and no replace the built-in words together: give both")
	}
	for i, list := range [][]string{c.spec.Yes, c.spec.No} {
		for _, w := range list {
			word := bytes.TrimSpace([]byte(w))
			if len(word) == 0 {
				return errors.New("yes and no: a word cannot be empty")
			}
			if i == 0 {
				c.yes = append(c.yes, word)
				continue
			}
			if matches(c.yes, word) {
				return fmt.Errorf("%q is in both yes and no", w)
			}
			c.no = append(c.no, word)
		}
	}
	return nil
}

// Storage says which slice holds the values.
func (c *Column) Storage() Storage { return c.store }

// Type is the declared type, as scoot spells it.
func (c *Column) Type() string { return c.typ.String() }

// Len is how many rows the column holds.
func (c *Column) Len() int { return c.n }

// Null says whether a row is NULL, or did not fit.
func (c *Column) Null(row int) bool { return c.Valid[row>>6]&(1<<(row&63)) == 0 }

// TextAt is a row of a text column.
func (c *Column) TextAt(row int) []byte { return c.Arena[c.Offsets[row]:c.Offsets[row+1]] }

// Reset empties the storage for the next batch and keeps its memory. The
// failures stay: they are counted over the whole file set.
func (c *Column) Reset() {
	c.n = 0
	c.Ints, c.Wide, c.Floats, c.Bools = c.Ints[:0], c.Wide[:0], c.Floats[:0], c.Bools[:0]
	c.Arena, c.Offsets, c.Valid = c.Arena[:0], c.Offsets[:1], c.Valid[:0]
}

// SetBook moves the column to the next file of the file set.
func (c *Column) SetBook(book Book) { c.book = book }

// slot starts the next row and says whether it holds a value.
func (c *Column) slot(valid uint64) {
	i := c.n & 63
	if i == 0 {
		c.Valid = append(c.Valid, valid)
	} else {
		c.Valid[c.n>>6] |= valid << i
	}
	c.n++
}

func (c *Column) null() {
	c.slot(0)
	switch c.store {
	case Int64:
		c.Ints = append(c.Ints, 0)
	case Int128s:
		c.Wide = append(c.Wide, Int128{})
	case Float64:
		c.Floats = append(c.Floats, 0)
	case Boolean:
		c.Bools = append(c.Bools, false)
	case Text:
		c.Offsets = append(c.Offsets, int64(len(c.Arena)))
	}
}

func (c *Column) putInt(v int64) why {
	c.slot(1)
	c.Ints = append(c.Ints, v)
	return fits
}

func (c *Column) putFloat(v float64) why {
	c.slot(1)
	c.Floats = append(c.Floats, v)
	return fits
}

func (c *Column) putBool(v bool) why {
	c.slot(1)
	c.Bools = append(c.Bools, v)
	return fits
}

// Add appends one value, a NULL, or a value that does not fit, which is
// counted. It never stops at a failure.
func (c *Column) Add(v cell.Value, row int32) {
	if v.Kind == cell.Blank {
		c.null()
		return
	}
	w := c.add(v)
	if w == fits {
		return
	}
	c.null()
	if w != isNull {
		c.fail(v, row, w)
	}
}

// add appends the value when it fits and nothing when it does not.
func (c *Column) add(v cell.Value) why {
	if v.Kind == cell.FormulaNoValue {
		return whyNoSavedValue
	}
	if v.Kind == cell.Text {
		return c.addText(v.Raw)
	}
	if len(c.nulls) > 0 {
		if w := c.nullWord(v); w != fits {
			return w
		}
	}
	switch v.Kind {
	case cell.Number:
		return c.addNumber(v)
	case cell.Bool:
		return c.addBool(v)
	case cell.ISODate:
		return c.addISODate(v)
	}
	return whyErrorCell
}

func (c *Column) addNumber(v cell.Value) why {
	if c.fam == famText {
		return c.addShown(v)
	}
	var n num
	if !parseStored(v.Raw, &n) {
		return whyNotNumber
	}
	switch c.fam {
	case famInt:
		return c.landInt(&n)
	case famDecimal:
		return c.landDecimal(&n)
	case famFloat:
		return c.landFloat(&n)
	case famDuration:
		days, ms, w := serialParts(&n)
		if w != fits {
			return w
		}
		total := days*dayMillis + ms
		if n.neg {
			total = -total
		}
		return c.landDuration(total)
	case famBit:
		return c.landStoredBit(&n)
	}
	return c.landStoredDate(&n)
}

func (c *Column) landStoredBit(n *num) why {
	// A number that rounds to 1 at 15 digits is held as 1, 10 or 100...
	one, zero := n.lo != 0 && n.exp <= 0 && n.exp >= -15 && !n.neg && n.lo == pow10[-n.exp], n.lo == 0
	if !one && !zero {
		return whyNotOneOrZero
	}
	digit := []byte("0")
	if one {
		digit = []byte("1")
	}
	// Lists that give the digit the other meaning leave no one reading.
	if len(c.spec.Yes) > 0 && (one && matches(c.no, digit) || zero && matches(c.yes, digit)) {
		return whyBitReversed
	}
	return c.putBool(one)
}

func (c *Column) addBool(v cell.Value) why {
	yes := len(v.Raw) == 1 && v.Raw[0] == '1'
	if !yes && (len(v.Raw) != 1 || v.Raw[0] != '0') {
		return whyNotBool
	}
	switch c.fam {
	case famBit:
		return c.putBool(yes)
	case famText:
		return c.landText(shownBool(v.Raw))
	}
	return whyBool
}

func shownBool(raw []byte) []byte {
	if string(raw) == "1" {
		return []byte("TRUE")
	}
	return []byte("FALSE")
}

func (c *Column) addISODate(v cell.Value) why {
	switch c.fam {
	case famText:
		return c.addShown(v)
	case famDate, famStamp, famTime:
		var m moment
		if w := parseISO(bytes.TrimSpace(v.Raw), &m); w != fits {
			return w
		}
		// A stored date and time is rounded to the millisecond, as a serial is.
		m.us = (m.us + 500) / 1000 * 1000
		if m.us == dayMicros && m.hasDate {
			m.days, m.us = m.days+1, 0
		}
		return c.landMoment(&m)
	}
	return whyISODate
}

// addText is the whole of what a CSV field needs, and an Excel cell of text.
func (c *Column) addText(raw []byte) why {
	b := bytes.TrimSpace(raw)
	if len(c.nulls) > 0 && matches(c.nulls, b) {
		return isNull
	}
	if c.fam == famText {
		if c.book.CSV {
			b = raw
		}
		return c.landText(b)
	}
	if len(b) == 0 {
		if c.book.CSV && len(raw) > 0 {
			return whyOnlySpaces
		}
		return isNull
	}
	switch c.fam {
	case famBit:
		switch {
		case matches(c.yes, b):
			return c.putBool(true)
		case matches(c.no, b):
			return c.putBool(false)
		}
		return whyNotYesNo
	case famDate, famStamp, famTime:
		return c.addDateText(b)
	case famDuration:
		ms, w := parseDuration(b)
		if w != fits {
			return w
		}
		return c.landDuration(ms)
	}
	var n num
	if w := c.num.parse(b, &n); w != fits {
		return w
	}
	switch c.fam {
	case famInt:
		return c.landInt(&n)
	case famDecimal:
		return c.landDecimal(&n)
	}
	return c.landFloat(&n)
}

// landText appends text that is no longer than the type holds. A char or
// varchar is counted in characters, as scoot's check before writing counts
// one (it is exact in a single-byte code page, the only kind that check
// allows), and nchar and nvarchar in UTF-16 units.
func (c *Column) landText(b []byte) why {
	if c.typ.n > 0 && len(b) > c.typ.n && c.textUnits(b) > c.typ.n {
		return whyTooLong
	}
	c.slot(1)
	c.Arena = append(c.Arena, b...)
	c.Offsets = append(c.Offsets, int64(len(c.Arena)))
	return fits
}

func (c *Column) textUnits(b []byte) int {
	units := utf8.RuneCount(b)
	if c.typ.name[0] == 'n' {
		for _, x := range b {
			if x >= 0xf0 { // the first byte of a character above U+FFFF
				units++
			}
		}
	}
	return units
}

// addShown lands a number or an ISO date in a text column as Excel shows it.
func (c *Column) addShown(v cell.Value) why {
	s, w := c.shown(v)
	if w != fits {
		return w
	}
	at := len(c.Arena)
	c.Arena = append(c.Arena, s...)
	b := bytes.TrimSpace(c.Arena[at:])
	c.Arena = c.Arena[:at] // landText moves b down over the spaces
	return c.landText(b)
}

func (c *Column) shown(v cell.Value) (string, why) {
	if c.book.Shown == nil {
		return "", whyCannotShow
	}
	raw := v.Raw
	if v.Kind == cell.ISODate {
		var m moment
		if w := parseISO(bytes.TrimSpace(raw), &m); w != fits {
			return "", w
		}
		raw = c.isoSerial(&m)
	}
	s, err := c.book.Shown(raw, v.Format)
	if err != nil {
		return "", whyCannotShow
	}
	return s, fits
}

// nullWord matches a value that is not text against the null words, as it is
// shown. isNull is a match, fits is none.
func (c *Column) nullWord(v cell.Value) why {
	switch v.Kind {
	case cell.Bool:
		if matches(c.nulls, shownBool(v.Raw)) {
			return isNull
		}
		return fits
	case cell.Error:
		if matches(c.nulls, bytes.TrimSpace(v.Raw)) {
			return isNull
		}
		return fits
	}
	// Rendering every number would cost more than converting it. A format
	// that always shows a digit cannot show a word that has none.
	if !c.nullDigits && c.showsDigit(v.Format) {
		return fits
	}
	s, w := c.shown(v)
	if w != fits {
		return w
	}
	if matches(c.nulls, []byte(strings.TrimSpace(s))) {
		return isNull
	}
	return fits
}

func (c *Column) showsDigit(format string) bool {
	if format == c.lastFormat && format != "" {
		return c.lastDigit
	}
	d, ok := c.digitByFmt[format]
	if !ok {
		d = alwaysShowsDigit(format)
		c.digitByFmt[format] = d
	}
	c.lastFormat, c.lastDigit = format, d
	return d
}

// matches says whether a trimmed value is one of a list's words, whatever the
// case.
func matches(words [][]byte, b []byte) bool {
	for _, w := range words {
		if len(w) == len(b) {
			if (w[0]^b[0])&0x5f == 0 || w[0] >= 0x80 || b[0] >= 0x80 {
				if bytes.EqualFold(w, b) {
					return true
				}
			}
			continue
		}
		// A few letters fold to one of another length: U+212A and k.
		if len(b) <= 3*len(w) && len(w) <= 3*len(b) && (!ascii(w) || !ascii(b)) && bytes.EqualFold(w, b) {
			return true
		}
	}
	return false
}

func ascii(b []byte) bool {
	return !slices.ContainsFunc(b, func(x byte) bool { return x >= 0x80 })
}

// alwaysShowsDigit says that every number under a format is shown with at
// least one digit. It may say false of a format that does.
func alwaysShowsDigit(format string) bool {
	if format == "" || strings.EqualFold(format, "General") {
		return true
	}
	section, digit := 0, false
	for i := 0; i < len(format); i++ {
		switch ch := format[i] | 0x20; format[i] {
		case '"':
			for i++; i < len(format) && format[i] != '"'; i++ {
			}
		case '\\', '_', '*':
			i++
		case '[':
			end := strings.IndexByte(format[i:], ']')
			if end < 0 {
				return false
			}
			inside := strings.ToLower(format[i+1 : i+end])
			digit = digit || inside != "" && strings.Trim(inside, "hms") == ""
			i += end
		case ';':
			if !digit {
				return false
			}
			if section++; section == 3 {
				return true // the fourth section is for text
			}
			digit = false
		case '0':
			digit = true
		default:
			switch ch {
			case 'y', 'h', 's':
				digit = true
			case 'd', 'm':
				run := 1
				for i+1 < len(format) && format[i+1]|0x20 == ch {
					i, run = i+1, run+1
				}
				digit = digit || run <= 2
			case 'g':
				if len(format) >= i+7 && strings.EqualFold(format[i:i+7], "General") {
					digit, i = true, i+6
				}
			}
		}
	}
	return digit
}
