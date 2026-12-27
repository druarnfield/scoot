package conv

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"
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

// Int128 is a signed 128-bit integer, laid out as DuckDB's hugeint is.
type Int128 struct {
	Lo uint64
	Hi int64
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

// parseStored reads a number as a workbook's XML writes it, rounded to 15
// significant digits, half away from zero, on the digits as written.
// It fills n, which is zero: a num is handed on by pointer, because copying one
// just written field by field stalls the processor.
func parseStored(b []byte, n *num) bool {
	i := 0
	if len(b) > 0 && (b[0] == '-' || b[0] == '+') {
		n.neg = b[0] == '-'
		i++
	}
	var m uint64
	sig, exp, digits, up := 0, 0, 0, false
	point := false
	for ; i < len(b); i++ {
		d := b[i] - '0'
		if d > 9 {
			if b[i] == '.' && !point {
				point = true
				continue
			}
			break
		}
		digits++
		if sig < 15 {
			m = m*10 + uint64(d)
			if m != 0 {
				sig++
			}
			if point {
				exp--
			}
			continue
		}
		if sig == 15 {
			up = d >= 5
			sig++
		}
		if !point {
			exp++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(b) {
		e, ok := exponent(b[i:])
		if !ok {
			return false
		}
		exp += e
	}
	if up {
		m++
	}
	if m == 0 {
		exp, n.neg = 0, false
	}
	n.lo, n.exp = m, int32(exp)
	return true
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

// numberRules is what a number column takes from text.
type numberRules struct {
	decimal, thousands []byte
	symbols            [][]byte
	brackets, trailing bool
	percent            bool
}

func newNumberRules(s Spec) (numberRules, error) {
	r := numberRules{decimal: []byte(cmp.Or(s.DecimalMark, ".")), thousands: []byte(s.ThousandsMark), percent: s.Percent}
	for _, m := range []struct{ key, mark string }{{"decimal_mark", string(r.decimal)}, {"thousands_mark", s.ThousandsMark}} {
		if m.mark != "" && (len([]rune(m.mark)) != 1 || strings.ContainsAny(m.mark, "0123456789+-()%eE")) {
			return r, fmt.Errorf("%s: %q cannot be a mark", m.key, m.mark)
		}
	}
	if bytes.Equal(r.decimal, r.thousands) {
		return r, fmt.Errorf("thousands_mark: %q is the decimal mark too", s.ThousandsMark)
	}
	for _, n := range s.Negative {
		switch n {
		case "brackets":
			r.brackets = true
		case "trailing_minus":
			r.trailing = true
		default:
			return r, fmt.Errorf("negative: %q is not brackets or trailing_minus", n)
		}
	}
	for _, sym := range s.Symbols {
		b := bytes.TrimSpace([]byte(sym))
		if len(b) == 0 || bytes.ContainsAny(b, "0123456789+-()%") || bytes.Equal(b, r.decimal) || bytes.Equal(b, r.thousands) {
			return r, fmt.Errorf("symbols: %q cannot be a symbol", sym)
		}
		r.symbols = append(r.symbols, b)
	}
	// The longest first, so US$ is taken before $.
	slices.SortStableFunc(r.symbols, func(a, b []byte) int { return len(b) - len(a) })
	return r, nil
}

// parse reads a number from trimmed text. From the outside in: one symbol at
// either end, then brackets or a trailing minus, a percent sign, a leading
// sign, and the digits.
func (r *numberRules) parse(b []byte, n *num) why {
	if len(r.symbols) > 0 {
		for _, s := range r.symbols {
			if bytes.HasPrefix(b, s) {
				b = bytes.TrimSpace(b[len(s):])
				break
			}
		}
		for _, s := range r.symbols {
			if bytes.HasSuffix(b, s) {
				b = bytes.TrimSpace(b[:len(b)-len(s)])
				break
			}
		}
	}
	if len(b) == 0 {
		return whyNotNumber
	}
	signed := false
	switch last := b[len(b)-1]; {
	case last == ')' && b[0] == '(':
		if !r.brackets {
			return whyBrackets
		}
		b, signed = b[1:len(b)-1], true
	case last == '-' && len(b) > 1:
		if !r.trailing {
			return whyTrailing
		}
		b, signed = b[:len(b)-1], true
	}
	n.neg = signed
	if len(b) > 0 && b[len(b)-1] == '%' {
		if !r.percent {
			return whyPercent
		}
		b, n.exp = b[:len(b)-1], -2
	}
	if len(b) > 0 && (b[0] == '-' || b[0] == '+') {
		if signed {
			return whyTwoSigns
		}
		n.neg, b = b[0] == '-', b[1:]
	}
	if len(b) == 0 || b[0] < '0' || b[0] > '9' {
		return whyNotNumber
	}

	sig, i := 0, 0
	group, marks := 0, false // digits since the last thousands mark
	for i < len(b) {
		if d := b[i] - '0'; d <= 9 {
			if sig > 0 || d != 0 {
				n.push(d, sig)
				sig++
			}
			group++
			i++
			continue
		}
		if len(r.thousands) == 0 || !bytes.HasPrefix(b[i:], r.thousands) {
			break
		}
		if marks && group != 3 || !marks && (group > 3 || b[0] == '0') {
			return whyGroups
		}
		marks, group = true, 0
		i += len(r.thousands)
	}
	if marks && group != 3 {
		return whyGroups
	}
	if i < len(b) && bytes.HasPrefix(b[i:], r.decimal) {
		i += len(r.decimal)
		start := i
		for ; i < len(b); i++ {
			d := b[i] - '0'
			if d > 9 {
				break
			}
			n.exp--
			if sig > 0 || d != 0 {
				n.push(d, sig)
				sig++
			}
		}
		if i == start {
			return whyNotNumber
		}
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
	if c.store == Int64 {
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
	c.Wide = append(c.Wide, Int128{Lo: u.lo, Hi: int64(u.hi)})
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
	if c.typ.name == "real" {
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

// plain appends the number with its point where it stands and no exponent:
// the digits a date format is tried on. ok is false for a number longer than
// any date.
func (n *num) plain(b []byte) (_ []byte, ok bool) {
	if n.exp > 20 || n.exp < -20 {
		return b, false
	}
	exp, m := int(n.exp), n.lo
	for ; exp < 0 && m%10 == 0; exp++ {
		m /= 10
	}
	start := len(b)
	b = strconv.AppendUint(b, m, 10)
	for ; exp > 0; exp-- {
		b = append(b, '0')
	}
	if exp < 0 {
		for len(b)-start <= -exp {
			b = append(b, 0)
			copy(b[start+1:], b[start:])
			b[start] = '0'
		}
		at := len(b) + exp
		b = append(b, 0)
		copy(b[at+1:], b[at:])
		b[at] = '.'
	}
	return b, true
}

// parseDuration reads h:mm or h:mm:ss as milliseconds.
func parseDuration(b []byte) (int64, why) {
	i, h := 0, int64(0)
	for ; i < len(b) && b[i]-'0' <= 9; i++ {
		if i == 9 {
			return 0, whyRange
		}
		h = h*10 + int64(b[i]-'0')
	}
	rest := b[i:]
	if i == 0 || len(rest) != 3 && len(rest) != 6 {
		return 0, whyNotDuration
	}
	total := h * 3600
	for unit := int64(60); len(rest) > 0; rest, unit = rest[3:], 1 {
		v, ok := two(rest[1:])
		if rest[0] != ':' || !ok || v > 59 {
			return 0, whyNotDuration
		}
		total += int64(v) * unit
	}
	return total * 1000, fits
}

// landDuration lands milliseconds in the column's unit.
func (c *Column) landDuration(ms int64) why {
	neg := ms < 0
	mag := uint64(ms)
	if neg {
		mag = -mag
	}
	unit := uint64(c.durUnit)
	switch {
	case c.store == Float64:
		f := float64(ms) / float64(c.durUnit)
		if c.typ.name == "real" {
			f = float64(float32(f))
		}
		return c.putFloat(f)
	case c.typ.integer():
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

func (t sqlType) integer() bool { return strings.HasSuffix(t.name, "int") }
