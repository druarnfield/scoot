package source

import (
	"fmt"
	"regexp"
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
// quoted column as it is, or the read expression of the step 1 spec's
// section 6.
func oracleReadExpression(c Column) string {
	q := oracleQuote(c.Name)
	if c.Type == "XMLTYPE" {
		return "XMLSERIALIZE(CONTENT " + q + " AS CLOB NO INDENT)"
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
// extract: every column named, in order, in Oracle's own SQL.
func OracleSelect(object OracleObject, columns []Column) string {
	items := make([]string, len(columns))
	for i, c := range columns {
		items[i] = oracleReadExpression(c)
		if name := oracleQuote(c.Name); items[i] != name {
			items[i] += " AS " + name
		}
	}
	return "SELECT " + strings.Join(items, ", ") + " FROM " + object.Quoted()
}

// oracleQuote puts a name in double quotes. Oracle allows no double quote
// inside a name, so there is nothing to escape.
func oracleQuote(name string) string { return `"` + name + `"` }
