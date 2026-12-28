package tablefunc

// SPIKE (#433), candidate A: the bulk write. A batch's column is copied into
// the DuckDB vector's memory in one pass, with no call a value. It reaches
// below the driver for the chunk's handle and its projection, which the
// driver keeps in fields it does not export.

import (
	"errors"
	"fmt"
	"math/big"
	"math/bits"
	"os"
	"reflect"
	"unicode/utf8"
	"unsafe"

	mapping "github.com/duckdb/duckdb-go-bindings"
	"github.com/duckdb/duckdb-go/v2"
)

// How the batches are written: "" is the driver's call a value, "bulk" is
// candidate A. SCOOT_HANDOFF_WRITE sets it for a process, and SetWrite for a
// measurement that takes both in one run.
var writeMode = os.Getenv("SCOOT_HANDOFF_WRITE")

// SetWrite chooses how the batches are written from now on, and returns what
// it was. No read may be in flight.
func SetWrite(mode string) (was string) {
	was, writeMode = writeMode, mode
	return was
}

// Where the driver's chunk keeps its handle and its projection. They are
// found by name, so a driver that renames or retypes either is refused when
// the first batch is written, not read wrongly.
var chunkHandle, chunkProjection, reachErr = func() (uintptr, uintptr, error) {
	t := reflect.TypeFor[duckdb.DataChunk]()
	handle, ok := t.FieldByName("chunk")
	if !ok || handle.Type != reflect.TypeFor[mapping.DataChunk]() {
		return 0, 0, errors.New("tablefunc: the driver's DataChunk has no field chunk of the bindings' DataChunk")
	}
	projection, ok := t.FieldByName("projection")
	if !ok || projection.Type != reflect.TypeFor[[]int]() {
		return 0, 0, errors.New("tablefunc: the driver's DataChunk has no field projection of []int")
	}
	return handle.Offset, projection.Offset, nil
}()

// text is DuckDB's duckdb_string_t: the length, then the value itself when
// it is of at most 12 bytes, and otherwise its first 4 bytes and a pointer.
type text struct {
	length uint32
	inline [12]byte
}

// hugeint is DuckDB's duckdb_hugeint.
type hugeint struct {
	lower uint64
	upper int64
}

// writeBulk puts a batch's vectors into the chunk's, a column at a time.
func (a *attempt) writeBulk(chunk *duckdb.DataChunk, b *Batch) error {
	if reachErr != nil {
		return reachErr
	}
	raw := *(*mapping.DataChunk)(unsafe.Add(unsafe.Pointer(chunk), chunkHandle))
	projection := *(*[]int)(unsafe.Add(unsafe.Pointer(chunk), chunkProjection))
	width := int(mapping.DataChunkGetColumnCount(raw))
	rows := b.rows
	for col := range b.cols {
		// The statement may take some of the columns, in an order of its
		// own: the driver says where each goes, and -1 for one not taken.
		at := col
		if projection != nil {
			at = projection[col]
		}
		if at < 0 || at >= width {
			continue
		}
		v := &b.cols[col]
		vec := mapping.DataChunkGetVector(raw, mapping.IdxT(at))
		data := mapping.VectorGetData(vec)
		switch v.kind {
		case Integer, Timestamp:
			copy(unsafe.Slice((*int64)(data), rows), v.ints[:rows])
		case Double:
			copy(unsafe.Slice((*float64)(data), rows), v.floats[:rows])
		case Boolean:
			copy(unsafe.Slice((*bool)(data), rows), v.bools[:rows])
		case Decimal:
			a.decimals(data, v, rows, a.columns[col].Precision)
		case Text:
			for row, value := range v.texts[:rows] {
				if !v.null[row] && !utf8.ValidString(value) {
					return fmt.Errorf("column %s: a text value is not valid UTF-8", a.columns[col].Name)
				}
			}
			a.long = joined(vec, data, rows, v.null, a.long, func(row int) []byte {
				return unsafe.Slice(unsafe.StringData(v.texts[row]), len(v.texts[row]))
			})
		case Bytes:
			a.long = joined(vec, data, rows, v.null, a.long, func(row int) []byte { return v.bytes[row] })
		}
		// The validity mask is made only for a column that has a NULL.
		var mask []uint64
		for row, null := range v.null[:rows] {
			if !null {
				continue
			}
			if mask == nil {
				mapping.VectorEnsureValidityWritable(vec)
				mask = unsafe.Slice((*uint64)(mapping.VectorGetValidity(vec)), (rows+63)/64)
			}
			mask[row/64] &^= 1 << (row % 64)
		}
	}
	return nil
}

// decimals writes a Decimal column in the width DuckDB keeps its precision
// in: 16, 32, 64 or 128 bits.
func (a *attempt) decimals(data unsafe.Pointer, v *vector, rows, precision int) {
	switch {
	case precision <= 4:
		out := unsafe.Slice((*int16)(data), rows)
		for row, units := range v.ints[:rows] {
			out[row] = int16(units)
		}
	case precision <= 9:
		out := unsafe.Slice((*int32)(data), rows)
		for row, units := range v.ints[:rows] {
			out[row] = int32(units)
		}
	case precision <= 18:
		copy(unsafe.Slice((*int64)(data), rows), v.ints[:rows])
	default:
		out := unsafe.Slice((*hugeint)(data), rows)
		for row, units := range v.ints[:rows] {
			if v.wide != nil && v.wide[row] != nil {
				out[row] = huge(v.wide[row])
				continue
			}
			out[row] = hugeint{lower: uint64(units), upper: units >> 63}
		}
	}
}

// huge is a count of at most 127 bits as DuckDB's 128, with no division.
func huge(units *big.Int) hugeint {
	var lower, upper uint64
	words := units.Bits()
	if bits.UintSize == 64 {
		if len(words) > 0 {
			lower = uint64(words[0])
		}
		if len(words) > 1 {
			upper = uint64(words[1])
		}
	} else {
		for i := 0; i < len(words) && i < 4; i++ {
			if i < 2 {
				lower |= uint64(words[i]) << (32 * i)
			} else {
				upper |= uint64(words[i]) << (32 * (i - 2))
			}
		}
	}
	if units.Sign() < 0 {
		var borrow uint64
		lower, borrow = bits.Sub64(0, lower, 0)
		upper, _ = bits.Sub64(0, upper, borrow)
	}
	return hugeint{lower: lower, upper: int64(upper)}
}

// far is a duckdb_string_t of more than 12 bytes: its length, its first 4
// bytes, and where DuckDB keeps the whole of it.
type far struct {
	length uint32
	prefix [4]byte
	at     uintptr
}

// joined writes a column of text or bytes. A value of at most 12 bytes is
// written where it stands. The longer ones are joined and given to DuckDB in
// one call, as the value of the first of them: DuckDB copies the whole into
// the vector's own memory, and each value is then pointed at its part of
// that copy. So a column costs one call into DuckDB, not one a value, and
// the memory is the vector's, to be let go of with it. long is the memory
// the values are joined in, kept from one column to the next.
func joined(vec mapping.Vector, data unsafe.Pointer, rows int, null []bool, long []byte, value func(row int) []byte) []byte {
	out := unsafe.Slice((*text)(data), rows)
	long = long[:0]
	first := -1
	for row := range rows {
		if null[row] {
			continue
		}
		val := value(row)
		if len(val) <= 12 {
			out[row] = text{length: uint32(len(val))}
			copy(out[row].inline[:], val)
			continue
		}
		if first < 0 {
			first = row
		}
		long = append(long, val...)
	}
	if first < 0 {
		return long
	}
	if len(long) > 1<<30 {
		// Too much for one value of DuckDB's: a call a value.
		for row := first; row < rows; row++ {
			if val := value(row); !null[row] && len(val) > 12 {
				mapping.UnsafeVectorAssignStringElementLen(vec, mapping.IdxT(row), val)
			}
		}
		return long[:0]
	}
	mapping.UnsafeVectorAssignStringElementLen(vec, mapping.IdxT(first), long)
	fars := unsafe.Slice((*far)(data), rows)
	at := fars[first].at
	for row := first; row < rows; row++ {
		if null[row] {
			continue
		}
		val := value(row)
		if len(val) <= 12 {
			continue
		}
		fars[row] = far{length: uint32(len(val)), prefix: [4]byte(val[:4]), at: at}
		at += uintptr(len(val))
	}
	return long
}
