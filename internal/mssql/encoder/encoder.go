// Package encoder is the bulk encoder (ADR 0014): it writes the rows of a
// SQL Server bulk copy straight from DuckDB's column vectors, read in place,
// with no value boxed on the way.
//
// It knows no driver. The caller starts the copy, declaring each column as
// Wire says, and sends the bytes Append gives.
//
// The rule it keeps (Go drivers spec #209, change 7): it sends the value it
// was handed, after the rounding copied from the mssql extension, or it
// fails. It never sends another value. A value it will not send is a
// *Refused, which names the column and the kind of value and never the value.
package encoder

import (
	"encoding/binary"
	"fmt"
	bindings "github.com/duckdb/duckdb-go-bindings"
	"slices"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/duckdb/duckdb-go/v2/mapping"
)

// TDS type tokens ([MS-TDS] 2.2.5.4).
const (
	tBit, tInt1, tInt2, tInt4, tInt8, tFlt4, tFlt8 = 0x32, 0x30, 0x34, 0x38, 0x7f, 0x3b, 0x3e
	tIntN, tBitN, tFltN, tMoneyN, tDateTimeN       = 0x26, 0x68, 0x6d, 0x6e, 0x6f
	tMoney, tMoney4, tDateTime, tDateTim4          = 0x3c, 0x7a, 0x3d, 0x3a
	tDecimalN, tNumericN, tGuid                    = 0x6a, 0x6c, 0x24
	tDateN, tTimeN, tDateTime2N, tDateTimeOffsetN  = 0x28, 0x29, 0x2a, 0x2b
	tBigVarBin, tBigVarChar, tBigBinary, tBigChar  = 0xa5, 0xa7, 0xad, 0xaf
	tNVarChar, tNChar                              = 0xe7, 0xef
)

// sizeMax is the size of a (max) type.
const sizeMax = 0xffff

// Column is one column of a bulk copy's table, as the server describes it to
// the copy.
type Column struct {
	Name string
	// TypeID is the TDS type token, Size the size in bytes (0xffff for a
	// (max) type), and Prec and Scale the precision and scale.
	TypeID uint8
	Size   int
	Prec   uint8
	Scale  uint8
	// UTF8 says a char or varchar column's collation is a UTF-8 one. It
	// must be true of no other column: the text of a column it is set on is
	// sent as its UTF-8 bytes, which another code page would read as its
	// own.
	UTF8 bool
}

// Wire is the column as the copy must declare it for the rows Append writes:
// the mssql extension's wire types, not always the column's own, with the
// server converting from one to the other. money and smallmoney go as
// decimal(19,4) and decimal(10,4), datetime as datetime2(3), smalldatetime
// as datetime2(0), numeric as decimal, binary as varbinary, nchar as
// nvarchar, and char and varchar as nvarchar (nvarchar(max) over 4000), so
// scoot holds no code-page tables; in a UTF-8 collation they go as varchar.
// Every other column goes as itself.
func Wire(c Column) Column {
	switch c.TypeID {
	case tMoney, tMoney4, tMoneyN:
		c.Prec, c.Scale = 19, 4
		if c.TypeID == tMoney4 || c.TypeID == tMoneyN && c.Size == 4 {
			c.Prec = 10
		}
		c.TypeID, c.Size = tDecimalN, 9
	case tNumericN:
		c.TypeID = tDecimalN
	case tDateTime, tDateTim4, tDateTimeN:
		c.Scale = 3
		if c.TypeID == tDateTim4 || c.TypeID == tDateTimeN && c.Size == 4 {
			c.Scale = 0
		}
		c.TypeID, c.Size, c.Prec = tDateTime2N, 0, 0
	case tBigBinary:
		c.TypeID = tBigVarBin
	case tNChar:
		c.TypeID = tNVarChar
	case tBigVarChar, tBigChar:
		if c.UTF8 {
			c.TypeID = tBigVarChar
			break
		}
		c.TypeID = tNVarChar
		if c.Size > 4000 {
			c.Size = sizeMax
		} else {
			c.Size *= 2
		}
	}
	return c
}

// Kind is a kind of value the encoder refuses.
type Kind string

const (
	// Null is a NULL for a column whose wire form has none: a NOT NULL bit,
	// integer, float or real.
	Null Kind = "a NULL, which the column's wire form does not have"
	// DateOutOfRange is a date, or the date of a datetime2, datetime,
	// smalldatetime or datetimeoffset, outside 0001-01-01 to 9999-12-31,
	// before or after rounding.
	DateOutOfRange Kind = "a date outside 0001-01-01 to 9999-12-31"
	// TimeOutOfRange is a time of day of 24:00:00 or later, or before
	// midnight.
	TimeOutOfRange Kind = "a time of day outside 00:00:00 to 23:59:59.999999"
	// NumberOutOfRange is a number the column's wire form cannot say.
	NumberOutOfRange Kind = "a number outside the range of the column's type"
	// TooLong is a string or binary value longer than a length on the wire
	// can say. One merely longer than its column is the server's to refuse.
	TooLong Kind = "a value longer than a bulk copy can carry in a column that is not (max)"
)

// Refused is the error for a value the encoder will not send. The check
// before writing should have stopped such a value first, so reaching one is
// a fault in scoot. It never holds the value.
type Refused struct {
	Column string
	Kind   Kind
}

func (e *Refused) Error() string {
	return fmt.Sprintf("the bulk encoder refused a value of column %s: %s", e.Column, e.Kind)
}

// kind is how a column's values go on the wire.
type kind uint8

const (
	kInt kind = iota
	kFloat
	kBool
	kDecimal
	kStamp
	kDate
	kTime
	kOffset
	kGuid
	kUTF16
	kBytes
)

// column is how one column goes from a DuckDB vector to the row.
type column struct {
	name string
	kind kind
	srcW int // the bytes a value takes in the vector
	dstW int // the bytes it takes on the wire
	// unsigned says the vector holds an unsigned byte; tiny that the wire
	// holds one.
	unsigned, tiny bool
	// nullable says the wire form has a NULL; lenPrefix that a value of a
	// fixed type goes behind one length byte.
	nullable, lenPrefix bool
	plp                 bool // a (max) type: partially length-prefixed
	// Dates and times.
	timeW    int   // the bytes of the time part
	timeDiv  int64 // microseconds in a unit of the wire's scale, when not finer
	timeMul  int64 // units of the wire's scale in a microsecond, at scale 7
	dayUnits int64 // the wire's units in a day
	scale    uint8
	once     bool // rounded once, a tie to the later unit, whatever the scale
	nanos    bool // the vector counts nanoseconds, and the wire's scale is 7
	// limit is the first magnitude a decimal's precision cannot hold, when
	// the vector's type can hold more: zero otherwise.
	limitLo, limitHi uint64
}

// Encoder writes the rows of one bulk copy.
type Encoder struct {
	cols []column
	data []unsafe.Pointer
	mask []unsafe.Pointer
}

// New plans the encoding of rows whose columns have the given DuckDB types
// into the given columns of a table, in the same order. columns are the
// table's own, not what Wire makes of them. The error says which column's
// DuckDB type has no encoding into its column.
func New(columns []Column, types []mapping.LogicalType) (*Encoder, error) {
	if len(columns) != len(types) {
		return nil, fmt.Errorf("the bulk encoder was given %d columns of rows for %d columns of the table", len(types), len(columns))
	}
	e := &Encoder{cols: make([]column, len(columns)), data: make([]unsafe.Pointer, len(columns)), mask: make([]unsafe.Pointer, len(columns))}
	for i, c := range columns {
		var err error
		if e.cols[i], err = plan(c, types[i]); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// intWidth is the bytes of each DuckDB integer type the encoder reads.
func intWidth(t mapping.Type) int {
	switch t {
	case mapping.TypeTinyInt, mapping.TypeUTinyInt:
		return 1
	case mapping.TypeSmallInt:
		return 2
	case mapping.TypeInteger:
		return 4
	case mapping.TypeBigInt:
		return 8
	case mapping.TypeHugeInt:
		return 16
	}
	return 0
}

func plan(own Column, lt mapping.LogicalType) (column, error) {
	wire := Wire(own)
	src := mapping.GetTypeId(lt)
	c := column{name: own.Name}
	ok := false
	switch wire.TypeID {
	case tInt1, tInt2, tInt4, tInt8, tIntN, tFlt4, tFlt8, tFltN, tBit, tBitN:
		ok = c.planNumber(wire, src)
	case tDecimalN:
		ok = c.planDecimal(wire, src, lt)
	case tDateTime2N, tDateN, tTimeN, tDateTimeOffsetN:
		ok = c.planTime(own, wire, src)
	case tGuid, tNVarChar, tBigVarChar, tBigVarBin:
		ok = c.planBytes(own, wire, src)
	}
	if !ok {
		return c, fmt.Errorf("the bulk encoder has no encoding of DuckDB type %d into column %s (TDS type %#x, sent as %#x)", src, own.Name, own.TypeID, wire.TypeID)
	}
	return c, nil
}

// planNumber plans a bit, an integer, a float or a real, whose NOT NULL wire
// forms have no NULL and no length.
func (c *column) planNumber(wire Column, src mapping.Type) bool {
	switch wire.TypeID {
	case tInt1, tInt2, tInt4, tInt8, tIntN:
		c.kind, c.srcW = kInt, intWidth(src)
		c.unsigned = src == mapping.TypeUTinyInt
		c.nullable, c.lenPrefix = wire.TypeID == tIntN, wire.TypeID == tIntN
		switch wire.TypeID {
		case tInt1:
			c.dstW = 1
		case tInt2:
			c.dstW = 2
		case tInt4:
			c.dstW = 4
		case tInt8:
			c.dstW = 8
		default:
			c.dstW = wire.Size
		}
		c.tiny = c.dstW == 1
		return c.srcW >= 1 && c.srcW <= 8 && (c.dstW == 1 || c.dstW == 2 || c.dstW == 4 || c.dstW == 8)
	case tFlt4, tFlt8, tFltN:
		c.kind, c.dstW = kFloat, 8
		c.nullable, c.lenPrefix = wire.TypeID == tFltN, wire.TypeID == tFltN
		if wire.TypeID == tFlt4 || wire.TypeID == tFltN && wire.Size == 4 {
			c.dstW = 4
		}
		// A real is a FLOAT and a float a DOUBLE: neither is converted here.
		c.srcW = c.dstW
		return src == mapping.TypeFloat && c.dstW == 4 || src == mapping.TypeDouble && c.dstW == 8
	}
	c.kind, c.srcW, c.dstW = kBool, 1, 1
	c.nullable, c.lenPrefix = wire.TypeID == tBitN, wire.TypeID == tBitN
	return src == mapping.TypeBoolean
}

// planDecimal plans a decimal, from a DECIMAL of its scale or, at scale 0,
// from an integer.
func (c *column) planDecimal(wire Column, src mapping.Type, lt mapping.LogicalType) bool {
	c.kind, c.nullable = kDecimal, true
	held := 0 // the digits the vector's type holds
	switch {
	case src == mapping.TypeDecimal && mapping.DecimalScale(lt) == wire.Scale:
		c.srcW, held = intWidth(mapping.DecimalInternalType(lt)), int(mapping.DecimalWidth(lt))
	case src != mapping.TypeDecimal && src != mapping.TypeUTinyInt && wire.Scale == 0:
		c.srcW, held = intWidth(src), 39
	}
	if c.srcW == 0 || wire.Prec < 1 || wire.Prec > 38 {
		return false
	}
	switch {
	case wire.Prec <= 9:
		c.dstW = 4
	case wire.Prec <= 19:
		c.dstW = 8
	case wire.Prec <= 28:
		c.dstW = 12
	default:
		c.dstW = 16
	}
	if held > int(wire.Prec) {
		c.limitLo = 1
		for range wire.Prec {
			c.limitHi, c.limitLo = mul10(c.limitHi, c.limitLo)
		}
	}
	return true
}

// planTime plans a date, a time, a datetime2 (which a datetime and a
// smalldatetime are sent as) or a datetimeoffset.
func (c *column) planTime(own, wire Column, src mapping.Type) bool {
	c.nullable = true
	switch wire.TypeID {
	case tDateN:
		c.kind, c.srcW = kDate, 4
		return src == mapping.TypeDate
	case tDateTime2N:
		c.kind, c.srcW = kStamp, 8
		// A datetime or smalldatetime column, sent as datetime2(3) or (0):
		// the extension rounds to that once, a tie to the later unit.
		c.once = own.TypeID != tDateTime2N
		c.setScale(wire.Scale)
		if c.nanos = src == mapping.TypeTimestampNS; c.nanos {
			return wire.Scale == 7
		}
		return src == mapping.TypeTimestamp && wire.Scale <= 7
	case tTimeN:
		c.kind, c.srcW, c.once = kTime, 8, true
		c.setScale(wire.Scale)
		if c.nanos = src == mapping.TypeTimeNS; c.nanos {
			return wire.Scale == 7
		}
		return src == mapping.TypeTime && wire.Scale <= 7
	}
	// No target definition has a datetimeoffset coarser than microseconds,
	// and how the extension rounds into one was never measured: there is
	// nothing to copy.
	//
	// A datetimeoffset(3) is that of a Parquet timestamp in milliseconds
	// adjusted to UTC (file sources spec #394, section 9): its values are
	// whole milliseconds, so nothing rounds into it.
	c.kind, c.srcW, c.once = kOffset, 8, true
	c.setScale(wire.Scale)
	if c.nanos = src == bindings.TypeTimestampTZNS; c.nanos {
		return wire.Scale == 7
	}
	return src == mapping.TypeTimestampTZ && (wire.Scale == 3 || wire.Scale == 6 || wire.Scale == 7)
}

// planBytes plans a uniqueidentifier, a string or a binary.
func (c *column) planBytes(own, wire Column, src mapping.Type) bool {
	c.srcW, c.nullable, c.plp = 16, true, wire.Size == sizeMax
	switch wire.TypeID {
	case tGuid:
		c.kind, c.plp = kGuid, false
		return src == mapping.TypeUUID
	case tNVarChar:
		c.kind = kUTF16
		return src == mapping.TypeVarchar
	case tBigVarChar:
		// Only a UTF-8 collation's column is sent as varchar.
		c.kind = kBytes
		return src == mapping.TypeVarchar && own.UTF8
	}
	c.kind = kBytes
	return src == mapping.TypeBlob
}

// mul10 is a 128-bit number times ten.
func mul10(hi, lo uint64) (uint64, uint64) {
	const mask = 1<<32 - 1
	a := (lo & mask) * 10
	b := (lo>>32)*10 + a>>32
	return hi*10 + b>>32, b<<32 | a&mask
}

const (
	dayMicros = 86_400_000_000
	// epochDays is 0001-01-01 to 1970-01-01, and lastDay 1970-01-01 to
	// 9999-12-31.
	epochDays = 719162
	lastDay   = 2932896
)

func (c *column) setScale(scale uint8) {
	switch {
	case scale <= 2:
		c.timeW = 3
	case scale <= 4:
		c.timeW = 4
	default:
		c.timeW = 5
	}
	c.timeDiv, c.timeMul = 1, 1
	for s := scale; s < 6; s++ {
		c.timeDiv *= 10
	}
	if scale == 7 {
		c.timeMul = 10
	}
	c.dayUnits = dayMicros / c.timeDiv * c.timeMul
	c.scale = scale
}

// halfAway divides, rounding to the nearest and a tie away from zero.
func halfAway(x, d int64) int64 {
	if x < 0 {
		return -((-x + d/2) / d)
	}
	return (x + d/2) / d
}

// stamp is microseconds since 1970 as days since 1970 and the time of day in
// the wire's units, rounded as the mssql extension v0.3.0 was measured to
// round (the prototype of issue #185, every microsecond of a second at each
// scale, then 620,160 values around every tie):
//
//   - a datetime2(0) column: to the second, from the count of microseconds
//     since 1970 with a tie away from zero, so a tie before 1970 goes to the
//     earlier second;
//   - a datetime2(1) to (3) column: first to the millisecond the same way,
//     and then to the scale with a tie to the later unit, so .0495 is
//     rounded twice and lands as .1;
//   - a datetime2(4) or (5) column, a time, and a datetime or smalldatetime
//     column (sent as datetime2(3) and (0), which the server rounds again):
//     once, a tie to the later unit, before 1970 as after.
//
// A time of day that rounds to 24:00:00 comes back as day+1 at 0.
func (c *column) stamp(us int64) (days int64, units int64) {
	switch {
	case !c.once && c.scale == 0:
		sec := halfAway(us, 1_000_000)
		days = sec / 86400
		if units = sec - days*86400; units < 0 {
			units, days = units+86400, days-1
		}
	case !c.once && c.scale <= 3:
		ms := halfAway(us, 1000)
		days = ms / 86_400_000
		rem := ms - days*86_400_000
		if rem < 0 {
			rem, days = rem+86_400_000, days-1
		}
		d := c.timeDiv / 1000
		units = (rem + d/2) / d
	default:
		days = us / dayMicros
		rem := us - days*dayMicros
		if rem < 0 {
			rem, days = rem+dayMicros, days-1
		}
		units = (rem + c.timeDiv/2) / c.timeDiv * c.timeMul
	}
	if units >= c.dayUnits {
		units, days = 0, days+1
	}
	return days, units
}

func appendTime(buf []byte, t uint64, w int) []byte {
	buf = append(buf, byte(t), byte(t>>8), byte(t>>16))
	if w > 3 {
		buf = append(buf, byte(t>>24))
	}
	if w > 4 {
		buf = append(buf, byte(t>>32))
	}
	return buf
}

// Append appends the rows of a chunk to buf, each a ROW token and its values
// in the columns' order, and returns it. The chunk's vectors are read in
// place: it must stay alive until Append returns. After an error buf holds
// part of a row and nothing of it may be sent.
func (e *Encoder) Append(buf []byte, chunk mapping.DataChunk) ([]byte, error) {
	if n := int(mapping.DataChunkGetColumnCount(chunk)); n != len(e.cols) {
		return buf, fmt.Errorf("the bulk encoder was given a chunk of %d columns for %d columns of the table", n, len(e.cols))
	}
	for i := range e.cols {
		vec := mapping.DataChunkGetVector(chunk, mapping.IdxT(i))
		e.data[i], e.mask[i] = mapping.VectorGetData(vec), mapping.VectorGetValidity(vec)
	}
	size := int(mapping.DataChunkGetSize(chunk))
	for r := 0; r < size; r++ {
		buf = append(buf, 0xd1) // ROW
		for i := range e.cols {
			var kind Kind
			if buf, kind = e.cols[i].value(buf, e.data[i], e.mask[i], r); kind != "" {
				return buf, &Refused{Column: e.cols[i].name, Kind: kind}
			}
		}
	}
	return buf, nil
}

func valid(mask unsafe.Pointer, r int) bool {
	if mask == nil {
		return true
	}
	return *(*uint64)(unsafe.Add(mask, (r/64)*8))&(1<<(r%64)) != 0
}

// text reads a duckdb_string_t in place: a 4-byte length, then 12 bytes
// inline or a pointer at offset 8.
func text(data unsafe.Pointer, r int) string {
	p := unsafe.Add(data, r*16)
	n := *(*uint32)(p)
	if n <= 12 {
		return unsafe.String((*byte)(unsafe.Add(p, 4)), int(n))
	}
	return unsafe.String(*(**byte)(unsafe.Add(p, 8)), int(n))
}

// integer reads row r of a vector of signed integers w bytes wide.
func integer(data unsafe.Pointer, r, w int) int64 {
	switch w {
	case 1:
		return int64(*(*int8)(unsafe.Add(data, r)))
	case 2:
		return int64(*(*int16)(unsafe.Add(data, r*2)))
	case 4:
		return int64(*(*int32)(unsafe.Add(data, r*4)))
	}
	return *(*int64)(unsafe.Add(data, r*8))
}

// plpUnknown starts a (max) value whose whole length is unsaid, the only way
// a bulk copy takes one.
const plpUnknown = 0xfffffffffffffffe

// value appends row r of the column's vector. It returns the kind of value
// it refuses, or "".
func (c *column) value(buf []byte, data, mask unsafe.Pointer, r int) ([]byte, Kind) {
	if !valid(mask, r) {
		switch {
		case !c.nullable:
			return buf, Null
		case c.plp:
			return binary.LittleEndian.AppendUint64(buf, 0xffffffffffffffff), ""
		case c.kind == kUTF16 || c.kind == kBytes:
			return append(buf, 0xff, 0xff), ""
		}
		return append(buf, 0), ""
	}
	switch c.kind {
	case kInt:
		return c.integer(buf, data, r)
	case kFloat:
		if c.lenPrefix {
			buf = append(buf, byte(c.dstW))
		}
		if c.dstW == 4 {
			return binary.LittleEndian.AppendUint32(buf, *(*uint32)(unsafe.Add(data, r*4))), ""
		}
		return binary.LittleEndian.AppendUint64(buf, *(*uint64)(unsafe.Add(data, r*8))), ""
	case kBool:
		if c.lenPrefix {
			buf = append(buf, 1)
		}
		return append(buf, *(*byte)(unsafe.Add(data, r))), ""
	case kDecimal:
		return c.decimal(buf, data, r)
	case kStamp, kOffset, kDate, kTime:
		return c.moment(buf, data, r)
	case kGuid:
		// DuckDB holds a UUID as a 128-bit integer with its top bit
		// flipped; the wire has the first three groups little-endian.
		lo, hi := *(*uint64)(unsafe.Add(data, r*16)), *(*uint64)(unsafe.Add(data, r*16+8))^(1<<63)
		buf = append(buf, 16)
		buf = binary.LittleEndian.AppendUint32(buf, uint32(hi>>32))
		buf = binary.LittleEndian.AppendUint16(buf, uint16(hi>>16))
		buf = binary.LittleEndian.AppendUint16(buf, uint16(hi))
		return binary.BigEndian.AppendUint64(buf, lo), ""
	case kUTF16:
		return c.utf16(buf, text(data, r))
	}
	return c.bytes(buf, text(data, r))
}

func (c *column) integer(buf []byte, data unsafe.Pointer, r int) ([]byte, Kind) {
	le := binary.LittleEndian
	v := integer(data, r, c.srcW)
	if c.unsigned {
		v = int64(*(*uint8)(unsafe.Add(data, r)))
	}
	// A tinyint is unsigned on the wire; the others are signed.
	switch {
	case c.tiny && (v < 0 || v > 255), c.dstW == 2 && v != int64(int16(v)), c.dstW == 4 && v != int64(int32(v)):
		return buf, NumberOutOfRange
	}
	if c.lenPrefix {
		buf = append(buf, byte(c.dstW))
	}
	switch c.dstW {
	case 1:
		return append(buf, byte(v)), ""
	case 2:
		return le.AppendUint16(buf, uint16(v)), ""
	case 4:
		return le.AppendUint32(buf, uint32(v)), ""
	}
	return le.AppendUint64(buf, uint64(v)), ""
}

func (c *column) decimal(buf []byte, data unsafe.Pointer, r int) ([]byte, Kind) {
	le := binary.LittleEndian
	// The magnitude, as 128 bits, and the sign.
	var lo, hi uint64
	var neg bool
	if c.srcW == 16 {
		lo, hi = *(*uint64)(unsafe.Add(data, r*16)), *(*uint64)(unsafe.Add(data, r*16+8))
		if neg = int64(hi) < 0; neg {
			lo, hi = ^lo+1, ^hi
			if lo == 0 {
				hi++
			}
		}
	} else {
		v := integer(data, r, c.srcW)
		lo = uint64(v)
		if neg = v < 0; neg {
			lo = -lo
		}
	}
	if (c.limitLo != 0 || c.limitHi != 0) && (hi > c.limitHi || hi == c.limitHi && lo >= c.limitLo) {
		return buf, NumberOutOfRange
	}
	sign := byte(1)
	if neg {
		sign = 0
	}
	buf = append(buf, byte(c.dstW+1), sign)
	switch c.dstW {
	case 4:
		return le.AppendUint32(buf, uint32(lo)), ""
	case 8:
		return le.AppendUint64(buf, lo), ""
	case 12:
		return le.AppendUint32(le.AppendUint64(buf, lo), uint32(hi)), ""
	}
	return le.AppendUint64(le.AppendUint64(buf, lo), hi), ""
}

// moment appends a date, a time, a datetime2 or a datetimeoffset.
func (c *column) moment(buf []byte, data unsafe.Pointer, r int) ([]byte, Kind) {
	if c.kind == kDate {
		days := int64(*(*int32)(unsafe.Add(data, r*4)))
		if days < -epochDays || days > lastDay {
			return buf, DateOutOfRange
		}
		d := uint32(days + epochDays)
		return append(buf, 3, byte(d), byte(d>>8), byte(d>>16)), ""
	}
	us := *(*int64)(unsafe.Add(data, r*8))
	if c.nanos {
		return c.nanoMoment(buf, us)
	}
	if c.kind == kTime {
		if us < 0 || us >= dayMicros {
			return buf, TimeOutOfRange
		}
		days, t := c.stamp(us)
		if days > 0 {
			// It rounds to 24:00:00: the extension lands the last time the
			// column holds.
			t = c.dayUnits - 1
		}
		buf = append(buf, byte(c.timeW))
		return appendTime(buf, uint64(t), c.timeW), ""
	}
	// Before rounding: a time just before year 1 must not round into it,
	// and DuckDB's infinities must not overflow.
	if us < -epochDays*dayMicros || us >= (lastDay+1)*dayMicros {
		return buf, DateOutOfRange
	}
	days, t := c.stamp(us)
	if days > lastDay {
		return buf, DateOutOfRange
	}
	d := uint32(days + epochDays)
	if c.kind == kOffset {
		// Always at +00:00, as the extension sends it.
		buf = append(buf, byte(c.timeW+5))
		buf = appendTime(buf, uint64(t), c.timeW)
		return append(buf, byte(d), byte(d>>8), byte(d>>16), 0, 0), ""
	}
	buf = append(buf, byte(c.timeW+3))
	buf = appendTime(buf, uint64(t), c.timeW)
	return append(buf, byte(d), byte(d>>8), byte(d>>16)), ""
}

// nanoMoment appends a time(7), a datetime2(7) or a datetimeoffset(7) from
// a count of nanoseconds, which is how DuckDB holds a TIME_NS, a
// TIMESTAMP_NS and a TIMESTAMPTZ_NS: the columns of a Parquet file written
// in nanoseconds (file sources spec #394, section 9). The column holds
// units of 100 ns, and a value finer than that is cut to it, towards the
// earlier moment before 1970 too, as every read of scoot's cuts a fraction;
// every moment a count of nanoseconds can hold is between 1677 and 2262,
// inside the column's range.
func (c *column) nanoMoment(buf []byte, ns int64) ([]byte, Kind) {
	const dayNanos = dayMicros * 1000
	if c.kind == kTime {
		if ns < 0 || ns >= dayNanos {
			return buf, TimeOutOfRange
		}
		buf = append(buf, byte(c.timeW))
		return appendTime(buf, uint64(ns/100), c.timeW), ""
	}
	days := ns / dayNanos
	rem := ns - days*dayNanos
	if rem < 0 {
		rem, days = rem+dayNanos, days-1
	}
	d := uint32(days + epochDays)
	if c.kind == kOffset {
		buf = append(buf, byte(c.timeW+5))
		buf = appendTime(buf, uint64(rem/100), c.timeW)
		return append(buf, byte(d), byte(d>>8), byte(d>>16), 0, 0), ""
	}
	buf = append(buf, byte(c.timeW+3))
	buf = appendTime(buf, uint64(rem/100), c.timeW)
	return append(buf, byte(d), byte(d>>8), byte(d>>16)), ""
}

// utf16 appends text as nvarchar has it.
func (c *column) utf16(buf []byte, s string) ([]byte, Kind) {
	le := binary.LittleEndian
	at := len(buf)
	if c.plp {
		buf = le.AppendUint64(buf, plpUnknown)
		buf = append(buf, 0, 0, 0, 0)
	} else {
		buf = append(buf, 0, 0)
	}
	start := len(buf)
	buf = appendUTF16(buf, s)
	n := len(buf) - start
	switch {
	case !c.plp && n >= 0xffff:
		// 0xffff is the NULL, and a longer length would wrap.
		return buf, TooLong
	case !c.plp:
		le.PutUint16(buf[at:], uint16(n))
	case n == 0:
		buf = buf[:start] // the four zero bytes are the terminator
	default:
		le.PutUint32(buf[at+8:], uint32(n))
		buf = append(buf, 0, 0, 0, 0)
	}
	return buf, ""
}

// bytes appends a binary value, or text in a UTF-8 collation, as it is.
func (c *column) bytes(buf []byte, s string) ([]byte, Kind) {
	le := binary.LittleEndian
	switch {
	case !c.plp && len(s) >= 0xffff:
		return buf, TooLong
	case !c.plp:
		buf = le.AppendUint16(buf, uint16(len(s)))
		return append(buf, s...), ""
	}
	buf = le.AppendUint64(buf, plpUnknown)
	if len(s) > 0 {
		buf = le.AppendUint32(buf, uint32(len(s)))
		buf = append(buf, s...)
	}
	return append(buf, 0, 0, 0, 0), ""
}

// appendUTF16 appends s, which is UTF-8, as UTF-16LE. No UTF-8 byte makes
// more than one code unit, so 2*len(s) bytes is room enough.
func appendUTF16(buf []byte, s string) []byte {
	n := len(buf)
	buf = slices.Grow(buf, 2*len(s))[:n+2*len(s)]
	for i := 0; i < len(s); {
		b := s[i]
		if b < 0x80 {
			buf[n], buf[n+1] = b, 0
			n += 2
			i++
			continue
		}
		r, w := utf8.DecodeRuneInString(s[i:])
		i += w
		if r >= 0x10000 {
			r1, r2 := utf16.EncodeRune(r)
			buf[n], buf[n+1], buf[n+2], buf[n+3] = byte(r1), byte(r1>>8), byte(r2), byte(r2>>8)
			n += 4
		} else {
			buf[n], buf[n+1] = byte(r), byte(r>>8)
			n += 2
		}
	}
	return buf[:n]
}
