package definition

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/source"
)

// A Parquet file's types (file sources spec #394, section 9, ADR 0025). A
// column's type is written here as its file states it, in one spelling
// whatever wrote the file: the Parquet format's own name for the type, with
// what the type takes in brackets.
//
//	BOOLEAN   INT8 INT16 INT32 INT64   UINT8 UINT16 UINT32 UINT64
//	FLOAT16 FLOAT DOUBLE   DECIMAL(p,s)   DATE   UUID
//	TIME(MILLIS) TIME(MICROS) TIME(NANOS), and each with ,UTC
//	TIMESTAMP(MILLIS) TIMESTAMP(MICROS) TIMESTAMP(NANOS), and each with ,UTC
//	INT96   STRING ENUM JSON BSON   BYTE_ARRAY FIXED_LEN_BYTE_ARRAY(n)
//	INTERVAL   LIST MAP STRUCT
//
// Two files state the same type exactly when they spell it the same, which
// is how the files of one file set are compared. The spelling is recorded
// as a column's source type.

// Unknown lengths: where Parquet text and bytes land.
const (
	parquetText = UnknownLengthString
	// UnknownLengthBytes is where the bytes of a Parquet file land: their
	// type carries no length.
	UnknownLengthBytes = "varbinary(8000)"
	parquetBytes       = UnknownLengthBytes
)

var (
	parquetDecimal = regexp.MustCompile(`^DECIMAL\(([0-9]+),([0-9]+)\)$`)
	parquetFixed   = regexp.MustCompile(`^FIXED_LEN_BYTE_ARRAY\(([0-9]+)\)$`)
)

// parquetTypes are the types that take nothing in brackets: where each
// lands, and the DuckDB type it is staged as, which is one the bulk encoder
// writes into that column.
var parquetTypes = map[string][2]string{
	"BOOLEAN": {"bit", "BOOLEAN"},
	// SQL Server's tinyint has no sign, so a signed byte lands a size up and
	// an unsigned type in the first signed type that holds it.
	"INT8": {"smallint", "SMALLINT"}, "INT16": {"smallint", "SMALLINT"}, "INT32": {"int", "INTEGER"}, "INT64": {"bigint", "BIGINT"},
	"UINT8": {"tinyint", "UTINYINT"}, "UINT16": {"int", "INTEGER"}, "UINT32": {"bigint", "BIGINT"}, "UINT64": {"decimal(20,0)", "DECIMAL(20,0)"},
	"FLOAT16": {"real", "FLOAT"}, "FLOAT": {"real", "FLOAT"}, "DOUBLE": {"float", "DOUBLE"},
	"DATE":         {"date", "DATE"},
	"TIME(MILLIS)": {"time(6)", "TIME"}, "TIME(MICROS)": {"time(6)", "TIME"}, "TIME(NANOS)": {"time(7)", "TIME_NS"},
	"TIMESTAMP(MILLIS)": {"datetime2(3)", "TIMESTAMP"}, "TIMESTAMP(MICROS)": {"datetime2(6)", "TIMESTAMP"},
	"TIMESTAMP(NANOS)": {"datetime2(7)", "TIMESTAMP_NS"},
	// INT96 is the old timestamp of Impala and Spark: nanoseconds, which
	// DuckDB reads to the microsecond.
	"INT96":                 {"datetime2(6)", "TIMESTAMP"},
	"TIMESTAMP(MILLIS,UTC)": {"datetimeoffset(3)", "TIMESTAMP WITH TIME ZONE"},
	"TIMESTAMP(MICROS,UTC)": {"datetimeoffset(6)", "TIMESTAMP WITH TIME ZONE"},
	"TIMESTAMP(NANOS,UTC)":  {"datetimeoffset(7)", "TIMESTAMPTZ_NS"},
	"STRING":                {parquetText, "VARCHAR"}, "ENUM": {parquetText, "VARCHAR"}, "JSON": {parquetText, "VARCHAR"},
	"BYTE_ARRAY": {parquetBytes, "BLOB"},
	"UUID":       {"uniqueidentifier", "UUID"},
}

// parquetType is where a Parquet type lands and the DuckDB type it is
// staged as, when it has a SQL Server type.
func parquetType(fileType string) (lands, staged string, ok bool) {
	if found, ok := parquetTypes[fileType]; ok {
		return found[0], found[1], true
	}
	if m := parquetDecimal.FindStringSubmatch(fileType); m != nil {
		p, _ := strconv.Atoi(m[1])
		s, _ := strconv.Atoi(m[2])
		if p >= 1 && p <= maxDecimalDigits && s <= p {
			return fmt.Sprintf("decimal(%d,%d)", p, s), fmt.Sprintf("DECIMAL(%d,%d)", p, s), true
		}
	}
	if m := parquetFixed.FindStringSubmatch(fileType); m != nil {
		switch n, _ := strconv.Atoi(m[1]); {
		case n >= 1 && n <= 8000:
			return fmt.Sprintf("binary(%d)", n), "BLOB", true
		case n > 8000:
			return "varbinary(max)", "BLOB", true
		}
	}
	return "", "", false
}

// ParquetStaged is the DuckDB type a Parquet column of a type is staged as;
// false for a type with no SQL Server type.
func ParquetStaged(fileType string) (string, bool) {
	_, staged, ok := parquetType(fileType)
	return staged, ok
}

// ParquetLandsAs is the SQL Server type a Parquet column of a type lands as
// where the pipeline declares none; false for a type with no SQL Server
// type.
func ParquetLandsAs(fileType string) (string, bool) {
	lands, _, ok := parquetType(fileType)
	return lands, ok
}

// RefusedParquetTypes is the error for Parquet columns whose types have no
// SQL Server type.
type RefusedParquetTypes struct {
	// Columns are the refused columns, each with the type its file states.
	Columns []RefusedColumn
}

func (e *RefusedParquetTypes) Error() string {
	parts := make([]string, len(e.Columns))
	for i, c := range e.Columns {
		parts[i] = fmt.Sprintf("column %s is %s", c.Column, c.Type)
		if m := parquetDecimal.FindStringSubmatch(c.Type); m != nil {
			if p, _ := strconv.Atoi(m[1]); p > maxDecimalDigits {
				parts[i] += fmt.Sprintf(", which has more than %d digits", maxDecimalDigits)
			}
		}
	}
	noun, each := "a type", "it"
	if len(parts) > 1 {
		noun, each = "types", "each"
	}
	return fmt.Sprintf("%s with no SQL Server type: %s; leave %s out of the pipeline's columns, which then lists every column it loads", noun, strings.Join(parts, ", "), each)
}

// FromParquetColumns derives the target definition of a pipeline that reads
// Parquet files from the columns it loads, each column's Type the type its
// files state: the names and the order given, each type as the table of the
// file sources spec's section 9 gives it, and every column nullable, for the
// file's REQUIRED mark changes from one night's file to the next (ADR
// 0025). Text and bytes carry a warning each, since a Parquet file gives
// neither a length. A column with no Type is one whose type the pipeline
// declares: it has none here until its column override gives it.
func FromParquetColumns(columns []source.Column) (Definition, error) {
	var def Definition
	var refused []RefusedColumn
	for _, c := range columns {
		if c.Type == "" {
			def.Columns = append(def.Columns, Column{Name: c.Name, Nullable: true})
			continue
		}
		lands, _, ok := parquetType(c.Type)
		if !ok {
			refused = append(refused, RefusedColumn{Column: c.Name, Type: c.Type})
			continue
		}
		def.Columns = append(def.Columns, Column{Name: c.Name, Type: lands, Nullable: true, SourceType: c.Type})
		what := ""
		switch lands {
		case parquetText:
			what = "text"
		case parquetBytes:
			what = "bytes"
		}
		if what != "" {
			name := c.Name
			def.Warnings = append(def.Warnings, engine.Warning{
				Code: engine.WarnUnknownStringLength, Column: &name,
				Message: fmt.Sprintf("%s is %s whose length a Parquet file does not give, and lands as %s; declare its type under the pipeline's columns to give it its own", c.Name, what, lands),
			})
		}
	}
	if refused != nil {
		return Definition{}, &RefusedParquetTypes{Columns: refused}
	}
	return def, nil
}

// parquetNanos says the column is one of a Parquet file written in
// nanoseconds and staged so: a time, or a timestamp with or without UTC,
// whose type no override declares. A declared type is converted to by the
// read, which stages what the override does.
func (c Column) parquetNanos() bool {
	if c.Declared != nil {
		return false
	}
	switch c.SourceType {
	case "TIME(NANOS)", "TIMESTAMP(NANOS)", "TIMESTAMP(NANOS,UTC)":
		return true
	}
	return false
}
