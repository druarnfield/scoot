package xmla

// The values a rowset carries (spec #123, section 5): each column's kind
// comes from the type its schema declares, and each cell is parsed once, by
// that kind. A column that declares no type, an MDX measure, takes each cell's
// kind from the cell. A cell of a binary XML reply is not parsed: it is made
// of its stored bytes, into the same Value (binvalue.go).

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Kind says how a value is held.
type Kind int

const (
	// None is the kind of a column whose schema declares no type. No value
	// has it.
	None Kind = iota
	// Null: a missing element, or xsi:nil="true".
	Null
	// Int: xsd:long and every narrower integer type, as an int64.
	Int
	// Float: xsd:double and xsd:float, as a float64. An xsd:float is the
	// 4-byte real itself, widened. INF is Go's, a NaN is Go's one NaN
	// whatever bits the server held, and negative zero is 0 (ADR 0030).
	Float
	// Decimal: xsd:decimal as its printed text, checked to be a well-formed
	// decimal. Its scale is the caller's to decide.
	Decimal
	// String: xsd:string. An empty element is the empty string.
	String
	// Time: xsd:dateTime, the printed wall clock held as UTC.
	Time
	// Bool: xsd:boolean.
	Bool
	// Other: any other declared type, as its printed text.
	Other
)

func (k Kind) String() string {
	switch k {
	case None:
		return "none"
	case Null:
		return "null"
	case Int:
		return "int"
	case Float:
		return "float"
	case Decimal:
		return "decimal"
	case String:
		return "string"
	case Time:
		return "time"
	case Bool:
		return "bool"
	case Other:
		return "other"
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

// Column is one column of a rowset, as its schema block declares it.
type Column struct {
	// Name is the sql:field name as the server wrote it: readable, neither
	// shortened nor in the _xHHHH_ form the row elements use.
	Name string
	// Type is the kind the column's cells are read as, or None when the
	// schema declares no type.
	Type Kind
	// XSDType is the declared type as written, "xsd:long" say. Every
	// declared type is reported, whatever the caller makes of it.
	XSDType string
}

// Value is one cell. Kind says which of the other fields holds it.
type Value struct {
	Kind  Kind
	Int   int64
	Float float64
	// Str holds a String, and the printed text of a Decimal or an Other.
	Str  string
	Time time.Time
	Bool bool
	// Text is the cell's printed text, for a cell of an undeclared column
	// read from a text reply. It is empty for a cell of a declared one, for
	// a Null, and for every cell read from a binary XML reply, which does
	// not carry what the server would have printed (spec #581, section 7).
	Text string
}

// kindOf maps a declared type, as written, to the kind its cells are read
// as. SSAS writes the XML Schema types under the xsd prefix; a type under any
// other name, such as the schema block's own uuid, is Other.
func kindOf(xsdType string) Kind {
	switch xsdType {
	case "":
		return None
	case "xsd:long", "xsd:int", "xsd:short", "xsd:byte",
		"xsd:unsignedInt", "xsd:unsignedShort", "xsd:unsignedByte":
		return Int
	case "xsd:double", "xsd:float":
		return Float
	case "xsd:decimal":
		return Decimal
	case "xsd:string":
		return String
	case "xsd:dateTime":
		return Time
	case "xsd:boolean":
		return Bool
	}
	return Other
}

// cellKind is the kind a cell of an undeclared column is read as: its own
// xsi:type's, or String when it carries none, as SSAS writes a string.
func cellKind(xsiType []byte) Kind {
	if len(xsiType) == 0 {
		return String
	}
	return kindOf(string(xsiType))
}

// errZoned is a dateTime that carries a zone offset. No server has been seen
// to send one, so it is refused and not guessed at.
var errZoned = fmt.Errorf("an xsd:dateTime with a zone offset is not read")

// xsdFloat is the declared type of a 4-byte real. The name is the wire's:
// xsd:float is SQL-REAL and xsd:double is the 8-byte one.
const xsdFloat = "xsd:float"

// isReal reports whether a type, as a schema block or a cell's xsi:type
// writes it, is the 4-byte real.
func isReal[T string | []byte](xsdType T) bool { return string(xsdType) == xsdFloat }

// parseValue reads a cell's text, already unescaped, as the kind. A Float is
// read as a 4-byte real when real is set, and as a double otherwise. The
// error never holds the text: a cell's value stays out of error messages.
func parseValue(kind Kind, real bool, text string) (Value, error) {
	switch kind {
	case String, Other:
		if !utf8.ValidString(text) {
			return Value{}, fmt.Errorf("the value is not UTF-8")
		}
		return Value{Kind: kind, Str: text}, nil
	}

	// Every other type collapses white space around its value (XML Schema
	// part 2, 4.3.6).
	s := strings.TrimSpace(text)
	switch kind {
	case Int:
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return Value{}, fmt.Errorf("the value is not an integer that fits 64 bits")
		}
		return Value{Kind: Int, Int: n}, nil
	case Float:
		bits, what := 64, "a double"
		if real {
			bits, what = 32, "a 4-byte real"
		}
		f, ok := parseFloat(s, bits)
		if !ok {
			return Value{}, fmt.Errorf("the value is not %s", what)
		}
		return Value{Kind: Float, Float: f}, nil
	case Decimal:
		if !wellFormedDecimal(s) {
			return Value{}, fmt.Errorf("the value is not a well-formed decimal")
		}
		return Value{Kind: Decimal, Str: s}, nil
	case Time:
		t, err := parseDateTime(s)
		if err != nil {
			return Value{}, err
		}
		return Value{Kind: Time, Time: t}, nil
	case Bool:
		switch s {
		case "true", "1":
			return Value{Kind: Bool, Bool: true}, nil
		case "false", "0":
			return Value{Kind: Bool}, nil
		}
		return Value{}, fmt.Errorf("the value is not a boolean")
	}
	return Value{}, fmt.Errorf("no reading for kind %v", kind)
}

// parseFloat reads the lexical form of xsd:double and xsd:float: INF, -INF
// and NaN, or a decimal with an optional exponent. SSAS prints 0.1 as
// "1.E-1". With 32 bits the value is the 4-byte real nearest the text,
// widened, and a number past a real's range is not one: the nine digits SSAS
// prints name one real, and read as a double they are another value.
//
// Negative zero, and a negative number too small to be held, are 0: the
// sign of a zero is not handed on.
func parseFloat(s string, bits int) (float64, bool) {
	switch s {
	case "INF":
		return math.Inf(1), true
	case "-INF":
		return math.Inf(-1), true
	case "NaN":
		return math.NaN(), true
	}
	// strconv also reads hexadecimal floats and the words inf and nan in
	// any case, none of which the two types allow.
	if strings.ContainsAny(s, "xXpPiInN_") {
		return 0, false
	}
	if rulingsOff {
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	}
	f, err := strconv.ParseFloat(s, bits)
	if f == 0 {
		return 0, err == nil
	}
	return f, err == nil
}

// wellFormedDecimal reports whether s is the lexical form of xsd:decimal: an
// optional sign, then digits with at most one point among them.
func wellFormedDecimal(s string) bool {
	if s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	whole, fraction, _ := strings.Cut(s, ".")
	return len(whole)+len(fraction) > 0 && allDigits(whole) && allDigits(fraction)
}

func allDigits(s string) bool {
	return strings.TrimLeft(s, "0123456789") == ""
}

// parseDateTime reads an xsd:dateTime with no zone: the printed wall clock,
// with fractional seconds of any length, held as UTC.
func parseDateTime(s string) (time.Time, error) {
	if n := len(s); n > 0 && s[n-1] == 'Z' ||
		n > 6 && (s[n-6] == '+' || s[n-6] == '-') && s[n-3] == ':' && strings.IndexByte(s, 'T') < n-6 {
		return time.Time{}, errZoned
	}
	// A layout with no fractional seconds still reads them.
	t, err := time.Parse("2006-01-02T15:04:05", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("the value is not an xsd:dateTime")
	}
	return t, nil
}
