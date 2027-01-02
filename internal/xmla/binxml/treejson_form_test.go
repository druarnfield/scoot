package binxml

import (
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"
)

// one is a tree of one atomic value, in the form of an expected tree.
func one(typ, value string) string {
	return `{"version": 1, "xmldecl": null, "content": [{"type": "` + typ + `", "value": ` + value + `}]}`
}

func mustBig(digits string) *big.Int {
	n, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		panic(digits)
	}
	return n
}

// spellings gives, for every atomic type, values as an expected tree spells
// them and as the tree holds them.
var spellings = map[Type][]struct {
	json string
	want any
}{
	SQLTinyInt:       {{`-128`, int8(-128)}, {`127`, int8(127)}, {`0`, int8(0)}},
	SQLSmallInt:      {{`-32768`, int16(-32768)}, {`32767`, int16(32767)}},
	SQLInt:           {{`-2147483648`, int32(math.MinInt32)}, {`2147483647`, int32(math.MaxInt32)}},
	SQLBigInt:        {{`"-9223372036854775808"`, int64(math.MinInt64)}, {`"9223372036854775807"`, int64(math.MaxInt64)}, {`"0"`, int64(0)}},
	XSDByte:          {{`255`, uint8(255)}},
	XSDUnsignedShort: {{`65535`, uint16(65535)}},
	XSDUnsignedInt:   {{`4294967295`, uint32(math.MaxUint32)}},
	XSDUnsignedLong:  {{`"18446744073709551615"`, uint64(math.MaxUint64)}},
	SQLBit:           {{`0`, uint8(0)}, {`1`, uint8(1)}, {`255`, uint8(255)}},
	XSDBoolean:       {{`true`, true}, {`false`, false}},
	SQLReal: {
		{`"1.5"`, float32(1.5)}, {`"-0"`, float32(math.Copysign(0, -1))}, {`"0"`, float32(0)},
		{`"NaN"`, float32(math.NaN())}, {`"Infinity"`, float32(math.Inf(1))}, {`"-Infinity"`, float32(math.Inf(-1))},
		{`"3.4028235e+38"`, float32(math.MaxFloat32)}, {`"1e-45"`, math.Float32frombits(1)},
		// More digits than the value needs name the same value.
		{`"0.100000001490116119384765625"`, float32(0.1)},
	},
	SQLFloat: {
		{`"1.5"`, 1.5}, {`"-0"`, math.Copysign(0, -1)}, {`"0"`, 0.0},
		{`"NaN"`, math.NaN()}, {`"Infinity"`, math.Inf(1)}, {`"-Infinity"`, math.Inf(-1)},
		{`"1.7976931348623157E308"`, math.MaxFloat64}, {`"5e-324"`, math.SmallestNonzeroFloat64},
		{`"0.1"`, 0.1},
	},
	SQLMoney:      {{`"103001"`, int64(103001)}, {`"-9223372036854775808"`, int64(math.MinInt64)}},
	SQLSmallMoney: {{`-2147483648`, int32(math.MinInt32)}, {`103001`, int32(103001)}},
	SQLDecimal: {
		{`{"precision": 6, "scale": 4, "negative": false, "value": "200030"}`, Decimal{6, 4, false, mustBig("200030")}},
		{`{"precision": 38, "scale": 0, "negative": true, "value": "340282366920938463463374607431768211455"}`,
			Decimal{38, 0, true, mustBig("340282366920938463463374607431768211455")}},
	},
	SQLNumeric:   {{`{"precision": 1, "scale": 0, "negative": true, "value": "0"}`, Decimal{1, 0, true, mustBig("0")}}},
	XSDDecimal:   {{`{"precision": 18, "scale": 18, "negative": false, "value": "1"}`, Decimal{18, 18, false, mustBig("1")}}},
	SQLNVarChar:  {{`"a\u0000b \ud83d\ude00"`, "a\x00b \U0001F600"}, {`""`, ""}},
	SQLNChar:     {{`"é"`, "é"}},
	SQLNText:     {{`"\n\t"`, "\n\t"}},
	SQLChar:      {{`{"codepage": 1252, "bytes": "E9"}`, CodePageText{1252, []byte{0xE9}}}},
	SQLVarChar:   {{`{"codepage": 1200, "bytes": "6100"}`, CodePageText{1200, []byte{0x61, 0}}}},
	SQLText:      {{`{"codepage": 4294967295, "bytes": ""}`, CodePageText{math.MaxUint32, []byte{}}}},
	SQLVarBinary: {{`"42ACEF"`, []byte{0x42, 0xAC, 0xEF}}, {`""`, []byte{}}},
	SQLBinary:    {{`"00"`, []byte{0}}},
	SQLImage:     {{`"FF"`, []byte{0xFF}}},
	SQLUDT:       {{`"0102"`, []byte{1, 2}}},
	XSDBinHex:    {{`"42ACEF"`, []byte{0x42, 0xAC, 0xEF}}},
	XSDBase64:    {{`"42ACEF"`, []byte{0x42, 0xAC, 0xEF}}},
	SQLUUID:      {{`"000102030405060708090A0B0C0D0E0F"`, [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}}},
	SQLDateTime: {
		{`{"dayticks": -53690, "timeticks": 25919999}`, DateTime{-53690, 25919999}},
		{`{"dayticks": 2147483647, "timeticks": 4294967295}`, DateTime{math.MaxInt32, math.MaxUint32}},
	},
	SQLSmallDateTime: {{`{"dayticks": 65535, "timeticks": 1439}`, SmallDateTime{65535, 1439}}},
	XSDDateType:      {{`{"year": -9999, "month": 2, "day": 31, "timezoneadj": -270}`, XSDDate{-9999, 2, 31, -270}}},
	XSDDateTimeType: {{`{"year": 2003, "month": 11, "day": 9, "hour": 23, "minutes": 59, "seconds": 58, "milliseconds": 999}`,
		XSDDateTime{2003, 11, 9, 23, 59, 58, 999}}},
	XSDTimeType:  {{`{"hour": 1, "minutes": 2, "seconds": 3, "milliseconds": 4}`, XSDTime{1, 2, 3, 4}}},
	XSDDate2:     {{`3652058`, uint32(3652058)}, {`16777215`, uint32(1<<24 - 1)}},
	XSDDateTime2: {{`{"precision": 7, "time": "1099511627775", "date": 693595}`, DateTime2{7, 1<<40 - 1, 693595}}},
	XSDTime2:     {{`{"precision": 0, "time": "86399", "date": 693595}`, DateTime2{0, 86399, 693595}}},
	XSDDateTimeOffset: {{`{"precision": 3, "time": "86399999", "date": 1, "timezone": -840}`,
		DateTimeOffset{3, 86399999, 1, -840}}},
	XSDDateOffset: {{`{"date": 730000, "timezone": 330}`, DateTimeOffset{0, 0, 730000, 330}}},
	XSDTimeOffset: {{`{"precision": 5, "time": "1", "timezone": 0}`, DateTimeOffset{5, 1, 0, 0}}},
	XSDQName:      {{`{"uri": "ns", "prefix": "p", "local": "name"}`, QName{"ns", "p", "name"}}},
}

// sameValue compares two values of the tree: any NaN is any other NaN, a
// zero is not the zero of the other sign, and a decimal's integer is
// compared as a number.
func sameValue(a, b any) bool {
	switch a := a.(type) {
	case float32:
		b, ok := b.(float32)
		return ok && (a != a && b != b || math.Float32bits(a) == math.Float32bits(b))
	case float64:
		b, ok := b.(float64)
		return ok && (a != a && b != b || math.Float64bits(a) == math.Float64bits(b))
	case Decimal:
		b, ok := b.(Decimal)
		return ok && a.Precision == b.Precision && a.Scale == b.Scale && a.Negative == b.Negative &&
			a.Value != nil && b.Value != nil && a.Value.Cmp(b.Value) == 0
	}
	return reflect.DeepEqual(a, b)
}

// Every atomic type of the document has a spelling as JSON, which is read
// to the value the tree holds and written back to a spelling that reads to
// the same value.
func TestEveryAtomicTypeHasASpelling(t *testing.T) {
	if len(Types()) != 42 {
		t.Fatalf("%d atomic types, and the grammar of [MS-BINXML] section 2 has 42", len(Types()))
	}
	for _, typ := range Types() {
		cases := spellings[typ]
		if len(cases) == 0 {
			t.Errorf("%s has no spelling in this test", typ)
		}
		for _, c := range cases {
			t.Run(typ.String()+" "+c.json, func(t *testing.T) {
				e, err := parseExpected([]byte(one(typ.String(), c.json)))
				if err != nil {
					t.Fatalf("the spelling is not read: %v", err)
				}
				got := e.tree.Content[0].(Value)
				if got.Type != typ || !sameValue(got.V, c.want) {
					t.Fatalf("read as %s %#v, want %s %#v", got.Type, got.V, typ, c.want)
				}
				written, err := encodeTree(e.tree)
				if err != nil {
					t.Fatalf("the tree is not written: %v", err)
				}
				again, err := parseExpected([]byte(written))
				if err != nil {
					t.Fatalf("what was written is not read: %v\n%s", err, written)
				}
				if back := again.tree.Content[0].(Value); back.Type != typ || !sameValue(back.V, c.want) {
					t.Fatalf("written as\n%s\nwhich reads as %#v, want %#v", written, back.V, c.want)
				}
			})
		}
	}
}

// Two trees that differ only in how a value was spelled are written the
// same: the comparison of a case is of what was written.
func TestOneValueIsWrittenOneWay(t *testing.T) {
	for _, pair := range [][3]string{
		{"SQL-FLOAT", `"0.1"`, `"1e-1"`},
		{"SQL-FLOAT", `"0.1"`, `"0.1000000000000000055511151231257827"`},
		{"SQL-REAL", `"16777216"`, `"1.6777216E7"`},
		{"SQL-FLOAT", `"NaN"`, `"NaN"`},
	} {
		a, err := parseExpected([]byte(one(pair[0], pair[1])))
		if err != nil {
			t.Fatal(err)
		}
		b, err := parseExpected([]byte(one(pair[0], pair[2])))
		if err != nil {
			t.Fatal(err)
		}
		wa, _ := encodeTree(a.tree)
		wb, _ := encodeTree(b.tree)
		if wa != wb {
			t.Errorf("%s and %s name one %s and are written apart:\n%s\n%s", pair[1], pair[2], pair[0], wa, wb)
		}
	}
	// And two values that differ are written apart.
	for _, pair := range [][3]string{
		{"SQL-FLOAT", `"0"`, `"-0"`},
		{"SQL-REAL", `"0"`, `"-0"`},
		{"SQL-FLOAT", `"0.1"`, `"0.10000000000000002"`},
	} {
		a, _ := parseExpected([]byte(one(pair[0], pair[1])))
		b, _ := parseExpected([]byte(one(pair[0], pair[2])))
		wa, _ := encodeTree(a.tree)
		wb, _ := encodeTree(b.tree)
		if wa == wb {
			t.Errorf("%s and %s are two values of %s and are written the same:\n%s", pair[1], pair[2], pair[0], wa)
		}
	}
}

// The whole of a tree has a form: the declaration, elements with their
// attributes, and each kind of content.
func TestATreeIsReadFromItsForm(t *testing.T) {
	const form = `{
	  "version": 2,
	  "xmldecl": {"version": "1.0", "encoding": "utf-16", "standalone": "yes"},
	  "content": [
	    {"comment": "before"},
	    {"pi": "target", "data": "some data"},
	    {"element": {"uri": "ns", "prefix": "p", "local": "root"},
	     "attributes": [
	       {"name": {"uri": "", "prefix": "xmlns:p", "local": ""}, "values": [{"type": "SQL-NVARCHAR", "value": "ns"}]},
	       {"name": {"uri": "", "prefix": "", "local": "empty"}, "values": []},
	       {"name": {"uri": "", "prefix": "", "local": "two"}, "values": [{"type": "SQL-INT", "value": 1}, {"type": "XSD-BOOLEAN", "value": true}]}
	     ],
	     "content": [
	       {"type": "SQL-NVARCHAR", "value": "text"},
	       {"cdata": "a < b"},
	       {"element": {"uri": "", "prefix": "", "local": "child"}, "attributes": [], "content": []}
	     ]}
	  ]
	}`
	encoding := "utf-16"
	want := &Document{
		Version: 2,
		XMLDecl: &XMLDecl{Version: "1.0", Encoding: &encoding, Standalone: StandaloneYes},
		Content: []Node{
			Comment{"before"},
			PI{"target", "some data"},
			&Element{
				Name: QName{"ns", "p", "root"},
				Attributes: []Attribute{
					{QName{"", "xmlns:p", ""}, []Value{{SQLNVarChar, "ns"}}},
					{QName{"", "", "empty"}, []Value{}},
					{QName{"", "", "two"}, []Value{{SQLInt, int32(1)}, {XSDBoolean, true}}},
				},
				Content: []Node{
					Value{SQLNVarChar, "text"},
					CData{"a < b"},
					&Element{Name: QName{"", "", "child"}, Attributes: []Attribute{}, Content: []Node{}},
				},
			},
		},
	}
	e, err := parseExpected([]byte(form))
	if err != nil {
		t.Fatal(err)
	}
	if e.refusal {
		t.Fatal("read as a refusal")
	}
	if !reflect.DeepEqual(e.tree, want) {
		got, _ := encodeTree(e.tree)
		t.Fatalf("read as\n%s", got)
	}
	// A tree made by hand with nil where the form has an empty list is
	// written as the form's tree is.
	want.Content[2].(*Element).Attributes[1].Values = nil
	want.Content[2].(*Element).Content[2].(*Element).Attributes = nil
	want.Content[2].(*Element).Content[2].(*Element).Content = nil
	a, err := encodeTree(e.tree)
	if err != nil {
		t.Fatal(err)
	}
	b, err := encodeTree(want)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("the two are written apart:\n%s\n%s", a, b)
	}
	for _, decl := range []struct {
		form string
		want XMLDecl
	}{
		{`{"version": "1.0", "encoding": null, "standalone": "unspecified"}`, XMLDecl{"1.0", nil, StandaloneUnspecified}},
		{`{"version": "", "encoding": null, "standalone": "no"}`, XMLDecl{"", nil, StandaloneNo}},
	} {
		e, err := parseExpected([]byte(`{"version": 1, "xmldecl": ` + decl.form + `, "content": []}`))
		if err != nil {
			t.Fatalf("%s: %v", decl.form, err)
		}
		if !reflect.DeepEqual(*e.tree.XMLDecl, decl.want) || e.tree.Version != 1 {
			t.Errorf("%s read as %#v", decl.form, *e.tree.XMLDecl)
		}
	}
}

// A case the decoder must refuse has a form too.
func TestAnExpectedRefusalHasAForm(t *testing.T) {
	e, err := parseExpected([]byte(`{"refused": "the version byte is 3 (2.1.1)"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !e.refusal || e.reason != "the version byte is 3 (2.1.1)" || e.tree != nil {
		t.Fatalf("read as %+v", e)
	}
}

// A file that is not in the form is an error that says where, and is never
// read as some other tree.
func TestWhatIsNotInTheFormIsNotRead(t *testing.T) {
	tree := func(content string) string {
		return `{"version": 1, "xmldecl": null, "content": [` + content + `]}`
	}
	for name, c := range map[string]struct{ form, says string }{
		"not JSON":                        {`{"version": 1,`, "is not JSON"},
		"two documents":                   {tree(``) + tree(``), "after the tree"},
		"a refusal with no reason":        {`{"refused": ""}`, "says why"},
		"a refusal that is also a tree":   {`{"refused": "why", "version": 1, "xmldecl": null, "content": []}`, "a refusal has the one key"},
		"a version that is none":          {`{"version": 3, "xmldecl": null, "content": []}`, "version"},
		"a key left out":                  {`{"version": 1, "content": []}`, `has no "xmldecl"`},
		"a key the form has not":          {`{"version": 1, "xmldecl": null, "content": [], "doctype": "x"}`, `"doctype"`},
		"a standalone that is none":       {`{"version": 1, "xmldecl": {"version": "1.0", "encoding": null, "standalone": "maybe"}, "content": []}`, "standalone"},
		"a type that is none":             {tree(`{"type": "SQL-INTEGER", "value": 1}`), "SQL-INTEGER is no atomic type"},
		"an element with no attributes":   {tree(`{"element": {"uri": "", "prefix": "", "local": "a"}, "content": []}`), `has no "attributes"`},
		"a node of no kind":               {tree(`{"text": "a"}`), "is no node"},
		"an integer out of its type":      {tree(`{"type": "SQL-TINYINT", "value": 128}`), "128"},
		"an integer with a fraction":      {tree(`{"type": "SQL-INT", "value": 1.0}`), "1.0"},
		"an integer with an exponent":     {tree(`{"type": "SQL-INT", "value": 1e2}`), "1e2"},
		"a 64-bit integer as a number":    {tree(`{"type": "SQL-BIGINT", "value": 1}`), "a string"},
		"a small integer as a string":     {tree(`{"type": "SQL-INT", "value": "1"}`), "a number"},
		"a negative zero integer":         {tree(`{"type": "SQL-INT", "value": -0}`), "-0"},
		"a long with a leading zero":      {tree(`{"type": "SQL-BIGINT", "value": "01"}`), "01"},
		"a long with a plus":              {tree(`{"type": "SQL-BIGINT", "value": "+1"}`), "+1"},
		"an unsigned long below zero":     {tree(`{"type": "XSD-UNSIGNEDLONG", "value": "-1"}`), "-1"},
		"a double as a number":            {tree(`{"type": "SQL-FLOAT", "value": 1.5}`), "a string"},
		"a double past the type":          {tree(`{"type": "SQL-FLOAT", "value": "1e999"}`), "Infinity"},
		"a real past the type":            {tree(`{"type": "SQL-REAL", "value": "1e39"}`), "Infinity"},
		"an infinity by another name":     {tree(`{"type": "SQL-FLOAT", "value": "+Inf"}`), "+Inf"},
		"a NaN by another name":           {tree(`{"type": "SQL-FLOAT", "value": "nan"}`), "nan"},
		"a double in hexadecimal":         {tree(`{"type": "SQL-FLOAT", "value": "0x1p-2"}`), "0x1p-2"},
		"bytes in lower case":             {tree(`{"type": "SQL-BINARY", "value": "ab"}`), "upper case"},
		"half a byte":                     {tree(`{"type": "SQL-BINARY", "value": "ABC"}`), "ABC"},
		"a UUID of 15 bytes":              {tree(`{"type": "SQL-UUID", "value": "000102030405060708090A0B0C0D0E"}`), "16 bytes"},
		"a boolean as a number":           {tree(`{"type": "XSD-BOOLEAN", "value": 1}`), "true or false"},
		"a decimal's value as a number":   {tree(`{"type": "SQL-DECIMAL", "value": {"precision": 1, "scale": 0, "negative": false, "value": 1}}`), "a string"},
		"a decimal's value past 16 bytes": {tree(`{"type": "SQL-DECIMAL", "value": {"precision": 1, "scale": 0, "negative": false, "value": "340282366920938463463374607431768211456"}}`), "16 bytes"},
		"a date offset with a time":       {tree(`{"type": "XSD-DATEOFFSET", "value": {"precision": 0, "time": "0", "date": 1, "timezone": 0}}`), `its keys are "date", "timezone"`},
		"a time as a number":              {tree(`{"type": "XSD-TIME2", "value": {"precision": 0, "time": 1, "date": 1}}`), "a string"},
		"an unpaired surrogate":           {tree(`{"type": "SQL-NVARCHAR", "value": "\ud800"}`), "surrogate"},
	} {
		t.Run(name, func(t *testing.T) {
			e, err := parseExpected([]byte(c.form))
			if err == nil {
				got, _ := encodeTree(e.tree)
				t.Fatalf("read, as\n%s", got)
			}
			if !strings.Contains(err.Error(), c.says) {
				t.Fatalf("the error does not say %q: %v", c.says, err)
			}
		})
	}
}

// A tree the decoder could return that holds a value of the wrong Go type is
// not written: the table of Value's comment is the rule.
func TestATreeThatBreaksTheTableIsNotWritten(t *testing.T) {
	for name, v := range map[string]Value{
		"an int for SQL-INT":        {SQLInt, 1},
		"a string for SQL-BIGINT":   {SQLBigInt, "1"},
		"a pointer for a decimal":   {SQLDecimal, &Decimal{1, 0, false, big.NewInt(1)}},
		"a decimal with no integer": {SQLDecimal, Decimal{1, 0, false, nil}},
		"a type that is none":       {Type(0x15), int32(1)},
		"a time for a date offset":  {XSDDateOffset, DateTimeOffset{1, 1, 1, 0}},
		"a date for a time offset":  {XSDTimeOffset, DateTimeOffset{1, 1, 1, 0}},
		"text that is not UTF-8":    {SQLNVarChar, "\xff"},
	} {
		t.Run(name, func(t *testing.T) {
			if written, err := encodeTree(&Document{Version: 1, Content: []Node{v}}); err == nil {
				t.Fatalf("written, as\n%s", written)
			}
		})
	}
	if written, err := encodeTree(&Document{Version: 3}); err == nil {
		t.Fatalf("a version 3 is written, as\n%s", written)
	}
	if written, err := encodeTree(nil); err == nil {
		t.Fatalf("no tree is written, as\n%s", written)
	}
}
