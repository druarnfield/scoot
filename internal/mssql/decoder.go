package mssql

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
)

// The TDS type tokens of a result column, as in [MS-TDS] 2.2.5.4.
const (
	tdsImage           = 0x22
	tdsText            = 0x23
	tdsGUID            = 0x24
	tdsIntN            = 0x26
	tdsDateN           = 0x28
	tdsTimeN           = 0x29
	tdsDateTime2N      = 0x2a
	tdsDateTimeOffsetN = 0x2b
	tdsInt1            = 0x30
	tdsBit             = 0x32
	tdsInt2            = 0x34
	tdsInt4            = 0x38
	tdsDateTim4        = 0x3a // smalldatetime
	tdsFlt4            = 0x3b
	tdsMoney           = 0x3c
	tdsDateTime        = 0x3d
	tdsFlt8            = 0x3e
	tdsNText           = 0x63
	tdsBitN            = 0x68
	tdsDecimalN        = 0x6a
	tdsNumericN        = 0x6c
	tdsFltN            = 0x6d
	tdsMoneyN          = 0x6e
	tdsDateTimeN       = 0x6f
	tdsMoney4          = 0x7a
	tdsInt8            = 0x7f
	tdsBigVarBin       = 0xa5
	tdsBigVarChar      = 0xa7
	tdsBigBinary       = 0xad // binary, and rowversion
	tdsBigChar         = 0xaf
	tdsNVarChar        = 0xe7
	tdsNChar           = 0xef
	tdsUDT             = 0xf0
	tdsXML             = 0xf1
)

// DecodeError is a value a decoder refused. It names the column and the
// row, counted from 1 in the result, and never shows the value.
type DecodeError struct {
	Column string
	Row    int64
	// Err is what was wrong with the value: bytes SQL Server does not send
	// for the column's type.
	Err error
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf("column %s, row %d: %v", e.Column, e.Row, e.Err)
}

func (e *DecodeError) Unwrap() error { return e.Err }

// ErrSecondResult is the error for a statement that returns rows twice: a
// source query is one statement with one result.
var ErrSecondResult = errors.New("the statement returned a second result: a source query is one statement that returns rows once")

// Decoder decodes the rows of one result from the bytes the server sent,
// straight into the typed columns of a batch: it is the raw row sink
// (mssqldb.WithRawRows) of the query the result is read by. The driver's own
// decoding is used for no column. Nothing in the product uses it yet: the
// SQL Server read moves onto it with the cutover of the Go drivers spec
// #209, change 6.
//
// Each column lands, through its stage expression (Select), as the DuckDB
// type and value the mssql extension staged for it:
//
//   - bit is a BOOLEAN; tinyint, smallint, int and bigint are UTINYINT,
//     SMALLINT, INTEGER and BIGINT.
//   - decimal and numeric are a DECIMAL of their precision and scale, money
//     a DECIMAL(19,4) and smallmoney a DECIMAL(10,4).
//   - real is a FLOAT and float a DOUBLE.
//   - date is a DATE and time a TIME. datetime, smalldatetime and datetime2
//     are a TIMESTAMP, and datetimeoffset, which scoot maps for no target, a
//     TIMESTAMP WITH TIME ZONE at its instant. All are in microseconds: a
//     seventh digit, and what a datetime's 300th of a second has past the
//     sixth, are cut.
//   - uniqueidentifier is a UUID.
//   - nchar, nvarchar, ntext and xml are a VARCHAR, an nchar without the
//     spaces that fill its length (and see Char). Half a surrogate pair is
//     U+FFFD.
//   - char, varchar and text have no decoder, because no code-page tables
//     are held: such a column is refused by RawColumns. It never comes to
//     that in a pipeline. A table's is cast to Unicode on the server by the
//     generated SELECT; a query's is refused before a row is read unless
//     its collation is _UTF8, and in a _UTF8 collation the server sends it
//     as nchar or nvarchar, since go-mssqldb does not say it reads UTF-8.
//   - binary, varbinary, image and rowversion are a BLOB.
//
// A sql_variant and an encrypted column are refused by the driver, and a
// column of any other type by RawColumns, each by the column's name before
// any row.
//
// The zero Decoder is ready for a query. It reads one result. It waits on
// nothing itself: a Ready or AfterRow that waits must give up with the very
// context the query was given through mssqldb.WithRawRows, since the driver
// keeps the connection only when a sink's error comes with that context done
// (ADR 0019, "Cancel").
type Decoder struct {
	// Ready, when set, is called once the result's columns are known and
	// before its first value: where the reader, which now has Columns and
	// Select, starts the DuckDB statement and gives the decoder its first
	// batch. Its error ends the read.
	Ready func() error
	// AfterRow, when set, is called after each row is added to the batch:
	// where the reader looks at its context, and gives the decoder its next
	// batch when this one is full. Its error ends the read.
	AfterRow func() error

	// Char says, by position in the result, which columns the reader knows
	// to be a char, from the description of the query it asked the server
	// for. A char in a _UTF8 collation is sent as an nvarchar filled with
	// spaces, which nothing on the wire tells from an nvarchar that ends in
	// spaces of its own. Set before the query; a column past its end is not
	// one.
	Char []bool

	cols  []resultColumn
	out   []tablefunc.Column
	stage []string
	batch *tablefunc.Batch
	row   int64
	text  []byte
}

// resultColumn is one result column and how its value is decoded.
type resultColumn struct {
	name   string
	decode func(d *Decoder, col int, b []byte) error
	// scale is the fractional-second digits of a time.
	scale int
	// narrow says a decimal's precision is of at most 18 digits, which a
	// count of 64 bits always holds.
	narrow bool
}

// unread names a type scoot has no decoder for.
func unread(typeID uint8) string {
	switch typeID {
	case tdsUDT:
		return "a CLR type (hierarchyid, geometry, geography or a type of the database's own)"
	}
	return fmt.Sprintf("TDS type 0x%02x", typeID)
}

// decoding is how a column's value is decoded and staged.
type decoding struct {
	kind tablefunc.Kind
	// as is the DuckDB type the column is cast to in the stage, where the
	// batch's own type is not the one the extension staged.
	as string
	// precision is that of a money.
	precision int
	decode    func(d *Decoder, col int, b []byte) error
}

// fixed is the types sent under a token of their own in a column that is
// never NULL: each is decoded as its nullable token and size are.
var fixed = map[uint8]struct {
	token uint8
	size  int
}{
	tdsInt1: {tdsIntN, 1}, tdsInt2: {tdsIntN, 2}, tdsInt4: {tdsIntN, 4}, tdsInt8: {tdsIntN, 8},
	tdsBit: {tdsBitN, 1}, tdsFlt4: {tdsFltN, 4}, tdsFlt8: {tdsFltN, 8},
	tdsMoney4: {tdsMoneyN, 4}, tdsMoney: {tdsMoneyN, 8},
	tdsDateTim4: {tdsDateTimeN, 4}, tdsDateTime: {tdsDateTimeN, 8},
}

// sized is the types a token holds several of, told apart by their size in
// bytes.
var sized = map[uint8]map[int]decoding{
	tdsIntN: {
		1: {kind: tablefunc.Integer, as: "UTINYINT", decode: (*Decoder).int1},
		2: {kind: tablefunc.Integer, as: "SMALLINT", decode: (*Decoder).int2},
		4: {kind: tablefunc.Integer, as: "INTEGER", decode: (*Decoder).int4},
		8: {kind: tablefunc.Integer, decode: (*Decoder).int8},
	},
	tdsFltN: {
		4: {kind: tablefunc.Double, as: "FLOAT", decode: (*Decoder).float4},
		8: {kind: tablefunc.Double, decode: (*Decoder).float8},
	},
	tdsMoneyN: {
		4: {kind: tablefunc.Decimal, precision: 10, decode: (*Decoder).money4},
		8: {kind: tablefunc.Decimal, precision: 19, decode: (*Decoder).money8},
	},
	tdsDateTimeN: {
		4: {kind: tablefunc.Timestamp, decode: (*Decoder).smalldatetime},
		8: {kind: tablefunc.Timestamp, decode: (*Decoder).datetime},
	},
}

// RawColumns plans the decoder of each column of the result, from what the
// driver says of it. A column of a type with no decoder is refused here, by
// name, before any row.
func (d *Decoder) RawColumns(columns []mssqldb.RawColumn) error {
	if d.cols != nil {
		return ErrSecondResult
	}
	d.cols = make([]resultColumn, len(columns))
	d.out = make([]tablefunc.Column, len(columns))
	d.stage = make([]string, len(columns))
	for i, rc := range columns {
		as, err := d.plan(i, rc)
		if err != nil {
			return err
		}
		q := sqltext.DuckName(rc.Name)
		switch as {
		case "":
			d.stage[i] = q
		case "TIMESTAMP WITH TIME ZONE":
			// The timestamp is the instant's UTC wall clock.
			d.stage[i] = "timezone('UTC', " + q + ") AS " + q
		default:
			d.stage[i] = "CAST(" + q + " AS " + as + ") AS " + q
		}
	}
	if d.Ready != nil {
		return d.Ready()
	}
	return nil
}

// plan sets how one column is decoded and what the table function returns
// for it, and gives the DuckDB type its stage casts it to, or none.
func (d *Decoder) plan(i int, rc mssqldb.RawColumn) (as string, err error) {
	c, out := &d.cols[i], &d.out[i]
	c.name, out.Name = rc.Name, rc.Name
	none := fmt.Errorf("column %s is %s, which scoot has no decoder for", rc.Name, unread(rc.TypeID))
	token, size := rc.TypeID, rc.Size
	if f, ok := fixed[token]; ok {
		token, size = f.token, f.size
	}
	if sizes, ok := sized[token]; ok {
		how, ok := sizes[size]
		if !ok {
			return "", none
		}
		out.Kind, c.decode = how.kind, how.decode
		if how.kind == tablefunc.Decimal {
			out.Precision, out.Scale = how.precision, 4
		}
		return how.as, nil
	}
	switch token {
	case tdsBitN:
		out.Kind, c.decode = tablefunc.Boolean, (*Decoder).bit
	case tdsDecimalN, tdsNumericN:
		if rc.Prec < 1 || rc.Prec > 38 || rc.Scale > rc.Prec {
			return "", none
		}
		out.Kind, out.Precision, out.Scale = tablefunc.Decimal, int(rc.Prec), int(rc.Scale)
		c.narrow, c.decode = rc.Prec <= 18, (*Decoder).decimal
	case tdsDateN:
		out.Kind, as, c.decode = tablefunc.Timestamp, "DATE", (*Decoder).date
	case tdsTimeN, tdsDateTime2N, tdsDateTimeOffsetN:
		if rc.Scale > 7 {
			return "", none
		}
		out.Kind, c.scale = tablefunc.Timestamp, int(rc.Scale)
		switch token {
		case tdsTimeN:
			as, c.decode = "TIME", (*Decoder).time
		case tdsDateTime2N:
			c.decode = (*Decoder).datetime2
		default:
			as, c.decode = "TIMESTAMP WITH TIME ZONE", (*Decoder).datetimeoffset
		}
	case tdsGUID:
		out.Kind, as, c.decode = tablefunc.Text, "UUID", (*Decoder).guid
	case tdsNVarChar, tdsNChar, tdsNText, tdsXML:
		out.Kind, c.decode = tablefunc.Text, (*Decoder).ucs2
		if token == tdsNChar || token == tdsNVarChar && i < len(d.Char) && d.Char[i] {
			c.decode = (*Decoder).ucs2Filled
		}
	case tdsBigVarChar, tdsBigChar, tdsText:
		return "", fmt.Errorf("column %s is a char, varchar or text in a code page, which scoot does not read as text: cast it to nchar or nvarchar in the query", rc.Name)
	case tdsBigVarBin, tdsBigBinary, tdsImage:
		out.Kind, c.decode = tablefunc.Bytes, (*Decoder).bytes
	default:
		return "", none
	}
	return as, nil
}

// Columns is the columns the decoder fills, which are the table function's:
// the result's own, in order and by name. It is known once Ready is called.
func (d *Decoder) Columns() []tablefunc.Column { return slices.Clone(d.out) }

// Select is the stage expressions: the select list, over Columns, of the
// DuckDB statement that lands the rows, which gives each column the DuckDB
// type the mssql extension staged it as. It is known once Ready is called.
func (d *Decoder) Select() string { return strings.Join(d.stage, ", ") }

// Into gives the decoder the batch its next rows go to. The decoder adds a
// row to it at each row's end, and never looks whether it is full: that is
// AfterRow's to see.
func (d *Decoder) Into(b *tablefunc.Batch) { d.batch = b }

// RawValue decodes one column of the row being read.
func (d *Decoder) RawValue(col int, b []byte, null bool) error {
	if null {
		d.batch.Null(col)
		return nil
	}
	c := &d.cols[col]
	if err := c.decode(d, col, b); err != nil {
		return &DecodeError{Column: c.name, Row: d.row + 1, Err: err}
	}
	return nil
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

func (d *Decoder) integer(col int, v int64, err error) error {
	if err != nil {
		return err
	}
	d.batch.Int(col, v)
	return nil
}

func (d *Decoder) int1(col int, b []byte) error { v, err := readInt1(b); return d.integer(col, v, err) }
func (d *Decoder) int2(col int, b []byte) error { v, err := readInt2(b); return d.integer(col, v, err) }
func (d *Decoder) int4(col int, b []byte) error { v, err := readInt4(b); return d.integer(col, v, err) }
func (d *Decoder) int8(col int, b []byte) error { v, err := readInt8(b); return d.integer(col, v, err) }

func (d *Decoder) bit(col int, b []byte) error {
	if len(b) != 1 {
		return errLength
	}
	d.batch.Bool(col, b[0] != 0)
	return nil
}

func (d *Decoder) double(col int, v float64, err error) error {
	if err != nil {
		return err
	}
	d.batch.Double(col, v)
	return nil
}

func (d *Decoder) float4(col int, b []byte) error { v, err := float4(b); return d.double(col, v, err) }
func (d *Decoder) float8(col int, b []byte) error { v, err := float8(b); return d.double(col, v, err) }

// decimal sets a count that fits 64 bits as one, and makes a wide count
// only of a number that needs it.
func (d *Decoder) decimal(col int, b []byte) error {
	low, high, negative, err := decimal(b)
	if err != nil {
		return err
	}
	if high == 0 && low <= math.MaxInt64 {
		v := int64(low)
		if negative {
			v = -v
		}
		d.batch.Decimal(col, v)
		return nil
	}
	if d.cols[col].narrow {
		return errDecimal
	}
	d.batch.WideDecimal(col, wide(low, high, negative))
	return nil
}

func (d *Decoder) units(col int, v int64, err error) error {
	if err != nil {
		return err
	}
	d.batch.Decimal(col, v)
	return nil
}

func (d *Decoder) money4(col int, b []byte) error { v, err := readInt4(b); return d.units(col, v, err) }
func (d *Decoder) money8(col int, b []byte) error { v, err := money8(b); return d.units(col, v, err) }

func (d *Decoder) timestamp(col int, micros int64, err error) error {
	if err != nil {
		return err
	}
	d.batch.Timestamp(col, micros)
	return nil
}

func (d *Decoder) date(col int, b []byte) error {
	v, err := date(b)
	return d.timestamp(col, v, err)
}

func (d *Decoder) time(col int, b []byte) error {
	v, err := timeOfDay(b, d.cols[col].scale)
	return d.timestamp(col, v, err)
}

func (d *Decoder) datetime2(col int, b []byte) error {
	v, err := datetime2(b, d.cols[col].scale)
	return d.timestamp(col, v, err)
}

func (d *Decoder) datetimeoffset(col int, b []byte) error {
	v, err := datetimeoffset(b, d.cols[col].scale)
	return d.timestamp(col, v, err)
}

func (d *Decoder) datetime(col int, b []byte) error {
	v, err := datetime(b)
	return d.timestamp(col, v, err)
}

func (d *Decoder) smalldatetime(col int, b []byte) error {
	v, err := smalldatetime(b)
	return d.timestamp(col, v, err)
}

func (d *Decoder) guid(col int, b []byte) (err error) {
	if d.text, err = appendGUID(d.text[:0], b); err != nil {
		return err
	}
	d.batch.Text(col, string(d.text))
	return nil
}

func (d *Decoder) ucs2(col int, b []byte) (err error) {
	if len(b) > shortText {
		s, err := d.longUCS2(b)
		if err != nil {
			return err
		}
		d.batch.Text(col, s)
		return nil
	}
	// Most text is a byte a character; append grows it for the rest.
	if d.text, err = appendUCS2(slices.Grow(d.text[:0], len(b)/2), b); err != nil {
		return err
	}
	d.batch.Text(col, string(d.text))
	return nil
}

// shortText is the most bytes of text that are decoded into the decoder's
// own room and copied out of it.
const shortText = 64 << 10

// longUCS2 decodes a long value a piece at a time into the string itself.
// Room made and text copied all at once are each one call the scheduler
// cannot interrupt, and for a value of 100 MB each held the thread for a
// tenth of a second and more.
func (d *Decoder) longUCS2(b []byte) (string, error) {
	if len(b)%2 != 0 {
		return "", errLength
	}
	var out strings.Builder
	out.Grow(len(b) / 2)
	for len(b) > 0 {
		n := min(len(b), pieceBytes)
		var used int
		d.text, used = ucs2Piece(d.text[:0], b[:n], n == len(b))
		out.Write(d.text)
		b = b[used:]
	}
	return out.String(), nil
}

// ucs2Filled is an nchar, or a char in a _UTF8 collation sent as an
// nvarchar, whose value the server fills to the column's length with spaces. They are taken off, as the read this replaces took
// them off; no other white space is. The column's length bounds the loop.
func (d *Decoder) ucs2Filled(col int, b []byte) error {
	for len(b) >= 2 && b[len(b)-2] == ' ' && b[len(b)-1] == 0 {
		b = b[:len(b)-2]
	}
	return d.ucs2(col, b)
}

// bytes copies the value: the batch keeps it, and the driver's is its
// buffer's.
func (d *Decoder) bytes(col int, b []byte) error {
	d.batch.Bytes(col, bytes.Clone(b))
	return nil
}
