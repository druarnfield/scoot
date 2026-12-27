package conversion

import (
	"bytes"
	"math"
	"math/bits"
	"strconv"
	"unsafe"
)

// num is a decimal number: (hi, lo) times ten to the exp. Up to 38 digits are
// held; of any more, next is the first and more says one of them was not 0.
type num struct {
	hi, lo uint64
	exp    int32
	neg    bool
	next   byte
	more   bool
}

type u128 struct{ hi, lo uint64 }

func (u u128) minusOne() u128 {
	lo, borrow := bits.Sub64(u.lo, 1, 0)
	return u128{u.hi - borrow, lo}
}

func (u u128) over(v u128) bool { return u.hi > v.hi || u.hi == v.hi && u.lo > v.lo }

// times10 is u times ten to the k, which is 19 or less.
func (u u128) times10(k int) (u128, bool) {
	hi, lo := bits.Mul64(u.lo, pow10[k])
	over, up := bits.Mul64(u.hi, pow10[k])
	hi, carry := bits.Add64(hi, up, 0)
	return u128{hi, lo}, over == 0 && carry == 0
}

func (u u128) div(d uint64) (u128, uint64) {
	q, r := bits.Div64(0, u.hi, d)
	lo, r := bits.Div64(r, u.lo, d)
	return u128{q, lo}, r
}

var (
	pow10  [20]uint64
	wide10 [39]u128
)

func init() {
	pow10[0], wide10[0] = 1, u128{0, 1}
	for i := 1; i < len(pow10); i++ {
		pow10[i] = pow10[i-1] * 10
	}
	for i := 1; i < len(wide10); i++ {
		wide10[i], _ = wide10[i-1].times10(1)
	}
}

// exponent reads E and what follows, to the end.
func exponent(b []byte) (int, bool) {
	if b[0] != 'E' && b[0] != 'e' {
		return 0, false
	}
	b = b[1:]
	neg := false
	if len(b) > 0 && (b[0] == '-' || b[0] == '+') {
		neg, b = b[0] == '-', b[1:]
	}
	if len(b) == 0 {
		return 0, false
	}
	e := 0
	for _, ch := range b {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		e = min(e*10+int(ch-'0'), 1_000_000)
	}
	if neg {
		e = -e
	}
	return e, true
}

// push takes the next digit, sig being how many significant ones came before.
func (n *num) push(d byte, sig int) {
	switch {
	case sig < 19:
		n.lo = n.lo*10 + uint64(d)
	case sig < 38:
		u, _ := u128{n.hi, n.lo}.times10(1)
		lo, carry := bits.Add64(u.lo, uint64(d), 0)
		n.hi, n.lo = u.hi+carry, lo
	default:
		if sig == 38 {
			n.next = d
		}
		n.more = n.more || d != 0
		n.exp++
	}
}

// numberRules are what a number column takes from text.
type numberRules struct {
	decimal, thousands []byte
	// spaced says the thousands mark is a space, which is also the no-break
	// and the narrow no-break space.
	spaced             bool
	symbols            [][]byte
	brackets, trailing bool
	percent            bool
	// keyed says some key is declared, so the plain rule is not the whole
	// of what the column takes.
	keyed bool
}

// symbol is the length of a declared symbol at the start of b, or at its end.
func (r *numberRules) symbol(b []byte, atEnd bool) int {
	for _, s := range r.symbols {
		if atEnd && bytes.HasSuffix(b, s) || !atEnd && bytes.HasPrefix(b, s) {
			return len(s)
		}
	}
	return 0
}

// mark is the length of the thousands mark at the start of b, or 0.
func (r *numberRules) mark(b []byte) int {
	if r.spaced {
		for _, m := range [...]string{" ", "\u00a0", "\u202f"} {
			if len(b) >= len(m) && string(b[:len(m)]) == m {
				return len(m)
			}
		}
		return 0
	}
	if len(r.thousands) > 0 && bytes.HasPrefix(b, r.thousands) {
		return len(r.thousands)
	}
	return 0
}

// pieces are what stands around a number's digits.
type pieces struct {
	open, closed, sign, minus, percent bool
	// neg says the leading sign is a minus.
	neg bool
}

// parse reads a number from trimmed text. Its pieces are a sign, brackets, a
// symbol at either end, a percent sign and the digits; a space may stand
// between any two pieces and never inside the digits. The digits are digits,
// in groups of three where a thousands mark is declared, one decimal mark
// and an exponent. It fills n, which is zero.
//
// A piece that needs a key is read whether or not the key is declared, so
// the reason can say which piece it was.
func (r *numberRules) parse(b []byte, n *num) why {
	var p pieces
	b = r.right(r.left(b, &p), &p)
	sig, w := r.digits(b, n)
	if w != fits {
		return w
	}
	switch {
	case p.open != p.closed:
		return whyNotNumber
	case p.open && !r.brackets:
		return whyBrackets
	case p.minus && !r.trailing:
		return whyTrailing
	case p.percent && !r.percent:
		return whyPercent
	case p.open && (p.sign || p.minus), p.sign && p.minus:
		return whyTwoSigns
	}
	n.neg = p.neg || p.open || p.minus
	if p.percent {
		n.exp -= 2
	}
	if sig == 0 {
		n.exp, n.neg = 0, false // there is no -0
	}
	return fits
}

// left takes the pieces before the digits, one of each at most and in any
// order: a bracket, a sign and a declared symbol.
func (r *numberRules) left(b []byte, p *pieces) []byte {
	symbol := false
	for len(b) > 0 {
		switch ch := b[0]; {
		case ch == '(' && !p.open:
			p.open, b = true, b[1:]
		case (ch == '-' || ch == '+') && !p.sign:
			p.sign, p.neg, b = true, ch == '-', b[1:]
		default:
			k := 0
			if !symbol && len(r.symbols) > 0 {
				k = r.symbol(b, false)
			}
			if k == 0 {
				return b
			}
			symbol, b = true, b[k:]
		}
		if len(b) > 0 && !plain(b[0]) {
			b = bytes.TrimLeft(b, spaces)
		}
	}
	return b
}

// right takes the pieces after the digits, one of each at most and in any
// order: a bracket, a minus, a percent sign and a declared symbol.
func (r *numberRules) right(b []byte, p *pieces) []byte {
	symbol := false
	for len(b) > 0 {
		switch ch := b[len(b)-1]; {
		case ch == ')' && !p.closed:
			p.closed, b = true, b[:len(b)-1]
		case ch == '-' && !p.minus:
			p.minus, b = true, b[:len(b)-1]
		case ch == '%' && !p.percent:
			p.percent, b = true, b[:len(b)-1]
		default:
			k := 0
			if !symbol && len(r.symbols) > 0 {
				k = r.symbol(b, true)
			}
			if k == 0 {
				return b
			}
			symbol, b = true, b[:len(b)-k]
		}
		if len(b) > 0 && !plain(b[len(b)-1]) {
			b = bytes.TrimRight(b, spaces)
		}
	}
	return b
}

// digits reads the whole of b as a number's digits: its whole part, grouped
// or not, its fraction and its exponent. sig is how many significant digits
// it has.
func (r *numberRules) digits(b []byte, n *num) (sig int, w why) {
	i, whole := 0, 0
	group, marks := 0, false // the digits since the last thousands mark
	for i < len(b) {
		if d := b[i] - '0'; d <= 9 {
			if sig > 0 || d != 0 {
				n.push(d, sig)
				sig++
			}
			whole++
			group++
			i++
			continue
		}
		k := r.mark(b[i:])
		if k == 0 {
			break
		}
		if whole == 0 {
			return 0, whyNotNumber
		}
		// Grouped digits do not start with a 0.
		if marks && group != 3 || !marks && (group > 3 || b[0] == '0') {
			return 0, whyGroups
		}
		marks, group = true, 0
		i += k
	}
	if marks && group != 3 {
		return 0, whyGroups
	}
	fraction := 0
	if i < len(b) && bytes.HasPrefix(b[i:], r.decimal) {
		for i += len(r.decimal); i < len(b); i++ {
			d := b[i] - '0'
			if d > 9 {
				break
			}
			fraction++
			n.exp--
			if sig > 0 || d != 0 {
				n.push(d, sig)
				sig++
			}
		}
	}
	if whole+fraction == 0 {
		return 0, whyNotNumber
	}
	if i < len(b) {
		e, ok := exponent(b[i:])
		if !ok {
			return 0, whyNotNumber
		}
		n.exp += int32(e)
	}
	return sig, fits
}

// parseDuration reads h:mm or h:mm:ss, with a leading minus and a fraction
// of a second allowed, as microseconds.
func parseDuration(b []byte) (us int64, neg bool, w why) {
	if len(b) > 0 && b[0] == '-' {
		neg, b = true, b[1:]
	}
	i, h := 0, int64(0)
	for ; i < len(b) && b[i]-'0' <= 9; i++ {
		if i == 9 {
			return 0, false, whyRange
		}
		h = h*10 + int64(b[i]-'0')
	}
	rest := b[i:]
	if i == 0 || len(rest) < 3 || rest[0] != ':' {
		return 0, false, whyNotDuration
	}
	m, ok := two(rest[1:])
	if !ok || m > 59 {
		return 0, false, whyNotDuration
	}
	us = (h*3600 + int64(m)*60) * 1_000_000
	if rest = rest[3:]; len(rest) > 0 {
		s, ok := two(rest[min(1, len(rest)):])
		if rest[0] != ':' || !ok || s > 59 {
			return 0, false, whyNotDuration
		}
		us += int64(s) * 1_000_000
		if rest = rest[3:]; len(rest) > 0 {
			if rest[0] != '.' || len(rest) == 1 || len(rest) > 8 {
				return 0, false, whyNotDuration
			}
			for _, ch := range rest[1:] {
				if ch-'0' > 9 {
					return 0, false, whyNotDuration
				}
			}
			fraction, _ := micros(rest[1:])
			us += fraction
		}
	}
	return us, neg && us != 0, fits
}

// landDuration lands microseconds in the column's unit: a whole number of
// them in an integer, and the nearest the scale holds in a decimal.
func (c *Column) landDuration(us int64, neg bool) why {
	mag, unit := uint64(us), uint64(c.durUnit)
	switch c.fam {
	case famFloat:
		f := float64(us) / float64(c.durUnit)
		if neg {
			f = -f
		}
		if c.typ.Name == "real" {
			f = float64(float32(f))
		}
		return c.putFloat(f)
	case famInt:
		if mag%unit != 0 {
			return whyNotWhole
		}
		return c.landInt(&num{lo: mag / unit, neg: neg})
	}
	u, ok := u128{0, mag}, true
	for k := c.scale; k > 0 && ok; k -= 19 {
		u, ok = u.times10(min(k, 19))
	}
	if !ok {
		return whyRange
	}
	u, rem := u.div(unit)
	if rem >= unit-rem {
		lo, carry := bits.Add64(u.lo, 1, 0)
		u = u128{u.hi + carry, lo}
	}
	return c.putUnits(u, neg)
}

// landInt lands a whole number.
func (c *Column) landInt(n *num) why {
	m, w := n.whole()
	if w != fits {
		return w
	}
	most := c.posMax.lo
	if n.neg {
		most = c.negMax.lo
	}
	if m > most {
		return whyRange
	}
	if n.neg {
		return c.putInt(-int64(m)) // of 1<<63 too, which is its own negative
	}
	return c.putInt(int64(m))
}

func (n *num) whole() (uint64, why) {
	if n.hi == 0 {
		switch {
		case n.exp == 0 || n.lo == 0:
			return n.lo, fits
		case n.exp > 0:
			if n.exp > 19 {
				return 0, whyRange
			}
			hi, lo := bits.Mul64(n.lo, pow10[n.exp])
			if hi != 0 {
				return 0, whyRange
			}
			return lo, fits
		case n.exp < -19:
			return 0, whyNotWhole
		}
		p := pow10[-n.exp]
		q := n.lo / p
		if q*p != n.lo {
			return 0, whyNotWhole
		}
		return q, fits
	}
	u := u128{n.hi, n.lo}
	if n.exp >= 0 {
		return 0, whyRange
	}
	k := int(-n.exp)
	for k > 0 {
		step := min(k, 19)
		var rem uint64
		if u, rem = u.div(pow10[step]); rem != 0 {
			return 0, whyNotWhole
		}
		k -= step
		if u == (u128{}) {
			break
		}
	}
	if n.more {
		return 0, whyNotWhole
	}
	if u.hi != 0 {
		return 0, whyRange
	}
	return u.lo, fits
}

// landDecimal lands a number at the type's scale, half away from zero.
func (c *Column) landDecimal(n *num) why {
	shift := int(n.exp) + c.scale
	var u u128
	switch {
	case n.hi == 0 && n.lo == 0:
	case n.hi == 0 && shift >= 0:
		if shift > 38 {
			return whyRange
		}
		u.lo = n.lo
		ok := true
		for shift > 0 && ok {
			step := min(shift, 19)
			u, ok = u.times10(step)
			shift -= step
		}
		if !ok {
			return whyRange
		}
	case n.hi == 0:
		// 20 places down, the most 64 bits hold is 0.18.
		if shift >= -19 {
			p := pow10[-shift]
			q := n.lo / p
			if r := n.lo - q*p; r >= p-r {
				q++
			}
			u.lo = q
		}
	case shift > 0:
		u = u128{n.hi, n.lo}
		ok := shift <= 19
		if ok {
			u, ok = u.times10(shift)
		}
		if !ok || n.more {
			return whyRange
		}
	default:
		u = u128{n.hi, n.lo}
		first := uint64(n.next) // the first digit dropped decides
		if k := -shift; k > 39 {
			u, first = u128{}, 0
		} else if k > 0 {
			for k > 1 {
				step := min(k-1, 19)
				u, _ = u.div(pow10[step])
				k -= step
			}
			u, first = u.div(10)
		}
		if first >= 5 {
			lo, carry := bits.Add64(u.lo, 1, 0)
			u = u128{u.hi + carry, lo}
		}
	}
	return c.putUnits(u, n.neg)
}

// putUnits lands a count of a decimal's smallest units.
func (c *Column) putUnits(u u128, neg bool) why {
	most := c.posMax
	if neg {
		most = c.negMax
	}
	if u.over(most) {
		return whyRange
	}
	if c.store == inInts {
		if neg {
			return c.putInt(-int64(u.lo))
		}
		return c.putInt(int64(u.lo))
	}
	if neg {
		lo, borrow := bits.Sub64(0, u.lo, 0)
		u = u128{-u.hi - borrow, lo}
	}
	c.slot(1)
	c.wide = append(c.wide, Int128{Lo: u.lo, Hi: int64(u.hi)})
	return fits
}

var float10 = [...]float64{1e0, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11,
	1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19, 1e20, 1e21, 1e22}

// landFloat lands the nearest float, or the nearest real.
func (c *Column) landFloat(n *num) why {
	var f float64
	if n.hi == 0 && n.lo <= 1<<53 && n.exp >= -22 && n.exp <= 22 {
		// Both are exact, so one operation rounds once.
		if n.exp < 0 {
			f = float64(n.lo) / float10[-n.exp]
		} else {
			f = float64(n.lo) * float10[n.exp]
		}
		if n.neg {
			f = -f
		}
	} else {
		var ok bool
		if f, ok = c.slowFloat(n, 64); !ok {
			return whyRange
		}
	}
	if c.typ.Name == "real" {
		abs := math.Abs(f)
		if abs != 0 && (abs < 0x1p-126 || math.Float64bits(f)&(1<<29-1) == 1<<28) {
			// Rounding twice could round a tie the wrong way.
			var ok bool
			if f, ok = c.slowFloat(n, 32); !ok {
				return whyRange
			}
		}
		f = float64(float32(f))
		if math.IsInf(f, 0) {
			return whyRange
		}
	}
	return c.putFloat(f)
}

func (c *Column) slowFloat(n *num, size int) (float64, bool) {
	b := c.scratch[:0]
	if n.neg {
		b = append(b, '-')
	}
	b = n.digits(b)
	exp := int64(n.exp)
	if n.more {
		b, exp = append(b, '0'+n.next, '1'), exp-2
	}
	b = strconv.AppendInt(append(b, 'e'), exp, 10)
	f, err := strconv.ParseFloat(unsafe.String(&b[0], len(b)), size)
	return f, err == nil
}

// digits appends the number's digits, its exponent left out.
func (n *num) digits(b []byte) []byte {
	if n.hi == 0 {
		return strconv.AppendUint(b, n.lo, 10)
	}
	u, low := u128{n.hi, n.lo}.div(pow10[19])
	b = strconv.AppendUint(b, u.lo, 10) // 38 digits or fewer, so 19 are left
	at := len(b)
	b = append(b, "0000000000000000000"...)
	for i := len(b) - 1; i >= at; i-- {
		b[i] = byte('0' + low%10)
		low /= 10
	}
	return b
}
