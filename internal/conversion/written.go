package conversion

import (
	"math/big"
	"strconv"
	"strings"
	"time"
)

// A converted value beside the text it came from, as a preview shows it.
// Nothing here is on a run's path: it is asked of the few values a person
// looks at.

// Loss is what a value that fitted lost of its text on the way.
type Loss uint8

const (
	// NothingLost is a value that holds what its text says.
	NothingLost Loss = iota
	// Rounded is a number, a date and time or a time with more digits than
	// its type holds.
	Rounded
	// TimeDropped is a date whose text has a time other than midnight.
	TimeDropped
)

// Written is a row's value as text, in the digits its type holds: a decimal
// at its scale, a date and time to the type's fraction of a second, 1 and 0
// for a bit. The row is not NULL.
func (c *Column) Written(row int) string {
	switch c.Holds() {
	case Integers:
		return strconv.FormatInt(c.Int(row), 10)
	case Decimals:
		units := big.NewInt(0)
		if c.IsWide() {
			units = c.Wide(row).Big()
		} else {
			units.SetInt64(c.Int(row))
		}
		return atScale(units, c.scale)
	case Floats:
		return strconv.FormatFloat(c.Float(row), 'g', -1, c.floatBits())
	case Booleans:
		if c.Bool(row) {
			return "1"
		}
		return "0"
	case Dates:
		return time.Unix(c.Int(row)*86_400, 0).UTC().Format(time.DateOnly)
	case Times:
		return time.UnixMicro(c.Int(row)).UTC().Format(time.TimeOnly + c.fractionLayout())
	case Timestamps:
		return time.UnixMicro(c.shownMicros(row)).UTC().Format(time.DateTime + c.fractionLayout())
	}
	return string(c.Text(row))
}

// atScale writes a count of units of ten to the minus scale.
func atScale(units *big.Int, scale int) string {
	digits := new(big.Int).Abs(units).String()
	if scale > 0 {
		if short := scale + 1 - len(digits); short > 0 {
			digits = strings.Repeat("0", short) + digits
		}
		digits = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	}
	if units.Sign() < 0 {
		return "-" + digits
	}
	return digits
}

func (c *Column) floatBits() int {
	if c.typ.Name == "real" {
		return 32
	}
	return 64
}

// fractionLayout is the type's fraction of a second in a layout of the time
// package.
func (c *Column) fractionLayout() string {
	digits := 0
	switch {
	case c.typ.Name == "datetime":
		digits = 3
	case len(c.typ.Args) == 1:
		digits = c.typ.Args[0]
	}
	if digits == 0 {
		return ""
	}
	return "." + strings.Repeat("0", digits)
}

// shownMicros is a date and time as its type shows it. A datetime is held as
// the 300th of a second it is and shown to the nearest thousandth.
func (c *Column) shownMicros(row int) int64 {
	if c.typ.Name == "datetime" {
		return roundTo(c.Int(row), 1000)
	}
	return c.Int(row)
}

// Lost says what a row's value lost of the text it was converted from. The
// row is not NULL.
func (c *Column) Lost(row int, raw []byte) Loss {
	b := trimmed(raw)
	switch c.fam {
	case famDecimal, famFloat:
		// What the text says, set against the value as it is written: a
		// float is not said to be rounded for having no exact 0.1.
		exact := c.exact(b)
		written, ok := new(big.Rat).SetString(c.Written(row))
		if exact == nil || !ok || exact.Cmp(written) != 0 {
			return Rounded
		}
	case famDate:
		if m, w := c.readMoment(b); w == fits && (m.us != 0 || m.cut) {
			return TimeDropped
		}
	case famStamp, famTime:
		m, w := c.readMoment(b)
		if w != fits {
			return NothingLost
		}
		us := m.us
		if c.fam == famStamp {
			us += m.days * dayMicros
		}
		if m.cut || us != c.shownMicros(row) {
			return Rounded
		}
	}
	return NothingLost
}

// exact is the number a text says, or nil for one with more digits than any
// type of SQL Server's holds.
func (c *Column) exact(b []byte) *big.Rat {
	if c.durUnit != 0 {
		us, neg, _ := parseDuration(b)
		if neg {
			us = -us
		}
		return big.NewRat(us, c.durUnit)
	}
	var n num
	c.num.parse(b, &n)
	if n.hi == 0 && n.lo == 0 {
		return new(big.Rat)
	}
	// The smallest float is above 1e-324, and 38 digits may be before it.
	if n.more || n.exp < -400 {
		return nil
	}
	digits := string(n.digits(nil))
	if n.neg {
		digits = "-" + digits
	}
	exact, ok := new(big.Rat).SetString(digits + "e" + strconv.Itoa(int(n.exp)))
	if !ok {
		return nil
	}
	return exact
}
