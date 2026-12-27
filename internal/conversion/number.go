package conversion

import (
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

// parseNumber reads a number from trimmed text: digits, a sign before them,
// one point as the decimal mark with a digit on each side, and an exponent. Anything else needs a key
// on the column. It fills n, which is zero.
func parseNumber(b []byte, n *num) why {
	if len(b) > 0 && (b[0] == '-' || b[0] == '+') {
		n.neg, b = b[0] == '-', b[1:]
	}
	sig, i, digits := 0, 0, 0
	for ; i < len(b); i++ {
		d := b[i] - '0'
		if d > 9 {
			break
		}
		digits++
		if sig > 0 || d != 0 {
			n.push(d, sig)
			sig++
		}
	}
	if digits == 0 {
		return whyNotNumber
	}
	if i < len(b) && b[i] == '.' {
		digits = 0 // a point has a digit on each side of it
		for i++; i < len(b); i++ {
			d := b[i] - '0'
			if d > 9 {
				break
			}
			digits++
			n.exp--
			if sig > 0 || d != 0 {
				n.push(d, sig)
				sig++
			}
		}
	}
	if digits == 0 {
		return whyNotNumber
	}
	if i < len(b) {
		e, ok := exponent(b[i:])
		if !ok {
			return whyNotNumber
		}
		n.exp += int32(e)
	}
	if sig == 0 {
		n.exp, n.neg = 0, false // there is no -0
	}
	return fits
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
