package ssas

import (
	"errors"
	"math"
	"math/big"
	"strings"

	"github.com/duckdb/duckdb-go/v2"

	"github.com/druarnfield/scoot/internal/xmla"
)

// A decimal is staged as DECIMAL(19,4), Tabular's fixed decimal exactly
// (SSAS spec #123, section 10).
const (
	decimalWidth = 19
	decimalScale = 4
)

// setValue writes one value into a vector of its column's kind. The error
// never holds the value.
func setValue(chunk duckdb.DataChunk, col, row int, kind xmla.Kind, v *xmla.Value) error {
	if v.Kind == xmla.Null {
		return chunk.SetValue(col, row, nil)
	}
	if v.Kind != kind {
		return errors.New("a value arrived as " + v.Kind.String() + " in a column read as " + kind.String())
	}
	switch kind {
	case xmla.Int:
		return duckdb.SetChunkValue(chunk, col, row, v.Int)
	case xmla.Float:
		// INF and NaN are DuckDB's too: the check before writing meets them.
		return duckdb.SetChunkValue(chunk, col, row, v.Float)
	case xmla.Decimal:
		units, wide, err := fixedDecimal(v.Str)
		switch {
		case err != nil:
			return err
		case wide != nil:
			return duckdb.SetChunkValue(chunk, col, row, wide)
		}
		return duckdb.SetChunkValue(chunk, col, row, units)
	case xmla.String:
		return duckdb.SetChunkValue(chunk, col, row, v.Str)
	case xmla.Time:
		return duckdb.SetChunkValue(chunk, col, row, v.Time)
	case xmla.Bool:
		return duckdb.SetChunkValue(chunk, col, row, v.Bool)
	}
	return errors.New("no vector holds a value of kind " + kind.String())
}

var (
	errDecimalPlaces = errors.New("a value has more than four decimal places, and the column is decimal(19,4): it is not rounded")
	errDecimalDigits = errors.New("a value has more than fifteen digits before the point, and the column is decimal(19,4)")
)

// fixedDecimal reads the printed text of a well-formed decimal as a count
// of ten-thousandths, the way DECIMAL(19,4) holds it, exactly: the text
// never passes through a double. The count comes back as units, or as wide
// when it does not fit 64 bits. A value with a digit other than zero past
// the fourth decimal place is an error, and so is one too large for the
// type.
func fixedDecimal(text string) (units int64, wide *big.Int, err error) {
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimLeft(text, "+-")
	whole, fraction, _ := strings.Cut(text, ".")
	whole = strings.TrimLeft(whole, "0")
	if len(fraction) > decimalScale {
		if strings.TrimRight(fraction[decimalScale:], "0") != "" {
			return 0, nil, errDecimalPlaces
		}
		fraction = fraction[:decimalScale]
	}
	if len(whole) > decimalWidth-decimalScale {
		return 0, nil, errDecimalDigits
	}
	// At most nineteen digits, which fit an unsigned 64 bits.
	var count uint64
	for _, digit := range []byte(whole + fraction) {
		count = count*10 + uint64(digit-'0')
	}
	for range decimalScale - len(fraction) {
		count *= 10
	}
	if count > math.MaxInt64 {
		wide = new(big.Int).SetUint64(count)
		if negative {
			wide.Neg(wide)
		}
		return 0, wide, nil
	}
	units = int64(count)
	if negative {
		units = -units
	}
	return units, nil, nil
}
