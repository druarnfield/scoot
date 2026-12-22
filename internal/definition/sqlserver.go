package definition

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// sqlServerTypes is the mapping of a SQL Server source: for each source
// type scoot carries, by its name in lower case, the target type of a
// column of it. That is the source type exactly, except for the old large
// types, rowversion and a seventh fractional digit. A char or varchar
// column carries its collation. The list is closed: a type not named here
// is refused.
var sqlServerTypes = map[string]func(c source.Column) string{
	"bit": sqlServerTypeText, "tinyint": sqlServerTypeText, "smallint": sqlServerTypeText, "int": sqlServerTypeText,
	"bigint": sqlServerTypeText, "money": sqlServerTypeText, "smallmoney": sqlServerTypeText, "real": sqlServerTypeText,
	"float": sqlServerTypeText, "date": sqlServerTypeText, "datetime": sqlServerTypeText, "smalldatetime": sqlServerTypeText,
	"uniqueidentifier": sqlServerTypeText, "decimal": sqlServerTypeText, "numeric": sqlServerTypeText,
	"nchar": sqlServerTypeText, "nvarchar": sqlServerTypeText, "binary": sqlServerTypeText, "varbinary": sqlServerTypeText,

	"char":    func(c source.Column) string { return collated(sqlServerTypeText(c), c.Collation) },
	"varchar": func(c source.Column) string { return collated(sqlServerTypeText(c), c.Collation) },
	"text":    func(c source.Column) string { return collated("varchar(max)", c.Collation) },
	"ntext":   func(source.Column) string { return "nvarchar(max)" },
	"xml":     func(source.Column) string { return "nvarchar(max)" },
	"image":   func(source.Column) string { return "varbinary(max)" },

	"timestamp":  func(source.Column) string { return "binary(8)" },
	"rowversion": func(source.Column) string { return "binary(8)" },

	// A seventh digit does not survive the read, and a seven-digit column
	// cannot be written to across its whole range.
	"datetime2": sixDigits,
	"time":      sixDigits,
}

func sixDigits(c source.Column) string {
	return fmt.Sprintf("%s(%d)", strings.ToLower(c.Type), min(c.Scale, 6))
}

// sqlServerType is the target type of a SQL Server column, when it is one
// scoot carries (sqlServerTypes).
func sqlServerType(c source.Column) (string, bool) {
	target, ok := sqlServerTypes[strings.ToLower(c.Type)]
	if !ok {
		return "", false
	}
	return target(c), true
}

// SQLServerSourceTypes is every SQL Server source type the mapping holds,
// by its name in lower case and in order: what a SQL Server source's read
// must be able to read.
func SQLServerSourceTypes() []string {
	return slices.Sorted(maps.Keys(sqlServerTypes))
}

// sqlServerTypeText writes a SQL Server column's own type as T-SQL does,
// without its collation.
func sqlServerTypeText(c source.Column) string {
	name := strings.ToLower(c.Type)
	switch name {
	case "char", "varchar", "nchar", "nvarchar", "binary", "varbinary":
		if c.Length < 0 {
			return name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", name, c.Length)
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", name, c.Precision, c.Scale)
	case "datetime2", "time", "datetimeoffset":
		return fmt.Sprintf("%s(%d)", name, c.Scale)
	}
	return name
}

// collated is a type with the collation it carries, as the DDL writes it.
func collated(typ, collation string) string {
	if collation == "" {
		return typ
	}
	return typ + " COLLATE " + collation
}

// splitCollation cuts a type as the DDL writes it into the type and the
// collation it states, which is empty when it states none.
func splitCollation(typ string) (base, collation string) {
	base, collation, _ = strings.Cut(typ, " COLLATE ")
	return base, collation
}

// codePageString says whether a type is char or varchar: a string held in a
// code page, which its collation fixes.
func codePageString(typ string) bool {
	lower := strings.ToLower(typ)
	return strings.HasPrefix(lower, "char(") || strings.HasPrefix(lower, "varchar(")
}

// CodePageStrings is the error for a query whose result has char, varchar
// or text columns in a collation that is not UTF-8. A query is sent as
// written, so scoot cannot cast them on the source as it does a table's,
// and their bytes would not arrive as text.
type CodePageStrings struct {
	Columns []CodePageColumn
}

// CodePageColumn is one such column: its type with its collation, and the
// Unicode type the author casts it to.
type CodePageColumn struct {
	Column, Type, CastTo string
}

func (e *CodePageStrings) Error() string {
	parts := make([]string, len(e.Columns))
	for i, c := range e.Columns {
		parts[i] = fmt.Sprintf("column %s is %s: write CAST(<expression> AS %s) AS %s", c.Column, c.Type, c.CastTo, sqltext.Bracket(c.Column))
	}
	noun := "a code-page string, which a query cannot carry as text"
	if len(parts) > 1 {
		noun = "code-page strings, which a query cannot carry as text"
	}
	return fmt.Sprintf("%s; cast each to Unicode in the query, where <expression> is what the column selects now: %s; "+
		"the column then lands as that Unicode type, and a column override is the way back to char or varchar",
		noun, strings.Join(parts, "; "))
}

// CheckQueryStrings checks the columns of a SQL Server query's result: a
// char, varchar or text column must be in a _UTF8 collation.
func CheckQueryStrings(columns []source.Column) error {
	var found []CodePageColumn
	for _, c := range columns {
		castTo, ok := source.SQLServerUnicodeType(c)
		if !ok || strings.HasSuffix(strings.ToUpper(c.Collation), "_UTF8") {
			continue
		}
		found = append(found, CodePageColumn{Column: c.Name, Type: collated(sqlServerTypeText(c), c.Collation), CastTo: castTo})
	}
	if found == nil {
		return nil
	}
	return &CodePageStrings{Columns: found}
}
