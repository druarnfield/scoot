package binxml

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"ssas-documents/bxml"
)

const raisedItems = 25

// agrees says whether a reader's answer is the one the case expects.
func agrees(c Case, d *bxml.Document, err error) bool {
	if c.Tree == nil {
		return err != nil
	}
	return err == nil && bytes.Equal(d.JSON(), c.JSON())
}

func depth(nodes []bxml.Node) int {
	most := 0
	for _, n := range nodes {
		if e, ok := n.(*bxml.Element); ok {
			if d := 1 + depth(e.Content); d > most {
				most = d
			}
		}
	}
	return most
}

// Every case is well named, said something of, within the sizes the page
// sets, and read by the module's reader as it expects.
func TestCases(t *testing.T) {
	cases := Cases()
	name := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	seen := map[string]bool{}
	seenBytes := map[string]string{}
	used := map[string]bool{}
	total := 0
	for _, c := range cases {
		if !name.MatchString(c.Name) {
			t.Errorf("%s: not a name of lower-case letters, digits and hyphens", c.Name)
		}
		if seen[c.Name] {
			t.Errorf("%s: name used twice", c.Name)
		}
		seen[c.Name] = true
		if other, ok := seenBytes[string(c.Document)]; ok {
			t.Errorf("%s: the same document as %s", c.Name, other)
		}
		seenBytes[string(c.Document)] = c.Name
		if c.Tries == "" || c.Rests == "" || c.Group == "" {
			t.Errorf("%s: nothing said of what it tries, rests on or belongs to", c.Name)
		}
		if (c.Tree == nil) != (c.Refused != "") {
			t.Errorf("%s: a case has a tree or a reason for its refusal, and not both", c.Name)
		}
		for _, id := range c.Raised {
			used[id] = true
			if n, err := strconv.Atoi(strings.TrimPrefix(id, "R")); err != nil || n < 1 || n > raisedItems {
				t.Errorf("%s: raised item %q is not one of R1..R%d", c.Name, id, raisedItems)
			}
		}
		js := c.JSON()
		if len(c.Document) > 1<<20 || len(js) > 1<<20 {
			t.Errorf("%s: a file over 1 MiB", c.Name)
		}
		total += len(c.Document) + len(js)
		if c.Tree != nil {
			if d := depth(c.Tree.Content); d > 100 {
				t.Errorf("%s: elements nest %d deep", c.Name, d)
			}
		}
		d, err := bxml.Decode(c.Document)
		switch {
		case c.Tree == nil && err == nil:
			t.Errorf("%s: the reader reads it, and the case expects a refusal: %s", c.Name, c.Refused)
		case c.Tree != nil && err != nil:
			t.Errorf("%s: the reader refuses it: %v", c.Name, err)
		case c.Tree != nil && !bytes.Equal(d.JSON(), js):
			t.Errorf("%s: the reader's tree is not the expected one:\n%s\n%s", c.Name, d.JSON(), js)
		}
	}
	if total > 8<<20 {
		t.Errorf("the cases are %d bytes together, over 8 MiB", total)
	}
	for i := 1; i <= raisedItems; i++ {
		id := fmt.Sprintf("R%d", i)
		if noCase := id == rSSASTypes || id == rMetadataRule || id == rOtherXMLNS || id == rAtUse || id == rOddDeclarations; !used[id] && !noCase {
			t.Errorf("no case rests on %s", id)
		}
	}
	again := Cases()
	for i, c := range cases {
		if !bytes.Equal(c.Document, again[i].Document) || !bytes.Equal(c.JSON(), again[i].JSON()) {
			t.Errorf("%s: not the same bytes on a second call", c.Name)
		}
	}
	t.Logf("%d cases, %d bytes", len(cases), total)
}

// The JSON of every case has the form the page gives: checked here by a
// reading of the JSON that shares nothing with the code that wrote it.
func TestJSONForm(t *testing.T) {
	for _, c := range Cases() {
		js := c.JSON()
		for _, b := range js {
			if b >= 0x7F || b < 0x20 && b != '\n' {
				t.Fatalf("%s: a byte %02X in the JSON", c.Name, b)
			}
		}
		dec := json.NewDecoder(bytes.NewReader(js))
		dec.UseNumber()
		var v map[string]any
		if err := dec.Decode(&v); err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		if dec.More() {
			t.Errorf("%s: more than one JSON value", c.Name)
		}
		if c.Tree == nil {
			if s, ok := v["refused"].(string); !ok || len(v) != 1 || s == "" {
				t.Errorf("%s: a refusal is one key, refused, and a string", c.Name)
			}
			continue
		}
		if err := formDocument(v); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
	}
}

func keys(m map[string]any, want ...string) error {
	if len(m) != len(want) {
		return fmt.Errorf("an object of %d keys where %v are expected", len(m), want)
	}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			return fmt.Errorf("no key %q", k)
		}
	}
	return nil
}

func formDocument(v map[string]any) error {
	if err := keys(v, "version", "xmldecl", "content"); err != nil {
		return err
	}
	if n, ok := v["version"].(json.Number); !ok || n != "1" && n != "2" {
		return fmt.Errorf("version is %v", v["version"])
	}
	if x := v["xmldecl"]; x != nil {
		m, ok := x.(map[string]any)
		if !ok {
			return fmt.Errorf("xmldecl is no object")
		}
		if err := keys(m, "version", "encoding", "standalone"); err != nil {
			return err
		}
		if _, ok := m["version"].(string); !ok {
			return fmt.Errorf("xmldecl's version is no string")
		}
		if _, ok := m["encoding"].(string); !ok && m["encoding"] != nil {
			return fmt.Errorf("xmldecl's encoding is no string and not null")
		}
		if s, _ := m["standalone"].(string); s != "unspecified" && s != "yes" && s != "no" {
			return fmt.Errorf("standalone is %v", m["standalone"])
		}
	}
	return formNodes(v["content"])
}

func formNodes(v any) error {
	list, ok := v.([]any)
	if !ok {
		return fmt.Errorf("content is no array")
	}
	for _, n := range list {
		m, ok := n.(map[string]any)
		if !ok {
			return fmt.Errorf("a node is no object")
		}
		var err error
		switch {
		case m["element"] != nil:
			if err = keys(m, "element", "attributes", "content"); err != nil {
				return err
			}
			if err = formQName(m["element"]); err != nil {
				return err
			}
			attrs, ok := m["attributes"].([]any)
			if !ok {
				return fmt.Errorf("attributes is no array")
			}
			for _, a := range attrs {
				am, ok := a.(map[string]any)
				if !ok {
					return fmt.Errorf("an attribute is no object")
				}
				if err = keys(am, "name", "values"); err != nil {
					return err
				}
				if err = formQName(am["name"]); err != nil {
					return err
				}
				vs, ok := am["values"].([]any)
				if !ok {
					return fmt.Errorf("values is no array")
				}
				for _, val := range vs {
					vm, ok := val.(map[string]any)
					if !ok {
						return fmt.Errorf("a value is no object")
					}
					if err = formValue(vm); err != nil {
						return err
					}
				}
			}
			err = formNodes(m["content"])
		case m["type"] != nil:
			err = formValue(m)
		case m["cdata"] != nil:
			err = formStrings(m, "cdata")
		case m["comment"] != nil:
			err = formStrings(m, "comment")
		case m["pi"] != nil:
			err = formStrings(m, "pi", "data")
		default:
			err = fmt.Errorf("a node of no kind: %v", m)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func formStrings(m map[string]any, want ...string) error {
	if err := keys(m, want...); err != nil {
		return err
	}
	for _, k := range want {
		if _, ok := m[k].(string); !ok {
			return fmt.Errorf("%s is no string", k)
		}
	}
	return nil
}

func formQName(v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("a qname is no object")
	}
	return formStrings(m, "uri", "prefix", "local")
}

var (
	integer = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)
	hex     = regexp.MustCompile(`^([0-9A-F][0-9A-F])*$`)
	decimal = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
)

// number checks a JSON number that is an integer between two bounds.
func number(v any, least, most float64) error {
	n, ok := v.(json.Number)
	if !ok || !integer.MatchString(string(n)) {
		return fmt.Errorf("%v is no integer written as a number", v)
	}
	f, _ := n.Float64()
	if f < least || f > most {
		return fmt.Errorf("%v is outside %v to %v", v, least, most)
	}
	return nil
}

// digits checks a JSON string of an integer's decimal digits.
func digits(v any) error {
	s, ok := v.(string)
	if !ok || !integer.MatchString(s) {
		return fmt.Errorf("%v is no integer written as a string", v)
	}
	return nil
}

func object(v any, want ...string) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%v is no object", v)
	}
	return m, keys(m, want...)
}

func numbers(v any, want ...string) error {
	m, err := object(v, want...)
	if err != nil {
		return err
	}
	for _, k := range want {
		if err := number(m[k], -math.MaxUint32, math.MaxUint32); err != nil {
			return err
		}
	}
	return nil
}

func formValue(m map[string]any) error {
	if err := keys(m, "type", "value"); err != nil {
		return err
	}
	typ, _ := m["type"].(string)
	v := m["value"]
	fail := func(err error) error {
		if err != nil {
			return fmt.Errorf("%s: %v", typ, err)
		}
		return nil
	}
	switch typ {
	case "SQL-TINYINT":
		return fail(number(v, -128, 127))
	case "SQL-SMALLINT":
		return fail(number(v, -32768, 32767))
	case "SQL-INT", "SQL-SMALLMONEY":
		return fail(number(v, math.MinInt32, math.MaxInt32))
	case "XSD-BYTE", "SQL-BIT":
		return fail(number(v, 0, 255))
	case "XSD-UNSIGNEDSHORT":
		return fail(number(v, 0, 65535))
	case "XSD-UNSIGNEDINT":
		return fail(number(v, 0, math.MaxUint32))
	case "XSD-DATE2":
		return fail(number(v, 0, 1<<24-1))
	case "SQL-BIGINT", "SQL-MONEY":
		if err := digits(v); err != nil {
			return fail(err)
		}
		_, err := strconv.ParseInt(v.(string), 10, 64)
		return fail(err)
	case "XSD-UNSIGNEDLONG":
		if err := digits(v); err != nil {
			return fail(err)
		}
		_, err := strconv.ParseUint(v.(string), 10, 64)
		return fail(err)
	case "XSD-BOOLEAN":
		if _, ok := v.(bool); !ok {
			return fail(fmt.Errorf("%v is not true or false", v))
		}
	case "SQL-REAL", "SQL-FLOAT":
		s, ok := v.(string)
		if !ok {
			return fail(fmt.Errorf("%v is no string", v))
		}
		if s == "NaN" || s == "Infinity" || s == "-Infinity" {
			return nil
		}
		if !decimal.MatchString(s) {
			return fail(fmt.Errorf("%q is no decimal number", s))
		}
		bits := 64
		if typ == "SQL-REAL" {
			bits = 32
		}
		if _, err := strconv.ParseFloat(s, bits); err != nil {
			return fail(err)
		}
	case "SQL-DECIMAL", "SQL-NUMERIC", "XSD-DECIMAL":
		d, err := object(v, "precision", "scale", "negative", "value")
		if err != nil {
			return fail(err)
		}
		if err := number(d["precision"], 0, 255); err != nil {
			return fail(err)
		}
		if err := number(d["scale"], 0, 255); err != nil {
			return fail(err)
		}
		if _, ok := d["negative"].(bool); !ok {
			return fail(fmt.Errorf("negative is not true or false"))
		}
		if s, ok := d["value"].(string); !ok || !integer.MatchString(s) || strings.HasPrefix(s, "-") {
			return fail(fmt.Errorf("value %v is no stored integer", d["value"]))
		}
	case "SQL-NVARCHAR", "SQL-NCHAR", "SQL-NTEXT":
		if _, ok := v.(string); !ok {
			return fail(fmt.Errorf("%v is no string", v))
		}
	case "SQL-CHAR", "SQL-VARCHAR", "SQL-TEXT":
		d, err := object(v, "codepage", "bytes")
		if err != nil {
			return fail(err)
		}
		if err := number(d["codepage"], 0, math.MaxUint32); err != nil {
			return fail(err)
		}
		if s, ok := d["bytes"].(string); !ok || !hex.MatchString(s) {
			return fail(fmt.Errorf("bytes %v is no hexadecimal", d["bytes"]))
		}
	case "SQL-VARBINARY", "SQL-BINARY", "SQL-IMAGE", "SQL-UDT", "XSD-BINHEX", "XSD-BASE64", "SQL-UUID":
		s, ok := v.(string)
		if !ok || !hex.MatchString(s) || typ == "SQL-UUID" && len(s) != 32 {
			return fail(fmt.Errorf("%v is no hexadecimal of the type's size", v))
		}
	case "SQL-DATETIME", "SQL-SMALLDATETIME":
		return fail(numbers(v, "dayticks", "timeticks"))
	case "XSD-DATE":
		return fail(numbers(v, "year", "month", "day", "timezoneadj"))
	case "XSD-DATETIME":
		return fail(numbers(v, "year", "month", "day", "hour", "minutes", "seconds", "milliseconds"))
	case "XSD-TIME":
		return fail(numbers(v, "hour", "minutes", "seconds", "milliseconds"))
	case "XSD-DATETIME2", "XSD-TIME2", "XSD-DATETIMEOFFSET", "XSD-DATEOFFSET", "XSD-TIMEOFFSET":
		want := map[string][]string{
			"XSD-DATETIME2":      {"precision", "time", "date"},
			"XSD-TIME2":          {"precision", "time", "date"},
			"XSD-DATETIMEOFFSET": {"precision", "time", "date", "timezone"},
			"XSD-DATEOFFSET":     {"date", "timezone"},
			"XSD-TIMEOFFSET":     {"precision", "time", "timezone"},
		}[typ]
		d, err := object(v, want...)
		if err != nil {
			return fail(err)
		}
		for _, k := range want {
			if k == "time" {
				err = digits(d[k])
			} else {
				err = number(d[k], -32768, 1<<24-1)
			}
			if err != nil {
				return fail(err)
			}
		}
	case "XSD-QNAME":
		return fail(formQName(v))
	default:
		return fmt.Errorf("no type %q", typ)
	}
	return nil
}

// wrongReaders returns every wrong reader by the name of its mistake.
func wrongReaders() map[string]bxml.Wrong {
	out := map[string]bxml.Wrong{}
	typ := reflect.TypeOf(bxml.Wrong{})
	for i := 0; i < typ.NumField(); i++ {
		var w bxml.Wrong
		reflect.ValueOf(&w).Elem().Field(i).SetBool(true)
		out[typ.Field(i).Name] = w
	}
	return out
}

// caught returns, for each wrong reader, the cases it does not answer as
// they expect.
func caught() map[string][]Case {
	out := map[string][]Case{}
	cases := Cases()
	for name, w := range wrongReaders() {
		out[name] = nil
		for _, c := range cases {
			d, err := bxml.DecodeWrong(c.Document, w)
			if !agrees(c, d, err) {
				out[name] = append(out[name], c)
			}
		}
	}
	return out
}

// Each wrong reader fails a case: no mistake the module can make on
// purpose passes every case.
func TestWrongReaders(t *testing.T) {
	for name, cs := range caught() {
		if len(cs) == 0 {
			t.Errorf("the wrong reader %s passes every case", name)
		}
	}
}

// readings names, for each raised thing, the wrong readers that take the
// other reading of it.
var readings = map[string][]string{
	rWideMB:         {"MBMinimal"},
	rExtensionPlace: {"ExtensionFirst", "CDataExtension"},
	rDateZone:       {"ZoneBalanced", "Zone14"},
	rDateTimeYear:   {"DateTimeAnyYear"},
	rTicks:          {"NoTicksLimit", "TicksUnderDay"},
	rTime2Date:      {"Time2AnyDate"},
	rIgnored:        {"IgnoredChecked", "IgnoredPrecision"},
	rDecimal:        {"PrecisionZero", "DecimalFits", "Precision39"},
	rDeclaration:    {"DeclByEmptyNames", "DeclNotMapping", "DeclByXmlnsStart"},
	rEmptyName:      {"EmptyLocal", "EmptyTarget", "EmptyNameDef"},
	rSameAttribute:  {"SameAttribute"},
	rSplitPair:      {"CDataJoinedCheck"},
	rPITarget:       {"PITargetQName"},
	rTimeOrder:      {"TimeBigEndian"},
	rCodeUnits:      {"LengthInChars"},
	rAnyCharacter:   {"XMLChars", "StripBOM"},
	rQNameValue:     {"QNameValueRules"},
	rEndAttributes:  {"EndAttrsAlone"},
	rOneElement:     {"PrefixInherited", "EmptyPrefixMapped"},
	rNoValueDecl:    {"NoValueDecl"},
}

// A case that a reader of the other reading answers differently names the
// raised thing, and each raised thing with a reading has such a case.
func TestRaised(t *testing.T) {
	all := caught()
	for id, names := range readings {
		found := false
		for _, name := range names {
			cs, ok := all[name]
			if !ok {
				t.Fatalf("no wrong reader %s", name)
			}
			for _, c := range cs {
				found = true
				if !strings.Contains(" "+strings.Join(c.Raised, " ")+" ", " "+id+" ") {
					t.Errorf("%s: the wrong reader %s answers it differently, and it does not name %s", c.Name, name, id)
				}
			}
		}
		if !found {
			t.Errorf("%s: no case is answered differently under its other reading", id)
		}
	}
}

// The reader gives an answer, and no panic, for every case cut short at
// every length and for every case with one byte changed.
func TestReaderStands(t *testing.T) {
	for _, c := range Cases() {
		doc := c.Document
		if len(doc) > 600 {
			doc = doc[:600]
		}
		for n := 0; n <= len(doc); n++ {
			bxml.Decode(doc[:n])
		}
		for i := range doc {
			p := append([]byte{}, doc...)
			for _, b := range []byte{0x00, 0x7F, 0x80, 0xFF, p[i] + 1} {
				p[i] = b
				bxml.Decode(p)
			}
		}
	}
}

// With LIST set, the tables of the cases and of the wrong readers are
// printed: LIST=cases, LIST=wrong or LIST=raised.
func TestList(t *testing.T) {
	esc := func(s string) string { return strings.ReplaceAll(s, "|", "\\|") }
	switch os.Getenv("LIST") {
	case "cases":
		group := ""
		for _, c := range Cases() {
			if c.Group != group {
				group = c.Group
				fmt.Printf("\n### %s\n\n| Case | Expects | What it tries | Rests on | Raised |\n|---|---|---|---|---|\n", group)
			}
			raised, expects := "–", "a tree"
			if len(c.Raised) > 0 {
				raised = strings.Join(c.Raised, ", ")
			}
			if c.Tree == nil {
				expects = "a refusal"
			}
			fmt.Printf("| `%s` | %s | %s | %s | %s |\n", c.Name, expects, esc(c.Tries), c.Rests, raised)
		}
	case "wrong":
		all := caught()
		typ := reflect.TypeOf(bxml.Wrong{})
		src, _ := os.ReadFile("../bxml/reader.go")
		for i := 0; i < typ.NumField(); i++ {
			name := typ.Field(i).Name
			m := regexp.MustCompile(`(?m)^\s*` + name + `\s+bool // (.*)$`).FindSubmatch(src)
			cs := all[name]
			var names []string
			for _, c := range cs {
				names = append(names, "`"+c.Name+"`")
			}
			sort.Strings(names)
			if len(names) > 3 {
				names = append(names[:3], "…")
			}
			fmt.Printf("| %s | %d | %s |\n", m[1], len(cs), strings.Join(names, ", "))
		}
	case "raised":
		by := map[string][]string{}
		for _, c := range Cases() {
			for _, id := range c.Raised {
				by[id] = append(by[id], "`"+c.Name+"`")
			}
		}
		for i := 1; i <= raisedItems; i++ {
			id := fmt.Sprintf("R%d", i)
			fmt.Printf("%s (%d): %s\n\n", id, len(by[id]), strings.Join(by[id], ", "))
		}
	}
}

// With LIST=unmoved, the cases that name a raised thing and that no reader
// of its other reading answers differently are printed.
func TestUnmoved(t *testing.T) {
	if os.Getenv("LIST") != "unmoved" {
		return
	}
	all := caught()
	for _, c := range Cases() {
		for _, id := range c.Raised {
			moved := false
			for _, name := range readings[id] {
				for _, o := range all[name] {
					moved = moved || o.Name == c.Name
				}
			}
			if !moved {
				fmt.Printf("%s %s\n", id, c.Name)
			}
		}
	}
}
