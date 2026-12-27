package conv

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// sqlType is a type from scoot's fixed list (internal/definition/writable.go,
// whose rules and spelling this copies), less uniqueidentifier, binary and
// varbinary, which are in none of ADR 0026's families.
type sqlType struct {
	name string
	// n is a length (0 for max), a precision, or fractional digits.
	n, scale int
}

func (t sqlType) String() string {
	switch t.name {
	case "char", "varchar", "nchar", "nvarchar":
		if t.n == 0 {
			return t.name + "(max)"
		}
		return fmt.Sprintf("%s(%d)", t.name, t.n)
	case "decimal", "numeric":
		return fmt.Sprintf("%s(%d,%d)", t.name, t.n, t.scale)
	case "datetime2", "time":
		return fmt.Sprintf("%s(%d)", t.name, t.n)
	}
	return t.name
}

var typeText = regexp.MustCompile(`^([a-z_][a-z0-9_]*)\s*(?:\(\s*([0-9]+|max)\s*(?:,\s*([0-9]+)\s*)?\))?$`)

func parseType(text string) (sqlType, error) {
	bad := func(why string) (sqlType, error) {
		return sqlType{}, fmt.Errorf("type: %q is not a type scoot can write: %s", text, why)
	}
	m := typeText.FindStringSubmatch(strings.ToLower(strings.TrimSpace(text)))
	if m == nil {
		return bad("it is not written as T-SQL writes a type")
	}
	t := sqlType{name: m[1]}
	args, max := 0, m[2] == "max"
	for i, s := range m[2:] {
		if s == "" || s == "max" {
			continue
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			return bad("the number in its brackets is too large")
		}
		args++
		if i == 0 {
			t.n = v
		} else {
			t.scale = v
		}
	}
	if max && m[3] != "" {
		return bad("max stands alone")
	}
	switch t.name {
	case "bit", "tinyint", "smallint", "int", "bigint", "money", "smallmoney", "real", "date", "datetime", "smalldatetime":
		if args > 0 || max {
			return bad("it takes nothing in brackets")
		}
	case "decimal", "numeric":
		if max {
			return bad("it takes a precision and a scale")
		}
		if args == 0 {
			t.n = 18
		}
		if t.n < 1 || t.n > 38 {
			return bad("the precision is 1 to 38")
		}
		if t.scale > t.n {
			return bad("the scale cannot exceed the precision")
		}
	case "float":
		if max || args > 1 || args == 1 && (t.n < 1 || t.n > 53) {
			return bad("the mantissa size is 1 to 53")
		}
		if args == 1 && t.n <= 24 {
			t.name = "real"
		}
		t.n = 0
	case "time":
		if args == 0 {
			t.n = 7
		}
		if max || args > 1 || t.n > 7 {
			return bad("the precision is 0 to 7")
		}
	case "datetime2":
		if max || args > 1 || t.n > 7 {
			return bad("the precision is 0 to 6")
		}
		if args == 0 || t.n == 7 {
			return bad("use datetime2(6)")
		}
	case "datetimeoffset":
		return bad("use datetime2(6)")
	case "char", "varchar", "nchar", "nvarchar":
		most := 8000
		if t.name[0] == 'n' {
			most = 4000
		}
		if max && !strings.Contains(t.name, "var") || args > 1 || !max && (args == 0 || t.n < 1 || t.n > most) {
			return bad(fmt.Sprintf("it needs a length of 1 to %d", most))
		}
	case "uniqueidentifier", "binary", "varbinary":
		return bad("ADR 0026 does not say what it takes from a data file")
	default:
		return bad("it is not on the list")
	}
	return t, nil
}
