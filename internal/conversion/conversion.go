package conversion

import (
	"bytes"
	"fmt"
	"math"
	"math/big"
	"unicode/utf8"

	"github.com/druarnfield/scoot/internal/definition"
)

// Spec is one declared column.
type Spec struct {
	// Type is a SQL Server type as T-SQL writes it, from the fixed list of
	// types scoot can write.
	Type string
}

// Holds says how a Column holds its values, and so which of its methods
// reads one.
type Holds uint8

const (
	// Integers are read with Int.
	Integers Holds = iota
	// Decimals are counts of the type's smallest unit: 12.34 in a
	// decimal(9,2) is 1234. One of a precision up to 18 is read with Int,
	// and a wider one with Wide.
	Decimals
	// Floats are read with Float; a real is already rounded to 32 bits.
	Floats
	// Booleans are read with Bool.
	Booleans
	// Texts are read with Text.
	Texts
	// Dates are days since 1970-01-01, read with Int.
	Dates
	// Times are microseconds since midnight, read with Int.
	Times
	// Timestamps are microseconds since 1970-01-01 00:00:00, read with Int.
	Timestamps
)

// family is what a type takes from text (ADR 0026).
type family uint8

const (
	famText family = iota
	famInt
	famDecimal
	famFloat
	famDate
	famStamp
	famTime
	famBit
)

// storage says which slice holds a column's values.
type storage uint8

const (
	inInts storage = iota
	inWide
	inFloats
	inBools
	inArena
)

// Kept is how many of a column's values that did not fit are kept, the
// first of them in the order they were added.
const Kept = 5

// Place is where a value is in its data file.
type Place struct {
	// Record is the number of a CSV file's record, from 1, the header not
	// counted.
	Record int64
}

func (p Place) String() string { return fmt.Sprintf("record %d", p.Record) }

// Misfit is one value that did not fit its column's type.
type Misfit struct {
	// File is the data file's name, and Place where the value is in it.
	File  string
	Place Place
	// Value is the value as the file holds it, cut at 60 characters.
	Value string
	// Reason says why it does not fit, as the rest of a sentence that
	// starts with the value: "is not a number".
	Reason string
}

// Column is the values of one declared column, a slot a row, and what did
// not fit. A value that does not fit takes a NULL's slot. It is not safe for
// two goroutines.
type Column struct {
	ints   []int64
	wide   []Int128
	floats []float64
	bools  []bool
	// arena holds text: row i is arena[offsets[i]:offsets[i+1]].
	arena   []byte
	offsets []int64
	// valid has a bit a row, lowest first; 0 is NULL.
	valid []uint64
	n     int

	failed   int64
	failures []Misfit
	file     string

	typ   definition.WritableType
	fam   family
	store storage

	// posMax and negMax are the greatest magnitudes of an integer and of a
	// decimal's units, and scale a decimal's.
	posMax, negMax u128
	scale          int
	// length is the most a bounded text column holds, 0 when it has no
	// bound, counted in UTF-16 code units when wideUnits is set and in
	// characters otherwise.
	length    int
	wideUnits bool
	// fraction is the digits of a second a date and time type holds.
	fraction int
	scratch  [64]byte
}

// Int128 is a signed 128-bit integer, laid out as DuckDB's hugeint is.
type Int128 struct {
	Lo uint64
	Hi int64
}

// Big is the value as a big integer.
func (v Int128) Big() *big.Int {
	out := new(big.Int).Lsh(big.NewInt(v.Hi), 64)
	return out.Add(out, new(big.Int).SetUint64(v.Lo))
}

// NewColumn checks a declaration and makes its column. The error is of a
// type a value that arrives as text cannot be read as.
func NewColumn(spec Spec) (*Column, error) {
	t, err := definition.ParseWritableType(spec.Type)
	if err != nil {
		return nil, err
	}
	c := &Column{typ: t, offsets: []int64{0}}
	switch t.Name {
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
		precision, scale, _ := t.PrecisionScale()
		c.fam, c.scale = famDecimal, scale
		c.posMax = wide10[precision].minusOne()
		c.negMax = c.posMax
		if precision > 18 {
			c.store = inWide
		}
	case "float", "real":
		c.fam, c.store = famFloat, inFloats
	case "bit":
		c.fam, c.store = famBit, inBools
	case "date":
		c.fam = famDate
	case "datetime2", "datetime", "smalldatetime":
		c.fam = famStamp
	case "time":
		c.fam = famTime
	case "char", "varchar", "nchar", "nvarchar":
		c.fam, c.store, c.wideUnits = famText, inArena, t.Name[0] == 'n'
		if !t.Max {
			c.length = t.Args[0]
		}
	default:
		return nil, fmt.Errorf("%s is in no family of types a value that arrives as text is read as", t)
	}
	if len(t.Args) == 1 && (c.fam == famStamp || c.fam == famTime) {
		c.fraction = min(t.Args[0], 6)
	}
	return c, nil
}

// Type is the declared type, as scoot spells it.
func (c *Column) Type() string { return c.typ.String() }

// Holds says how the values are held.
func (c *Column) Holds() Holds {
	switch c.fam {
	case famInt:
		return Integers
	case famDecimal:
		return Decimals
	case famFloat:
		return Floats
	case famBit:
		return Booleans
	case famDate:
		return Dates
	case famTime:
		return Times
	case famStamp:
		return Timestamps
	}
	return Texts
}

// PrecisionScale are a Decimals column's: those of its type.
func (c *Column) PrecisionScale() (precision, scale int) {
	precision, scale, _ = c.typ.PrecisionScale()
	return precision, scale
}

// IsWide says a Decimals column's values are read with Wide and not Int: its
// precision is over 18.
func (c *Column) IsWide() bool { return c.store == inWide }

// Len is how many rows the column holds.
func (c *Column) Len() int { return c.n }

// IsNull says whether a row is NULL, or did not fit.
func (c *Column) IsNull(row int) bool { return c.valid[row>>6]&(1<<(row&63)) == 0 }

// Int is a row of an integer, a narrow decimal, a date or a time.
func (c *Column) Int(row int) int64 { return c.ints[row] }

// Wide is a row of a decimal of a precision over 18.
func (c *Column) Wide(row int) Int128 { return c.wide[row] }

// Float is a row of a float or a real.
func (c *Column) Float(row int) float64 { return c.floats[row] }

// Bool is a row of a bit.
func (c *Column) Bool(row int) bool { return c.bools[row] }

// Text is a row of a text column. It is valid until NextBatch.
func (c *Column) Text(row int) []byte { return c.arena[c.offsets[row]:c.offsets[row+1]] }

// NextBatch empties the storage for the next batch and keeps its memory. What
// did not fit stays: it is counted over the whole file set.
func (c *Column) NextBatch() {
	c.n = 0
	c.ints, c.wide, c.floats, c.bools = c.ints[:0], c.wide[:0], c.floats[:0], c.bools[:0]
	c.arena, c.offsets, c.valid = c.arena[:0], c.offsets[:1], c.valid[:0]
}

// From moves the column to a data file: the values that follow are named as
// that file's when they do not fit.
func (c *Column) From(file string) { c.file = file }

// Misfits are how many values did not fit since NewColumn, and the first
// Kept of them.
func (c *Column) Misfits() (count int64, first []Misfit) { return c.failed, c.failures }

// slot starts the next row and says whether it holds a value.
func (c *Column) slot(valid uint64) {
	i := c.n & 63
	if i == 0 {
		c.valid = append(c.valid, valid)
	} else {
		c.valid[c.n>>6] |= valid << i
	}
	c.n++
}

// Null appends a NULL: a value that is not there, as an unquoted empty value
// of a CSV file is not.
func (c *Column) Null() {
	c.slot(0)
	switch c.store {
	case inInts:
		c.ints = append(c.ints, 0)
	case inWide:
		c.wide = append(c.wide, Int128{})
	case inFloats:
		c.floats = append(c.floats, 0)
	case inBools:
		c.bools = append(c.bools, false)
	case inArena:
		c.offsets = append(c.offsets, int64(len(c.arena)))
	}
}

func (c *Column) putInt(v int64) why {
	c.slot(1)
	c.ints = append(c.ints, v)
	return fits
}

func (c *Column) putFloat(v float64) why {
	c.slot(1)
	c.floats = append(c.floats, v)
	return fits
}

func (c *Column) putBool(v bool) why {
	c.slot(1)
	c.bools = append(c.bools, v)
	return fits
}

// Field appends one field of a CSV file that is there, a quoted empty one
// included: its value, a NULL, or a value that does not fit, which is
// counted. It never stops at a failure. raw is not kept.
func (c *Column) Field(raw []byte, at Place) {
	w := c.addField(raw)
	if w == fits {
		return
	}
	c.Null()
	if w != isNull {
		c.fail(raw, at, w)
	}
}

// space reports whether a character is white space as Unicode has it, the
// no-break spaces included.
var spaces = "\t\n\v\f\r \u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

// trimmed is a field without the spaces around it. Nearly every field has
// none, and is told so by its first and last bytes: no space is a single
// byte above the space character and below 0x80, and none begins or ends
// with one.
func trimmed(raw []byte) []byte {
	if n := len(raw); n > 0 && plain(raw[0]) && plain(raw[n-1]) {
		return raw
	}
	return bytes.Trim(raw, spaces)
}

// plain reports whether a byte is a character of its own that is no space.
func plain(b byte) bool { return b > ' ' && b < 0x80 }

// addField appends the field when it fits and nothing when it does not.
// Text lands as written, spaces kept; a field of spaces only is empty text.
// Any other type ignores the spaces around its value, and takes empty text
// or spaces as no value.
func (c *Column) addField(raw []byte) why {
	b := trimmed(raw)
	if c.fam == famText {
		if len(b) == 0 {
			return c.landText(b)
		}
		return c.landText(raw)
	}
	if len(b) == 0 {
		return isNull
	}
	switch c.fam {
	case famBit:
		switch {
		case matches(yesWords, b):
			return c.putBool(true)
		case matches(noWords, b):
			return c.putBool(false)
		}
		return whyNotYesNo
	case famDate, famStamp, famTime:
		var m moment
		if w := parseISO(b, &m); w != fits {
			return w
		}
		return c.landMoment(&m)
	}
	var n num
	if w := parseNumber(b, &n); w != fits {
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

// The words for yes and for no, whatever their case.
var (
	yesWords = [][]byte{[]byte("true"), []byte("yes"), []byte("y"), []byte("1")}
	noWords  = [][]byte{[]byte("false"), []byte("no"), []byte("n"), []byte("0")}
)

// matches says whether a trimmed value is one of a list's words, whatever
// the case.
func matches(words [][]byte, b []byte) bool {
	for _, w := range words {
		if bytes.EqualFold(w, b) {
			return true
		}
	}
	return false
}

// landText appends text that is no longer than the type holds. A char or
// varchar is counted in characters, as scoot's check before writing counts
// one, and nchar and nvarchar in UTF-16 code units.
func (c *Column) landText(b []byte) why {
	if c.length > 0 && len(b) > c.length && c.textUnits(b) > c.length {
		return whyTooLong
	}
	c.slot(1)
	c.arena = append(c.arena, b...)
	c.offsets = append(c.offsets, int64(len(c.arena)))
	return fits
}

func (c *Column) textUnits(b []byte) int {
	units := utf8.RuneCount(b)
	if c.wideUnits {
		for _, x := range b {
			if x >= 0xf0 { // the first byte of a character above U+FFFF
				units++
			}
		}
	}
	return units
}
