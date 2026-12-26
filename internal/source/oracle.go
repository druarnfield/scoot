package source

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// An Oracle column is described as ALL_TAB_COLUMNS describes it. Type is its
// DATA_TYPE, which carries a timestamp's fractional digits and time zone
// (TIMESTAMP(6) WITH LOCAL TIME ZONE); a type that belongs to a schema is
// written OWNER.TYPE. Length is CHAR_LENGTH for a string and DATA_LENGTH for
// a RAW.

var oracleTimestamp = regexp.MustCompile(`^TIMESTAMP\((\d)\)( WITH LOCAL TIME ZONE)?$`)

// OracleTimestamp reads an Oracle timestamp type scoot carries: its
// fractional-second digits, and whether it is WITH LOCAL TIME ZONE. A
// TIMESTAMP WITH TIME ZONE is not one.
func OracleTimestamp(typ string) (digits int, local, ok bool) {
	m := oracleTimestamp.FindStringSubmatch(typ)
	if m == nil {
		return 0, false, false
	}
	digits, _ = strconv.Atoi(m[1])
	return digits, m[2] != "", true
}

// OracleObject is an Oracle source object: a table or view, in a schema or
// in the connecting user's own.
type OracleObject struct {
	// Owner is the schema, or empty for the connecting user's.
	Owner string
	Name  string
}

// ParseOracleObject reads a source object as a pipeline's `table` writes it:
// TABLE or SCHEMA.TABLE. As in Oracle's own SQL, a plain part names the
// upper-cased object and a part in double quotes is taken exactly.
func ParseOracleObject(written string) (OracleObject, error) {
	bad := func(why string) (OracleObject, error) {
		return OracleObject{}, fmt.Errorf("%q is not an Oracle table name: %s", written, why)
	}
	var parts []string
	rest := strings.TrimSpace(written)
	for {
		var part string
		if strings.HasPrefix(rest, `"`) {
			end := strings.IndexByte(rest[1:], '"')
			if end < 0 {
				return bad(`a " is not closed`)
			}
			part, rest = rest[1:1+end], strings.TrimSpace(rest[end+2:])
		} else {
			i := strings.IndexByte(rest, '.')
			if i < 0 {
				i = len(rest)
			}
			part, rest = strings.TrimSpace(rest[:i]), rest[i:]
			if strings.ContainsAny(part, "\" \t") {
				return bad("a part with a space or a quote must be in double quotes")
			}
			part = strings.ToUpper(part)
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
		rest = strings.TrimSpace(rest[1:])
		if rest == "" {
			return bad("a part is empty")
		}
	}
	switch len(parts) {
	case 1:
		return OracleObject{Name: parts[0]}, nil
	case 2:
		return OracleObject{Owner: parts[0], Name: parts[1]}, nil
	}
	return bad("it has more than two parts: write TABLE or SCHEMA.TABLE")
}

// Quoted is the object with every part in double quotes, for a statement.
func (o OracleObject) Quoted() string {
	if o.Owner == "" {
		return oracleQuote(o.Name)
	}
	return oracleQuote(o.Owner) + "." + oracleQuote(o.Name)
}

// The format every digit of an Oracle timestamp is printed in, with a signed
// year.
const oracleTimestampText = "'SYYYY-MM-DD HH24:MI:SS.FF9'"

// oracleReadExpression is how the generated SELECT reads a column: the
// quoted column as it is, or its read expression (the step 1 spec's section
// 6; the Go drivers spec #209, change 4).
func oracleReadExpression(c Column) string {
	q := oracleQuote(c.Name)
	switch c.Type {
	case "XMLTYPE":
		return "XMLSERIALIZE(CONTENT " + q + " AS CLOB NO INDENT)"
	case "ROWID", "UROWID":
		// A row id is not plain bytes on the wire. As text, a NULL is a NULL.
		return "ROWIDTOCHAR(" + q + ")"
	case "JSON":
		return "JSON_SERIALIZE(" + q + " RETURNING CLOB)"
	case OracleLocalTimestamp:
		// A query's, whose digits are not known: decoded, not read as text.
		return "SYS_EXTRACT_UTC(" + q + ")"
	}
	digits, local, ok := OracleTimestamp(c.Type)
	if !ok {
		return q
	}
	if local {
		q = "SYS_EXTRACT_UTC(" + q + ")"
	}
	if digits > 6 {
		q = "TO_CHAR(" + q + ", " + oracleTimestampText + ")"
	}
	return q
}

// OracleSelect is the SELECT scoot generates to read an Oracle table's
// extract: every column named, in order, in Oracle's own SQL, and beside
// each LOB its hidden column (OracleEmptyFlags). start, when set, is where
// the read starts.
func OracleSelect(object OracleObject, columns []Column, start *Start) string {
	return "SELECT " + oracleSelectList(columns) + " FROM " + object.Quoted() + oracleStart(start)
}

// OracleLocalTimestamp is the name go-ora reports for a TIMESTAMP WITH
// LOCAL TIME ZONE of a query's result, whatever its digits.
const OracleLocalTimestamp = "TIMESTAMP WITH LOCAL TIME ZONE"

// oracleWrapped says a query's result column of this type, as go-ora names
// it, is read through an expression of scoot's.
func oracleWrapped(typ string) bool {
	switch typ {
	case "CLOB", "NCLOB", "BLOB", "ROWID", "UROWID", "JSON", OracleLocalTimestamp:
		return true
	}
	return false
}

// OracleQuery is the statement sent to read a query's extract, given the
// result's columns, each Type the name go-ora reports. A query is sent as
// written unless its result has a LOB, a row id, a JSON column or a
// TIMESTAMP WITH LOCAL TIME ZONE: it is then the source of a SELECT of
// every one of its columns, in which those are read as a table's are (ADR
// 0016). The server sends a local time zone timestamp on the database's own
// clock, which a region's rules move about, so Oracle is asked for it at
// UTC. The line breaks keep a trailing -- comment of the query to itself.
func OracleQuery(sql string, columns []Column) string {
	if !slices.ContainsFunc(columns, func(c Column) bool { return oracleWrapped(c.Type) }) {
		return sql
	}
	return OracleQueryFrom(sql, columns, nil)
}

// OracleQueryFrom is the statement sent to read a query's extract past a
// watermark: the query is the source of the SELECT of OracleQuery whatever its
// result has, with the filter outside it. start is nil when every row is read.
func OracleQueryFrom(sql string, columns []Column, start *Start) string {
	plain := make([]Column, len(columns))
	for i, c := range columns {
		// Only those are read through an expression here: every other
		// column is the author's own to cast.
		plain[i] = Column{Name: c.Name}
		if oracleWrapped(c.Type) {
			plain[i].Type = c.Type
		}
	}
	return "SELECT " + oracleSelectList(plain) + " FROM (\n" + sql + "\n)" + oracleStart(start)
}

func oracleSelectList(columns []Column) string {
	flags := OracleEmptyFlags(columns)
	var items []string
	for i, c := range columns {
		item, name := oracleReadExpression(c), oracleQuote(c.Name)
		if item != name {
			item += " AS " + name
		}
		items = append(items, item)
		if flags[i] != "" {
			items = append(items, "NVL2("+name+", 0, 1) AS "+oracleQuote(flags[i]))
		}
	}
	return strings.Join(items, ", ")
}

// OracleEmptyFlags are the names of the hidden columns of a read, by
// column: one beside each CLOB, NCLOB and BLOB, in the result straight
// after it, and empty for any other column. An empty LOB arrives as a NULL
// does; the hidden column is 0 for a LOB that is not NULL and 1 for one
// that is, so scoot can tell them apart, and it is dropped. Its name is one
// no column has.
func OracleEmptyFlags(columns []Column) []string {
	names := Names(columns)
	flags := make([]string, len(columns))
	for i, c := range columns {
		switch c.Type {
		case "CLOB", "NCLOB", "BLOB":
			flags[i] = unusedName(names, fmt.Sprintf("SCOOT_EMPTY_%d", i+1))
		}
	}
	return flags
}

// OracleCompanion is the name of the companion column of a date column of
// an Oracle extract, which has these columns: the text of a date the target
// cannot hold, beside the date. Its name is one no column has.
func OracleCompanion(names []string, name string) string {
	return unusedName(names, name+"__PRINTED")
}

// unusedName lengthens a name until no column has it. DuckDB tells names
// apart by their letters alone, whatever their case.
func unusedName(names []string, name string) string {
	for slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, name) }) {
		name += "_"
	}
	return name
}

// oracleQuote puts a name in double quotes. Oracle allows no double quote
// inside a name, so there is nothing to escape.
func oracleQuote(name string) string { return `"` + name + `"` }
