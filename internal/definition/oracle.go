package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// UnconstrainedNumber is where an Oracle NUMBER that declares no precision
// lands, and what scoot casts one to as it is staged.
const UnconstrainedNumber = "decimal(38,10)"

// The widest decimal SQL Server has, and the widest NUMBER read as a bigint.
const (
	maxDecimalDigits = 38
	maxBigintDigits  = 18
	// maxSizedString is the longest nvarchar with a declared length.
	maxSizedString = 4000
)

// FromOracleTable derives the target definition of an Oracle table from its
// columns as ALL_TAB_COLUMNS describes them: Oracle's names and order, every
// column nullable, the types of the step 1 spec's section 5. A column whose
// type is not in that table is refused.
func FromOracleTable(columns []source.Column) (Definition, error) {
	var def Definition
	var refused []RefusedColumn
	for _, c := range columns {
		typ, ok := oracleType(c)
		if !ok {
			refused = append(refused, RefusedColumn{Column: c.Name, Type: c.Type})
			continue
		}
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: typ, Nullable: true, OracleDate: oracleTableDate(c), SourceType: oracleTypeText(c), TooWide: oracleTooWide(c)})
		if c.Type == "NUMBER" && c.Unconstrained {
			name := c.Name
			def.Warnings = append(def.Warnings, engine.Warning{
				Code: engine.WarnUnconstrainedNumber, Column: &name,
				Message: fmt.Sprintf("%s is a NUMBER with no precision and lands as %s: a value rounds past 10 decimal places, and one with 29 or more integer digits fails the read", c.Name, UnconstrainedNumber),
			})
		}
	}
	if refused != nil {
		return Definition{}, &RefusedTypes{Columns: refused}
	}
	return def, nil
}

// oracleType is the target type of an Oracle column, when it is one scoot
// carries.
func oracleType(c source.Column) (string, bool) {
	switch c.Type {
	case "VARCHAR2", "NVARCHAR2":
		if c.Length > maxSizedString {
			return "nvarchar(max)", true
		}
		return fmt.Sprintf("nvarchar(%d)", c.Length), true
	case "CHAR", "NCHAR":
		return fmt.Sprintf("nchar(%d)", c.Length), true
	case "CLOB", "NCLOB", "LONG", "XMLTYPE", "JSON":
		return "nvarchar(max)", true
	case "NUMBER":
		return oracleNumber(c), true
	case "FLOAT", "BINARY_DOUBLE":
		return "float", true
	case "BINARY_FLOAT":
		return "real", true
	case "DATE":
		return "datetime2(0)", true
	case "BLOB", "LONG RAW":
		return "varbinary(max)", true
	case "RAW":
		return fmt.Sprintf("varbinary(%d)", c.Length), true
	case "ROWID":
		return "varchar(18)", true
	case "BOOLEAN":
		return "bit", true
	}
	if digits, local, ok := source.OracleTimestamp(c.Type); ok {
		if local {
			return "datetimeoffset(6)", true
		}
		// Scoot carries microseconds: seven to nine digits are cut to six.
		return fmt.Sprintf("datetime2(%d)", min(digits, 6)), true
	}
	return "", false
}

// oracleTypeText writes an Oracle table column's own type as Oracle does: a
// string's length is in characters however it was declared, and a NUMBER that
// has a precision always has its scale.
func oracleTypeText(c source.Column) string {
	switch c.Type {
	case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR", "RAW":
		return fmt.Sprintf("%s(%d)", c.Type, c.Length)
	case "NUMBER":
		switch {
		case c.Unconstrained:
			return "NUMBER"
		case c.Precision == 0:
			return fmt.Sprintf("NUMBER(*,%d)", c.Scale)
		}
		return fmt.Sprintf("NUMBER(%d,%d)", c.Precision, c.Scale)
	case "FLOAT":
		return fmt.Sprintf("FLOAT(%d)", c.Precision)
	}
	return c.Type
}

// oracleNumber is the target type of a NUMBER.
func oracleNumber(c source.Column) string {
	p, s := c.Precision, c.Scale
	switch {
	case c.Unconstrained:
		return UnconstrainedNumber
	case p == 0:
		// NUMBER(*,s), and INTEGER, which is NUMBER(*,0). Oracle's scale
		// runs from -84 to 127 and SQL Server's from 0 to 38: a negative
		// one has no fraction, and one past 38 is held to 38 places.
		return fmt.Sprintf("decimal(%d,%d)", maxDecimalDigits, min(max(s, 0), maxDecimalDigits))
	case s < 0:
		// A negative scale rounds to the left of the point: p - s integer
		// digits and no fraction.
		digits := p - s
		if digits <= maxBigintDigits {
			return "bigint"
		}
		return fmt.Sprintf("decimal(%d,0)", min(digits, maxDecimalDigits))
	case s == 0 && p <= maxBigintDigits:
		return "bigint"
	}
	// Oracle allows a scale wider than the precision, NUMBER(3,5), and one
	// past 38 places; SQL Server allows neither.
	s = min(s, maxDecimalDigits)
	return fmt.Sprintf("decimal(%d,%d)", max(p, s), s)
}

// oracleTooWide is the digits a NUMBER can need when no decimal has as many:
// a negative scale adds that many zeros to the precision, which is 38 where
// the column declares none. Zero for any other column.
func oracleTooWide(c source.Column) int {
	if c.Type != "NUMBER" || c.Unconstrained || c.Scale >= 0 {
		return 0
	}
	p := c.Precision
	if p == 0 {
		p = maxDecimalDigits
	}
	if digits := p - c.Scale; digits > maxDecimalDigits {
		return digits
	}
	return 0
}

// CheckWidth refuses every Oracle NUMBER that can need more digits than a
// decimal has and whose type no column override declares. Its values are
// staged as text, which only a declared type is converted from, so it is
// asked of the definition as overridden.
func (d Definition) CheckWidth() error {
	var columns []string
	widest := 0
	for _, c := range d.Columns {
		if c.TooWide > 0 && c.Declared == nil {
			columns = append(columns, fmt.Sprintf("column %s is %s, a number of up to %d digits", c.Name, c.SourceType, c.TooWide))
			widest = max(widest, c.TooWide)
		}
	}
	if columns == nil {
		return nil
	}
	// The one more character is the minus sign.
	return fmt.Errorf("a NUMBER scoot derives no type for: %s; no decimal has more than %d digits: declare its type under the pipeline's columns: decimal(%d,0) where every value has at most %d digits, nvarchar(%d) to take any",
		strings.Join(columns, "; "), maxDecimalDigits, maxDecimalDigits, maxDecimalDigits, widest+1)
}

// oracleTableDate is how the staged extract of a table holds a column's
// dates: the day scoot decoded, or, for the seven to nine digit
// timestamps the generated SELECT reads as text, what Oracle printed.
func oracleTableDate(c source.Column) OracleDate {
	if c.Type == "DATE" {
		return OracleDay
	}
	digits, local, ok := source.OracleTimestamp(c.Type)
	switch {
	case !ok:
		return ""
	case digits > 6 && local:
		return OraclePrintedUTC
	case digits > 6:
		return OraclePrinted
	case local:
		return OracleDayUTC
	}
	return OracleDay
}
