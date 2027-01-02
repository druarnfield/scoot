package bxml

import (
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// The sizes of the table of 2.3.2, at both ends of each range, and the
// reader's reading of what the writer wrote.
func TestMultiByte(t *testing.T) {
	for _, c := range []struct {
		n    uint64
		want []byte
	}{
		{0x00, []byte{0x00}},
		{0x7F, []byte{0x7F}},
		{0x80, []byte{0x80, 0x01}},
		{0x3FFF, []byte{0xFF, 0x7F}},
		{0x4000, []byte{0x80, 0x80, 0x01}},
		{0x1FFFFF, []byte{0xFF, 0xFF, 0x7F}},
		{0x200000, []byte{0x80, 0x80, 0x80, 0x01}},
		{0x0FFFFFFF, []byte{0xFF, 0xFF, 0xFF, 0x7F}},
		{0x10000000, []byte{0x80, 0x80, 0x80, 0x80, 0x01}},
		{0x7FFFFFFF, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x07}},
	} {
		w := &Writer{}
		w.MB(c.n)
		if !bytes.Equal(w.Bytes(), c.want) {
			t.Errorf("MB(%#x) is % X, want % X", c.n, w.Bytes(), c.want)
		}
		for _, wide := range []bool{false, true} {
			r := &reader{p: c.want}
			if got := r.mb(wide, "a test"); got != c.n || r.pos != len(c.want) {
				t.Errorf("% X is read as %#x", c.want, got)
			}
		}
		for width := len(c.want); width <= 10; width++ {
			w := &Writer{}
			w.MBIn(c.n, width)
			if w.Len() != width {
				t.Errorf("MBIn(%#x, %d) is %d bytes", c.n, width, w.Len())
			}
			r := &reader{p: w.Bytes()}
			if got := r.mb(true, "a test"); got != c.n {
				t.Errorf("% X is read as %#x", w.Bytes(), got)
			}
		}
	}
	w := &Writer{}
	w.MB(math.MaxInt64)
	if r := (&reader{p: w.Bytes()}); w.Len() != 9 || r.mb(true, "a test") != math.MaxInt64 {
		t.Errorf("the largest mb64 is % X", w.Bytes())
	}
	for _, p := range [][]byte{
		{0x80, 0x80, 0x80, 0x80, 0x08},       // 2^31
		{0x80, 0x80, 0x80, 0x80, 0x80, 0x00}, // six bytes
		{0x80},                               // ends
	} {
		if _, err := Decode(append([]byte{0xDF, 0xFF, 1, 0xB0, 4, 0xF3}, p...)); err == nil {
			t.Errorf("a comment whose length is % X is read", p)
		}
	}
}

// The document of 3.1, typed in here a second time, gives the tree the
// page of the cases sets out for it.
func TestExampleOf31(t *testing.T) {
	doc := []byte{
		0xDF, 0xFF, 0x01, 0xB0, 0x04,
		0xF0, 0x04, 'r', 0, 'o', 0, 'o', 0, 't', 0,
		0xEF, 0x00, 0x00, 0x01,
		0xF8, 0x01,
		0x11, 0x02, 0x0A, 0x00, 0x09, 0x00,
		0xF0, 0x02, 'p', 0, 'i', 0,
		0xF4, 0x02, 0x04, 't', 0, 'e', 0, 'x', 0, 't', 0,
		0x11, 0x02, 0x0A, 0x00, 0x09, 0x00,
		0xF3, 0x07, 'c', 0, 'o', 0, 'm', 0, 'm', 0, 'e', 0, 'n', 0, 't', 0,
		0x11, 0x01, 0x0A, 0x00,
		0xF7,
	}
	d, err := Decode(doc)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version": 1, "xmldecl": null, "content": [
 {"element": {"uri": "", "prefix": "", "local": "root"}, "attributes": [], "content": [
  {"type": "SQL-NVARCHAR", "value": "\u000a\u0009"},
  {"pi": "pi", "data": "text"},
  {"type": "SQL-NVARCHAR", "value": "\u000a\u0009"},
  {"comment": "comment"},
  {"type": "SQL-NVARCHAR", "value": "\u000a"}
 ]}
]}
`
	if string(d.JSON()) != want {
		t.Errorf("the example of 3.1 is\n%s", d.JSON())
	}
}

// A value is spelled as the page of the cases spells its example.
func TestSpellings(t *testing.T) {
	for _, c := range []struct {
		v    Value
		want string
	}{
		{Value{SQLTinyInt, int64(-128)}, `-128`},
		{Value{SQLBigInt, int64(math.MaxInt64)}, `"9223372036854775807"`},
		{Value{SQLBigInt, int64(math.MinInt64)}, `"-9223372036854775808"`},
		{Value{XSDByte, uint64(255)}, `255`},
		{Value{XSDUnsignedLong, uint64(math.MaxUint64)}, `"18446744073709551615"`},
		{Value{SQLBit, uint64(1)}, `1`},
		{Value{XSDBoolean, true}, `true`},
		{Value{SQLReal, float32(1.5)}, `"1.5"`},
		{Value{SQLReal, float32(0.1)}, `"0.1"`},
		{Value{SQLFloat, 0.1}, `"0.1"`},
		{Value{SQLFloat, math.Copysign(0, -1)}, `"-0"`},
		{Value{SQLFloat, 0.0}, `"0"`},
		{Value{SQLFloat, math.NaN()}, `"NaN"`},
		{Value{SQLFloat, math.Inf(-1)}, `"-Infinity"`},
		{Value{SQLReal, float32(math.Inf(1))}, `"Infinity"`},
		{Value{SQLFloat, -2.5e-3}, `"-0.0025"`},
		{Value{SQLFloat, 1e30}, `"1e+30"`},
		{Value{SQLMoney, int64(103001)}, `"103001"`},
		{Value{SQLSmallMoney, int64(103001)}, `103001`},
		{Value{SQLDecimal, Dec(6, 4, false, "200030")}, `{"precision": 6, "scale": 4, "negative": false, "value": "200030"}`},
		{Value{SQLNVarChar, "a b"}, `"a b"`},
		{Value{SQLNVarChar, "\x00\"\\\U0001F600"}, `"\u0000\"\\\ud83d\ude00"`},
		{Value{SQLChar, CodePageText{1252, []byte{0xE9}}}, `{"codepage": 1252, "bytes": "E9"}`},
		{Value{XSDBinHex, []byte{0x42, 0xAC, 0xEF}}, `"42ACEF"`},
		{Value{SQLBinary, []byte{}}, `""`},
		{Value{SQLUUID, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}}, `"000102030405060708090A0B0C0D0E0F"`},
		{Value{SQLDateTime, DateTime{45000, 1080000}}, `{"dayticks": 45000, "timeticks": 1080000}`},
		{Value{SQLSmallDateTime, SmallDateTime{45000, 60}}, `{"dayticks": 45000, "timeticks": 60}`},
		{Value{XSDDate, DateParts{2003, 11, 9, 270}}, `{"year": 2003, "month": 11, "day": 9, "timezoneadj": 270}`},
		{Value{XSDDateTime, DateTimeParts{2003, 11, 9, 23, 59, 58, 999}}, `{"year": 2003, "month": 11, "day": 9, "hour": 23, "minutes": 59, "seconds": 58, "milliseconds": 999}`},
		{Value{XSDTime, TimeParts{23, 59, 58, 999}}, `{"hour": 23, "minutes": 59, "seconds": 58, "milliseconds": 999}`},
		{Value{XSDDate2, uint64(730000)}, `730000`},
		{Value{XSDDateTime2, DateTime2{7, 863999999999, 730000}}, `{"precision": 7, "time": "863999999999", "date": 730000}`},
		{Value{XSDDateTimeOffset, DateTimeOffset{3, 86399999, 730000, -300}}, `{"precision": 3, "time": "86399999", "date": 730000, "timezone": -300}`},
		{Value{XSDDateOffset, DateTimeOffset{3, 86399999, 730000, 60}}, `{"date": 730000, "timezone": 60}`},
		{Value{XSDTimeOffset, DateTimeOffset{0, 86399, 730000, 0}}, `{"precision": 0, "time": "86399", "timezone": 0}`},
		{Value{XSDQName, QName{"ns", "p", "name"}}, `{"uri": "ns", "prefix": "p", "local": "name"}`},
	} {
		if got := valueOnly(c.v); got != c.want {
			t.Errorf("%v is spelled %s, want %s", c.v.Type, got, c.want)
		}
	}
}

// The three formulas of 2.3.11 to 2.3.13 and the reader's way back agree
// over the whole of their ranges, sampled.
func TestFormulas(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	read := func(w *Writer) Value {
		d, err := Decode(w.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return d.Content[0].(Value)
	}
	for i := 0; i < 20000; i++ {
		date := DateParts{rnd.Intn(19999) - 9999, rnd.Intn(12) + 1, rnd.Intn(31) + 1, rnd.Intn(1681) - 840}
		dt := DateTimeParts{rnd.Intn(19999) - 9999, rnd.Intn(12) + 1, rnd.Intn(31) + 1, rnd.Intn(24), rnd.Intn(60), rnd.Intn(60), rnd.Intn(1000)}
		tm := TimeParts{rnd.Intn(24), rnd.Intn(60), rnd.Intn(60), rnd.Intn(1000)}
		if i == 0 {
			date, dt, tm = DateParts{-9999, 1, 1, -840}, DateTimeParts{-9999, 1, 1, 0, 0, 0, 0}, TimeParts{}
		}
		if i == 1 {
			date, dt, tm = DateParts{9999, 12, 31, 840}, DateTimeParts{9999, 12, 31, 23, 59, 59, 999}, TimeParts{23, 59, 59, 999}
		}
		w := &Writer{}
		w.Header(1)
		w.Date(date)
		if got := read(w).V; got != date {
			t.Fatalf("%v is read as %v", date, got)
		}
		w = &Writer{}
		w.Header(1)
		w.DateTimeX(dt)
		if got := read(w).V; got != dt {
			t.Fatalf("%v is read as %v", dt, got)
		}
		w = &Writer{}
		w.Header(1)
		w.Time(tm)
		if got := read(w).V; got != tm {
			t.Fatalf("%v is read as %v", tm, got)
		}
	}
	// The number of the day 1900-1-1 counted from 0001-1-1, and of
	// 9999-12-31, by counting the days of each year.
	days, day1900 := 0, 0
	for y := 1; y <= 9999; y++ {
		if y == 1900 {
			day1900 = days
		}
		days += 365
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			days++
		}
	}
	if day1900 != 693595 || days-1 != 3652058 {
		t.Errorf("1900-1-1 is day %d and 9999-12-31 day %d", day1900, days-1)
	}
	// The most ticks a time within the bounds of 2.3.14 gives, and that
	// every number of ticks up to it is given by some time.
	most, seen := 0, map[int]bool{}
	for ms := 0; ms <= 999; ms++ {
		ticks := int(float64(ms)*0.3 + 0.5)
		seen[ticks] = true
		if total := 23*1080000 + 59*18000 + 59*300 + ticks; total > most {
			most = total
		}
	}
	if most != 25920000 || len(seen) != 301 {
		t.Errorf("the most ticks are %d, and a second's milliseconds give %d different ticks", most, len(seen))
	}
}

// random writes a document of the grammar with the upper layer of the
// writer, taking a writer's choices at random.
func random(rnd *rand.Rand) *Writer {
	w := &Writer{}
	version := byte(1 + rnd.Intn(2))
	w.Header(version)
	if rnd.Intn(3) == 0 {
		var enc *string
		if rnd.Intn(2) == 0 {
			s := []string{"", "utf-16", "UTF-8"}[rnd.Intn(3)]
			enc = &s
		}
		w.XMLDecl("1.0", enc, byte(rnd.Intn(3)))
	}
	texts := []string{"", "a", "a b", "\n\t", "\u00e9\u4e2d", "\U0001F600", strings.Repeat("x", 130)}
	text := func() string { return texts[rnd.Intn(len(texts))] }
	spaces := []struct{ uri, prefix string }{{"", ""}, {"", ""}, {"urn:a", "a"}, {"urn:b", "b"}, {"urn:c", ""}}
	meta := func() {
		for rnd.Intn(4) == 0 {
			switch rnd.Intn(4) {
			case 0:
				w.NameDef(text())
			case 1:
				w.Flush()
			case 2:
				w.Extension(make([]byte, rnd.Intn(200)))
			case 3:
				w.QName("urn:unused", "u", fmt.Sprintf("n%d", rnd.Intn(5)))
			}
		}
	}
	value := func() {
		if rnd.Intn(8) == 0 {
			w.Width = 2 + rnd.Intn(4)
		}
		types := Types()
		typ := types[rnd.Intn(len(types))]
		for typ.Version2() && version == 1 {
			typ = types[rnd.Intn(len(types))]
		}
		switch {
		case typ == SQLNVarChar || typ == SQLNChar || typ == SQLNText:
			w.String(typ, text())
		case typ == SQLBigInt:
			w.Int(typ, int64(rnd.Uint64()))
		case typ == XSDUnsignedLong:
			w.Uint(typ, rnd.Uint64())
		case typ == SQLFloat:
			w.Float(rnd.Uint64())
		case typ == SQLReal:
			w.Real(rnd.Uint32())
		case typ == XSDQName:
			w.QNameValue(w.QName("urn:q", "q", fmt.Sprintf("v%d", rnd.Intn(3))))
		default:
			w.Sample(typ, 0)
		}
		w.Width = 0
	}
	var content func(depth int)
	content = func(depth int) {
		for n := rnd.Intn(5); n > 0; n-- {
			meta()
			switch k := rnd.Intn(10); {
			case k < 3 && depth < 6:
				sp := spaces[rnd.Intn(len(spaces))]
				w.Element(w.QName(sp.uri, sp.prefix, fmt.Sprintf("e%d", rnd.Intn(4))))
				if rnd.Intn(2) == 0 {
					for i, n := 0, 1+rnd.Intn(3); i < n; i++ {
						meta()
						asp := spaces[rnd.Intn(4)]
						w.Attribute(w.QName(asp.uri, asp.prefix, fmt.Sprintf("a%d", i)))
						for j := rnd.Intn(3); j > 0; j-- {
							meta()
							value()
						}
					}
					meta()
					w.EndAttributes()
				}
				content(depth + 1)
				w.EndElement()
			case k < 7:
				value()
			case k == 7:
				w.Comment(text())
			case k == 8:
				w.PI(w.Name(fmt.Sprintf("t%d", rnd.Intn(3))), text())
			case k == 9:
				for i := rnd.Intn(3); i >= 0; i-- {
					w.CData(text())
				}
				w.CDataEnd()
			}
		}
		meta()
	}
	content(0)
	return w
}

// What the writer writes the reader reads, as the tree the writer kept;
// and cut short anywhere, or with a byte changed, the reader still gives an
// answer.
func TestRandomDocuments(t *testing.T) {
	rnd := rand.New(rand.NewSource(20270102))
	for i := 0; i < 3000; i++ {
		w := random(rnd)
		doc := w.Bytes()
		d, err := Decode(doc)
		if err != nil {
			t.Fatalf("document %d: %v\n% X", i, err, doc)
		}
		if !bytes.Equal(d.JSON(), w.Tree().JSON()) {
			t.Fatalf("document %d is read as\n%s and was written as\n%s", i, d.JSON(), w.Tree().JSON())
		}
		if i < 300 {
			for n := 0; n < len(doc) && n < 400; n++ {
				Decode(doc[:n])
				p := append([]byte{}, doc...)
				p[n] = byte(rnd.Intn(256))
				Decode(p)
			}
		}
	}
	for i := 0; i < 20000; i++ {
		p := make([]byte, rnd.Intn(40))
		rnd.Read(p)
		Decode(append([]byte{0xDF, 0xFF, 2, 0xB0, 4}, p...))
	}
}

// A refusal names the byte where the document was refused.
func TestErrorOffsets(t *testing.T) {
	for _, c := range []struct {
		doc  []byte
		want int
	}{
		{nil, 0},
		{[]byte{0xDF}, 1},
		{[]byte{0xDE, 0xFF, 1, 0xB0, 4}, 0},
		{[]byte{0xDF, 0xFF, 3, 0xB0, 4}, 2},
		{[]byte{0xDF, 0xFF, 1, 0xB0, 5}, 3},
		{[]byte{0xDF, 0xFF, 1, 0xB0, 4, 0xF7}, 5},
		{[]byte{0xDF, 0xFF, 1, 0xB0, 4, 0x02, 1, 2}, 8},
		{[]byte{0xDF, 0xFF, 1, 0xB0, 4, 0xF8, 0x01}, 6},
	} {
		_, err := Decode(c.doc)
		e, ok := err.(*Error)
		if !ok || e.Offset != c.want {
			t.Errorf("% X: %v, want a refusal at byte %d", c.doc, err, c.want)
		}
	}
}
