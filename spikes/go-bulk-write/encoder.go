// Prototype for issue #172: an INSERT BULK row encoder that reads DuckDB's
// column vectors in place and writes TDS ROW tokens without boxing a value.
//
// Throwaway. It covers the types the benchmark's shapes use and refuses the
// rest. It sends through go-mssqldb's connection by two small methods added to
// a copy of the driver (driverpatch/bulkraw.go): the driver still logs in,
// sends INSERT BULK and the column metadata, frames the packets and reads the
// reply; only the rows are encoded here.
package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/duckdb/duckdb-go-bindings"
	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"
	mssql "github.com/microsoft/go-mssqldb"
	"golang.org/x/text/encoding/charmap"
)

// TDS type tokens, as go-mssqldb names them.
const (
	tBit, tInt1, tInt2, tInt4, tInt8, tFlt8 = 0x32, 0x30, 0x34, 0x38, 0x7f, 0x3e
	tIntN, tBitN, tFltN                     = 0x26, 0x68, 0x6d
	tDecimalN, tNumericN                    = 0x6a, 0x6c
	tDateN, tDateTime2N                     = 0x28, 0x2a
	tBigVarBin, tBigVarChar, tBigChar       = 0xa5, 0xa7, 0xaf
	tNVarChar, tNChar                       = 0xe7, 0xef
	// Added for issue #185.
	tFlt4, tMoney, tMoney4, tMoneyN  = 0x3b, 0x3c, 0x7a, 0x6e
	tDateTime, tDateTim4, tDateTimeN = 0x3d, 0x3a, 0x6f
	tGuid, tTimeN, tDTON, tBigBinary = 0x24, 0x29, 0x2b, 0xad
)

// wireMode is how a char or varchar column is declared in the copy (issue
// #185). nvarchar: declared nvarchar and sent as UTF-16 unless its collation
// is a UTF-8 one, whose bytes are sent as they are. nvarchar-all: a UTF-8
// collation too. native: the column's own type, encoded here (code page 1252
// and UTF-8 only).
var wireMode = "nvarchar"

// roundMode is what a time finer than the wire type holds does. extension:
// as the mssql extension v0.3.0 was measured to (see stamp). halfup: to the
// nearest unit, a tie to the later one.
var roundMode = "extension"

const collationUTF8 = 0x04000000 // fUTF8 in a TDS collation's flags

func wire(c *mssql.BulkColumn) {
	if wireMode == "native" {
		return
	}
	// What the mssql extension v0.3.0 declares (read from its debug log):
	// the server then converts to the column's type as it does for the
	// extension.
	switch c.TypeId {
	case tMoney, tMoney4, tMoneyN:
		c.Prec, c.Scale = 19, 4
		if c.TypeId == tMoney4 || c.TypeId == tMoneyN && c.Size == 4 {
			c.Prec = 10
		}
		c.TypeId, c.Size = tDecimalN, 9
	case tNumericN:
		c.TypeId = tDecimalN
	case tDateTime, tDateTim4, tDateTimeN:
		c.Scale = 3 // datetime as datetime2(3)
		if c.TypeId == tDateTim4 || c.TypeId == tDateTimeN && c.Size == 4 {
			c.Scale = 0 // smalldatetime as datetime2(0)
		}
		c.TypeId, c.Size = tDateTime2N, 0
	case tBigBinary:
		c.TypeId = tBigVarBin
	case tNChar:
		c.TypeId = tNVarChar
	case tBigVarChar, tBigChar:
		if c.LcidAndFlags&collationUTF8 != 0 && wireMode != "nvarchar-all" {
			c.TypeId = tBigVarChar // UTF-8 bytes as they are
			return
		}
		c.TypeId = tNVarChar
		if c.Size > 4000 {
			c.Size = 0xffff // nvarchar(max)
		} else {
			c.Size *= 2
		}
	}
}

const (
	kInt = iota
	kFloat
	kBool
	kDecimal
	kTimestamp
	kDate
	kNText
	kText
	kBin
	kMoney
	kDateTime
	kSmallDateTime
	kGuid
	kTime
	kDTO
)

// encCol is how one column goes from a DuckDB vector to the row stream.
type encCol struct {
	name      string
	kind      int
	srcW      int  // bytes a value takes in the vector
	dstW      int  // bytes the value takes on the wire
	lenPrefix bool // a nullable fixed type: one length byte first
	plp       bool // a (max) type: partially length-prefixed
	timeW     int  // datetime2: bytes of the time part
	timeDiv   int64
	timeMul   int64
	codepage  *charmap.Charmap // nil: the bytes as they are (UTF-8)
	unsigned  bool
	dayUnits  int64 // datetime2, time, datetimeoffset: the column's units in a day
	scale     uint8
	once      bool // rounded once, a tie to the later unit, whatever the scale
}

// noSend is a diagnostic: read and encode, send no rows.
var noSend bool

const epochDays = 719162 // 0001-01-01 to 1970-01-01
const lastDay = 2932896  // 1970-01-01 to 9999-12-31

// smallDateTimeHalf is where a smalldatetime's seconds start rounding up.
var smallDateTimeHalf int64 = 30_000_000

func planColumn(src column, dst mssql.BulkColumn) (encCol, error) {
	c := encCol{name: dst.Name}
	bad := func() (encCol, error) {
		return c, fmt.Errorf("encoder: column %s: DuckDB type %d into TDS type %#x is not built", dst.Name, src.typ, dst.TypeId)
	}
	intW := map[mapping.Type]int{duckdb.TYPE_TINYINT: 1, duckdb.TYPE_SMALLINT: 2, duckdb.TYPE_INTEGER: 4, duckdb.TYPE_BIGINT: 8, duckdb.TYPE_HUGEINT: 16}
	switch dst.TypeId {
	case tInt1, tInt2, tInt4, tInt8, tIntN:
		w, ok := intW[src.typ]
		if src.typ == duckdb.TYPE_UTINYINT {
			w, ok, c.unsigned = 1, true, true
		}
		if !ok || w > 8 {
			return bad()
		}
		c.kind, c.srcW = kInt, w
		c.dstW = map[uint8]int{tInt1: 1, tInt2: 2, tInt4: 4, tInt8: 8, tIntN: dst.Size}[dst.TypeId]
		c.lenPrefix = dst.TypeId == tIntN
	case tFlt8, tFlt4, tFltN:
		c.kind, c.srcW, c.dstW, c.lenPrefix = kFloat, 8, 8, dst.TypeId == tFltN
		switch dst.TypeId {
		case tFltN:
			c.dstW = dst.Size
		case tFlt4:
			c.dstW = 4
		}
		switch {
		case src.typ == duckdb.TYPE_FLOAT && c.dstW == 4:
			c.srcW = 4
		case src.typ == duckdb.TYPE_DOUBLE && c.dstW == 8:
		default:
			return bad()
		}
	case tMoney, tMoney4, tMoneyN:
		if src.typ != duckdb.TYPE_DECIMAL || src.scale != 4 {
			return bad()
		}
		c.kind, c.srcW, c.lenPrefix = kMoney, intW[src.internal], dst.TypeId == tMoneyN
		c.dstW = map[uint8]int{tMoney: 8, tMoney4: 4, tMoneyN: dst.Size}[dst.TypeId]
	case tDateTime, tDateTim4, tDateTimeN:
		if src.typ != duckdb.TYPE_TIMESTAMP {
			return bad()
		}
		c.kind, c.srcW, c.lenPrefix = kDateTime, 8, dst.TypeId == tDateTimeN
		if dst.TypeId == tDateTim4 || dst.TypeId == tDateTimeN && dst.Size == 4 {
			c.kind = kSmallDateTime
		}
	case tGuid:
		if src.typ != duckdb.TYPE_UUID {
			return bad()
		}
		c.kind, c.srcW = kGuid, 16
	case tTimeN, tDTON:
		c.kind = kTime
		if dst.TypeId == tDTON {
			c.kind = kDTO
		}
		if c.kind == kTime && src.typ != duckdb.TYPE_TIME || c.kind == kDTO && src.typ != duckdb.TYPE_TIMESTAMP_TZ {
			return bad()
		}
		c.srcW = 8
		c.setScale(dst.Scale)
		c.once = c.kind == kTime // measured: a time is rounded once
	case tBit, tBitN:
		if src.typ != duckdb.TYPE_BOOLEAN {
			return bad()
		}
		c.kind, c.srcW, c.dstW, c.lenPrefix = kBool, 1, 1, dst.TypeId == tBitN
	case tDecimalN, tNumericN:
		switch {
		case src.typ == duckdb.TYPE_DECIMAL && src.scale == dst.Scale:
			c.srcW = intW[src.internal]
		case src.typ != duckdb.TYPE_DECIMAL && intW[src.typ] > 0 && dst.Scale == 0:
			c.srcW = intW[src.typ]
		default:
			return bad()
		}
		c.kind = kDecimal
		switch {
		case dst.Prec <= 9:
			c.dstW = 4
		case dst.Prec <= 19:
			c.dstW = 8
		case dst.Prec <= 28:
			c.dstW = 12
		default:
			c.dstW = 16
		}
	case tDateTime2N:
		if src.typ != duckdb.TYPE_TIMESTAMP {
			return bad()
		}
		c.kind, c.srcW = kTimestamp, 8
		c.setScale(dst.Scale)
		// A datetime or smalldatetime column, sent as datetime2(3) or (0):
		// the extension rounds to that once, a tie to the later unit.
		c.once = dst.ColumnTypeId != tDateTime2N
	case tDateN:
		if src.typ != duckdb.TYPE_DATE {
			return bad()
		}
		c.kind, c.srcW = kDate, 4
	case tNVarChar, tNChar:
		if src.typ != duckdb.TYPE_VARCHAR {
			return bad()
		}
		c.kind, c.srcW, c.plp = kNText, 16, dst.Size == 0xffff
	case tBigVarChar, tBigChar:
		if src.typ != duckdb.TYPE_VARCHAR {
			return bad()
		}
		// Only the code page the check needs. A real encoder maps every
		// collation to its code page, and sends UTF-8 as it is where the
		// collation is a UTF8 one.
		c.kind, c.srcW, c.plp = kText, 16, dst.Size == 0xffff
		if dst.LcidAndFlags&collationUTF8 == 0 {
			if lcid := dst.LcidAndFlags & 0xfffff; lcid != 0x409 && lcid != 0x809 {
				return c, fmt.Errorf("encoder: column %s: collation LCID %#x sort %d: native wire is built for Windows-1252 and UTF-8 only", dst.Name, lcid, dst.CollationSort)
			}
			c.codepage = charmap.Windows1252
		}
	case tBigVarBin, tBigBinary:
		if src.typ != duckdb.TYPE_BLOB {
			return bad()
		}
		c.kind, c.srcW, c.plp = kBin, 16, dst.Size == 0xffff
	default:
		return bad()
	}
	return c, nil
}

func (c *encCol) setScale(scale uint8) {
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

const dayMicros = 86_400_000_000

// splitDay cuts microseconds since 1970 into days and microseconds of the day.
func splitDay(us int64) (days, rem int64) {
	days = us / dayMicros
	rem = us - days*dayMicros
	if rem < 0 {
		rem += dayMicros
		days--
	}
	return
}

// halfAway divides rounding to the nearest, a tie away from zero.
func halfAway(x, d int64) int64 {
	if x < 0 {
		return -((-x + d/2) / d)
	}
	return (x + d/2) / d
}

// stamp is microseconds since 1970 as days since 1970 and the time of day in
// the wire type's units.
//
// In extension mode it rounds as the mssql extension v0.3.0 was measured to,
// every microsecond of a second at each scale (round.go): to scale 0 from the
// count of microseconds since 1970 with a tie away from zero, so a tie before
// 1970 goes to the earlier second; to scales 1 to 3 first to milliseconds the
// same way and then to the scale with a tie to the later unit, so .0495 is
// rounded twice and lands as .1; to scales 4 and 5 once, a tie to the later
// unit. A time, and a timestamp into a datetime or smalldatetime column (sent
// as datetime2(3) and datetime2(0), which the server then converts), are
// rounded once at every scale, a tie to the later unit.
func (c *encCol) stamp(us int64) (days int64, t uint64) {
	var units int64
	switch {
	case roundMode == "extension" && !c.once && c.scale == 0:
		sec := halfAway(us, 1_000_000)
		days = sec / 86400
		if units = sec - days*86400; units < 0 {
			units, days = units+86400, days-1
		}
	case roundMode == "extension" && !c.once && c.scale <= 3:
		ms := halfAway(us, 1000)
		days = ms / 86_400_000
		rem := ms - days*86_400_000
		if rem < 0 {
			rem, days = rem+86_400_000, days-1
		}
		d := c.timeDiv / 1000
		units = (rem + d/2) / d
	default:
		var rem int64
		days, rem = splitDay(us)
		units = (rem + c.timeDiv/2) / c.timeDiv * c.timeMul
	}
	if units >= c.dayUnits {
		units, days = 0, days+1
	}
	return days, uint64(units)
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

// loadEnc is one slice by the encoder: DuckDB chunks read in place, rows
// written as bytes, one atomic copy. With stream the result is not
// materialized: chunks come as the scan makes them.
func loadEnc(ctx context.Context, duck, ms *sql.DB, columns []string, query string, stream, tablock bool) error {
	dconn, err := duck.Conn(ctx)
	if err != nil {
		return err
	}
	defer dconn.Close()
	mconn, err := ms.Conn(ctx)
	if err != nil {
		return err
	}
	defer mconn.Close()
	return mconn.Raw(func(dc any) error {
		bulk := dc.(*mssql.Conn).CreateBulkContext(ctx, table, columns)
		bulk.Options.Tablock = tablock
		// As the extension sends: it asks for these three too.
		bulk.Options.KeepNulls, bulk.Options.CheckConstraints, bulk.Options.FireTriggers = true, true, true
		dst, err := bulk.StartAs(wire)
		if err != nil {
			return err
		}
		var sent int64
		err = dconn.Raw(func(dd any) error {
			return duckdb.WithNativeConnection(dd.(driver.Conn), func(c mapping.Connection) error {
				write := bulk.WriteRows
				if noSend {
					write = func([]byte, int) error { return nil }
				}
				n, err := encodeQuery(c, query, stream, dst, write)
				sent = n
				return err
			})
		})
		if err != nil {
			// A half-sent copy: the connection must not be used again.
			return errors.Join(err, driver.ErrBadConn)
		}
		if noSend {
			return driver.ErrBadConn // nothing was sent: drop the half-open copy
		}
		n, err := bulk.Done()
		if err == nil && n != sent {
			err = fmt.Errorf("encoder: sent %d rows, server counted %d", sent, n)
		}
		return err
	})
}

func encodeQuery(c mapping.Connection, query string, stream bool, dst []mssql.BulkColumn, write func([]byte, int) error) (int64, error) {
	var res mapping.Result
	if stream {
		var stmt mapping.PreparedStatement
		if mapping.Prepare(c, query, &stmt) == mapping.StateError {
			defer mapping.DestroyPrepare(&stmt)
			return 0, fmt.Errorf("prepare: %s", mapping.PrepareError(stmt))
		}
		defer mapping.DestroyPrepare(&stmt)
		if duckdb_go_bindings.ExecutePreparedStreaming(stmt, &res) == mapping.StateError {
			defer mapping.DestroyResult(&res)
			return 0, fmt.Errorf("query: %s", mapping.ResultError(&res))
		}
	} else if mapping.Query(c, query, &res) == mapping.StateError {
		defer mapping.DestroyResult(&res)
		return 0, fmt.Errorf("query: %s", mapping.ResultError(&res))
	}
	defer mapping.DestroyResult(&res)

	n := int(mapping.ColumnCount(&res))
	if n != len(dst) {
		return 0, fmt.Errorf("encoder: %d result columns, %d target columns", n, len(dst))
	}
	cols := make([]encCol, n)
	for i := range cols {
		var src column
		lt := mapping.ColumnLogicalType(&res, mapping.IdxT(i))
		src.typ = mapping.ColumnType(&res, mapping.IdxT(i))
		if src.typ == duckdb.TYPE_DECIMAL {
			src.internal = mapping.DecimalInternalType(lt)
			src.scale = mapping.DecimalScale(lt)
		}
		mapping.DestroyLogicalType(&lt)
		var err error
		if cols[i], err = planColumn(src, dst[i]); err != nil {
			return 0, err
		}
	}

	vecs := make([]unsafe.Pointer, n)
	masks := make([]unsafe.Pointer, n)
	buf := make([]byte, 0, 1<<20)
	var sent int64
	for {
		chunk := mapping.FetchChunk(res)
		if chunk.Ptr == nil {
			if msg := mapping.ResultError(&res); msg != "" {
				return sent, fmt.Errorf("fetch: %s", msg)
			}
			return sent, nil
		}
		size := int(mapping.DataChunkGetSize(chunk))
		if size == 0 {
			mapping.DestroyDataChunk(&chunk)
			return sent, nil
		}
		for ci := range cols {
			vec := mapping.DataChunkGetVector(chunk, mapping.IdxT(ci))
			vecs[ci], masks[ci] = mapping.VectorGetData(vec), mapping.VectorGetValidity(vec)
		}
		var err error
		buf, err = encodeChunk(buf[:0], cols, vecs, masks, size)
		if err == nil {
			err = write(buf, size)
		}
		mapping.DestroyDataChunk(&chunk)
		if err != nil {
			return sent, err
		}
		sent += int64(size)
	}
}

// encodeChunk appends one ROW token a row.
func encodeChunk(buf []byte, cols []encCol, vecs, masks []unsafe.Pointer, size int) ([]byte, error) {
	le := binary.LittleEndian
	for r := 0; r < size; r++ {
		buf = append(buf, 0xd1) // ROW
		for ci := range cols {
			c := &cols[ci]
			data := vecs[ci]
			if !valid(masks[ci], r) {
				switch {
				case c.kind == kNText || c.kind == kText || c.kind == kBin:
					if c.plp {
						buf = le.AppendUint64(buf, 0xffffffffffffffff)
					} else {
						buf = append(buf, 0xff, 0xff)
					}
				case c.lenPrefix || c.kind == kDecimal || c.kind == kTimestamp || c.kind == kDate || c.kind == kGuid || c.kind == kTime || c.kind == kDTO:
					buf = append(buf, 0)
				default:
					return buf, fmt.Errorf("encoder: NULL for the NOT NULL column %s", c.name)
				}
				continue
			}
			switch c.kind {
			case kInt:
				var v int64
				switch c.srcW {
				case 1:
					v = int64(*(*int8)(unsafe.Add(data, r)))
					if c.unsigned {
						v = int64(*(*uint8)(unsafe.Add(data, r)))
					}
				case 2:
					v = int64(*(*int16)(unsafe.Add(data, r*2)))
				case 4:
					v = int64(*(*int32)(unsafe.Add(data, r*4)))
				default:
					v = *(*int64)(unsafe.Add(data, r*8))
				}
				if c.lenPrefix {
					buf = append(buf, byte(c.dstW))
				}
				switch c.dstW {
				case 1:
					buf = append(buf, byte(v))
				case 2:
					buf = le.AppendUint16(buf, uint16(v))
				case 4:
					buf = le.AppendUint32(buf, uint32(v))
				default:
					buf = le.AppendUint64(buf, uint64(v))
				}
			case kFloat:
				if c.lenPrefix {
					buf = append(buf, byte(c.dstW))
				}
				if c.srcW == 4 {
					buf = le.AppendUint32(buf, *(*uint32)(unsafe.Add(data, r*4)))
				} else {
					buf = le.AppendUint64(buf, *(*uint64)(unsafe.Add(data, r*8)))
				}
			case kMoney:
				var v int64
				switch c.srcW {
				case 2:
					v = int64(*(*int16)(unsafe.Add(data, r*2)))
				case 4:
					v = int64(*(*int32)(unsafe.Add(data, r*4)))
				case 8:
					v = *(*int64)(unsafe.Add(data, r*8))
				default:
					lo, hi := *(*uint64)(unsafe.Add(data, r*16)), *(*int64)(unsafe.Add(data, r*16+8))
					v = int64(lo)
					if hi != v>>63 {
						return buf, fmt.Errorf("encoder: value out of range for the money column %s", c.name)
					}
				}
				if c.lenPrefix {
					buf = append(buf, byte(c.dstW))
				}
				if c.dstW == 4 {
					if v != int64(int32(v)) {
						return buf, fmt.Errorf("encoder: value out of range for the smallmoney column %s", c.name)
					}
					buf = le.AppendUint32(buf, uint32(v))
				} else {
					buf = le.AppendUint32(buf, uint32(uint64(v)>>32))
					buf = le.AppendUint32(buf, uint32(v))
				}
			case kDateTime:
				// Days since 1900 and three-hundredths of a second.
				days, rem := splitDay(*(*int64)(unsafe.Add(data, r*8)))
				ticks := (rem*3 + 5000) / 10000
				if roundMode == "trunc" {
					ticks = rem * 3 / 10000
				}
				if ticks >= 300*86400 {
					ticks, days = 0, days+1
				}
				if c.lenPrefix {
					buf = append(buf, 8)
				}
				buf = le.AppendUint32(buf, uint32(int32(days+25567)))
				buf = le.AppendUint32(buf, uint32(ticks))
			case kSmallDateTime:
				// Days since 1900 and minutes.
				days, rem := splitDay(*(*int64)(unsafe.Add(data, r*8)))
				mins := (rem + smallDateTimeHalf) / 60_000_000
				if roundMode == "trunc" {
					mins = rem / 60_000_000
				}
				if mins >= 1440 {
					mins, days = 0, days+1
				}
				if days+25567 < 0 || days+25567 > 65535 {
					return buf, fmt.Errorf("encoder: value out of range for the smalldatetime column %s", c.name)
				}
				if c.lenPrefix {
					buf = append(buf, 4)
				}
				buf = le.AppendUint16(buf, uint16(days+25567))
				buf = le.AppendUint16(buf, uint16(mins))
			case kGuid:
				// DuckDB holds a UUID as a 128-bit integer with its top bit
				// flipped; the wire has the first three groups little-endian.
				lo, hi := *(*uint64)(unsafe.Add(data, r*16)), *(*uint64)(unsafe.Add(data, r*16+8))^(1<<63)
				buf = append(buf, 16)
				buf = le.AppendUint32(buf, uint32(hi>>32))
				buf = le.AppendUint16(buf, uint16(hi>>16))
				buf = le.AppendUint16(buf, uint16(hi))
				buf = binary.BigEndian.AppendUint64(buf, lo)
			case kTime:
				us := *(*int64)(unsafe.Add(data, r*8))
				if us < 0 || us >= dayMicros {
					return buf, fmt.Errorf("encoder: time out of range for column %s", c.name)
				}
				days, t := c.stamp(us)
				if days > 0 {
					// Rounds to 24:00:00. The extension lands the last time
					// the column holds.
					if roundMode != "extension" {
						return buf, fmt.Errorf("encoder: time rounds to 24:00:00 in column %s", c.name)
					}
					t = uint64(c.dayUnits - 1)
				}
				buf = append(buf, byte(c.timeW))
				buf = appendTime(buf, t, c.timeW)
			case kDTO:
				us := *(*int64)(unsafe.Add(data, r*8))
				// Before rounding: a time just before year 1 must not round
				// into it, and DuckDB's infinity must not overflow.
				if us < -epochDays*dayMicros || us >= (lastDay+1)*dayMicros {
					return buf, fmt.Errorf("encoder: value out of range for column %s", c.name)
				}
				days, t := c.stamp(us)
				if days > lastDay {
					return buf, fmt.Errorf("encoder: value out of range for the datetimeoffset column %s", c.name)
				}
				d := uint32(days + epochDays)
				buf = append(buf, byte(c.timeW+5))
				buf = appendTime(buf, t, c.timeW)
				buf = append(buf, byte(d), byte(d>>8), byte(d>>16), 0, 0) // offset +00:00
			case kBool:
				if c.lenPrefix {
					buf = append(buf, 1)
				}
				buf = append(buf, *(*byte)(unsafe.Add(data, r)))
			case kDecimal:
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
					var v int64
					switch c.srcW {
					case 2:
						v = int64(*(*int16)(unsafe.Add(data, r*2)))
					case 4:
						v = int64(*(*int32)(unsafe.Add(data, r*4)))
					default:
						v = *(*int64)(unsafe.Add(data, r*8))
					}
					lo = uint64(v)
					if neg = v < 0; neg {
						lo = -lo
					}
				}
				sign := byte(1)
				if neg {
					sign = 0
				}
				buf = append(buf, byte(c.dstW+1), sign)
				switch c.dstW {
				case 4:
					if hi != 0 || lo>>32 != 0 {
						return buf, fmt.Errorf("encoder: decimal out of range for column %s", c.name)
					}
					buf = le.AppendUint32(buf, uint32(lo))
				case 8:
					if hi != 0 {
						return buf, fmt.Errorf("encoder: decimal out of range for column %s", c.name)
					}
					buf = le.AppendUint64(buf, lo)
				case 12:
					if hi>>32 != 0 {
						return buf, fmt.Errorf("encoder: decimal out of range for column %s", c.name)
					}
					buf = le.AppendUint64(buf, lo)
					buf = le.AppendUint32(buf, uint32(hi))
				default:
					buf = le.AppendUint64(buf, lo)
					buf = le.AppendUint64(buf, hi)
				}
			case kTimestamp:
				us := *(*int64)(unsafe.Add(data, r*8))
				// Before rounding: a time just before year 1 must not round
				// into it, and DuckDB's infinity must not overflow.
				if us < -epochDays*dayMicros || us >= (lastDay+1)*dayMicros {
					return buf, fmt.Errorf("encoder: value out of range for column %s", c.name)
				}
				days, t := c.stamp(us)
				if days > lastDay {
					return buf, fmt.Errorf("encoder: value out of range for the datetime2 column %s", c.name)
				}
				d := uint32(days + epochDays)
				buf = append(buf, byte(c.timeW+3))
				buf = appendTime(buf, t, c.timeW)
				buf = append(buf, byte(d), byte(d>>8), byte(d>>16))
			case kDate:
				days := int64(*(*int32)(unsafe.Add(data, r*4)))
				if days < -epochDays || days > lastDay {
					return buf, fmt.Errorf("encoder: value out of range for the date column %s", c.name)
				}
				d := uint32(days + epochDays)
				buf = append(buf, 3, byte(d), byte(d>>8), byte(d>>16))
			case kNText:
				s := str(data, r)
				at := len(buf)
				if c.plp {
					buf = le.AppendUint64(buf, 0xfffffffffffffffe)
					buf = append(buf, 0, 0, 0, 0)
				} else {
					buf = append(buf, 0, 0)
				}
				start := len(buf)
				buf = appendUTF16(buf, s)
				n := len(buf) - start
				if c.plp {
					if n == 0 {
						buf = buf[:start] // the four zero bytes are the terminator
					} else {
						le.PutUint32(buf[at+8:], uint32(n))
						buf = append(buf, 0, 0, 0, 0)
					}
				} else {
					le.PutUint16(buf[at:], uint16(n))
				}
			case kText:
				s := str(data, r)
				at := len(buf)
				if c.plp {
					buf = le.AppendUint64(buf, 0xfffffffffffffffe)
					buf = append(buf, 0, 0, 0, 0)
				} else {
					buf = append(buf, 0, 0)
				}
				start := len(buf)
				if c.codepage == nil {
					buf = append(buf, s...)
				} else {
					buf = appendCodepage(buf, s, c.codepage)
				}
				n := len(buf) - start
				if c.plp {
					if n == 0 {
						buf = buf[:start]
					} else {
						le.PutUint32(buf[at+8:], uint32(n))
						buf = append(buf, 0, 0, 0, 0)
					}
				} else {
					le.PutUint16(buf[at:], uint16(n))
				}
			case kBin:
				s := str(data, r)
				if c.plp {
					buf = le.AppendUint64(buf, 0xfffffffffffffffe)
					if len(s) > 0 {
						buf = le.AppendUint32(buf, uint32(len(s)))
						buf = append(buf, s...)
					}
					buf = append(buf, 0, 0, 0, 0)
				} else {
					buf = le.AppendUint16(buf, uint16(len(s)))
					buf = append(buf, s...)
				}
			}
		}
	}
	return buf, nil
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

// appendCodepage appends s, which is UTF-8, in a single-byte code page. A
// character the code page lacks goes as '?', as the server's own conversion
// from nvarchar does.
func appendCodepage(buf []byte, s string, cp *charmap.Charmap) []byte {
	for i := 0; i < len(s); {
		b := s[i]
		if b < 0x80 {
			buf = append(buf, b)
			i++
			continue
		}
		r, w := utf8.DecodeRuneInString(s[i:])
		i += w
		e, ok := cp.EncodeRune(r)
		if !ok {
			e = '?'
			if r >= 0x10000 {
				buf = append(buf, '?') // one a UTF-16 code unit, as the extension lands it
			}
		}
		buf = append(buf, e)
	}
	return buf
}
