package definition

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// WritableType is a SQL Server type from the fixed list of types scoot can
// write: the types a column override may declare. It is held in SQL Server's
// own spelling of the type (see canonical), whatever the file wrote.
type WritableType struct {
	// Name is the type's name in lower case, as T-SQL writes it.
	Name string
	// Args are the numbers in the brackets: a length, a precision and scale,
	// or a fractional-second precision. Empty when the type is written bare.
	Args []int
	// Max is true for varchar(max), nvarchar(max) and varbinary(max).
	Max bool
}

// String is the type as the DDL writes it: lower case, no spaces.
func (t WritableType) String() string {
	switch {
	case t.Max:
		return t.Name + "(max)"
	case len(t.Args) == 0:
		return t.Name
	}
	parts := make([]string, len(t.Args))
	for i, a := range t.Args {
		parts[i] = strconv.Itoa(a)
	}
	return t.Name + "(" + strings.Join(parts, ",") + ")"
}

// writable is the fixed list. Each rule checks the arguments of one type name
// and returns what is wrong with them, or "".
var writable = map[string]func(args []int, max bool) string{
	"bit":              bare,
	"tinyint":          bare,
	"smallint":         bare,
	"int":              bare,
	"bigint":           bare,
	"money":            bare,
	"smallmoney":       bare,
	"real":             bare,
	"date":             bare,
	"datetime":         bare,
	"smalldatetime":    bare,
	"uniqueidentifier": bare,
	"decimal":          precisionAndScale,
	"numeric":          precisionAndScale,
	"float":            optional("a mantissa size", 1, 53),
	"time":             optional("a precision", 0, 7),
	"datetime2":        datetime2,
	"char":             length(8000, false),
	"varchar":          length(8000, true),
	"binary":           length(8000, false),
	"varbinary":        length(8000, true),
	"nchar":            length(4000, false),
	"nvarchar":         length(4000, true),
}

const useDatetime2Of6 = "use datetime2(6)"

var (
	typeText    = regexp.MustCompile(`^([a-z_][a-z0-9_]*)\s*(?:\(\s*([a-z0-9]+)\s*((?:,\s*[0-9]+\s*)*)\))?$`)
	collateWord = regexp.MustCompile(`\bcollate\b`)
)

// ParseWritableType reads a column override's type, written as in T-SQL. The
// error says why a type is not one scoot can write.
func ParseWritableType(text string) (WritableType, error) {
	s := strings.ToLower(strings.TrimSpace(text))
	if collateWord.MatchString(s) {
		return WritableType{}, fmt.Errorf("%q states a collation, which a column override cannot do", text)
	}
	m := typeText.FindStringSubmatch(s)
	if m == nil {
		return WritableType{}, fmt.Errorf("%q is not a type scoot can write", text)
	}
	t := WritableType{Name: m[1]}
	if t.Name == "datetimeoffset" {
		return WritableType{}, fmt.Errorf("%q is not a type scoot can write; %s", text, useDatetime2Of6)
	}
	rule, ok := writable[t.Name]
	if !ok {
		return WritableType{}, fmt.Errorf("%q is not a type scoot can write", text)
	}
	if m[2] == "max" {
		t.Max = true
	} else if m[2] != "" {
		for _, a := range append([]string{m[2]}, strings.Split(m[3], ",")[1:]...) {
			n, err := strconv.Atoi(strings.TrimSpace(a))
			if err != nil {
				return WritableType{}, fmt.Errorf("%q is not a type scoot can write", text)
			}
			t.Args = append(t.Args, n)
		}
	}
	if m[3] != "" && t.Max {
		return WritableType{}, fmt.Errorf("%q is not a type scoot can write", text)
	}
	if fault := rule(t.Args, t.Max); fault != "" {
		return WritableType{}, fmt.Errorf("%q is not a type scoot can write: %s", text, fault)
	}
	return t.canonical(), nil
}

// canonical is the type as SQL Server's metadata spells the column it
// makes, which is not always how T-SQL lets it be written: a bare decimal is
// decimal(18,0), a float of 24 mantissa bits or fewer is real and any other
// float is float, a bare time is time(7). A definition holds this spelling
// so that a declared type compares equal to the live column it made.
func (t WritableType) canonical() WritableType {
	switch t.Name {
	case "decimal", "numeric":
		switch len(t.Args) {
		case 0:
			t.Args = []int{18, 0}
		case 1:
			t.Args = []int{t.Args[0], 0}
		}
	case "float":
		if len(t.Args) == 1 && t.Args[0] <= 24 {
			t.Name = "real"
		}
		t.Args = nil
	case "time":
		if len(t.Args) == 0 {
			t.Args = []int{7}
		}
	}
	return t
}

func bare(args []int, max bool) string {
	if len(args) > 0 || max {
		return "it takes nothing in brackets"
	}
	return ""
}

func precisionAndScale(args []int, max bool) string {
	switch {
	case max || len(args) > 2:
		return "it takes a precision and a scale"
	case len(args) >= 1 && (args[0] < 1 || args[0] > 38):
		return "the precision is 1 to 38"
	case len(args) == 2 && args[1] > args[0]:
		return "the scale cannot exceed the precision"
	}
	return ""
}

func optional(what string, low, high int) func([]int, bool) string {
	return func(args []int, max bool) string {
		switch {
		case max || len(args) > 1:
			return "it takes only " + what
		case len(args) == 1 && (args[0] < low || args[0] > high):
			return fmt.Sprintf("%s is %d to %d", strings.TrimPrefix(strings.TrimPrefix(what, "a "), "an "), low, high)
		}
		return ""
	}
}

func datetime2(args []int, max bool) string {
	switch {
	case max || len(args) > 1:
		return "it takes only a precision"
	case len(args) == 0 || args[0] == 7:
		return useDatetime2Of6
	case args[0] > 7:
		return "the precision is 0 to 6"
	}
	return ""
}

func length(most int, allowMax bool) func([]int, bool) string {
	return func(args []int, max bool) string {
		switch {
		case max && allowMax:
			return ""
		case max:
			return fmt.Sprintf("the length is 1 to %d", most)
		case len(args) == 0:
			return "it needs a length"
		case len(args) > 1:
			return "it takes only a length"
		case args[0] < 1 || args[0] > most:
			if allowMax {
				return fmt.Sprintf("the length is 1 to %d, or max", most)
			}
			return fmt.Sprintf("the length is 1 to %d", most)
		}
		return ""
	}
}

// PrecisionScale are the precision and scale of an exact number with decimal
// places: decimal and numeric with T-SQL's defaults (a bare decimal is
// (18,0), and a scale not given is 0), money (19,4) and smallmoney (10,4).
// ok is false for every other type.
func (t WritableType) PrecisionScale() (precision, scale int, ok bool) {
	switch t.Name {
	case "money":
		return 19, 4, true
	case "smallmoney":
		return 10, 4, true
	case "decimal", "numeric":
		precision, scale = 18, 0
		if len(t.Args) > 0 {
			precision = t.Args[0]
		}
		if len(t.Args) > 1 {
			scale = t.Args[1]
		}
		return precision, scale, true
	}
	return 0, 0, false
}

// DuckDB is the DuckDB type an extract column is converted to for this
// type: the one a column of the type is staged as when it is read, so a
// converted column is written as a carried one is. A narrower numeric
// precision or scale rounds in the conversion; fractional seconds past the
// declared precision round when the value is written.
func (t WritableType) DuckDB() string {
	switch t.Name {
	case "bit":
		return "BOOLEAN"
	case "tinyint":
		return "UTINYINT"
	case "smallint":
		return "SMALLINT"
	case "int":
		return "INTEGER"
	case "bigint":
		return "BIGINT"
	case "money", "smallmoney", "decimal", "numeric":
		precision, scale, _ := t.PrecisionScale()
		return fmt.Sprintf("DECIMAL(%d,%d)", precision, scale)
	case "real":
		return "FLOAT"
	case "float":
		// A mantissa of 24 bits or fewer is stored as real.
		if len(t.Args) == 1 && t.Args[0] <= 24 {
			return "FLOAT"
		}
		return "DOUBLE"
	case "date":
		return "DATE"
	case "datetime", "smalldatetime", "datetime2":
		return "TIMESTAMP"
	case "time":
		return "TIME"
	case "uniqueidentifier":
		return "UUID"
	case "binary", "varbinary":
		return "BLOB"
	}
	return "VARCHAR"
}
