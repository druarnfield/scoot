package conversion

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/numshown"
)

// The number as shown (ADR 0029): a text column loads, from a cell that
// holds a number, the text the number makes under the cell's number format.
// The renderer is internal/numshown; here a stored number is handed to it,
// what it shows lands as text does, and what it refuses is worded.

// landShown lands a stored number in a text column as its cell's number
// format shows it; nil is General.
func (c *Column) landShown(v float64, f *numshown.Format) why {
	if f == nil {
		return c.landText(numshown.General(c.scratch[:0], v))
	}
	shown, err := f.Show(c.scratch[:0], v, numshown.Rules{Date1904: c.date1904, ShortDate: c.shortDate})
	if err != nil {
		c.refusal, _ = numshown.AsRefused(err)
		switch {
		case c.refusal == nil:
			return whyStoredNotNumber
		case c.refusal.Viewer == numshown.ShortDateOfViewer:
			return whyShortDate
		case c.refusal.Viewer == numshown.SystemTag:
			return whySystemTag
		}
		return whyNotShown
	}
	return c.landText(shown)
}

// notShown words a number the renderer refused.
func (c *Column) notShown(w why) string {
	const date = "a date column takes the cell whatever its format"
	r := c.refusal
	if r == nil {
		return reasons[whyStoredNotNumber]
	}
	switch w {
	case whyShortDate:
		return fmt.Sprintf("is a stored number in a cell of %s, the short date of whoever opens the workbook, so the workbook does not say what the cell shows: "+
			"declare short_date on the column or in the excel block to say how that date is written, or make the column a date column, which takes the cell whatever its format", r.Format)
	case whySystemTag:
		return fmt.Sprintf("is a stored number in a cell whose number format, %s, is the long date or the time of whoever opens the workbook, so the workbook does not say what the cell shows, "+
			"and no key says how it is written: %s", r.Format, date)
	}
	return fmt.Sprintf("is a stored number that scoot cannot show exactly as its cell's number format, %s, shows it (%s): "+
		"a text column loads a number as its cell shows it, and a number, a date or a time column takes the stored number whatever its format", r.Format, r.Why)
}

// float is a stored number as a float. Its 15 digits and a power of ten up
// to 22 are each held exactly, so one multiplication or division rounds
// once, as reading the digits does.
func (n *num) float() float64 {
	v := float64(n.lo)
	switch {
	case n.exp == 0:
	case n.exp > 0 && n.exp <= 22:
		v *= float64(pow10[min(n.exp, 19)])
		if n.exp > 19 {
			v *= float64(pow10[n.exp-19])
		}
	case n.exp < 0 && n.exp >= -19:
		v /= float64(pow10[-n.exp])
	default:
		v, _ = strconv.ParseFloat(strconv.FormatUint(n.lo, 10)+"e"+strconv.Itoa(int(n.exp)), 64)
	}
	if n.neg {
		v = -v
	}
	return v
}

// parseShortDate reads short_date: a date in the letters of T-SQL's
// FORMAT(), as an entry of formats is written, and no time. Its error
// starts with the text.
func parseShortDate(written string) (*numshown.ShortDate, error) {
	f, err := parseFormatOf(written, func(seen map[byte]int) string {
		for _, letter := range []byte("Hhmsft") {
			if seen[letter] != 0 {
				hint := ""
				if letter == 'm' {
					hint = ": a month is M"
				}
				return fmt.Sprintf("holds a time (%c), and the short date is a date and no more%s", letter, hint)
			}
		}
		if seen['d'] == 0 || seen['M'] == 0 || seen['y'] == 0 {
			return "holds part of a date, and a date needs a day (d or dd), a month and a year"
		}
		return ""
	})
	if err != nil {
		return nil, err
	}
	// The same date as the code of a number format, which the renderer
	// reads: its letters for a day, a month and a year, and every other
	// character standing for itself.
	var code strings.Builder
	for _, p := range f.parts {
		switch p.kind {
		case 0:
			for _, r := range p.text {
				code.WriteByte('\\')
				code.WriteRune(r)
			}
		case 'd', 'w':
			code.WriteString(strings.Repeat("d", p.n))
		case 'M':
			code.WriteString(strings.Repeat("m", p.n))
		case 'y':
			code.WriteString(strings.Repeat("y", p.n))
		}
	}
	short, err := numshown.NewShortDate(code.String())
	if err != nil {
		return nil, fmt.Errorf("%q is not a date scoot can show: %w", written, err)
	}
	return short, nil
}
