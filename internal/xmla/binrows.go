package xmla

// A throwaway rowset reader over binary XML, for ticket #572: the second
// reader path, as far as reading a rowset to the cells the text reader
// gives. It reads the schema block, then a row at a time.

import (
	"fmt"
	"io"
	"strconv"
)

// binRows is the rowset of one statement, read from binary XML.
type binRows struct {
	r     *binReader
	cols  []Column
	names []string // the element that carries each column
	row   []Value
	n     int

	// Types counts the atoms read for cells, by token byte.
	Types [256]int
	// Rendered counts typed atoms printed as text for a column that
	// declares a string.
	Rendered int
	// Valueless counts cells that held no atomic value.
	Valueless int

	ahead     binKind // a token read and not yet used
	haveAhead bool
	buf       []byte
}

// binFault is what the server said in place of a rowset, or among its rows.
type binFault struct{ Text string }

func (f *binFault) Error() string { return "the server refused the statement: " + f.Text }

func (b *binRows) next() (binKind, error) {
	if b.haveAhead {
		b.haveAhead = false
		return b.ahead, nil
	}
	return b.r.Next()
}

// attributes reads an element's attributes, if it has any, and calls have
// with each one's name and value.
func (b *binRows) attributes(have func(name *binName, value string)) error {
	k, err := b.next()
	if err != nil {
		return err
	}
	if k != binAttr {
		b.ahead, b.haveAhead = k, true
		return nil
	}
	for {
		name, value := b.r.Name, ""
		for {
			if k, err = b.r.Next(); err != nil {
				return err
			}
			if k != binValue {
				break
			}
			value += atomText(&b.r.Atom)
		}
		if have != nil {
			have(name, value)
		}
		switch k {
		case binAttr:
		case binEndAttrs:
			return nil
		default:
			return b.r.errorf("attributes are followed by token kind %d", k)
		}
	}
}

// atomText prints an atom, for an attribute's value or a message.
func atomText(a *binAtom) string {
	switch a.Type {
	case bxNChar, bxNVarChar, bxNText, bxCData:
		return string(a.Text)
	case bxTinyInt, bxSmallInt, bxInt, bxBigInt:
		return strconv.FormatInt(a.I, 10)
	case bxByte, bxUnsignedShort, bxUnsignedInt, bxUnsignedLong:
		return strconv.FormatUint(a.U, 10)
	case bxBoolean, bxBit:
		return strconv.FormatBool(a.I != 0)
	case bxFloat, bxReal:
		return strconv.FormatFloat(a.F, 'g', -1, 64)
	case bxMoney, bxSmallMoney:
		return string(appendMoney(nil, a.I))
	case bxDateTime, bxSmallDateTime, bxXSDDateTime:
		return a.Time.Format("2006-01-02T15:04:05.999999999")
	case bxQName:
		return a.QName.Prefix + ":" + a.QName.Local
	}
	return fmt.Sprintf("%s(% x)", bxTokenName(a.Type), a.Bytes)
}

// appendMoney prints a money value, an integer of ten-thousandths, as a
// decimal with no trailing zeros.
func appendMoney(dst []byte, v int64) []byte {
	u := uint64(v)
	if v < 0 {
		dst = append(dst, '-')
		u = -u
	}
	dst = strconv.AppendUint(dst, u/10000, 10)
	frac := u % 10000
	if frac == 0 {
		return dst
	}
	digits := [4]byte{byte('0' + frac/1000), byte('0' + frac/100%10), byte('0' + frac/10%10), byte('0' + frac%10)}
	n := 4
	for digits[n-1] == '0' {
		n--
	}
	dst = append(dst, '.')
	return append(dst, digits[:n]...)
}

// text reads an element's content as text, through its end.
func (b *binRows) text() (string, error) {
	s := ""
	depth := 1
	for depth > 0 {
		k, err := b.next()
		if err != nil {
			return "", err
		}
		switch k {
		case binStart:
			depth++
		case binEnd:
			depth--
		case binValue, binCData:
			s += atomText(&b.r.Atom)
		case binEOF:
			return "", io.ErrUnexpectedEOF
		}
	}
	return s, nil
}

// fault reads a Fault or an Exception and what follows it, and returns what
// the server said.
func (b *binRows) fault() error {
	said := ""
	for {
		k, err := b.next()
		if err != nil {
			return err
		}
		switch k {
		case binEOF:
			return &binFault{Text: said}
		case binStart:
			local := b.r.Name.Local
			if err := b.attributes(func(name *binName, value string) {
				if local == "Error" && name.Local == "Description" && said == "" {
					said = value
				}
			}); err != nil {
				return err
			}
		case binValue:
		}
	}
}

// readBinRowset reads the head of a binary XML response, through the schema
// block. The rows it returns read the rest.
func readBinRowset(r io.Reader) (*binRows, error) {
	b := &binRows{r: newBinReader(r)}
	inRowType, inSchema, schemaDepth, depth := false, false, 0, 0
	for {
		k, err := b.next()
		if err != nil {
			return nil, err
		}
		switch k {
		case binEOF:
			return nil, responseError("the server's reply holds no rowset")
		case binEnd:
			depth--
			if inSchema && depth < schemaDepth {
				if b.cols == nil {
					return nil, responseError("the schema block declares no row type")
				}
				b.row = make([]Value, len(b.cols))
				return b, nil
			}
		case binStart:
			depth++
			name := b.r.Name
			switch {
			case name.Local == "Fault" && name.URI == nsSOAP, name.Local == "Exception" || name.Local == "Messages":
				if err := b.attributes(nil); err != nil {
					return nil, err
				}
				return nil, b.fault()
			case name.Local == "root" && name.URI == nsCellset:
				return nil, responseError("the server answered with a cellset")
			case name.Local == "schema" && name.URI == nsSchema && !inSchema:
				inSchema, schemaDepth = true, depth
			}
			var field, element, typ, typeName string
			if err := b.attributes(func(a *binName, value string) {
				switch {
				case a.Local == "field" && a.URI == "urn:schemas-microsoft-com:xml-sql":
					field = value
				case a.Local == "name" && a.URI == "":
					element, typeName = value, value
				case a.Local == "type" && a.URI == "":
					typ = value
				}
			}); err != nil {
				return nil, err
			}
			if !inSchema {
				continue
			}
			switch name.Local {
			case "complexType":
				inRowType = typeName == "row"
				if inRowType {
					b.cols, b.names = []Column{}, []string{}
				}
			case "element":
				if inRowType && depth == schemaDepth+3 {
					col := Column{Name: field, Type: kindOf(typ), XSDType: typ}
					if field == "" {
						col.Name = element
					}
					b.cols = append(b.cols, col)
					b.names = append(b.names, element)
				}
			}
		}
	}
}

// Next reads the next row into b.row and reports whether there was one.
func (b *binRows) Next() (bool, error) {
	k, err := b.next()
	if err != nil {
		return false, err
	}
	for k == binEnd {
		// The elements the head opened close after the last row.
		if k, err = b.next(); err != nil {
			return false, err
		}
	}
	if k == binEOF {
		return false, nil
	}
	if k != binStart {
		return false, b.r.errorf("token kind %d where a row begins", k)
	}
	if b.r.Name.Local != "row" {
		if local := b.r.Name.Local; local == "Exception" || local == "Messages" || local == "Fault" {
			if err := b.attributes(nil); err != nil {
				return false, err
			}
			return false, b.fault()
		}
		return false, responseError("an element, %s, follows the rows; only rows are read", b.r.Name.Local)
	}
	b.n++
	for i := range b.row {
		b.row[i] = Value{Kind: Null}
	}
	at := 0
	for {
		if k, err = b.r.Next(); err != nil {
			return false, err
		}
		if k == binEnd {
			return true, nil
		}
		if k != binStart {
			return false, b.r.errorf("row %d holds token kind %d where a cell begins", b.n, k)
		}
		i := -1
		for j := range b.names {
			if c := (at + j) % len(b.names); b.names[c] == b.r.Name.Local {
				i = c
				break
			}
		}
		if i < 0 {
			return false, responseError("row %d holds an element, %s, that the schema block does not declare", b.n, b.r.Name.Local)
		}
		at = i + 1
		if err := b.cell(i); err != nil {
			return false, err
		}
	}
}

// cell reads one cell, whose start was just read, into b.row[i].
func (b *binRows) cell(i int) error {
	k, err := b.r.Next()
	if err != nil {
		return err
	}
	null := false
	if k == binAttr {
		b.ahead, b.haveAhead = k, true
		b.haveAhead = false
		// An attribute on a cell: xsi:nil or xsi:type. Read by hand, since
		// the attribute token is already taken.
		for k == binAttr {
			name, value := b.r.Name, ""
			for {
				if k, err = b.r.Next(); err != nil {
					return err
				}
				if k != binValue {
					break
				}
				value += atomText(&b.r.Atom)
			}
			if name.Local == "nil" && (value == "true" || value == "1") {
				null = true
			}
		}
		if k != binEndAttrs {
			return b.r.errorf("a cell's attributes are followed by token kind %d", k)
		}
		if k, err = b.r.Next(); err != nil {
			return err
		}
	}
	kind := b.cols[i].Type
	switch k {
	case binEnd:
		b.Valueless++
		if !null && (kind == String || kind == None) {
			b.row[i] = Value{Kind: String}
		} else if !null {
			return fmt.Errorf("row %d, column %q: a cell of kind %v holds no value", b.n, b.cols[i].Name, kind)
		}
		return nil
	case binValue:
	default:
		if b.r.Name != nil && k == binStart && b.r.Name.Local == "Error" {
			return &binFault{Text: fmt.Sprintf("an error in the cell at row %d, column %q", b.n, b.cols[i].Name)}
		}
		return b.r.errorf("row %d, column %q: a cell holds token kind %d", b.n, b.cols[i].Name, k)
	}
	a := &b.r.Atom
	b.Types[a.Type]++
	v, ok := b.value(kind, a)
	if !ok {
		return fmt.Errorf("row %d, column %q: a cell of declared type %q arrived as %s", b.n, b.cols[i].Name, b.cols[i].XSDType, bxTokenName(a.Type))
	}
	if !null {
		if binPrintUndeclared && kind == None {
			v.Text = b.printed(v)
		}
		b.row[i] = v
	}
	if k, err = b.r.Next(); err != nil {
		return err
	}
	if k != binEnd {
		return b.r.errorf("row %d, column %q: a cell holds more than one value", b.n, b.cols[i].Name)
	}
	return nil
}

// value turns an atom into the Value the text reader gives for the kind. A
// column that declares no type takes each cell's kind from its atom.
func (b *binRows) value(kind Kind, a *binAtom) (Value, bool) {
	switch a.Type {
	case bxBigInt, bxInt, bxSmallInt, bxTinyInt:
		if kind == Int || kind == None {
			return Value{Kind: Int, Int: a.I}, true
		}
	case bxUnsignedInt, bxUnsignedShort, bxByte, bxUnsignedLong:
		if (kind == Int || kind == None) && a.U <= 1<<63-1 {
			return Value{Kind: Int, Int: int64(a.U)}, true
		}
	case bxFloat, bxReal:
		if kind == Float || kind == None {
			return Value{Kind: Float, Float: a.F}, true
		}
	case bxMoney, bxSmallMoney:
		if kind == Decimal || kind == None {
			b.buf = appendMoney(b.buf[:0], a.I)
			return Value{Kind: Decimal, Str: string(b.buf)}, true
		}
	case bxNVarChar, bxNChar, bxNText:
		if kind == String || kind == None || kind == Other {
			return Value{Kind: String, Str: string(a.Text)}, true
		}
	case bxDateTime:
		if kind == Time || kind == None {
			return Value{Kind: Time, Time: a.Time}, true
		}
		if kind == String {
			// A member property of a date in a column that declares
			// xsd:string: the text reply prints it, and so must this.
			b.Rendered++
			return Value{Kind: String, Str: a.Time.Format("2006-01-02T15:04:05.999999")}, true
		}
	case bxBoolean:
		if kind == Bool || kind == None {
			return Value{Kind: Bool, Bool: a.I != 0}, true
		}
	}
	return Value{}, false
}

// binPrintUndeclared has the reader give every cell of a column with no
// declared type a printed text as well, as the text reader keeps the
// server's. For the timing of ticket #573: what printing costs. The text is
// Go's, not the server's spelling.
var binPrintUndeclared bool

func (b *binRows) printed(v Value) string {
	b.buf = b.buf[:0]
	switch v.Kind {
	case Int:
		b.buf = strconv.AppendInt(b.buf, v.Int, 10)
	case Float:
		b.buf = strconv.AppendFloat(b.buf, v.Float, 'E', -1, 64)
	case Time:
		b.buf = v.Time.AppendFormat(b.buf, "2006-01-02T15:04:05.999999")
	case Bool:
		b.buf = strconv.AppendBool(b.buf, v.Bool)
	default:
		return v.Str
	}
	return string(b.buf)
}
