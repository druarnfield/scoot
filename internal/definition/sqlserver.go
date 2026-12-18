package definition

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/source"
)

// sqlServerType is the target type of a SQL Server column, when it is one
// scoot carries: the source type exactly, except for the old large types,
// rowversion and a seventh fractional digit. A char or varchar column
// carries its collation. The list is closed: a type not named here is
// refused.
func sqlServerType(c source.Column) (string, bool) {
	name := strings.ToLower(c.Type)
	switch name {
	case "bit", "tinyint", "smallint", "int", "bigint", "money", "smallmoney", "real", "float",
		"date", "datetime", "smalldatetime", "uniqueidentifier",
		"decimal", "numeric", "nchar", "nvarchar", "binary", "varbinary":
		return sqlServerTypeText(c), true
	case "char", "varchar":
		return collated(sqlServerTypeText(c), c.Collation), true
	case "text":
		return collated("varchar(max)", c.Collation), true
	case "ntext", "xml":
		return "nvarchar(max)", true
	case "image":
		return "varbinary(max)", true
	case "timestamp", "rowversion":
		return "binary(8)", true
	case "datetime2", "time":
		// A seventh digit does not survive the read, and a seven-digit
		// column cannot be written to across its whole range.
		return fmt.Sprintf("%s(%d)", name, min(c.Scale, 6)), true
	}
	return "", false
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
