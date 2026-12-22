package oracle

import (
	"bytes"
	"fmt"
	"slices"

	go_ora "github.com/sijms/go-ora/v3"
	"github.com/sijms/go-ora/v3/converters"

	"github.com/druarnfield/scoot/internal/tablefunc"
)

// Oracle's type codes for a result column, as go-ora describes one.
const (
	typeVarchar      = 1 // VARCHAR2 and NVARCHAR2
	typeNumber       = 2 // NUMBER and FLOAT
	typeLong         = 8
	typeDate         = 12
	typeRaw          = 23
	typeLongRaw      = 24 // LONG RAW, and a BLOB read inline
	typeLongVarChar  = 94 // a CLOB or NCLOB read inline
	typeLongVarRaw   = 95
	typeChar         = 96 // CHAR and NCHAR
	typeBinaryFloat  = 100
	typeBinaryDouble = 101
	typeTimestamp    = 180
	typeTimestampTZ  = 181
	typeTimestampLTZ = 231
	typeBoolean      = 252
)

// The character sets scoot decodes itself.
const (
	charsetAL32UTF8  = 873
	charsetAL16UTF16 = 2000
)

// StringCoders gives go-ora's converter for a character set, as a go-ora
// connection does: the database character set is the server's, so only a
// connection knows it.
type StringCoders interface {
	GetStringCoder(charsetID, charsetForm int) (converters.IStringConverter, error)
}

// DecodeError is a value a decoder refused. It names the column and the
// row, counted from 1 in the result, and never shows the value.
type DecodeError struct {
	Column string
	Row    int64
	// Err is what was wrong with the value: ErrInfinity, ErrSurrogate,
	// ErrRegion, or bytes Oracle does not write.
	Err error
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf("column %s, row %d: %v", e.Column, e.Row, e.Err)
}

func (e *DecodeError) Unwrap() error { return e.Err }

// Decoder decodes the rows of one result from the bytes the server sent,
// straight into the typed columns of a batch: it is the raw sink of the
// go-ora connection the result is read on. The driver's own decoding is
// used for no column.
//
// What each Oracle type becomes:
//
//   - A NUMBER(p,s) of at most 18 digits is an integer, or a decimal(p,s)
//     when it has a scale. Any other NUMBER, and a FLOAT, is exact text.
//   - BINARY_FLOAT and BINARY_DOUBLE are doubles.
//   - A DATE, a TIMESTAMP and a TIMESTAMP WITH LOCAL TIME ZONE are a
//     timestamp, the fields Oracle prints as microseconds, with a companion
//     text column beside it (Companion).
//   - A TIMESTAMP WITH TIME ZONE is the text scoot lands for one.
//   - Character types, a LONG and a CLOB or NCLOB read inline are text;
//     RAW, LONG RAW and a BLOB read inline are bytes; BOOLEAN is a boolean.
type Decoder struct {
	// AfterRow, when set, is called after each row is added to the batch:
	// where the reader looks at its context, and gives the decoder its next
	// batch when this one is full. Its error ends the read.
	AfterRow func() error

	cols  []column
	out   []tablefunc.Column
	batch *tablefunc.Batch
	row   int64
	text  []byte
}

// column is one result column: where its value goes and how it is decoded.
type column struct {
	name      string
	decode    func(d *Decoder, c *column, b []byte) error
	value     int
	companion int // -1 when the column has none
	scale     int
	zone      bool // a TIMESTAMP WITH LOCAL TIME ZONE
	conv      converters.IStringConverter
	// last is the bytes of the column's value in the row before, which the
	// server does not send again when the next row's are the same. A value
	// of a few bytes, as a number's and a date's are, is kept in short, in
	// the column itself: lastShort says how many of its bytes, or -1 for a
	// value kept in last.
	last      []byte
	short     [24]byte
	lastShort int
}

// NewDecoder makes the decoder of a result with these columns, as go-ora
// describes them. A column of a type with no decoder is refused here,
// before any row: an interval, an XMLTYPE, a ROWID, a JSON, which are read
// through an expression or not at all.
func NewDecoder(columns []go_ora.RawColumn, coders StringCoders) (*Decoder, error) {
	d := &Decoder{cols: make([]column, len(columns))}
	names := make([]string, len(columns))
	for i, rc := range columns {
		names[i] = rc.Name
	}
	for i, rc := range columns {
		c := &d.cols[i]
		c.name, c.value, c.companion = rc.Name, len(d.out), -1
		out := tablefunc.Column{Name: rc.Name}
		none := fmt.Errorf("column %s is %s (Oracle type %d), which scoot has no decoder for", rc.Name, rc.TypeName, rc.DataType)
		if !rc.Raw {
			return nil, none
		}
		switch rc.DataType {
		case typeNumber:
			digits := rc.Precision - min(rc.Scale, 0)
			switch {
			case rc.TypeName != "NUMBER" || rc.Precision < 1 || rc.Scale < -84 || max(digits, rc.Scale) > 18:
				out.Kind, c.decode = tablefunc.Text, (*Decoder).numberText
			case rc.Scale <= 0:
				out.Kind, c.decode = tablefunc.Integer, (*Decoder).integer
			default:
				out.Kind, out.Precision, out.Scale = tablefunc.Decimal, max(rc.Precision, rc.Scale), rc.Scale
				c.scale, c.decode = rc.Scale, (*Decoder).decimal
			}
		case typeBinaryFloat:
			out.Kind, c.decode = tablefunc.Double, (*Decoder).binaryFloat
		case typeBinaryDouble:
			out.Kind, c.decode = tablefunc.Double, (*Decoder).binaryDouble
		case typeDate, typeTimestamp, typeTimestampLTZ:
			out.Kind, c.decode, c.zone = tablefunc.Timestamp, (*Decoder).date, rc.DataType == typeTimestampLTZ
		case typeTimestampTZ:
			out.Kind, c.decode = tablefunc.Text, (*Decoder).zoned
		case typeVarchar, typeChar, typeLong, typeLongVarChar:
			out.Kind = tablefunc.Text
			conv, err := coders.GetStringCoder(rc.CharsetID, rc.CharsetForm)
			switch {
			case rc.CharsetID == charsetAL16UTF16 || err == nil && conv.GetLangID() == charsetAL16UTF16:
				c.decode = (*Decoder).utf16
			case rc.CharsetID == charsetAL32UTF8 || err == nil && conv.GetLangID() == charsetAL32UTF8:
				c.decode = (*Decoder).utf8
			case err != nil:
				return nil, fmt.Errorf("column %s is in a character set scoot cannot read: %w", rc.Name, err)
			default:
				c.conv, c.decode = conv, (*Decoder).converted
			}
		case typeRaw, typeLongRaw, typeLongVarRaw:
			out.Kind, c.decode = tablefunc.Bytes, (*Decoder).raw
		case typeBoolean:
			out.Kind, c.decode = tablefunc.Boolean, (*Decoder).boolean
		default:
			return nil, none
		}
		d.out = append(d.out, out)
		if out.Kind == tablefunc.Timestamp {
			c.companion = len(d.out)
			name := rc.Name + "__PRINTED"
			for slices.Contains(names, name) {
				name += "_"
			}
			names = append(names, name)
			d.out = append(d.out, tablefunc.Column{Name: name, Kind: tablefunc.Text})
		}
	}
	return d, nil
}

// Columns is the columns the decoder fills, which are the table function's:
// the result's own, in order and by name, each date column followed by its
// companion.
func (d *Decoder) Columns() []tablefunc.Column { return slices.Clone(d.out) }

// Value is where in Columns a result column's value is.
func (d *Decoder) Value(col int) int { return d.cols[col].value }

// Companion is where in Columns the companion of a result column is, and
// whether it has one: a DATE, a TIMESTAMP and a TIMESTAMP WITH LOCAL TIME
// ZONE do. The companion is NULL except in a row whose date the target
// cannot hold as Oracle prints it, one of the twelve 29 Februaries of the
// Julian calendar alone or a date before year 1. It then holds the date as
// the check before writing shows it, and the value is NULL.
func (d *Decoder) Companion(col int) (int, bool) {
	return d.cols[col].companion, d.cols[col].companion >= 0
}

// Into gives the decoder the batch its next rows go to. The decoder adds a
// row to it at each row's end, and never looks whether it is full: that is
// AfterRow's to see.
func (d *Decoder) Into(b *tablefunc.Batch) { d.batch = b }

// RawValue decodes one column of the row being read. An empty value is a
// NULL.
func (d *Decoder) RawValue(col int, b []byte) error {
	c := &d.cols[col]
	if len(b) <= len(c.short) {
		c.lastShort = copy(c.short[:], b)
	} else {
		c.lastShort = -1
		c.last = append(c.last[:0], b...)
	}
	return d.set(c, b)
}

// RawRepeat gives the column the value it had in the row before.
func (d *Decoder) RawRepeat(col int) error {
	c := &d.cols[col]
	if c.lastShort >= 0 {
		return d.set(c, c.short[:c.lastShort])
	}
	return d.set(c, c.last)
}

// RawRowEnd adds the row to the batch.
func (d *Decoder) RawRowEnd() error {
	d.batch.Add()
	d.row++
	if d.AfterRow != nil {
		return d.AfterRow()
	}
	return nil
}

func (d *Decoder) set(c *column, b []byte) error {
	if len(b) == 0 {
		d.batch.Null(c.value)
		if c.companion >= 0 {
			d.batch.Null(c.companion)
		}
		return nil
	}
	if err := c.decode(d, c, b); err != nil {
		return &DecodeError{Column: c.name, Row: d.row + 1, Err: err}
	}
	return nil
}

func (d *Decoder) integer(c *column, b []byte) error {
	v, err := numberUnits(b, 0)
	if err != nil {
		return err
	}
	d.batch.Int(c.value, v)
	return nil
}

func (d *Decoder) decimal(c *column, b []byte) error {
	v, err := numberUnits(b, c.scale)
	if err != nil {
		return err
	}
	d.batch.Decimal(c.value, v)
	return nil
}

func (d *Decoder) numberText(c *column, b []byte) (err error) {
	if d.text, err = appendNumber(d.text[:0], b); err != nil {
		return err
	}
	d.batch.Text(c.value, string(d.text))
	return nil
}

func (d *Decoder) binaryFloat(c *column, b []byte) error {
	v, err := binaryFloat(b)
	if err != nil {
		return err
	}
	d.batch.Double(c.value, float64(v))
	return nil
}

func (d *Decoder) binaryDouble(c *column, b []byte) error {
	v, err := binaryDouble(b)
	if err != nil {
		return err
	}
	d.batch.Double(c.value, v)
	return nil
}

func (d *Decoder) date(c *column, b []byte) error {
	v, err := parseDate(b)
	if err != nil {
		return err
	}
	if v.loadable() {
		d.batch.Timestamp(c.value, v.micros())
		d.batch.Null(c.companion)
		return nil
	}
	d.text = v.appendPrinted(d.text[:0])
	if c.zone {
		// The session is at +00:00, and the check shows it.
		d.text = append(d.text, " +00:00"...)
	}
	d.batch.Null(c.value)
	d.batch.Text(c.companion, string(d.text))
	return nil
}

func (d *Decoder) zoned(c *column, b []byte) (err error) {
	if d.text, err = appendZoned(d.text[:0], b); err != nil {
		return err
	}
	d.batch.Text(c.value, string(d.text))
	return nil
}

func (d *Decoder) utf16(c *column, b []byte) error {
	s, err := utf16Text(b)
	if err != nil {
		return err
	}
	d.batch.Text(c.value, s)
	return nil
}

// utf8 takes the bytes of a UTF-8 database as they are.
func (d *Decoder) utf8(c *column, b []byte) error {
	d.batch.Text(c.value, string(b))
	return nil
}

// converted is text in any other database character set, through go-ora's
// converter for it.
func (d *Decoder) converted(c *column, b []byte) error {
	d.batch.Text(c.value, c.conv.Decode(b))
	return nil
}

// raw copies the bytes: the batch keeps them, and the driver's are its
// buffer's.
func (d *Decoder) raw(c *column, b []byte) error {
	d.batch.Bytes(c.value, bytes.Clone(b))
	return nil
}

func (d *Decoder) boolean(c *column, b []byte) error {
	if len(b) > 4 {
		return errBoolean
	}
	d.batch.Bool(c.value, b[len(b)-1] != 0)
	return nil
}
