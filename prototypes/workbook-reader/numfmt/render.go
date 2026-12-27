package numfmt

import (
	"math"
	"strconv"
)

// Render appends v as Excel shows it under the format.
func (f *Format) Render(dst []byte, v float64, date1904 bool) ([]byte, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return dst, &RefusedError{f.code, "not a finite number"}
	}
	if v == 0 {
		v = 0 // no negative zero
	}
	if len(f.num) == 0 { // a text format: a number shows as General
		return AppendGeneral(dst, v), nil
	}
	s, dropSign, refused := f.choose(v)
	if refused != "" {
		return dst, &RefusedError{f.code, refused}
	}
	start := len(dst)
	switch {
	case s.date:
		dst, refused = s.renderDate(dst, v, date1904)
	default:
		if v < 0 && !dropSign {
			// The sign goes before everything the section shows, literals too,
			// and stays when the digits round to zero.
			if !s.digits && !s.general {
				refused = "negative number under a single section of plain text"
			} else if s.toks[0].kind == kPad {
				refused = "negative number under a single section that starts with _"
			}
			dst = append(dst, '-')
		}
		if refused == "" {
			dst = s.renderNumber(dst, math.Abs(v))
		}
	}
	if refused != "" {
		return dst[:start], &RefusedError{f.code, refused}
	}
	return dst, nil
}

// RenderText appends a text value as the format shows it.
func (f *Format) RenderText(dst []byte, s string) []byte {
	if f.text == nil {
		return append(dst, s...)
	}
	for _, t := range f.text.toks {
		switch t.kind {
		case kLit:
			dst = append(dst, t.s...)
		case kPad:
			dst = append(dst, ' ')
		case kText:
			dst = append(dst, s...)
		}
	}
	return dst
}

func (c *condition) holds(v float64) bool {
	switch c.op {
	case "<":
		return v < c.val
	case "<=":
		return v <= c.val
	case ">":
		return v > c.val
	case ">=":
		return v >= c.val
	case "=":
		return v == c.val
	}
	return v != c.val
}

// choose picks the section a number uses, and whether the section stands for
// the sign, so that the number is shown without one.
func (f *Format) choose(v float64) (s *section, dropSign bool, refused string) {
	first := &f.num[0]
	if first.cond == nil { // then no section has a condition
		switch {
		case len(f.num) == 1 || v > 0 || v == 0 && len(f.num) == 2:
			return first, false, ""
		case v == 0:
			return &f.num[2], false, ""
		case len(f.num) == 2 && len(f.num[1].toks) == 0:
			return nil, false, "negative number under an empty second section of two"
		}
		return &f.num[1], true, ""
	}
	c := first.cond
	if c.holds(v) {
		if v >= 0 {
			return first, false, ""
		}
		// Sources agree that the sign is dropped when only negative numbers
		// can meet the condition, and disagree otherwise. At the limit of a <=
		// or = the record of Excel's own output has the sign kept.
		if (c.op == "<" || c.op == "<=") && c.val <= 0 && v != c.val {
			return first, true, ""
		}
		return nil, false, "sign of a negative number under a condition"
	}
	if len(f.num) == 1 {
		return nil, false, "number that no section's condition takes"
	}
	second := &f.num[1]
	if second.cond == nil || second.cond.holds(v) {
		if v >= 0 {
			return second, false, ""
		}
		if (c.op == ">" || c.op == ">=") && c.val == 0 {
			return second, true, ""
		}
		return nil, false, "sign of a negative number under a condition"
	}
	if len(f.num) == 2 {
		return nil, false, "number that no section's condition takes"
	}
	return &f.num[2], false, ""
}

// decimal is a non-negative number as up to 15 significant digits, without
// trailing zeros: 0.d[0]d[1]... times ten to the point. Zero has no digits.
type decimal struct {
	buf   [32]byte
	n     int
	point int
}

// set rounds v to 15 significant digits, as Excel does before it shows a number.
func (d *decimal) set(v float64) {
	d.n, d.point = 0, 0
	if v == 0 {
		return
	}
	d.scientific(strconv.AppendFloat(d.buf[:0], v, 'e', -1, 64))
	if d.n <= 15 {
		return
	}
	if d.n == 16 && d.buf[15] == '5' {
		// Perhaps an exact half, which strconv rounds to even and Excel away
		// from zero: 60 digits settle it.
		var long [80]byte
		exact := strconv.AppendFloat(long[:0], v, 'e', 60, 64)
		if exact[0] == d.buf[0] && exact[16] >= '5' {
			d.round(15)
			return
		}
	}
	d.scientific(strconv.AppendFloat(d.buf[:0], v, 'e', 14, 64))
}

// scientific reads d.ddde±xx from b, which starts at buf.
func (d *decimal) scientific(b []byte) {
	e := len(b) - 1
	for b[e] != 'e' {
		e--
	}
	x := 0
	for _, c := range b[e+2:] {
		x = x*10 + int(c-'0')
	}
	if b[e+1] == '-' {
		x = -x
	}
	d.point = x + 1
	d.n = 1
	if e > 1 {
		copy(d.buf[1:], b[2:e])
		d.n = e - 1
	}
	d.trim()
}

func (d *decimal) trim() {
	for d.n > 0 && d.buf[d.n-1] == '0' {
		d.n--
	}
}

// round keeps the first keep digits, halves away from zero.
func (d *decimal) round(keep int) {
	if keep >= d.n {
		return
	}
	if keep < 0 {
		d.n = 0
		return
	}
	up := d.buf[keep] >= '5'
	d.n = keep
	if up {
		for d.n > 0 && d.buf[d.n-1] == '9' {
			d.n--
		}
		if d.n > 0 {
			d.buf[d.n-1]++
		} else {
			d.buf[0], d.n = '1', 1
			d.point++
		}
	}
	d.trim()
}

func (d *decimal) digit(i int) byte {
	if i < 0 || i >= d.n {
		return '0'
	}
	return d.buf[i]
}

func (s *section) renderNumber(dst []byte, v float64) []byte {
	var d decimal
	exp := 0
	if s.digits {
		d.set(v)
		if d.n > 0 {
			d.point += s.scale
			if s.exp {
				exp = floorDiv(d.point-1, s.nInt) * s.nInt
				d.point -= exp
			}
			d.round(d.point + s.nFrac)
			if s.exp && d.point > s.nInt {
				d.point -= s.nInt
				exp += s.nInt
			}
		}
		if d.n == 0 {
			d.point = 0
		}
	}
	whole := max(d.point, 0) // integer digits there are
	left := s.nInt           // integer placeholders still to come
	frac := 0
	for i := range s.toks {
		t := &s.toks[i]
		switch t.kind {
		case kLit:
			dst = append(dst, t.s...)
		case kPad:
			dst = append(dst, ' ')
		case kGeneral:
			dst = AppendGeneral(dst, v)
		case kInt:
			from := left - 1
			if left == s.nInt && whole > left { // the first takes the digits that have no place
				from = whole - 1
			}
			left--
			for r := from; r >= left; r-- {
				switch {
				case r < whole || t.ph == '0':
					dst = append(dst, d.digit(d.point-1-r))
					if s.group && r > 0 && r%3 == 0 {
						dst = append(dst, ',')
					}
				case t.ph == '?':
					dst = append(dst, ' ')
				}
			}
		case kPoint:
			if s.nInt == 0 {
				for r := whole - 1; r >= 0; r-- {
					dst = append(dst, d.digit(d.point-1-r))
				}
			}
			dst = append(dst, '.')
		case kFrac:
			at := d.point + frac
			frac++
			switch {
			case at < d.n || t.ph == '0':
				dst = append(dst, d.digit(at))
			case t.ph == '?':
				dst = append(dst, ' ')
			}
		case kExp:
			dst = append(dst, 'E')
			if exp < 0 {
				dst = append(dst, '-')
			} else if t.ph == '+' {
				dst = append(dst, '+')
			}
			dst = pad(dst, int64(max(exp, -exp)), t.n)
		}
	}
	return dst
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

// AppendGeneral appends v as stored to 15 significant digits, in the shortest
// form: what Excel turns a number into when it becomes text, not what a cell
// has room for. Digits are written out unless that takes more than 20 of them.
func AppendGeneral(dst []byte, v float64) []byte {
	if v < 0 {
		dst = append(dst, '-')
	}
	var d decimal
	d.set(math.Abs(v))
	if d.point > 20 || d.n-d.point > 20 {
		return d.appendScientific(dst)
	}
	return d.appendPlain(dst)
}

// AppendGeneralInCell appends v as a cell of General format shows it when the
// column is wide enough: at most 11 characters besides the sign.
func AppendGeneralInCell(dst []byte, v float64) []byte {
	if v < 0 {
		dst = append(dst, '-')
	}
	var d decimal
	d.set(math.Abs(v))
	switch {
	case d.n == 0:
	case d.point > 11 || d.point < -3 && 2+d.n-d.point > 11:
		d.round(6)
		return d.appendScientific(dst)
	case d.point > 0:
		if d.round(max(d.point, 10)); d.point > 11 {
			return d.appendScientific(dst)
		}
	default:
		d.round(d.point + 9)
	}
	return d.appendPlain(dst)
}

func (d *decimal) appendPlain(dst []byte) []byte {
	if d.n == 0 {
		return append(dst, '0')
	}
	if d.point <= 0 {
		dst = append(dst, '0')
	}
	for i := 0; i < d.point; i++ {
		dst = append(dst, d.digit(i))
	}
	if d.n > d.point {
		dst = append(dst, '.')
		for i := d.point; i < d.n; i++ {
			dst = append(dst, d.digit(i))
		}
	}
	return dst
}

func (d *decimal) appendScientific(dst []byte) []byte {
	dst = append(dst, d.buf[0])
	if d.n > 1 {
		dst = append(dst, '.')
		dst = append(dst, d.buf[1:d.n]...)
	}
	x := d.point - 1
	if x < 0 {
		x = -x
		dst = append(dst, 'E', '-')
	} else {
		dst = append(dst, 'E', '+')
	}
	return pad(dst, int64(x), 2)
}
