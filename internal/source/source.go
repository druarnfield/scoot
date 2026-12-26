package source

import (
	"fmt"
	"strings"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// Column is the neutral description of one source column, as the source's
// own metadata gives it.
type Column struct {
	// Name is the column's name, in the source's spelling.
	Name string
	// Type is the source's name for the type, without length or precision:
	// nvarchar, decimal, datetime2.
	Type string
	// Length is the declared length in characters for a string type and in
	// bytes for a binary one; -1 means max. Zero for other types.
	Length int
	// Precision and Scale are those of a numeric type; Scale is also the
	// fractional-second digits of a date and time type.
	Precision, Scale int
	// Nullable is the source's nullability. It is never copied to a target.
	Nullable bool
	// Collation is the collation of a string column, or empty.
	Collation string
	// Unconstrained says an Oracle NUMBER declares neither a precision nor a
	// scale. A NUMBER(*,s) has a scale and a zero Precision.
	Unconstrained bool
}

// Names are the columns' names, in their order.
func Names(columns []Column) []string {
	names := make([]string, len(columns))
	for i, c := range columns {
		names[i] = c.Name
	}
	return names
}

// SQLServerObject is a SQL Server source object: a table or view named by
// one, two or three parts.
type SQLServerObject struct {
	parts []string
}

// ParseSQLServerObject reads a source object as a pipeline's `table` writes
// it: table, schema.table or database.schema.table, each part plain or in
// brackets.
func ParseSQLServerObject(written string) (SQLServerObject, error) {
	bad := func(why string) (SQLServerObject, error) {
		return SQLServerObject{}, fmt.Errorf("%q is not a SQL Server table name: %s", written, why)
	}
	var parts []string
	rest := strings.TrimSpace(written)
	for {
		rest = strings.TrimSpace(rest)
		var part string
		if strings.HasPrefix(rest, "[") {
			// A bracketed part ends at a ] that is not doubled.
			i, closed := 1, false
			var b strings.Builder
			for i < len(rest) {
				if rest[i] == ']' {
					if i+1 < len(rest) && rest[i+1] == ']' {
						b.WriteByte(']')
						i += 2
						continue
					}
					closed = true
					i++
					break
				}
				b.WriteByte(rest[i])
				i++
			}
			if !closed {
				return bad("a [ is not closed")
			}
			part, rest = b.String(), strings.TrimSpace(rest[i:])
		} else {
			i := strings.IndexByte(rest, '.')
			if i < 0 {
				i = len(rest)
			}
			part, rest = strings.TrimSpace(rest[:i]), rest[i:]
		}
		if part == "" {
			return bad("a part is empty")
		}
		parts = append(parts, part)
		if rest == "" {
			break
		}
		if !strings.HasPrefix(rest, ".") {
			return bad("expected a dot between parts")
		}
		rest = rest[1:]
		if strings.TrimSpace(rest) == "" {
			return bad("a part is empty")
		}
	}
	if len(parts) > 3 {
		return bad("it has more than three parts")
	}
	return SQLServerObject{parts: parts}, nil
}

// Quoted is the object with every part in brackets.
func (o SQLServerObject) Quoted() string {
	quoted := make([]string, len(o.parts))
	for i, p := range o.parts {
		quoted[i] = sqltext.Bracket(p)
	}
	return strings.Join(quoted, ".")
}

// Database is the database a three-part name gives, or empty: the object is
// then in the source's own database.
func (o SQLServerObject) Database() string {
	if len(o.parts) == 3 {
		return o.parts[0]
	}
	return ""
}

// SQLServerSelect is the SELECT scoot generates to read a SQL Server table's
// extract: every column named, in order, in SQL Server's own SQL. A char,
// varchar or text column is cast to Unicode on the source; every other
// column is read as it is. start, when set, is where the read starts.
func SQLServerSelect(object SQLServerObject, columns []Column, start *Start) string {
	exprs := make([]string, len(columns))
	for i, c := range columns {
		exprs[i] = sqlServerRead(c)
	}
	return "SELECT " + strings.Join(exprs, ", ") + " FROM " + object.Quoted() + sqlServerStart(start)
}

// SQLServerQueryFrom is the statement sent to read a query's extract past a
// watermark: a SELECT of every one of the result's columns with the author's
// query as its source, and the filter outside it (ADR 0016). start is nil when
// every row is read, and the query is the source of a SELECT all the same. The
// line breaks keep a trailing -- comment of the query to itself.
func SQLServerQueryFrom(sql string, columns []Column, start *Start) string {
	names := make([]string, len(columns))
	for i, c := range columns {
		names[i] = sqltext.Bracket(c.Name)
	}
	return "SELECT " + strings.Join(names, ", ") + " FROM (\n" + sql + "\n) AS [scoot_query]" + sqlServerStart(start)
}

// unicodeMax is the longest nchar or nvarchar with a declared length.
const unicodeMax = 4000

// sqlServerRead is how one column is read. A code-page string comes through
// the scan as its bytes, not as text, so it is cast whatever its collation;
// only the read changes, and the target keeps the source's type.
func sqlServerRead(c Column) string {
	name := sqltext.Bracket(c.Name)
	as, ok := SQLServerUnicodeType(c)
	if !ok {
		return name
	}
	return "CAST(" + name + " AS " + as + ") AS " + name
}

// SQLServerUnicodeType is the Unicode type a char, varchar or text column
// is cast to on the source so that it arrives as text: the same length
// where a Unicode type can declare it, max otherwise. It reports false for
// any other column.
func SQLServerUnicodeType(c Column) (string, bool) {
	fixed := ""
	switch strings.ToLower(c.Type) {
	case "char":
		fixed = "nchar"
	case "varchar":
		fixed = "nvarchar"
	case "text":
	default:
		return "", false
	}
	if fixed != "" && c.Length > 0 && c.Length <= unicodeMax {
		return fmt.Sprintf("%s(%d)", fixed, c.Length), true
	}
	return "nvarchar(max)", true
}
