package definition

import (
	"fmt"
	"math"
	"strings"

	"github.com/druarnfield/scoot/internal/source"
)

// OracleResultColumn is a result column of an Oracle query as go-ora
// reports it.
type OracleResultColumn struct {
	Name string
	// Type is go-ora's name for the type: NUMBER, TIMESTAMP WITH TIME ZONE.
	Type string
	// Precision and Scale are those of a NUMBER, both zero for one that
	// Oracle computes and both the largest integer for one that declares
	// neither.
	Precision, Scale int64
}

// FromOracleResult gives each result column of an Oracle query the DuckDB
// type it is staged as, written as DuckDB writes it, which is what
// FromOracleQuery derives the target definition from. The table is fixed
// (Go drivers spec #209, change 4) and closed: every column of any other
// type is refused under the name go-ora reports.
func FromOracleResult(columns []OracleResultColumn) ([]source.Column, error) {
	out := make([]source.Column, 0, len(columns))
	var refused []RefusedColumn
	for _, c := range columns {
		typ, ok := oracleResultType(c)
		if !ok {
			refused = append(refused, RefusedColumn{Column: c.Name, Type: c.Type})
			continue
		}
		out = append(out, source.Column{Name: c.Name, Type: typ, Nullable: true})
	}
	if refused != nil {
		return nil, &RefusedTypes{Columns: refused}
	}
	return out, nil
}

func oracleResultType(c OracleResultColumn) (string, bool) {
	switch c.Type {
	case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR", "CLOB", "NCLOB", "LONG", "ROWID", "UROWID":
		return "VARCHAR", true
	case "JSON":
		return "JSON", true
	case "NUMBER":
		return oracleResultNumber(c.Precision, c.Scale), true
	case "FLOAT":
		// Up to 126 binary digits, more than a DOUBLE holds: exact text.
		return "VARCHAR", true
	case "BINARY_FLOAT":
		return "FLOAT", true
	case "BINARY_DOUBLE":
		return "DOUBLE", true
	case "DATE", "TIMESTAMP":
		return "TIMESTAMP", true
	case "TIMESTAMP WITH LOCAL TIME ZONE":
		return "TIMESTAMP WITH TIME ZONE", true
	case "TIMESTAMP WITH TIME ZONE":
		return "VARCHAR", true
	case "BLOB", "RAW", "LONG RAW":
		return "BLOB", true
	case "BOOLEAN":
		return "BOOLEAN", true
	}
	return "", false
}

// oracleResultNumber is the DuckDB type of a NUMBER.
func oracleResultNumber(precision, scale int64) string {
	if precision == 0 && scale == 0 || precision == math.MaxInt64 && scale == math.MaxInt64 {
		return strings.ToUpper(UnconstrainedNumber)
	}
	digits := max(precision, scale)
	if scale <= 0 {
		// A negative scale rounds to the left of the point: p - s integer
		// digits and no fraction.
		digits, scale = precision-scale, 0
		if digits <= maxBigintDigits {
			return "BIGINT"
		}
	}
	if digits > maxDecimalDigits {
		// No decimal is this wide: exact text.
		return "VARCHAR"
	}
	return fmt.Sprintf("DECIMAL(%d,%d)", digits, scale)
}
