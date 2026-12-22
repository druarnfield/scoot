package ssas

import (
	"errors"
	"math/big"
	"strings"

	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/xmla"
)

// A decimal is staged as DECIMAL(19,4), Tabular's fixed decimal exactly
// (SSAS spec #123, section 10).
const (
	decimalWidth = 19
	decimalScale = 4
)

// setValue decodes one value into the batch's column of its kind. The
// error never holds the value.
func setValue(b *tablefunc.Batch, col int, kind xmla.Kind, v *xmla.Value) error {
	if v.Kind == xmla.Null {
		b.Null(col)
		return nil
	}
	if v.Kind != kind {
		return errors.New("a value arrived as " + v.Kind.String() + " in a column read as " + kind.String())
	}
	switch kind {
	case xmla.Int:
		b.Int(col, v.Int)
	case xmla.Float:
		// INF and NaN are DuckDB's too: the check before writing meets them.
		b.Double(col, v.Float)
	case xmla.Decimal:
		units, wide, err := fixedDecimal(v.Str, decimalWidth, decimalScale)
		switch err {
		case errDecimalPlaces:
			return errors.New("a value has more than four decimal places, and the column is decimal(19,4): it is not rounded")
		case errDecimalDigits:
			return errors.New("a value has more than fifteen digits before the point, and the column is decimal(19,4)")
		}
		setDecimal(b, col, units, wide)
	case xmla.String:
		b.Text(col, v.Str)
	case xmla.Time:
		b.Timestamp(col, v.Time.UnixMicro())
	case xmla.Bool:
		b.Bool(col, v.Bool)
	default:
		return errors.New("no vector holds a value of kind " + kind.String())
	}
	return nil
}

var (
	errDecimalPlaces = errors.New("more decimal places than the type holds")
	errDecimalDigits = errors.New("more digits before the point than the type holds")
)

// fixedDecimal reads the printed text of a well-formed decimal as a count
// of the smallest unit a DECIMAL(width,scale) holds, exactly: the text
// never passes through a double. The count comes back as units, or as wide
// when it does not fit 64 bits. A value with a digit other than zero past
// the last decimal place of the type is errDecimalPlaces, and one too large
// for the type errDecimalDigits.
func fixedDecimal(text string, width, scale int) (units int64, wide *big.Int, err error) {
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimLeft(text, "+-")
	whole, fraction, _ := strings.Cut(text, ".")
	whole = strings.TrimLeft(whole, "0")
	if len(fraction) > scale {
		if strings.TrimRight(fraction[scale:], "0") != "" {
			return 0, nil, errDecimalPlaces
		}
		fraction = fraction[:scale]
	}
	if len(whole) > width-scale {
		return 0, nil, errDecimalDigits
	}
	digits := whole + fraction + strings.Repeat("0", scale-len(fraction))
	if len(digits) > 18 {
		// It may not fit 64 bits.
		wide, _ = new(big.Int).SetString(digits, 10)
		if negative {
			wide.Neg(wide)
		}
		if wide.IsInt64() {
			return wide.Int64(), nil, nil
		}
		return 0, wide, nil
	}
	for _, digit := range []byte(digits) {
		units = units*10 + int64(digit-'0')
	}
	if negative {
		units = -units
	}
	return units, nil, nil
}

// setDecimal sets a count of a decimal's smallest units.
func setDecimal(b *tablefunc.Batch, col int, units int64, wide *big.Int) {
	if wide != nil {
		b.WideDecimal(col, wide)
		return
	}
	b.Decimal(col, units)
}
