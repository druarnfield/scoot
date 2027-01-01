package xmla

// The comparison of ticket #572: a binary XML reply against the text reply
// to the same statement, the whole document in step, and then the rows as
// the two reader paths give them.

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// ValueStat is how the cells of one pairing of types compared.
type ValueStat struct {
	N, Same  int
	Examples []string // the first few that differ
}

// CellLine is one cell of a small rowset, as each reply carried it.
type CellLine struct {
	Row    int
	Column string // sql:field
	Type   string // the declared type, or the cell's xsi:type with a *
	Text   string // the text reply's printed value; "(absent)" when the row has no element
	Binary string // the binary reply's value, with its token
	Same   bool
	Note   string
}

// SXCompare is what a binary reply and a text reply had in common and not.
type SXCompare struct {
	Elements   int
	Seen       string         // the token histogram
	Header     string         // version and XML declaration
	Names      int            // name definitions
	Flushes    int            // FLUSH-DEFINED-NAME-TOKENS
	Extensions int            // EXTN-TOKEN
	BadUTF16   int            // unpaired surrogates
	Renamed    map[string]int // element or name-attribute pairs that differ, by class
	OnlyText   map[string]int // attributes only the text reply has
	OnlyBinary map[string]int // attributes only the binary reply has
	Namespaces [2]int         // namespace declarations: text, binary
	Values     map[string]*ValueStat
	Structure  []string // what did not line up, first few
	Cells      []CellLine
	Err        error
}

func (c *SXCompare) String() string {
	var s strings.Builder
	fmt.Fprintf(&s, "  binary: %s; %d elements in step; %d names defined, %d flushes, %d extensions, %d unpaired surrogates\n", c.Header, c.Elements, c.Names, c.Flushes, c.Extensions, c.BadUTF16)
	fmt.Fprintf(&s, "  tokens: %s\n", c.Seen)
	fmt.Fprintf(&s, "  namespace declarations: %d in text, %d in binary\n", c.Namespaces[0], c.Namespaces[1])
	line := func(title string, m map[string]int) {
		if len(m) == 0 {
			return
		}
		var keys []string
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			keys[i] = fmt.Sprintf("%s x%d", k, m[k])
		}
		fmt.Fprintf(&s, "  %s: %s\n", title, strings.Join(keys, "; "))
	}
	line("names that differ", c.Renamed)
	line("attributes only in text", c.OnlyText)
	line("attributes only in binary", c.OnlyBinary)
	var keys []string
	for k := range c.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := c.Values[k]
		fmt.Fprintf(&s, "  values, %s: %d, the same %d", k, v.N, v.Same)
		if len(v.Examples) > 0 {
			fmt.Fprintf(&s, "; differ: %s", strings.Join(v.Examples, " | "))
		}
		s.WriteString("\n")
	}
	for _, d := range c.Structure {
		fmt.Fprintf(&s, "  NOT IN STEP: %s\n", d)
	}
	if c.Err != nil {
		fmt.Fprintf(&s, "  STOPPED: %v\n", c.Err)
	}
	return s.String()
}

// Clean reports whether the two documents lined up and every value was the
// same.
func (c *SXCompare) Clean() bool {
	if c.Err != nil || len(c.Structure) > 0 {
		return false
	}
	for _, v := range c.Values {
		if v.Same != v.N {
			return false
		}
	}
	return true
}

type binAttrValue struct {
	name  binName
	value string
	types []byte
}

type stepper struct {
	out      *SXCompare
	r        *binReader
	dec      *xml.Decoder
	ahead    binKind
	have     bool
	keep     bool     // keep every cell
	declared []string // the type each column declares, in the text reply
	fields   []string
	textName map[string]int // the text reply's element for each column
	binName  map[string]int
	row      int
}

func (s *stepper) next() (binKind, error) {
	if s.have {
		s.have = false
		return s.ahead, nil
	}
	return s.r.Next()
}

func (s *stepper) odd(format string, args ...any) {
	if len(s.out.Structure) < 12 {
		s.out.Structure = append(s.out.Structure, fmt.Sprintf(format, args...))
	}
}

// atomExact prints an atom so that nothing of it is lost.
func atomExact(a *binAtom) string {
	name := bxTokenName(a.Type)
	switch a.Type {
	case bxNChar, bxNVarChar, bxNText:
		t := string(a.Text)
		if len(t) > 60 {
			t = fmt.Sprintf("%s… (%d bytes of UTF-8)", t[:40], len(t))
		}
		return fmt.Sprintf("%s %q", name, t)
	case bxFloat, bxReal:
		return fmt.Sprintf("%s %s (bits %016x)", name, strconv.FormatFloat(a.F, 'g', -1, 64), math.Float64bits(a.F))
	case bxDateTime:
		return fmt.Sprintf("%s day %d tick %d = %s", name, a.I, a.U, a.Time.Format("2006-01-02T15:04:05.000000000"))
	case bxDecimal, bxNumeric, bxXSDDecimal:
		return fmt.Sprintf("%s precision %d scale %d negative %v digits % x", name, a.Precision, a.Scale, a.Negative, a.Bytes)
	}
	return name + " " + atomText(a)
}

func ratOf(text string) (*big.Rat, bool) {
	text = strings.TrimSpace(text)
	if r, ok := new(big.Rat).SetString(text); ok {
		return r, true
	}
	if f, ok := parseDouble(text); ok && !math.IsInf(f, 0) && !math.IsNaN(f) {
		return new(big.Rat).SetFloat64(f), true
	}
	return nil, false
}

// sameAtom compares a binary value with the text reply's printed value.
func sameAtom(a *binAtom, text string) (bool, string) {
	trimmed := strings.TrimSpace(text)
	switch a.Type {
	case bxNChar, bxNVarChar, bxNText, bxCData:
		return string(a.Text) == text, ""
	case bxTinyInt, bxSmallInt, bxInt, bxBigInt:
		n, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			if r, ok := ratOf(trimmed); ok {
				return r.Cmp(new(big.Rat).SetInt64(a.I)) == 0, "the text is not printed as an integer"
			}
			return false, "the text is not a number"
		}
		return n == a.I, ""
	case bxByte, bxUnsignedShort, bxUnsignedInt, bxUnsignedLong:
		n, err := strconv.ParseUint(trimmed, 10, 64)
		return err == nil && n == a.U, ""
	case bxFloat, bxReal:
		f, ok := parseDouble(trimmed)
		if !ok {
			return false, "the text is not a double"
		}
		if math.IsNaN(f) && math.IsNaN(a.F) {
			return true, ""
		}
		if math.Float64bits(f) == math.Float64bits(a.F) {
			return true, ""
		}
		if g, err := strconv.ParseFloat(trimmed, 32); a.Type == bxReal && err == nil && float64(float32(g)) == a.F {
			return false, fmt.Sprintf("the same 4-byte real, but the text read as a double is bits %016x", math.Float64bits(f))
		}
		return false, fmt.Sprintf("the text reads as bits %016x", math.Float64bits(f))
	case bxMoney, bxSmallMoney:
		r, ok := ratOf(trimmed)
		if !ok {
			return false, "the text is not a number"
		}
		return r.Cmp(big.NewRat(a.I, 10000)) == 0, ""
	case bxDateTime:
		t, err := parseDateTime(trimmed)
		if err != nil {
			return false, "the text is not a dateTime without a zone"
		}
		if t.Equal(a.Time) {
			return true, ""
		}
		return false, fmt.Sprintf("binary is %v after text", a.Time.Sub(t))
	case bxBoolean, bxBit:
		switch trimmed {
		case "true", "1":
			return a.I != 0, ""
		case "false", "0":
			return a.I == 0, ""
		}
		return false, "the text is not a boolean"
	}
	return false, "no rule for this type"
}

func textAttrKey(n xml.Name) string { return "{" + n.Space + "}" + n.Local }

// head reads the attributes of the binary element just begun.
func (s *stepper) head() ([]binAttrValue, error) {
	k, err := s.next()
	if err != nil {
		return nil, err
	}
	if k != binAttr {
		s.ahead, s.have = k, true
		return nil, nil
	}
	var attrs []binAttrValue
	for {
		a := binAttrValue{name: *s.r.Name}
		for {
			if k, err = s.r.Next(); err != nil {
				return nil, err
			}
			if k != binValue {
				break
			}
			a.value += atomText(&s.r.Atom)
			a.types = append(a.types, s.r.Atom.Type)
		}
		attrs = append(attrs, a)
		switch k {
		case binAttr:
		case binEndAttrs:
			return attrs, nil
		default:
			return nil, s.r.errorf("attributes are followed by token kind %d", k)
		}
	}
}

// element compares one element, whose start both sides have just read.
func (s *stepper) element(t xml.StartElement, parent string) error {
	s.out.Elements++
	name := *s.r.Name
	attrs, err := s.head()
	if err != nil {
		return err
	}
	inRow := parent == "row" && t.Name.Space == nsRowset
	column := -1
	if name.URI != t.Name.Space {
		s.odd("<%s> is in namespace %q in text and %q in binary", t.Name.Local, t.Name.Space, name.URI)
	}
	if name.Local != t.Name.Local {
		if inRow {
			ti, tok := s.textName[t.Name.Local]
			bi, bok := s.binName[name.Local]
			if tok && bok && ti == bi {
				s.out.Renamed["a cell's element: the escaped column name in text, C<ordinal> in binary"]++
			} else {
				s.odd("row %d: text has <%s> (column %d), binary <%s> (column %d)", s.row, t.Name.Local, ti, name.Local, bi)
			}
		} else {
			s.odd("text has <%s> where binary has <%s>", t.Name.Local, name.Local)
		}
	}
	if inRow {
		if i, ok := s.textName[t.Name.Local]; ok {
			column = i
		}
	}

	// Attributes.
	own := ""
	textAttrs := map[string]string{}
	for _, a := range t.Attr {
		if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
			s.out.Namespaces[0]++
			continue
		}
		textAttrs[textAttrKey(a.Name)] = a.Value
		if a.Name.Local == "type" && a.Name.Space == "http://www.w3.org/2001/XMLSchema-instance" {
			own = a.Value
		}
	}
	class := t.Name.Local
	if inRow {
		class = "a cell"
	}
	var field, textElement, binElement, declared string
	for _, a := range attrs {
		if a.name.Local == "" {
			s.out.Namespaces[1]++
			for _, typ := range a.types {
				if typ != bxNChar && typ != bxNVarChar && typ != bxNText {
					s.odd("a namespace declaration's value is %s", bxTokenName(typ))
				}
			}
			continue
		}
		key := "{" + a.name.URI + "}" + a.name.Local
		want, ok := textAttrs[key]
		delete(textAttrs, key)
		switch {
		case !ok:
			s.out.OnlyBinary[key+" on "+class]++
		case want != a.value && t.Name.Local == "element" && a.name.Local == "name":
			s.out.Renamed["the schema block's element name: escaped in text, C<ordinal> in binary"]++
		case want != a.value:
			s.odd("<%s %s>: text %q, binary %q", t.Name.Local, a.name.Local, want, a.value)
		}
		for _, typ := range a.types {
			s.out.value("attribute values as "+bxTokenName(typ), true, "")
		}
		if len(a.types) == 0 {
			s.out.value("attribute values with no atom", want == "", "")
		}
		switch key {
		case "{urn:schemas-microsoft-com:xml-sql}field":
			field = a.value
		case "{}name":
			textElement, binElement = want, a.value
		case "{}type":
			declared = a.value
		}
	}
	for key := range textAttrs {
		s.out.OnlyText[key+" on "+class]++
	}
	if t.Name.Local == "element" && t.Name.Space == nsSchema && field != "" {
		s.textName[textElement] = len(s.fields)
		s.binName[binElement] = len(s.fields)
		s.fields = append(s.fields, field)
		s.declared = append(s.declared, declared)
	}
	if t.Name.Local == "row" && t.Name.Space == nsRowset {
		s.row++
	}

	// Content.
	var atoms []string
	var types []byte
	var last binAtom
	var text strings.Builder
	cdata := false
	for {
		k, err := s.next()
		if err != nil {
			return err
		}
		switch k {
		case binValue, binCData:
			last = s.r.Atom
			last.Text = bytes.Clone(last.Text)
			types = append(types, last.Type)
			cdata = cdata || k == binCData
			if s.keep || len(atoms) == 0 {
				atoms = append(atoms, atomExact(&last))
			}
			if len(types) > 1 {
				last.Text = append([]byte(nil), last.Text...)
			}
			continue
		case binOther:
			continue
		case binStart:
			child, err := s.textStart(&text)
			if err != nil {
				return err
			}
			if child == nil {
				s.odd("binary has a <%s> inside <%s> that text has not", s.r.Name.Local, t.Name.Local)
				return fmt.Errorf("the documents fell out of step")
			}
			if err := s.element(*child, t.Name.Local); err != nil {
				return err
			}
			continue
		case binEOF:
			return io.ErrUnexpectedEOF
		case binEnd:
		}
		break
	}
	// The text side's end.
	if child, err := s.textStart(&text); err != nil {
		return err
	} else if child != nil {
		s.odd("text has a <%s> inside <%s> that binary has not", child.Name.Local, t.Name.Local)
		return fmt.Errorf("the documents fell out of step")
	}

	printed := text.String()
	typeOf := "outside the rows"
	if inRow {
		typeOf = "undeclared, no xsi:type"
		if column >= 0 && s.declared[column] != "" {
			typeOf = "declared " + s.declared[column]
		} else if own != "" {
			typeOf = "undeclared, xsi:type " + own
		}
	}
	same, note := true, ""
	switch {
	case len(types) == 0:
		same = printed == ""
		if inRow || printed != "" {
			s.out.value("no atom, for "+typeOf, same, fmt.Sprintf("text %q", clip(printed)))
		}
	case len(types) == 1:
		same, note = sameAtom(&last, printed)
		key := bxTokenName(types[0]) + ", for " + typeOf
		if cdata {
			key = "CDATA, for " + typeOf
		}
		example := ""
		if !same {
			example = fmt.Sprintf("row %d %s: text %q, binary %s (%s)", s.row, s.columnName(column), clip(printed), atoms[0], note)
		}
		s.out.value(key, same, example)
	default:
		same, note = false, "more than one atom in an element"
		s.out.value("several atoms, for "+typeOf, false, fmt.Sprintf("%d atoms", len(types)))
	}
	if inRow && s.keep {
		typ := typeOf
		s.out.Cells = append(s.out.Cells, CellLine{Row: s.row, Column: s.columnName(column), Type: typ, Text: printed, Binary: strings.Join(atoms, " + "), Same: same, Note: note})
	}
	return nil
}

func clip(s string) string {
	if len(s) > 48 {
		return s[:40] + "…"
	}
	return s
}

func (s *stepper) columnName(i int) string {
	if i < 0 || i >= len(s.fields) {
		return "?"
	}
	return s.fields[i]
}

func (c *SXCompare) value(key string, same bool, example string) {
	v := c.Values[key]
	if v == nil {
		v = &ValueStat{}
		c.Values[key] = v
	}
	v.N++
	if same {
		v.Same++
	} else if len(v.Examples) < 4 && example != "" {
		v.Examples = append(v.Examples, example)
	}
}

// textStart reads the text reply to its next start tag, which it returns,
// or to the end tag of the element it is in, when it returns nil. Character
// data on the way is added to text.
func (s *stepper) textStart(text *strings.Builder) (*xml.StartElement, error) {
	for {
		tok, err := s.dec.Token()
		if err != nil {
			return nil, fmt.Errorf("the text reply: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			c := t.Copy()
			return &c, nil
		case xml.EndElement:
			return nil, nil
		case xml.CharData:
			text.Write(t)
		}
	}
}

// CompareSX reads a binary XML reply and the text reply to the same
// statement in step.
func CompareSX(text, sx []byte, keepCells bool) *SXCompare {
	out := &SXCompare{Renamed: map[string]int{}, OnlyText: map[string]int{}, OnlyBinary: map[string]int{}, Values: map[string]*ValueStat{}}
	s := &stepper{out: out, r: newBinReader(bytes.NewReader(sx)), dec: xml.NewDecoder(bytes.NewReader(text)), keep: keepCells, textName: map[string]int{}, binName: map[string]int{}}
	out.Err = func() error {
		var ignored strings.Builder
		for {
			k, err := s.next()
			if err != nil {
				return err
			}
			switch k {
			case binEOF:
				if start, err := s.textStart(&ignored); start != nil {
					return fmt.Errorf("text has a <%s> after binary has ended", start.Name.Local)
				} else if err == nil {
					return fmt.Errorf("text closes an element after binary has ended")
				} else if !strings.HasSuffix(err.Error(), "EOF") {
					return err
				}
				return nil
			case binStart:
				start, err := s.textStart(&ignored)
				if err != nil {
					return err
				}
				if start == nil {
					return fmt.Errorf("binary has a root element that text has not")
				}
				if err := s.element(*start, ""); err != nil {
					return err
				}
			case binOther:
			default:
				return fmt.Errorf("token kind %d at the document's root", k)
			}
		}
	}()
	out.Seen = histogram(s.r.Seen)
	out.Header = fmt.Sprintf("version %d, %s", s.r.Seen.Version, s.r.Seen.XMLDecl)
	out.Names, out.Flushes, out.Extensions, out.BadUTF16 = s.r.Seen.Names, s.r.Seen.Flushes, len(s.r.Seen.Extension), s.r.Seen.BadUTF16
	return out
}

func histogram(seen binSeen) string {
	var parts []string
	for b, n := range seen.Tokens {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%s x%d", bxTokenName(byte(b)), n))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}

// textRows is scoot's own reader over a text reply held in memory: no
// socket, seal or DIME under it.
func textRows(text []byte) (*Rows, error) {
	return (&Conn{}).readRowset(bytes.NewReader(text))
}

func sameValue(a, b Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case Int:
		return a.Int == b.Int
	case Float:
		return math.Float64bits(a.Float) == math.Float64bits(b.Float) || math.IsNaN(a.Float) && math.IsNaN(b.Float)
	case Decimal:
		x, ok1 := new(big.Rat).SetString(a.Str)
		y, ok2 := new(big.Rat).SetString(b.Str)
		return ok1 && ok2 && x.Cmp(y) == 0
	case String, Other:
		return a.Str == b.Str
	case Time:
		return a.Time.Equal(b.Time)
	case Bool:
		return a.Bool == b.Bool
	}
	return true
}

func showValue(v Value) string {
	switch v.Kind {
	case Int:
		return fmt.Sprintf("int %d", v.Int)
	case Float:
		return fmt.Sprintf("float %v", v.Float)
	case Decimal:
		return "decimal " + v.Str
	case String, Other:
		return fmt.Sprintf("%v %q", v.Kind, clip(v.Str))
	case Time:
		return "time " + v.Time.Format("2006-01-02T15:04:05.000000000")
	case Bool:
		return fmt.Sprintf("bool %v", v.Bool)
	}
	return v.Kind.String()
}

// RowsCompare is how the two reader paths agreed on a rowset.
type RowsCompare struct {
	Columns, Rows, Cells, Differ int
	Examples                     []string
	Types                        string // the atoms the binary rows held
	Valueless, Rendered          int
	TextErr, BinaryErr           error
}

func (c RowsCompare) String() string {
	s := fmt.Sprintf("  the two readers: %d columns, %d rows, %d cells, %d differ; binary cells were %s; %d cells with no atom, %d typed atoms printed for a string column", c.Columns, c.Rows, c.Cells, c.Differ, c.Types, c.Valueless, c.Rendered)
	if len(c.Examples) > 0 {
		s += "\n    " + strings.Join(c.Examples, "\n    ")
	}
	if c.TextErr != nil || c.BinaryErr != nil {
		s += fmt.Sprintf("\n    the text reader ended with: %v\n    the binary reader ended with: %v", c.TextErr, c.BinaryErr)
	}
	return s
}

// CompareRows reads the text reply with scoot's reader and the binary reply
// with the throwaway one, and compares the values each gives a caller.
func CompareRows(text, sx []byte) RowsCompare {
	var out RowsCompare
	tr, terr := textRows(text)
	br, berr := readBinRowset(bytes.NewReader(sx))
	if terr != nil || berr != nil {
		out.TextErr, out.BinaryErr = terr, berr
		return out
	}
	out.Columns = len(tr.cols)
	if len(tr.cols) != len(br.cols) {
		out.Examples = append(out.Examples, fmt.Sprintf("text declares %d columns, binary %d", len(tr.cols), len(br.cols)))
		out.Differ++
		return out
	}
	for i := range tr.cols {
		if tr.cols[i] != br.cols[i] {
			out.Differ++
			out.Examples = append(out.Examples, fmt.Sprintf("column %d: text %+v, binary %+v", i+1, tr.cols[i], br.cols[i]))
		}
	}
	for {
		tmore, terr := tr.next()
		bmore, berr := br.Next()
		if terr != nil || berr != nil || tmore != bmore {
			if terr != nil || berr != nil {
				out.TextErr, out.BinaryErr = terr, berr
			}
			if tmore != bmore {
				out.Differ++
				out.Examples = append(out.Examples, fmt.Sprintf("after row %d text has another row: %v, binary: %v", out.Rows, tmore, bmore))
			}
			break
		}
		if !tmore {
			break
		}
		out.Rows++
		for i := range tr.row {
			out.Cells++
			if !sameValue(tr.row[i], br.row[i]) {
				out.Differ++
				if len(out.Examples) < 8 {
					out.Examples = append(out.Examples, fmt.Sprintf("row %d, %s: text %s, binary %s", out.Rows, tr.cols[i].Name, showValue(tr.row[i]), showValue(br.row[i])))
				}
			}
		}
	}
	var types []string
	for b, n := range br.Types {
		if n > 0 {
			types = append(types, fmt.Sprintf("%s x%d", bxTokenName(byte(b)), n))
		}
	}
	out.Types, out.Valueless, out.Rendered = strings.Join(types, ", "), br.Valueless, br.Rendered
	return out
}

// DrainText and DrainSX read every row of a reply and drop it: what the
// benchmarks time.
func DrainText(text []byte) (int, error) {
	r, err := textRows(text)
	if err != nil {
		return 0, err
	}
	n := 0
	for {
		more, err := r.next()
		if err != nil || !more {
			return n, err
		}
		n++
	}
}

func DrainSX(r io.Reader) (int, error) {
	b, err := readBinRowset(r)
	if err != nil {
		return 0, err
	}
	n := 0
	for {
		more, err := b.Next()
		if err != nil || !more {
			return n, err
		}
		n++
	}
}

// Unxpress decompresses the compression data blocks of a reply.
func Unxpress(raw []byte) ([]byte, error) {
	return io.ReadAll(&xpressReader{r: bytes.NewReader(raw)})
}

var _ = binary.LittleEndian
