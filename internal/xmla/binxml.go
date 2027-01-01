package xmla

// A throwaway reader of binary XML, for ticket #572: the tokens of
// [MS-BINXML] section 2, written from its grammar. It fails on any byte the
// grammar does not define, and counts what it meets, so that a capture can
// show whether the server keeps to the document.

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"time"
	"unicode/utf8"
)

const (
	typeSX       = "application/sx"
	typeSXXpress = "application/sx+xpress"
)

// The token bytes of [MS-BINXML] section 2.
const (
	bxSmallInt       = 0x01
	bxInt            = 0x02
	bxReal           = 0x03
	bxFloat          = 0x04
	bxMoney          = 0x05
	bxBit            = 0x06
	bxTinyInt        = 0x07
	bxBigInt         = 0x08
	bxUUID           = 0x09
	bxDecimal        = 0x0A
	bxNumeric        = 0x0B
	bxBinary         = 0x0C
	bxChar           = 0x0D
	bxNChar          = 0x0E
	bxVarBinary      = 0x0F
	bxVarChar        = 0x10
	bxNVarChar       = 0x11
	bxDateTime       = 0x12
	bxSmallDateTime  = 0x13
	bxSmallMoney     = 0x14
	bxText           = 0x16
	bxImage          = 0x17
	bxNText          = 0x18
	bxUDT            = 0x1B
	bxTimeOffset     = 0x7A
	bxDateTimeOffset = 0x7B
	bxDateOffset     = 0x7C
	bxTime2          = 0x7D
	bxDateTime2      = 0x7E
	bxDate2          = 0x7F
	bxXSDTime        = 0x81
	bxXSDDateTime    = 0x82
	bxXSDDate        = 0x83
	bxBinHex         = 0x84
	bxBase64         = 0x85
	bxBoolean        = 0x86
	bxXSDDecimal     = 0x87
	bxByte           = 0x88
	bxUnsignedShort  = 0x89
	bxUnsignedInt    = 0x8A
	bxUnsignedLong   = 0x8B
	bxQName          = 0x8C
	bxFlush          = 0xE9
	bxExtn           = 0xEA
	bxEndNest        = 0xEB
	bxNest           = 0xEC
	bxQNameDef       = 0xEF
	bxNameDef        = 0xF0
	bxCDataEnd       = 0xF1
	bxCData          = 0xF2
	bxComment        = 0xF3
	bxPI             = 0xF4
	bxEndAttributes  = 0xF5
	bxAttribute      = 0xF6
	bxEndElement     = 0xF7
	bxElement        = 0xF8
	bxSubset         = 0xF9
	bxPublic         = 0xFA
	bxSystem         = 0xFB
	bxDoctypeDecl    = 0xFC
	bxEncoding       = 0xFD
	bxXMLDecl        = 0xFE
)

var bxTokenNames = map[byte]string{
	bxSmallInt: "SQL-SMALLINT", bxInt: "SQL-INT", bxReal: "SQL-REAL", bxFloat: "SQL-FLOAT", bxMoney: "SQL-MONEY",
	bxBit: "SQL-BIT", bxTinyInt: "SQL-TINYINT", bxBigInt: "SQL-BIGINT", bxUUID: "SQL-UUID", bxDecimal: "SQL-DECIMAL",
	bxNumeric: "SQL-NUMERIC", bxBinary: "SQL-BINARY", bxChar: "SQL-CHAR", bxNChar: "SQL-NCHAR", bxVarBinary: "SQL-VARBINARY",
	bxVarChar: "SQL-VARCHAR", bxNVarChar: "SQL-NVARCHAR", bxDateTime: "SQL-DATETIME", bxSmallDateTime: "SQL-SMALLDATETIME",
	bxSmallMoney: "SQL-SMALLMONEY", bxText: "SQL-TEXT", bxImage: "SQL-IMAGE", bxNText: "SQL-NTEXT", bxUDT: "SQL-UDT",
	bxTimeOffset: "XSD-TIMEOFFSET", bxDateTimeOffset: "XSD-DATETIMEOFFSET", bxDateOffset: "XSD-DATEOFFSET",
	bxTime2: "XSD-TIME2", bxDateTime2: "XSD-DATETIME2", bxDate2: "XSD-DATE2", bxXSDTime: "XSD-TIME",
	bxXSDDateTime: "XSD-DATETIME", bxXSDDate: "XSD-DATE", bxBinHex: "XSD-BINHEX", bxBase64: "XSD-BASE64",
	bxBoolean: "XSD-BOOLEAN", bxXSDDecimal: "XSD-DECIMAL", bxByte: "XSD-BYTE", bxUnsignedShort: "XSD-UNSIGNEDSHORT",
	bxUnsignedInt: "XSD-UNSIGNEDINT", bxUnsignedLong: "XSD-UNSIGNEDLONG", bxQName: "XSD-QNAME",
	bxFlush: "FLUSH-DEFINED-NAME-TOKENS", bxExtn: "EXTN-TOKEN", bxEndNest: "ENDNEST-TOKEN", bxNest: "NEST-TOKEN",
	bxQNameDef: "QNAMEDEF-TOKEN", bxNameDef: "NAMEDEF-TOKEN", bxCDataEnd: "CDATAEND-TOKEN", bxCData: "CDATA-TOKEN",
	bxComment: "COMMENT-TOKEN", bxPI: "PI-TOKEN", bxEndAttributes: "ENDATTRIBUTES-TOKEN", bxAttribute: "ATTRIBUTE-TOKEN",
	bxEndElement: "ENDELEMENT-TOKEN", bxElement: "ELEMENT-TOKEN", bxSubset: "SUBSET-TOKEN", bxPublic: "PUBLIC-TOKEN",
	bxSystem: "SYSTEM-TOKEN", bxDoctypeDecl: "DOCTYPEDECL-TOKEN", bxEncoding: "ENCODING-TOKEN", bxXMLDecl: "XMLDECL-TOKEN",
}

// bxTokenName names a token byte as the document does.
func bxTokenName(b byte) string {
	if n, ok := bxTokenNames[b]; ok {
		return n
	}
	return fmt.Sprintf("0x%02X", b)
}

// binKind is what Next read.
type binKind uint8

const (
	binStart    binKind = iota + 1 // an element begins: Name
	binAttr                        // an attribute begins: Name; its values follow
	binEndAttrs                    // the element's attributes have ended
	binEnd                         // an element ends
	binValue                       // an atomic value: Atom
	binCData                       // a CDATA section's text: Atom.Text
	binOther                       // a comment or a processing instruction, not kept
	binEOF
)

// binName is a qname as its definition gave it.
type binName struct{ URI, Prefix, Local string }

// binAtom is one atomic value. Type is its token byte, which says which
// field holds it. Text and Bytes are valid until the next call of Next.
type binAtom struct {
	Type byte
	I    int64   // the signed integers; SQL-MONEY and SQL-SMALLMONEY times 10,000; a boolean or a bit
	U    uint64  // the unsigned integers
	F    float64 // SQL-FLOAT, and SQL-REAL widened
	Text []byte  // a string, as UTF-8
	// Bytes is a binary value; for a date or a decimal, the bytes as they
	// were on the wire.
	Bytes []byte
	Time  time.Time // the date types
	// A decimal: its digits are Mag, least significant byte first.
	Precision, Scale byte
	Negative         bool
	QName            *binName
}

// binSeen counts what a document held.
type binSeen struct {
	Version   byte
	XMLDecl   string // version, encoding and standalone, as written
	Tokens    [256]int
	Names     int // name definitions
	QNames    int // qname definitions
	Flushes   int
	Extension []int // the length of each extension
	BadUTF16  int
}

// binReader reads one binary XML document.
type binReader struct {
	br      *bufio.Reader
	started bool
	off     int64 // bytes read
	names   []string
	qnames  []*binName
	depth   int
	inAttrs bool // an ATTRIBUTE-TOKEN was read and ENDATTRIBUTES-TOKEN not yet
	inCData bool

	Name *binName
	Atom binAtom
	Seen binSeen

	text []byte // the UTF-8 of the last string
	wide []byte // a value longer than the buffer
}

func newBinReader(r io.Reader) *binReader {
	br, ok := r.(*bufio.Reader)
	if !ok || br.Size() < 64<<10 {
		br = bufio.NewReaderSize(r, 64<<10)
	}
	return &binReader{br: br}
}

func (r *binReader) errorf(format string, args ...any) error {
	return fmt.Errorf("binary XML, byte %d: %s", r.off, fmt.Sprintf(format, args...))
}

func unexpectedEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// take returns the next n bytes, valid until the next read.
func (r *binReader) take(n int) ([]byte, error) {
	if n <= r.br.Size() {
		p, err := r.br.Peek(n)
		if err != nil {
			return nil, unexpectedEOF(err)
		}
		_, _ = r.br.Discard(n)
		r.off += int64(n)
		return p, nil
	}
	if cap(r.wide) < n {
		r.wide = make([]byte, n)
	}
	p := r.wide[:n]
	if _, err := io.ReadFull(r.br, p); err != nil {
		return nil, unexpectedEOF(err)
	}
	r.off += int64(n)
	return p, nil
}

func (r *binReader) byte() (byte, error) {
	b, err := r.br.ReadByte()
	if err != nil {
		return 0, unexpectedEOF(err)
	}
	r.off++
	return b, nil
}

// mb32 is the multi-byte integer of 2.3.2: seven bits a byte, least
// significant first, at most five bytes, and it fits a signed 32 bits.
func (r *binReader) mb32() (int, error) {
	var v uint64
	for shift := 0; ; shift += 7 {
		b, err := r.byte()
		if err != nil {
			return 0, err
		}
		v |= uint64(b&0x7F) << shift
		if b < 0x80 {
			break
		}
		if shift == 28 {
			return 0, r.errorf("a multi-byte integer of more than five bytes")
		}
	}
	if v > math.MaxInt32 {
		return 0, r.errorf("a multi-byte integer that does not fit 31 bits")
	}
	return int(v), nil
}

// textdata reads a length in UTF-16 code units and the units, into r.text as
// UTF-8. An unpaired surrogate becomes U+FFFD and is counted.
func (r *binReader) textdata() ([]byte, error) {
	n, err := r.mb32()
	if err != nil {
		return nil, err
	}
	if n > binMaxUnits {
		return nil, responseError("a value of %d UTF-16 units is longer than the %d that are read", n, binMaxUnits)
	}
	p, err := r.take(2 * n)
	if err != nil {
		return nil, err
	}
	out := r.text[:0]
	for i := 0; i < len(p); i += 2 {
		c := rune(p[i]) | rune(p[i+1])<<8
		switch {
		case c < 0x80:
			out = append(out, byte(c))
			continue
		case c >= 0xD800 && c < 0xDC00 && i+3 < len(p):
			if d := rune(p[i+2]) | rune(p[i+3])<<8; d >= 0xDC00 && d < 0xE000 {
				c = 0x10000 + (c-0xD800)<<10 + (d - 0xDC00)
				i += 2
			} else {
				c = utf8.RuneError
				r.Seen.BadUTF16++
			}
		case c >= 0xD800 && c < 0xE000:
			c = utf8.RuneError
			r.Seen.BadUTF16++
		}
		out = utf8.AppendRune(out, c)
	}
	r.text = out
	return out, nil
}

func (r *binReader) name() (string, error) {
	i, err := r.mb32()
	if err != nil {
		return "", err
	}
	if i == 0 {
		return "", nil
	}
	if i > len(r.names) {
		return "", r.errorf("name %d is used and %d are defined", i, len(r.names))
	}
	return r.names[i-1], nil
}

func (r *binReader) qname() (*binName, error) {
	i, err := r.mb32()
	if err != nil {
		return nil, err
	}
	if i == 0 || i > len(r.qnames) {
		return nil, r.errorf("qname %d is used and %d are defined", i, len(r.qnames))
	}
	return r.qnames[i-1], nil
}

// header reads the signature, version, encoding and the optional XML
// declaration (2.1.1, 2.1.2).
func (r *binReader) header() error {
	p, err := r.take(5)
	if err != nil {
		return err
	}
	if p[0] != 0xDF || p[1] != 0xFF {
		return r.errorf("the signature is %x, not dfff", p[:2])
	}
	if p[2] != 1 && p[2] != 2 {
		return r.errorf("version %d", p[2])
	}
	if p[3] != 0xB0 || p[4] != 0x04 {
		return r.errorf("the encoding is %x, not b004", p[3:5])
	}
	r.Seen.Version = p[2]
	return nil
}

// Next reads the next token that is not metadata.
func (r *binReader) Next() (binKind, error) {
	if !r.started {
		r.started = true
		if err := r.header(); err != nil {
			return 0, err
		}
	}
	for {
		b, err := r.br.ReadByte()
		if err == io.EOF {
			if r.depth != 0 || r.inAttrs || r.inCData {
				return 0, r.errorf("the document ends with %d elements open", r.depth)
			}
			return binEOF, nil
		}
		if err != nil {
			return 0, err
		}
		r.off++
		r.Seen.Tokens[b]++
		if r.inCData && b != bxCData && b != bxCDataEnd {
			return 0, r.errorf("%s inside a CDATA section", bxTokenName(b))
		}
		switch b {
		case bxNameDef:
			t, err := r.textdata()
			if err != nil {
				return 0, err
			}
			r.names = append(r.names, string(t))
			r.Seen.Names++
		case bxQNameDef:
			var q binName
			if q.URI, err = r.name(); err != nil {
				return 0, err
			}
			if q.Prefix, err = r.name(); err != nil {
				return 0, err
			}
			if q.Local, err = r.name(); err != nil {
				return 0, err
			}
			r.qnames = append(r.qnames, &q)
			r.Seen.QNames++
		case bxFlush:
			r.names, r.qnames = r.names[:0], r.qnames[:0]
			r.Seen.Flushes++
		case bxExtn:
			n, err := r.mb32()
			if err != nil {
				return 0, err
			}
			if _, err := r.take(n); err != nil {
				return 0, err
			}
			r.Seen.Extension = append(r.Seen.Extension, n)
		case bxXMLDecl:
			if r.depth != 0 || r.Seen.XMLDecl != "" {
				return 0, r.errorf("an XML declaration that does not open the document")
			}
			t, err := r.textdata()
			if err != nil {
				return 0, err
			}
			decl := "version=" + string(t)
			p, err := r.br.Peek(1)
			if err == nil && p[0] == bxEncoding {
				_, _ = r.byte()
				r.Seen.Tokens[bxEncoding]++
				if t, err = r.textdata(); err != nil {
					return 0, err
				}
				decl += " encoding=" + string(t)
			}
			s, err := r.byte()
			if err != nil {
				return 0, err
			}
			if s > 2 {
				return 0, r.errorf("standalone is %d", s)
			}
			r.Seen.XMLDecl = decl + fmt.Sprintf(" standalone=%d", s)
		case bxElement:
			if r.inAttrs {
				return 0, r.errorf("an element begins before the attributes of the one before it have ended")
			}
			if r.Name, err = r.qname(); err != nil {
				return 0, err
			}
			r.depth++
			return binStart, nil
		case bxAttribute:
			if r.depth == 0 {
				return 0, r.errorf("an attribute outside an element")
			}
			if r.Name, err = r.qname(); err != nil {
				return 0, err
			}
			r.inAttrs = true
			return binAttr, nil
		case bxEndAttributes:
			if !r.inAttrs {
				return 0, r.errorf("ENDATTRIBUTES-TOKEN with no attribute before it")
			}
			r.inAttrs = false
			return binEndAttrs, nil
		case bxEndElement:
			if r.inAttrs {
				return 0, r.errorf("an element ends before its attributes have")
			}
			if r.depth == 0 {
				return 0, r.errorf("ENDELEMENT-TOKEN with no element open")
			}
			r.depth--
			return binEnd, nil
		case bxCData:
			r.inCData = true
			t, err := r.textdata()
			if err != nil {
				return 0, err
			}
			r.Atom = binAtom{Type: bxCData, Text: t}
			return binCData, nil
		case bxCDataEnd:
			if !r.inCData {
				return 0, r.errorf("CDATAEND-TOKEN with no CDATA section open")
			}
			r.inCData = false
		case bxComment:
			if _, err := r.textdata(); err != nil {
				return 0, err
			}
			return binOther, nil
		case bxPI:
			if _, err := r.name(); err != nil {
				return 0, err
			}
			if _, err := r.textdata(); err != nil {
				return 0, err
			}
			return binOther, nil
		case bxNest, bxEndNest, bxDoctypeDecl, bxSystem, bxPublic, bxSubset, bxEncoding:
			return 0, r.errorf("%s, which this reader does not read", bxTokenName(b))
		default:
			if err := r.atom(b); err != nil {
				return 0, err
			}
			return binValue, nil
		}
	}
}

var (
	day1900 = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	day0001 = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
)

// atom reads the atomic value whose token byte is typ (2.3).
func (r *binReader) atom(typ byte) error {
	a := &r.Atom
	*a = binAtom{Type: typ}
	fixed := func(n int) ([]byte, error) { return r.take(n) }
	switch typ {
	case bxBit, bxBoolean:
		p, err := fixed(1)
		if err != nil {
			return err
		}
		a.I = int64(p[0])
	case bxTinyInt:
		p, err := fixed(1)
		if err != nil {
			return err
		}
		a.I = int64(int8(p[0]))
	case bxByte:
		p, err := fixed(1)
		if err != nil {
			return err
		}
		a.U = uint64(p[0])
	case bxSmallInt:
		p, err := fixed(2)
		if err != nil {
			return err
		}
		a.I = int64(int16(binary.LittleEndian.Uint16(p)))
	case bxUnsignedShort:
		p, err := fixed(2)
		if err != nil {
			return err
		}
		a.U = uint64(binary.LittleEndian.Uint16(p))
	case bxInt, bxSmallMoney:
		p, err := fixed(4)
		if err != nil {
			return err
		}
		a.I = int64(int32(binary.LittleEndian.Uint32(p)))
	case bxUnsignedInt:
		p, err := fixed(4)
		if err != nil {
			return err
		}
		a.U = uint64(binary.LittleEndian.Uint32(p))
	case bxBigInt, bxMoney:
		p, err := fixed(8)
		if err != nil {
			return err
		}
		a.I = int64(binary.LittleEndian.Uint64(p))
	case bxUnsignedLong:
		p, err := fixed(8)
		if err != nil {
			return err
		}
		a.U = binary.LittleEndian.Uint64(p)
	case bxReal:
		p, err := fixed(4)
		if err != nil {
			return err
		}
		a.F = float64(math.Float32frombits(binary.LittleEndian.Uint32(p)))
	case bxFloat:
		p, err := fixed(8)
		if err != nil {
			return err
		}
		a.F = math.Float64frombits(binary.LittleEndian.Uint64(p))
	case bxDateTime:
		// 2.3.12: days since 1900-01-01 as a signed 32 bits, then 1/300 s
		// since midnight as an unsigned 32 bits.
		p, err := fixed(8)
		if err != nil {
			return err
		}
		a.Bytes = p
		days := int64(int32(binary.LittleEndian.Uint32(p)))
		ticks := int64(binary.LittleEndian.Uint32(p[4:]))
		a.I, a.U = days, uint64(ticks)
		// Held to the microsecond, rounded, which is how the text reply
		// prints a tick: one tick is 00:00:00.003333.
		a.Time = day1900.AddDate(0, 0, int(days)).Add(time.Duration((ticks*10_000+1)/3) * time.Microsecond)
	case bxSmallDateTime:
		p, err := fixed(4)
		if err != nil {
			return err
		}
		a.Bytes = p
		a.Time = day1900.AddDate(0, 0, int(binary.LittleEndian.Uint16(p))).Add(time.Duration(binary.LittleEndian.Uint16(p[2:])) * time.Minute)
	case bxXSDTime, bxXSDDateTime, bxXSDDate:
		// 2.3.9 to 2.3.11: kept as the 8 bytes; the fields are packed by
		// the document's arithmetic, which the captures will say is used
		// or not.
		p, err := fixed(8)
		if err != nil {
			return err
		}
		a.Bytes = p
		a.U = binary.LittleEndian.Uint64(p)
		if typ == bxXSDDateTime {
			a.Time = xsdDateTime(a.U)
		}
	case bxUUID:
		p, err := fixed(16)
		if err != nil {
			return err
		}
		a.Bytes = p
	case bxDecimal, bxNumeric, bxXSDDecimal:
		n, err := r.mb32()
		if err != nil {
			return err
		}
		if n != 7 && n != 11 && n != 15 && n != 19 {
			return r.errorf("a decimal of length %d", n)
		}
		p, err := fixed(n)
		if err != nil {
			return err
		}
		if p[2] > 1 {
			return r.errorf("a decimal whose sign is %d", p[2])
		}
		a.Precision, a.Scale, a.Negative, a.Bytes = p[0], p[1], p[2] == 0, p[3:]
	case bxNChar:
		t, err := r.textdata()
		if err != nil {
			return err
		}
		a.Text = t
	case bxNVarChar, bxNText:
		// textdata64: a length of up to ten bytes. The Microsoft
		// implementation treats it as mb32 (note <10>), and so does this.
		t, err := r.textdata()
		if err != nil {
			return err
		}
		a.Text = t
	case bxBinary, bxUDT, bxBinHex, bxBase64, bxVarBinary, bxImage:
		n, err := r.mb32()
		if err != nil {
			return err
		}
		if a.Bytes, err = r.take(n); err != nil {
			return err
		}
	case bxChar, bxVarChar, bxText:
		n, err := r.mb32()
		if err != nil {
			return err
		}
		if n < 4 {
			return r.errorf("a code page string of length %d", n)
		}
		if a.Bytes, err = r.take(n); err != nil {
			return err
		}
	case bxQName:
		q, err := r.qname()
		if err != nil {
			return err
		}
		a.QName = q
	case bxDate2:
		p, err := fixed(3)
		if err != nil {
			return err
		}
		a.Bytes = p
		a.Time = day0001.AddDate(0, 0, int(p[0])|int(p[1])<<8|int(p[2])<<16)
	case bxTime2, bxDateTime2, bxTimeOffset, bxDateTimeOffset, bxDateOffset:
		// 2.4: a precision byte, 3 to 5 bytes of time, 3 of date, and for
		// the offset types 2 of zone.
		prec, err := r.byte()
		if err != nil {
			return err
		}
		if prec > 7 {
			return r.errorf("a time of precision %d", prec)
		}
		n := []int{3, 3, 3, 4, 4, 5, 5, 5}[prec] + 3
		if typ == bxTimeOffset || typ == bxDateTimeOffset || typ == bxDateOffset {
			n += 2
		}
		if a.Bytes, err = fixed(n); err != nil {
			return err
		}
		a.Precision = prec
	default:
		return r.errorf("the byte %#02x is no token of [MS-BINXML]", typ)
	}
	return nil
}

// xsdDateTime unpacks the XSD-DATETIME of 2.3.10.
func xsdDateTime(v uint64) time.Time {
	v /= 4
	ms := v % 1000
	v /= 1000
	sec := v % 60
	v /= 60
	minute := v % 60
	v /= 60
	hour := v % 24
	v /= 24
	day := v%31 + 1
	v /= 31
	month := v%12 + 1
	v /= 12
	year := int(v) - 9999
	return time.Date(year, time.Month(month), int(day), int(hour), int(minute), int(sec), int(ms)*1_000_000, time.UTC)
}
