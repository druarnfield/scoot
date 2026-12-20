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
	"math"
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
)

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
	codepage  *charmap.Charmap
}

// noSend is a diagnostic: read and encode, send no rows.
var noSend bool

const epochDays = 719162 // 0001-01-01 to 1970-01-01

func planColumn(src column, dst mssql.BulkColumn) (encCol, error) {
	c := encCol{name: dst.Name}
	bad := func() (encCol, error) {
		return c, fmt.Errorf("encoder: column %s: DuckDB type %d into TDS type %#x is not built", dst.Name, src.typ, dst.TypeId)
	}
	intW := map[mapping.Type]int{duckdb.TYPE_TINYINT: 1, duckdb.TYPE_SMALLINT: 2, duckdb.TYPE_INTEGER: 4, duckdb.TYPE_BIGINT: 8, duckdb.TYPE_HUGEINT: 16}
	switch dst.TypeId {
	case tInt1, tInt2, tInt4, tInt8, tIntN:
		w, ok := intW[src.typ]
		if !ok || w > 8 {
			return bad()
		}
		c.kind, c.srcW = kInt, w
		c.dstW = map[uint8]int{tInt1: 1, tInt2: 2, tInt4: 4, tInt8: 8, tIntN: dst.Size}[dst.TypeId]
		c.lenPrefix = dst.TypeId == tIntN
	case tFlt8, tFltN:
		if src.typ != duckdb.TYPE_DOUBLE {
			return bad()
		}
		c.kind, c.srcW, c.dstW, c.lenPrefix = kFloat, 8, 8, dst.TypeId == tFltN
		if dst.TypeId == tFltN {
			c.dstW = dst.Size
		}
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
		switch {
		case dst.Scale <= 2:
			c.timeW = 3
		case dst.Scale <= 4:
			c.timeW = 4
		default:
			c.timeW = 5
		}
		c.timeDiv, c.timeMul = 1, 1
		for s := dst.Scale; s < 6; s++ {
			c.timeDiv *= 10
		}
		if dst.Scale == 7 {
			c.timeMul = 10
		}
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
		if lcid := dst.LcidAndFlags & 0xfffff; lcid != 0x409 || dst.CollationSort != 0 {
			return c, fmt.Errorf("encoder: column %s: collation LCID %#x sort %d: only Windows-1252 by LCID 0x409 is built", dst.Name, lcid, dst.CollationSort)
		}
		c.kind, c.srcW, c.plp, c.codepage = kText, 16, dst.Size == 0xffff, charmap.Windows1252
	case tBigVarBin:
		if src.typ != duckdb.TYPE_BLOB {
			return bad()
		}
		c.kind, c.srcW, c.plp = kBin, 16, dst.Size == 0xffff
	default:
		return bad()
	}
	return c, nil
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
		dst, err := bulk.Start()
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
				case c.lenPrefix || c.kind == kDecimal || c.kind == kTimestamp || c.kind == kDate:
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
				bits := *(*uint64)(unsafe.Add(data, r*8))
				if c.lenPrefix {
					buf = append(buf, byte(c.dstW))
				}
				if c.dstW == 4 {
					buf = le.AppendUint32(buf, math.Float32bits(float32(math.Float64frombits(bits))))
				} else {
					buf = le.AppendUint64(buf, bits)
				}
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
				const dayMicros = 86_400_000_000
				us := *(*int64)(unsafe.Add(data, r*8))
				days := us / dayMicros
				rem := us - days*dayMicros
				if rem < 0 {
					rem += dayMicros
					days--
				}
				t := uint64(rem / c.timeDiv * c.timeMul) // truncates below the column's scale
				d := uint32(days + epochDays)
				buf = append(buf, byte(c.timeW+3), byte(t), byte(t>>8), byte(t>>16))
				if c.timeW > 3 {
					buf = append(buf, byte(t>>24))
				}
				if c.timeW > 4 {
					buf = append(buf, byte(t>>32))
				}
				buf = append(buf, byte(d), byte(d>>8), byte(d>>16))
			case kDate:
				d := uint32(int64(*(*int32)(unsafe.Add(data, r*4))) + epochDays)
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
				buf = appendCodepage(buf, s, c.codepage)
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
