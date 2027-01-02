package binxml

// The form of a case's expected result as JSON, which
// ../testdata/documents/README.md describes: a tree, or a refusal.
// parseExpected reads a file in the form and refuses one that is not in it;
// encodeTree writes a tree in the form, one way, so that two trees are the
// same tree when they are written the same.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// expected is what a case expects: a tree, or a refusal and its reason.
type expected struct {
	tree    *Document
	refusal bool
	reason  string
}

var (
	integerForm = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)
	floatForm   = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
	bytesForm   = regexp.MustCompile(`^([0-9A-F]{2})*$`)
	// maxDecimal is the largest integer of 16 bytes.
	maxDecimal = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
)

var typesByName = func() map[string]Type {
	byName := map[string]Type{}
	for _, t := range Types() {
		byName[t.String()] = t
	}
	return byName
}()

func parseExpected(data []byte) (expected, error) {
	if err := pairedSurrogates(data); err != nil {
		return expected{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return expected{}, fmt.Errorf("the file is not JSON: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return expected{}, fmt.Errorf("the file goes on after the tree")
	}
	top, ok := v.(map[string]any)
	if !ok {
		return expected{}, fmt.Errorf("the file is not a JSON object")
	}
	if reason, ok := top["refused"]; ok {
		if len(top) != 1 {
			return expected{}, fmt.Errorf(`a refusal has the one key "refused", and this has %s`, keysOf(top))
		}
		s, ok := reason.(string)
		if !ok || s == "" {
			return expected{}, fmt.Errorf(`"refused" is a string that says why the document is refused`)
		}
		return expected{refusal: true, reason: s}, nil
	}
	tree, err := parseDocument(top)
	if err != nil {
		return expected{}, err
	}
	return expected{tree: tree}, nil
}

// pairedSurrogates refuses a \u escape of a surrogate that has no pair:
// Go's decoder would read it as U+FFFD, and the file would then name a
// string that it does not hold.
func pairedSurrogates(data []byte) error {
	escape := func(i int) (rune, bool) {
		if i+6 > len(data) || data[i] != '\\' || data[i+1] != 'u' {
			return 0, false
		}
		n, err := strconv.ParseUint(string(data[i+2:i+6]), 16, 16)
		return rune(n), err == nil
	}
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		r, ok := escape(i)
		if !ok {
			i++ // another escape, of two bytes
			continue
		}
		switch {
		case r >= 0xD800 && r < 0xDC00:
			if low, ok := escape(i + 6); !ok || low < 0xDC00 || low > 0xDFFF {
				return fmt.Errorf("byte %d of the file: a surrogate with no pair, which no string of the tree holds", i)
			}
			i += 11
		case r >= 0xDC00 && r < 0xE000:
			return fmt.Errorf("byte %d of the file: a surrogate with no pair, which no string of the tree holds", i)
		default:
			i += 5
		}
	}
	return nil
}

func keysOf(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, strconv.Quote(k))
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}

// object holds v to a JSON object with exactly these keys.
func object(v any, what string, keys ...string) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not a JSON object", what)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return nil, fmt.Errorf("%s has no %q: its keys are %s, each of them always there", what, k, strings.Join(quoted(keys), ", "))
		}
	}
	for k := range m {
		if !slices.Contains(keys, k) {
			return nil, fmt.Errorf("%s has the key %q, and its keys are %s", what, k, strings.Join(quoted(keys), ", "))
		}
	}
	return m, nil
}

func quoted(keys []string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = strconv.Quote(k)
	}
	return out
}

func text(v any, what string) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s is not a JSON string", what)
	}
	return s, nil
}

func list(v any, what string) ([]any, error) {
	l, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s is not a JSON array", what)
	}
	return l, nil
}

// number reads an integer written as a JSON number, and wide reads one
// written as a JSON string: both within lo and hi.
func number(v any, what string, lo, hi int64) (int64, error) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s is not a number: it is written as a JSON number", what)
	}
	return integer(string(n), what, big.NewInt(lo), big.NewInt(hi))
}

func wide(v any, what string, lo, hi *big.Int) (*big.Int, error) {
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("%s is not a string: it is written as a string of decimal digits, since a JSON number may not carry it exactly", what)
	}
	if !integerForm.MatchString(s) {
		return nil, fmt.Errorf("%s is %q, which is not an integer in decimal digits with no sign but a minus and no leading zero", what, s)
	}
	n, _ := new(big.Int).SetString(s, 10)
	if n.Cmp(lo) < 0 || n.Cmp(hi) > 0 {
		return nil, fmt.Errorf("%s is %s, outside %s to %s", what, s, lo, hi)
	}
	return n, nil
}

func integer(s, what string, lo, hi *big.Int) (int64, error) {
	if !integerForm.MatchString(s) {
		return 0, fmt.Errorf("%s is %s, which is not an integer in decimal digits with no fraction, no exponent, no leading zero and no sign but a minus", what, s)
	}
	n, _ := new(big.Int).SetString(s, 10)
	if n.Cmp(lo) < 0 || n.Cmp(hi) > 0 {
		return 0, fmt.Errorf("%s is %s, outside %s to %s", what, s, lo, hi)
	}
	return n.Int64(), nil
}

func float(v any, what string, bits int) (float64, error) {
	s, ok := v.(string)
	if !ok {
		return 0, fmt.Errorf("%s is not a string: a floating point number is written as a string, since a JSON number may not carry it exactly", what)
	}
	switch s {
	case "NaN":
		return math.NaN(), nil
	case "Infinity":
		return math.Inf(1), nil
	case "-Infinity":
		return math.Inf(-1), nil
	}
	if !floatForm.MatchString(s) {
		return 0, fmt.Errorf("%s is %q, which is not a decimal number, NaN, Infinity or -Infinity", what, s)
	}
	f, err := strconv.ParseFloat(s, bits)
	if err != nil {
		return 0, fmt.Errorf("%s is %q, which is past the type's largest number: an infinity is written Infinity or -Infinity", what, s)
	}
	return f, nil
}

func blob(v any, what string) ([]byte, error) {
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("%s is not a string: bytes are written as a string of hexadecimal digits", what)
	}
	if !bytesForm.MatchString(s) {
		return nil, fmt.Errorf("%s is %q, which is not two hexadecimal digits a byte, in upper case", what, s)
	}
	b, _ := hex.DecodeString(s)
	return b, nil
}

func parseDocument(top map[string]any) (*Document, error) {
	top, err := object(top, "the tree", "version", "xmldecl", "content")
	if err != nil {
		return nil, err
	}
	version, err := number(top["version"], `"version"`, 1, 2)
	if err != nil {
		return nil, err
	}
	d := &Document{Version: int(version)}
	if top["xmldecl"] != nil {
		m, err := object(top["xmldecl"], `"xmldecl"`, "version", "encoding", "standalone")
		if err != nil {
			return nil, err
		}
		decl := &XMLDecl{}
		if decl.Version, err = text(m["version"], `the declaration's "version"`); err != nil {
			return nil, err
		}
		if m["encoding"] != nil {
			encoding, err := text(m["encoding"], `the declaration's "encoding"`)
			if err != nil {
				return nil, err
			}
			decl.Encoding = &encoding
		}
		switch m["standalone"] {
		case "unspecified":
			decl.Standalone = StandaloneUnspecified
		case "yes":
			decl.Standalone = StandaloneYes
		case "no":
			decl.Standalone = StandaloneNo
		default:
			return nil, fmt.Errorf(`the declaration's "standalone" is %v, and it is "unspecified", "yes" or "no"`, m["standalone"])
		}
		d.XMLDecl = decl
	}
	if d.Content, err = parseContent(top["content"], "the tree's content"); err != nil {
		return nil, err
	}
	return d, nil
}

func parseContent(v any, what string) ([]Node, error) {
	items, err := list(v, what)
	if err != nil {
		return nil, err
	}
	nodes := make([]Node, 0, len(items))
	for i, item := range items {
		node, err := parseNode(item, fmt.Sprintf("item %d of %s", i, what))
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func parseNode(v any, what string) (Node, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not a JSON object", what)
	}
	switch {
	case m["element"] != nil:
		return parseElement(v, what)
	case m["type"] != nil:
		return parseValue(v, what)
	case m["cdata"] != nil:
		if _, err := object(v, what, "cdata"); err != nil {
			return nil, err
		}
		s, err := text(m["cdata"], what+`'s "cdata"`)
		return CData{s}, err
	case m["comment"] != nil:
		if _, err := object(v, what, "comment"); err != nil {
			return nil, err
		}
		s, err := text(m["comment"], what+`'s "comment"`)
		return Comment{s}, err
	case m["pi"] != nil:
		if _, err := object(v, what, "pi", "data"); err != nil {
			return nil, err
		}
		target, err := text(m["pi"], what+`'s "pi"`)
		if err != nil {
			return nil, err
		}
		data, err := text(m["data"], what+`'s "data"`)
		return PI{target, data}, err
	}
	return nil, fmt.Errorf(`%s is no node: a node has the key "element", "type", "cdata", "comment" or "pi", and this has %s`, what, keysOf(m))
}

func parseQName(v any, what string) (QName, error) {
	m, err := object(v, what, "uri", "prefix", "local")
	if err != nil {
		return QName{}, err
	}
	var q QName
	if q.URI, err = text(m["uri"], what+`'s "uri"`); err != nil {
		return q, err
	}
	if q.Prefix, err = text(m["prefix"], what+`'s "prefix"`); err != nil {
		return q, err
	}
	q.Local, err = text(m["local"], what+`'s "local"`)
	return q, err
}

func parseElement(v any, what string) (*Element, error) {
	m, err := object(v, what, "element", "attributes", "content")
	if err != nil {
		return nil, err
	}
	e := &Element{}
	if e.Name, err = parseQName(m["element"], what+`'s "element"`); err != nil {
		return nil, err
	}
	what = fmt.Sprintf("%s (the element %s)", what, e.Name.Local)
	attributes, err := list(m["attributes"], what+`'s "attributes"`)
	if err != nil {
		return nil, err
	}
	e.Attributes = make([]Attribute, 0, len(attributes))
	for i, item := range attributes {
		of := fmt.Sprintf("attribute %d of %s", i, what)
		am, err := object(item, of, "name", "values")
		if err != nil {
			return nil, err
		}
		var a Attribute
		if a.Name, err = parseQName(am["name"], of+`'s "name"`); err != nil {
			return nil, err
		}
		values, err := list(am["values"], of+`'s "values"`)
		if err != nil {
			return nil, err
		}
		a.Values = make([]Value, 0, len(values))
		for j, item := range values {
			value, err := parseValue(item, fmt.Sprintf("value %d of %s", j, of))
			if err != nil {
				return nil, err
			}
			a.Values = append(a.Values, value)
		}
		e.Attributes = append(e.Attributes, a)
	}
	if e.Content, err = parseContent(m["content"], "the content of "+what); err != nil {
		return nil, err
	}
	return e, nil
}

func parseValue(v any, what string) (Value, error) {
	m, err := object(v, what, "type", "value")
	if err != nil {
		return Value{}, err
	}
	name, err := text(m["type"], what+`'s "type"`)
	if err != nil {
		return Value{}, err
	}
	typ, ok := typesByName[name]
	if !ok {
		return Value{}, fmt.Errorf("%s: %s is no atomic type of [MS-BINXML]", what, name)
	}
	what = fmt.Sprintf("%s, a value of %s", what, name)
	val, err := parseValueOf(typ, m["value"], what)
	return Value{typ, val}, err
}

func big64(n int64) *big.Int { return big.NewInt(n) }

// A reader reads the spelling of one type's value. what names the value,
// for an error.
type reader func(v any, what string) (any, error)

// narrow reads an integer written as a JSON number, into the Go type of
// its atomic type.
func narrow[T int8 | int16 | int32 | uint8 | uint16 | uint32](lo, hi int64) reader {
	return func(v any, what string) (any, error) {
		n, err := number(v, what, lo, hi)
		return T(n), err
	}
}

func readInt64(v any, what string) (any, error) {
	n, err := wide(v, what, big64(math.MinInt64), big64(math.MaxInt64))
	if err != nil {
		return nil, err
	}
	return n.Int64(), nil
}

func readUint64(v any, what string) (any, error) {
	n, err := wide(v, what, big64(0), new(big.Int).SetUint64(math.MaxUint64))
	if err != nil {
		return nil, err
	}
	return n.Uint64(), nil
}

func readBool(v any, what string) (any, error) {
	b, ok := v.(bool)
	if !ok {
		return nil, fmt.Errorf("%s is not true or false", what)
	}
	return b, nil
}

func readReal(v any, what string) (any, error) {
	f, err := float(v, what, 32)
	return float32(f), err
}

func readFloat(v any, what string) (any, error) { return float(v, what, 64) }

func readDecimal(v any, what string) (any, error) {
	m, err := object(v, what, "precision", "scale", "negative", "value")
	if err != nil {
		return nil, err
	}
	precision, err := number(m["precision"], what+`'s "precision"`, 0, math.MaxUint8)
	if err != nil {
		return nil, err
	}
	scale, err := number(m["scale"], what+`'s "scale"`, 0, math.MaxUint8)
	if err != nil {
		return nil, err
	}
	negative, ok := m["negative"].(bool)
	if !ok {
		return nil, fmt.Errorf(`%s's "negative" is not true or false`, what)
	}
	value, err := wide(m["value"], what+`'s "value", an integer of at most 16 bytes`, big64(0), maxDecimal)
	if err != nil {
		return nil, err
	}
	return Decimal{uint8(precision), uint8(scale), negative, value}, nil
}

func readText(v any, what string) (any, error) { return text(v, what) }

func readCodePageText(v any, what string) (any, error) {
	m, err := object(v, what, "codepage", "bytes")
	if err != nil {
		return nil, err
	}
	codepage, err := number(m["codepage"], what+`'s "codepage"`, 0, math.MaxUint32)
	if err != nil {
		return nil, err
	}
	b, err := blob(m["bytes"], what+`'s "bytes"`)
	return CodePageText{uint32(codepage), b}, err
}

func readBytes(v any, what string) (any, error) { return blob(v, what) }

func readUUID(v any, what string) (any, error) {
	b, err := blob(v, what)
	if err != nil {
		return nil, err
	}
	if len(b) != 16 {
		return nil, fmt.Errorf("%s is %d bytes, and a UUID is 16 bytes", what, len(b))
	}
	return [16]byte(b), nil
}

func readDateTime(v any, what string) (any, error) {
	m, err := object(v, what, "dayticks", "timeticks")
	if err != nil {
		return nil, err
	}
	days, err := number(m["dayticks"], what+`'s "dayticks"`, math.MinInt32, math.MaxInt32)
	if err != nil {
		return nil, err
	}
	ticks, err := number(m["timeticks"], what+`'s "timeticks"`, 0, math.MaxUint32)
	return DateTime{int32(days), uint32(ticks)}, err
}

func readSmallDateTime(v any, what string) (any, error) {
	m, err := object(v, what, "dayticks", "timeticks")
	if err != nil {
		return nil, err
	}
	days, err := number(m["dayticks"], what+`'s "dayticks"`, 0, math.MaxUint16)
	if err != nil {
		return nil, err
	}
	ticks, err := number(m["timeticks"], what+`'s "timeticks"`, 0, math.MaxUint16)
	return SmallDateTime{uint16(days), uint16(ticks)}, err
}

func readXSDDate(v any, what string) (any, error) {
	n, err := ints(v, what, "year", "month", "day", "timezoneadj")
	if err != nil {
		return nil, err
	}
	return XSDDate{n[0], n[1], n[2], n[3]}, nil
}

func readXSDDateTime(v any, what string) (any, error) {
	n, err := ints(v, what, "year", "month", "day", "hour", "minutes", "seconds", "milliseconds")
	if err != nil {
		return nil, err
	}
	return XSDDateTime{n[0], n[1], n[2], n[3], n[4], n[5], n[6]}, nil
}

func readXSDTime(v any, what string) (any, error) {
	n, err := ints(v, what, "hour", "minutes", "seconds", "milliseconds")
	if err != nil {
		return nil, err
	}
	return XSDTime{n[0], n[1], n[2], n[3]}, nil
}

func readDateTime2(v any, what string) (any, error) {
	m, err := object(v, what, "precision", "time", "date")
	if err != nil {
		return nil, err
	}
	o, err := offsetParts(m, what)
	return DateTime2{o.Precision, o.Time, o.Date}, err
}

// offset reads a version 2 date with a time zone, which has these keys.
func offset(keys ...string) reader {
	return func(v any, what string) (any, error) {
		m, err := object(v, what, keys...)
		if err != nil {
			return nil, err
		}
		return offsetParts(m, what)
	}
}

func readQName(v any, what string) (any, error) { return parseQName(v, what) }

// valueReaders has the reader of every atomic type.
var valueReaders = func() map[Type]reader {
	readers := map[Type]reader{}
	set := func(read reader, types ...Type) {
		for _, t := range types {
			readers[t] = read
		}
	}
	set(narrow[int8](math.MinInt8, math.MaxInt8), SQLTinyInt)
	set(narrow[int16](math.MinInt16, math.MaxInt16), SQLSmallInt)
	set(narrow[int32](math.MinInt32, math.MaxInt32), SQLInt, SQLSmallMoney)
	set(readInt64, SQLBigInt, SQLMoney)
	set(narrow[uint8](0, math.MaxUint8), XSDByte, SQLBit)
	set(narrow[uint16](0, math.MaxUint16), XSDUnsignedShort)
	set(narrow[uint32](0, math.MaxUint32), XSDUnsignedInt)
	set(narrow[uint32](0, 1<<24-1), XSDDate2)
	set(readUint64, XSDUnsignedLong)
	set(readBool, XSDBoolean)
	set(readReal, SQLReal)
	set(readFloat, SQLFloat)
	set(readDecimal, SQLDecimal, SQLNumeric, XSDDecimal)
	set(readText, SQLNVarChar, SQLNChar, SQLNText)
	set(readCodePageText, SQLChar, SQLVarChar, SQLText)
	set(readBytes, SQLVarBinary, SQLBinary, SQLImage, SQLUDT, XSDBinHex, XSDBase64)
	set(readUUID, SQLUUID)
	set(readDateTime, SQLDateTime)
	set(readSmallDateTime, SQLSmallDateTime)
	set(readXSDDate, XSDDateType)
	set(readXSDDateTime, XSDDateTimeType)
	set(readXSDTime, XSDTimeType)
	set(readDateTime2, XSDDateTime2, XSDTime2)
	set(offset("precision", "time", "date", "timezone"), XSDDateTimeOffset)
	set(offset("date", "timezone"), XSDDateOffset)
	set(offset("precision", "time", "timezone"), XSDTimeOffset)
	set(readQName, XSDQName)
	return readers
}()

func parseValueOf(typ Type, v any, what string) (any, error) {
	read, ok := valueReaders[typ]
	if !ok {
		return nil, fmt.Errorf("%s: the form has no spelling for %s", what, typ)
	}
	return read(v, what)
}

// ints reads an object of integers, each of which fits 32 bits: the parts
// of a date of 2.3.11 to 2.3.13.
func ints(v any, what string, keys ...string) ([]int, error) {
	m, err := object(v, what, keys...)
	if err != nil {
		return nil, err
	}
	out := make([]int, len(keys))
	for i, k := range keys {
		n, err := number(m[k], fmt.Sprintf("%s's %q", what, k), math.MinInt32, math.MaxInt32)
		if err != nil {
			return nil, err
		}
		out[i] = int(n)
	}
	return out, nil
}

// offsetParts reads the parts of a version 2 date that m holds.
func offsetParts(m map[string]any, what string) (DateTimeOffset, error) {
	var o DateTimeOffset
	if v, ok := m["precision"]; ok {
		n, err := number(v, what+`'s "precision"`, 0, math.MaxUint8)
		if err != nil {
			return o, err
		}
		o.Precision = uint8(n)
	}
	if v, ok := m["time"]; ok {
		// The SqlTime's integer is at most five bytes.
		n, err := wide(v, what+`'s "time"`, big64(0), big64(1<<40-1))
		if err != nil {
			return o, err
		}
		o.Time = n.Uint64()
	}
	if v, ok := m["date"]; ok {
		n, err := number(v, what+`'s "date"`, 0, 1<<24-1)
		if err != nil {
			return o, err
		}
		o.Date = uint32(n)
	}
	if v, ok := m["timezone"]; ok {
		n, err := number(v, what+`'s "timezone"`, math.MinInt16, math.MaxInt16)
		if err != nil {
			return o, err
		}
		o.TimeZone = int16(n)
	}
	return o, nil
}

// encodeTree writes a tree in the form, a node to a line. It writes one
// value one way, and any NaN as NaN.
func encodeTree(d *Document) (string, error) {
	if d == nil {
		return "", fmt.Errorf("there is no tree")
	}
	if d.Version != 1 && d.Version != 2 {
		return "", fmt.Errorf("the tree's Version is %d, and a document's is 1 or 2", d.Version)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "{\n \"version\": %d,\n \"xmldecl\": ", d.Version)
	if d.XMLDecl == nil {
		b.WriteString("null")
	} else {
		standalone, ok := map[Standalone]string{StandaloneUnspecified: "unspecified", StandaloneYes: "yes", StandaloneNo: "no"}[d.XMLDecl.Standalone]
		if !ok {
			return "", fmt.Errorf("the declaration's Standalone is %d", d.XMLDecl.Standalone)
		}
		encoding := "null"
		if d.XMLDecl.Encoding != nil {
			encoding = quote(*d.XMLDecl.Encoding)
		}
		fmt.Fprintf(&b, `{"version": %s, "encoding": %s, "standalone": %q}`, quote(d.XMLDecl.Version), encoding, standalone)
	}
	b.WriteString(",\n \"content\": ")
	if err := encodeContent(&b, d.Content, " "); err != nil {
		return "", err
	}
	b.WriteString("\n}\n")
	if !utf8.ValidString(b.String()) {
		return "", fmt.Errorf("the tree holds text that is not UTF-8")
	}
	return b.String(), nil
}

// quote writes a string as JSON, with no character changed for HTML's sake.
func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func encodeQName(q QName) string {
	return fmt.Sprintf(`{"uri": %s, "prefix": %s, "local": %s}`, quote(q.URI), quote(q.Prefix), quote(q.Local))
}

func encodeContent(b *strings.Builder, nodes []Node, indent string) error {
	if len(nodes) == 0 {
		b.WriteString("[]")
		return nil
	}
	b.WriteString("[")
	for i, node := range nodes {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n" + indent + " ")
		switch n := node.(type) {
		case *Element:
			if n == nil {
				return fmt.Errorf("the tree holds an *Element that is nil")
			}
			fmt.Fprintf(b, `{"element": %s, "attributes": `, encodeQName(n.Name))
			if len(n.Attributes) == 0 {
				b.WriteString("[]")
			} else {
				b.WriteString("[")
				for j, a := range n.Attributes {
					if j > 0 {
						b.WriteString(",")
					}
					fmt.Fprintf(b, "\n%s   {\"name\": %s, \"values\": [", indent, encodeQName(a.Name))
					for k, v := range a.Values {
						if k > 0 {
							b.WriteString(", ")
						}
						s, err := encodeValue(v)
						if err != nil {
							return fmt.Errorf("the attribute %s of the element %s: %v", a.Name.Local, n.Name.Local, err)
						}
						b.WriteString(s)
					}
					b.WriteString("]}")
				}
				b.WriteString("\n" + indent + "  ]")
			}
			b.WriteString(`, "content": `)
			if err := encodeContent(b, n.Content, indent+"  "); err != nil {
				return err
			}
			b.WriteString("}")
		case Value:
			s, err := encodeValue(n)
			if err != nil {
				return err
			}
			b.WriteString(s)
		case CData:
			fmt.Fprintf(b, `{"cdata": %s}`, quote(n.Text))
		case Comment:
			fmt.Fprintf(b, `{"comment": %s}`, quote(n.Text))
		case PI:
			fmt.Fprintf(b, `{"pi": %s, "data": %s}`, quote(n.Target), quote(n.Data))
		default:
			return fmt.Errorf("the tree holds a node of the Go type %T", node)
		}
	}
	b.WriteString("\n" + indent + "]")
	return nil
}

func encodeFloat(f float64, bits int) string {
	switch {
	case f != f:
		return `"NaN"`
	case math.IsInf(f, 1):
		return `"Infinity"`
	case math.IsInf(f, -1):
		return `"-Infinity"`
	}
	return `"` + strconv.FormatFloat(f, 'g', -1, bits) + `"`
}

func encodeBytes(b []byte) string {
	return `"` + strings.ToUpper(hex.EncodeToString(b)) + `"`
}

// A writer writes one type's value. errWrongType says the value is not of
// the Go type the table of Value's comment gives its Type.
type writer func(v any) (string, error)

var errWrongType = errors.New("the wrong Go type")

func writes[T any](write func(T) (string, error)) writer {
	return func(v any) (string, error) {
		t, ok := v.(T)
		if !ok {
			return "", errWrongType
		}
		return write(t)
	}
}

func plain[T any](write func(T) string) writer {
	return writes(func(t T) (string, error) { return write(t), nil })
}

func signed[T int8 | int16 | int32]() writer {
	return plain(func(n T) string { return strconv.FormatInt(int64(n), 10) })
}

func unsigned[T uint8 | uint16 | uint32]() writer {
	return plain(func(n T) string { return strconv.FormatUint(uint64(n), 10) })
}

func writeDecimal(d Decimal) (string, error) {
	if d.Value == nil || d.Value.Sign() < 0 || d.Value.Cmp(maxDecimal) > 0 {
		return "", fmt.Errorf("a decimal holds the integer %v, which is not one of 0 to 16 bytes", d.Value)
	}
	return fmt.Sprintf(`{"precision": %d, "scale": %d, "negative": %t, "value": "%s"}`, d.Precision, d.Scale, d.Negative, d.Value), nil
}

func writeText(t string) (string, error) {
	if !utf8.ValidString(t) {
		return "", fmt.Errorf("the text is not UTF-8")
	}
	return quote(t), nil
}

func writeDateOffset(d DateTimeOffset) (string, error) {
	if d.Precision != 0 || d.Time != 0 {
		return "", fmt.Errorf("it holds a time (precision %d, %d), and the tree holds none for it", d.Precision, d.Time)
	}
	return fmt.Sprintf(`{"date": %d, "timezone": %d}`, d.Date, d.TimeZone), nil
}

func writeTimeOffset(d DateTimeOffset) (string, error) {
	if d.Date != 0 {
		return "", fmt.Errorf("it holds a date (%d), and the tree holds none for it", d.Date)
	}
	return fmt.Sprintf(`{"precision": %d, "time": "%d", "timezone": %d}`, d.Precision, d.Time, d.TimeZone), nil
}

// valueWriters has the writer of every atomic type.
var valueWriters = func() map[Type]writer {
	writers := map[Type]writer{}
	set := func(write writer, types ...Type) {
		for _, t := range types {
			writers[t] = write
		}
	}
	set(signed[int8](), SQLTinyInt)
	set(signed[int16](), SQLSmallInt)
	set(signed[int32](), SQLInt, SQLSmallMoney)
	set(plain(func(n int64) string { return `"` + strconv.FormatInt(n, 10) + `"` }), SQLBigInt, SQLMoney)
	set(unsigned[uint8](), XSDByte, SQLBit)
	set(unsigned[uint16](), XSDUnsignedShort)
	set(unsigned[uint32](), XSDUnsignedInt, XSDDate2)
	set(plain(func(n uint64) string { return `"` + strconv.FormatUint(n, 10) + `"` }), XSDUnsignedLong)
	set(plain(strconv.FormatBool), XSDBoolean)
	set(plain(func(f float32) string { return encodeFloat(float64(f), 32) }), SQLReal)
	set(plain(func(f float64) string { return encodeFloat(f, 64) }), SQLFloat)
	set(writes(writeDecimal), SQLDecimal, SQLNumeric, XSDDecimal)
	set(writes(writeText), SQLNVarChar, SQLNChar, SQLNText)
	set(plain(func(t CodePageText) string {
		return fmt.Sprintf(`{"codepage": %d, "bytes": %s}`, t.CodePage, encodeBytes(t.Bytes))
	}), SQLChar, SQLVarChar, SQLText)
	set(plain(encodeBytes), SQLVarBinary, SQLBinary, SQLImage, SQLUDT, XSDBinHex, XSDBase64)
	set(plain(func(b [16]byte) string { return encodeBytes(b[:]) }), SQLUUID)
	set(plain(func(d DateTime) string {
		return fmt.Sprintf(`{"dayticks": %d, "timeticks": %d}`, d.DayTicks, d.TimeTicks)
	}), SQLDateTime)
	set(plain(func(d SmallDateTime) string {
		return fmt.Sprintf(`{"dayticks": %d, "timeticks": %d}`, d.DayTicks, d.TimeTicks)
	}), SQLSmallDateTime)
	set(plain(func(d XSDDate) string {
		return fmt.Sprintf(`{"year": %d, "month": %d, "day": %d, "timezoneadj": %d}`, d.Year, d.Month, d.Day, d.TimeZoneAdj)
	}), XSDDateType)
	set(plain(func(d XSDDateTime) string {
		return fmt.Sprintf(`{"year": %d, "month": %d, "day": %d, "hour": %d, "minutes": %d, "seconds": %d, "milliseconds": %d}`,
			d.Year, d.Month, d.Day, d.Hour, d.Minutes, d.Seconds, d.Milliseconds)
	}), XSDDateTimeType)
	set(plain(func(d XSDTime) string {
		return fmt.Sprintf(`{"hour": %d, "minutes": %d, "seconds": %d, "milliseconds": %d}`, d.Hour, d.Minutes, d.Seconds, d.Milliseconds)
	}), XSDTimeType)
	set(plain(func(d DateTime2) string {
		return fmt.Sprintf(`{"precision": %d, "time": "%d", "date": %d}`, d.Precision, d.Time, d.Date)
	}), XSDDateTime2, XSDTime2)
	set(plain(func(d DateTimeOffset) string {
		return fmt.Sprintf(`{"precision": %d, "time": "%d", "date": %d, "timezone": %d}`, d.Precision, d.Time, d.Date, d.TimeZone)
	}), XSDDateTimeOffset)
	set(writes(writeDateOffset), XSDDateOffset)
	set(writes(writeTimeOffset), XSDTimeOffset)
	set(plain(encodeQName), XSDQName)
	return writers
}()

// encodeValue writes one atomic value, and refuses one whose Go type is not
// the type the table of Value's comment gives its Type.
func encodeValue(v Value) (string, error) {
	write, ok := valueWriters[v.Type]
	if !ok {
		return "", fmt.Errorf("a value's Type is %s, which is no atomic type", v.Type)
	}
	s, err := write(v.V)
	if errors.Is(err, errWrongType) {
		return "", fmt.Errorf("a value of %s holds the Go type %T", v.Type, v.V)
	}
	if err != nil {
		return "", fmt.Errorf("a value of %s: %v", v.Type, err)
	}
	return fmt.Sprintf(`{"type": "%s", "value": %s}`, v.Type, s), nil
}
