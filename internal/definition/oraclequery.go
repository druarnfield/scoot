package definition

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// UnknownLengthString is where a string of an Oracle query lands: its
// DuckDB type carries no length.
const UnknownLengthString = "nvarchar(4000)"

// FromOracleQuery derives the target definition of an Oracle query from the
// DuckDB type of each result column alone, which is each column's Type as
// DuckDB writes it: the result's names and order, every column nullable,
// the closed table of the step 1 spec's section 5. Any other type is
// refused under its DuckDB name. A string and a DECIMAL(38,10) each carry a
// warning, since the type does not say how long the one is or whether the
// other ever had a precision.
func FromOracleQuery(columns []source.Column) (Definition, error) {
	var def Definition
	var refused []RefusedColumn
	for _, c := range columns {
		typ, ok := oracleQueryType(c.Type)
		if !ok {
			refused = append(refused, RefusedColumn{Column: c.Name, Type: c.Type})
			continue
		}
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: typ, Nullable: true, OracleDate: oracleQueryDate(c.Type)})
		name := c.Name
		switch {
		case c.Type == "VARCHAR":
			def.Warnings = append(def.Warnings, engine.Warning{
				Code: engine.WarnUnknownStringLength, Column: &name,
				Message: fmt.Sprintf("%s is a string whose length a query's result does not give, and lands as %s; declare its type under the pipeline's columns to give it its own", c.Name, UnknownLengthString),
			})
		case typ == UnconstrainedNumber:
			def.Warnings = append(def.Warnings, engine.Warning{
				Code: engine.WarnUnconstrainedNumber, Column: &name,
				Message: fmt.Sprintf("%s lands as %s, which is how a NUMBER with no precision arrives, a SUM, a COUNT and any arithmetic included: a value rounds past 10 decimal places, and one with 29 or more integer digits fails the read; cast it in the query, or declare the column under the pipeline's columns", c.Name, UnconstrainedNumber),
			})
		}
	}
	if refused != nil {
		return Definition{}, &RefusedTypes{Columns: refused}
	}
	return def, nil
}

var duckDecimal = regexp.MustCompile(`^DECIMAL\(([0-9]+),([0-9]+)\)$`)

// oracleQueryType is the target type of a DuckDB type, when it is one of
// the closed list.
func oracleQueryType(duckType string) (string, bool) {
	switch duckType {
	case "BIGINT":
		return "bigint", true
	case "FLOAT":
		return "real", true
	case "DOUBLE":
		return "float", true
	case "VARCHAR":
		return UnknownLengthString, true
	case "JSON":
		return "nvarchar(max)", true
	case "BLOB":
		return "varbinary(max)", true
	case "TIMESTAMP", "TIMESTAMP_NS":
		// Scoot carries microseconds: nanoseconds are cut to them.
		return "datetime2(6)", true
	case "TIMESTAMP WITH TIME ZONE":
		return "datetimeoffset(6)", true
	case "BOOLEAN":
		return "bit", true
	}
	if m := duckDecimal.FindStringSubmatch(duckType); m != nil {
		p, _ := strconv.Atoi(m[1])
		s, _ := strconv.Atoi(m[2])
		if p >= 1 && p <= maxDecimalDigits && s <= p {
			return fmt.Sprintf("decimal(%d,%d)", p, s), true
		}
	}
	return "", false
}

// oracleQueryDate is how the staged extract of a query holds a column's
// dates. A TIMESTAMP_NS holds no day before 1677, so it has none to
// relabel.
func oracleQueryDate(duckType string) OracleDate {
	switch duckType {
	case "TIMESTAMP":
		return OracleDay
	case "TIMESTAMP WITH TIME ZONE":
		return OracleDayUTC
	}
	return ""
}
