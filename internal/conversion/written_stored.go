package conversion

import "math/big"

// LostOfCell says what a row's value lost of the cell it was converted from,
// as Lost says it of a text. A cell of text is read by the rules of text; a
// stored number is set against the value as its type holds it. The row is
// not NULL.
func (c *Column) LostOfCell(row int, v Stored) Loss {
	if v.Kind == Text {
		return c.Lost(row, v.Raw)
	}
	var n num
	if v.Kind != Number || !parseStored(v.Raw, &n) {
		return NothingLost
	}
	switch c.fam {
	case famDecimal, famFloat:
		if c.durUnit != 0 {
			return NothingLost
		}
		digits, plain := n.plain(nil)
		if !plain {
			return NothingLost
		}
		exact, ok := new(big.Rat).SetString(string(digits))
		written, wrote := new(big.Rat).SetString(c.Written(row))
		if ok && wrote && exact.Cmp(written) != 0 {
			return Rounded
		}
	case famDate:
		if _, ms, w := serialParts(&n); w == fits && ms != 0 && !c.noSerials {
			return TimeDropped
		}
	case famStamp, famTime:
		var m moment
		if c.noSerials || c.serial(&n, &m) != fits {
			return NothingLost
		}
		us := m.us
		if c.fam == famStamp {
			us += m.days * dayMicros
		}
		if us != c.shownMicros(row) {
			return Rounded
		}
	}
	return NothingLost
}
