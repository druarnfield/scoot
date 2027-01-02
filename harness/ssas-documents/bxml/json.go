package bxml

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

// JSON returns the tree as the JSON of a case's expected result: one
// object, its keys in a fixed order, in ASCII, ending with a line feed. A
// node of content has a line of its own.
func (d *Document) JSON() []byte {
	var b strings.Builder
	fmt.Fprintf(&b, `{"version": %d, "xmldecl": `, d.Version)
	if d.XMLDecl == nil {
		b.WriteString("null")
	} else {
		x := d.XMLDecl
		fmt.Fprintf(&b, `{"version": %s, "encoding": `, quote(x.Version))
		if x.Encoding == nil {
			b.WriteString("null")
		} else {
			b.WriteString(quote(*x.Encoding))
		}
		fmt.Fprintf(&b, `, "standalone": %s}`, quote(standaloneName(x.Standalone)))
	}
	b.WriteString(`, "content": `)
	writeNodes(&b, d.Content, 1)
	b.WriteString("}\n")
	return []byte(b.String())
}

// RefusedJSON returns the JSON of a case whose document must be refused.
func RefusedJSON(reason string) []byte {
	return []byte(`{"refused": ` + quote(reason) + "}\n")
}

func standaloneName(s byte) string {
	switch s {
	case 0:
		return "unspecified"
	case 1:
		return "yes"
	case 2:
		return "no"
	}
	return fmt.Sprintf("not a standalone byte: %d", s)
}

func writeNodes(b *strings.Builder, nodes []Node, depth int) {
	if len(nodes) == 0 {
		b.WriteString("[]")
		return
	}
	in := strings.Repeat(" ", depth)
	b.WriteString("[\n")
	for i, n := range nodes {
		b.WriteString(in)
		switch n := n.(type) {
		case *Element:
			fmt.Fprintf(b, `{"element": %s, "attributes": `, qnameJSON(n.Name))
			if len(n.Attributes) == 0 {
				b.WriteString("[]")
			} else {
				b.WriteString("[\n")
				for j, a := range n.Attributes {
					fmt.Fprintf(b, `%s {"name": %s, "values": [`, in, qnameJSON(a.Name))
					for k, v := range a.Values {
						if k > 0 {
							b.WriteString(", ")
						}
						b.WriteString(valueJSON(v))
					}
					b.WriteString("]}")
					if j < len(n.Attributes)-1 {
						b.WriteString(",")
					}
					b.WriteString("\n")
				}
				b.WriteString(in + "]")
			}
			b.WriteString(`, "content": `)
			writeNodes(b, n.Content, depth+1)
			b.WriteString("}")
		case Value:
			b.WriteString(valueJSON(n))
		case CData:
			fmt.Fprintf(b, `{"cdata": %s}`, quote(n.Text))
		case Comment:
			fmt.Fprintf(b, `{"comment": %s}`, quote(n.Text))
		case PI:
			fmt.Fprintf(b, `{"pi": %s, "data": %s}`, quote(n.Target), quote(n.Data))
		default:
			panic(fmt.Sprintf("bxml: a node of type %T", n))
		}
		if i < len(nodes)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString(strings.Repeat(" ", depth-1) + "]")
}

func qnameJSON(q QName) string {
	return fmt.Sprintf(`{"uri": %s, "prefix": %s, "local": %s}`, quote(q.URI), quote(q.Prefix), quote(q.Local))
}

func valueJSON(v Value) string {
	return fmt.Sprintf(`{"type": %s, "value": %s}`, quote(v.Type.String()), valueOnly(v))
}

func valueOnly(v Value) string {
	switch v.Type {
	case SQLTinyInt, SQLSmallInt, SQLInt, SQLSmallMoney:
		return strconv.FormatInt(v.V.(int64), 10)
	case SQLBigInt, SQLMoney:
		return quote(strconv.FormatInt(v.V.(int64), 10))
	case XSDByte, XSDUnsignedShort, XSDUnsignedInt, SQLBit, XSDDate2:
		return strconv.FormatUint(v.V.(uint64), 10)
	case XSDUnsignedLong:
		return quote(strconv.FormatUint(v.V.(uint64), 10))
	case XSDBoolean:
		return strconv.FormatBool(v.V.(bool))
	case SQLReal:
		return quote(floatString(float64(v.V.(float32)), 32))
	case SQLFloat:
		return quote(floatString(v.V.(float64), 64))
	case SQLDecimal, SQLNumeric, XSDDecimal:
		d := v.V.(Decimal)
		return fmt.Sprintf(`{"precision": %d, "scale": %d, "negative": %t, "value": %s}`,
			d.Precision, d.Scale, d.Negative, quote(d.Value.String()))
	case SQLNVarChar, SQLNChar, SQLNText:
		return quote(v.V.(string))
	case SQLChar, SQLVarChar, SQLText:
		c := v.V.(CodePageText)
		return fmt.Sprintf(`{"codepage": %d, "bytes": %s}`, c.CodePage, quote(hexUpper(c.Bytes)))
	case SQLVarBinary, SQLBinary, SQLImage, SQLUDT, XSDBinHex, XSDBase64, SQLUUID:
		return quote(hexUpper(v.V.([]byte)))
	case SQLDateTime:
		d := v.V.(DateTime)
		return fmt.Sprintf(`{"dayticks": %d, "timeticks": %d}`, d.DayTicks, d.TimeTicks)
	case SQLSmallDateTime:
		d := v.V.(SmallDateTime)
		return fmt.Sprintf(`{"dayticks": %d, "timeticks": %d}`, d.DayTicks, d.TimeTicks)
	case XSDDate:
		d := v.V.(DateParts)
		return fmt.Sprintf(`{"year": %d, "month": %d, "day": %d, "timezoneadj": %d}`, d.Year, d.Month, d.Day, d.TimeZoneAdj)
	case XSDDateTime:
		d := v.V.(DateTimeParts)
		return fmt.Sprintf(`{"year": %d, "month": %d, "day": %d, "hour": %d, "minutes": %d, "seconds": %d, "milliseconds": %d}`,
			d.Year, d.Month, d.Day, d.Hour, d.Minutes, d.Seconds, d.Milliseconds)
	case XSDTime:
		d := v.V.(TimeParts)
		return fmt.Sprintf(`{"hour": %d, "minutes": %d, "seconds": %d, "milliseconds": %d}`, d.Hour, d.Minutes, d.Seconds, d.Milliseconds)
	case XSDDateTime2, XSDTime2:
		d := v.V.(DateTime2)
		return fmt.Sprintf(`{"precision": %d, "time": "%d", "date": %d}`, d.Precision, d.Time, d.Date)
	case XSDDateTimeOffset:
		d := v.V.(DateTimeOffset)
		return fmt.Sprintf(`{"precision": %d, "time": "%d", "date": %d, "timezone": %d}`, d.Precision, d.Time, d.Date, d.TimeZone)
	case XSDDateOffset:
		d := v.V.(DateTimeOffset)
		return fmt.Sprintf(`{"date": %d, "timezone": %d}`, d.Date, d.TimeZone)
	case XSDTimeOffset:
		d := v.V.(DateTimeOffset)
		return fmt.Sprintf(`{"precision": %d, "time": "%d", "timezone": %d}`, d.Precision, d.Time, d.TimeZone)
	case XSDQName:
		return qnameJSON(v.V.(QName))
	}
	panic("bxml: a value of type " + v.Type.String())
}

// floatString spells a floating point number: the shortest decimal digits
// that name it among the values of its size, or the name of what is not a
// number.
func floatString(f float64, bits int) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	return strconv.FormatFloat(f, 'g', -1, bits)
}

func hexUpper(p []byte) string {
	const digits = "0123456789ABCDEF"
	out := make([]byte, 0, 2*len(p))
	for _, c := range p {
		out = append(out, digits[c>>4], digits[c&15])
	}
	return string(out)
}

// quote writes a string as a JSON string in ASCII: every character outside
// the printable ASCII is a \u escape, a character past U+FFFF two of them.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= 0x20 && r < 0x7F:
			b.WriteRune(r)
		case r > 0xFFFF:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
