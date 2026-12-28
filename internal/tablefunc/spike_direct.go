package tablefunc

// SPIKE (#433), candidate B: the batch is the chunk. A batch is a DuckDB
// chunk of its own from the start, the setters write into its vectors on the
// kind's goroutine, and the function points its output at them
// (duckdb_vector_reference_vector). Nothing is copied on DuckDB's thread.
//
// What it costs: a batch owns memory of DuckDB's that Go's collector knows
// nothing of, so every batch has to be let go of by hand, whatever became
// of its read.

import (
	"errors"
	"fmt"
	"math/big"
	"runtime"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	mapping "github.com/duckdb/duckdb-go-bindings"
	"github.com/duckdb/duckdb-go/v2"
)

// liveChunks is how many chunks the batches hold that have not been let go
// of. A test holds it to none after a read, however the read ended.
var liveChunks atomic.Int64

// LiveChunks is how many DuckDB chunks the batches of every read hold.
func LiveChunks() int64 { return liveChunks.Load() }

// direct is what a batch of candidate B holds beside its rows.
type direct struct {
	on    bool
	chunk mapping.DataChunk
	// sealed says the long values and the NULLs are in the chunk.
	sealed bool
	// invalid is one more than the column a text value that is not valid
	// UTF-8 was set in, since a setter has no error to return.
	invalid int
}

// directTypes are the DuckDB types of an attempt's columns, made once.
func directTypes(columns []Column) []mapping.LogicalType {
	types := make([]mapping.LogicalType, len(columns))
	for i, c := range columns {
		switch c.Kind {
		case Integer:
			types[i] = mapping.CreateLogicalType(mapping.TypeBigInt)
		case Double:
			types[i] = mapping.CreateLogicalType(mapping.TypeDouble)
		case Decimal:
			types[i] = mapping.CreateDecimalType(uint8(c.Precision), uint8(c.Scale))
		case Text:
			types[i] = mapping.CreateLogicalType(mapping.TypeVarchar)
		case Bytes:
			types[i] = mapping.CreateLogicalType(mapping.TypeBlob)
		case Boolean:
			types[i] = mapping.CreateLogicalType(mapping.TypeBoolean)
		case Timestamp:
			types[i] = mapping.CreateLogicalType(mapping.TypeTimestamp)
		}
	}
	return types
}

// prepare gives a batch of candidate B a chunk to fill, if it has none.
func (b *Batch) prepare(a *attempt) {
	if !b.d.on || b.d.chunk.Ptr != nil {
		return
	}
	b.d.chunk = mapping.CreateDataChunk(a.types)
	liveChunks.Add(1)
	for col := range b.cols {
		v := &b.cols[col]
		v.vec = mapping.DataChunkGetVector(b.d.chunk, mapping.IdxT(col))
		v.data = mapping.VectorGetData(v.vec)
	}
	// A batch a kind takes and never hands over is simply dropped, and its
	// chunk with it only if something lets go of it then.
	runtime.SetFinalizer(b, (*Batch).release)
}

// release lets go of the batch's chunk, if it still has it.
func (b *Batch) release() {
	if b.d.chunk.Ptr == nil {
		return
	}
	mapping.DestroyDataChunk(&b.d.chunk)
	b.d.chunk.Ptr = nil
	liveChunks.Add(-1)
}

// width is how many bytes DuckDB keeps a decimal of a precision in.
func width(precision int) int {
	switch {
	case precision <= 4:
		return 2
	case precision <= 9:
		return 4
	case precision <= 18:
		return 8
	}
	return 16
}

func (v *vector) decimal(row int, units int64) {
	at := unsafe.Add(v.data, row*v.width)
	switch v.width {
	case 2:
		*(*int16)(at) = int16(units)
	case 4:
		*(*int32)(at) = int32(units)
	case 8:
		*(*int64)(at) = units
	default:
		*(*hugeint)(at) = hugeint{lower: uint64(units), upper: units >> 63}
	}
}

func (v *vector) wideDecimal(row int, units *big.Int) {
	if v.width == 16 {
		*(*hugeint)(unsafe.Add(v.data, row*16)) = huge(units)
		return
	}
	v.decimal(row, units.Int64())
}

// value sets a text or a bytes value: one of at most 12 bytes where it
// stands, and a longer one in the column's long values, with where it is
// among them until the batch is sealed.
func (v *vector) value(row int, val []byte) {
	at := (*text)(unsafe.Add(v.data, row*16))
	if len(val) <= 12 {
		*at = text{length: uint32(len(val))}
		copy(at.inline[:], val)
		return
	}
	*(*far)(unsafe.Pointer(at)) = far{length: uint32(len(val)), prefix: [4]byte(val[:4]), at: uintptr(len(v.long))}
	v.long = append(v.long, val...)
}

func (b *Batch) directText(col int, v *vector, value string) {
	if !utf8.ValidString(value) {
		b.d.invalid = col + 1
		value = ""
	}
	v.value(b.rows, unsafe.Slice(unsafe.StringData(value), len(value)))
}

// seal puts into the chunk what the setters could not: each column's long
// values, given to DuckDB in one call and each value pointed at its part of
// DuckDB's copy, and the NULLs. It runs on the kind's goroutine, as the
// batch is handed over.
func (b *Batch) seal() {
	if !b.d.on || b.d.sealed || b.d.chunk.Ptr == nil {
		return
	}
	b.d.sealed = true
	rows := b.rows
	for col := range b.cols {
		v := &b.cols[col]
		if (v.kind == Text || v.kind == Bytes) && len(v.long) > 0 {
			fars := unsafe.Slice((*far)(v.data), rows)
			first := -1
			for row := range rows {
				if !v.null[row] && fars[row].length > 12 {
					first = row
					break
				}
			}
			if first >= 0 {
				was := fars[first]
				mapping.UnsafeVectorAssignStringElementLen(v.vec, mapping.IdxT(first), v.long)
				base := fars[first].at
				fars[first] = was
				for row := first; row < rows; row++ {
					if !v.null[row] && fars[row].length > 12 {
						fars[row].at += base
					}
				}
			}
		}
		var mask []uint64
		for row, null := range v.null[:rows] {
			if !null {
				continue
			}
			if mask == nil {
				mapping.VectorEnsureValidityWritable(v.vec)
				mask = unsafe.Slice((*uint64)(mapping.VectorGetValidity(v.vec)), (rows+63)/64)
			}
			mask[row/64] &^= 1 << (row % 64)
		}
	}
}

// writeDirect points the function's output at the batch's vectors. The
// batch's chunk is let go of when the next one has taken its place, or the
// read has ended.
func (a *attempt) writeDirect(chunk *duckdb.DataChunk, b *Batch) error {
	if reachErr != nil {
		return reachErr
	}
	if b.d.invalid > 0 {
		return fmt.Errorf("column %s: a text value is not valid UTF-8", a.columns[b.d.invalid-1].Name)
	}
	if b.d.chunk.Ptr == nil {
		return errors.New("tablefunc: a batch with no chunk")
	}
	b.seal()
	raw := *(*mapping.DataChunk)(unsafe.Add(unsafe.Pointer(chunk), chunkHandle))
	projection := *(*[]int)(unsafe.Add(unsafe.Pointer(chunk), chunkProjection))
	out := int(mapping.DataChunkGetColumnCount(raw))
	for col := range b.cols {
		at := col
		if projection != nil {
			at = projection[col]
		}
		if at < 0 || at >= out {
			continue
		}
		mapping.VectorReferenceVector(mapping.DataChunkGetVector(raw, mapping.IdxT(at)), b.cols[col].vec)
	}
	if a.last.Ptr != nil {
		mapping.DestroyDataChunk(&a.last)
		liveChunks.Add(-1)
	}
	a.last, b.d.chunk.Ptr = b.d.chunk, nil
	runtime.SetFinalizer(b, nil)
	return nil
}

// letGo lets go of every chunk the attempt's batches still hold, once its
// statement has ended and its filler has returned.
func (a *attempt) letGo() {
	for b := range a.queue {
		b.release()
	}
	for {
		select {
		case b := <-a.free:
			b.release()
			continue
		default:
		}
		break
	}
	if a.last.Ptr != nil {
		mapping.DestroyDataChunk(&a.last)
		a.last.Ptr = nil
		liveChunks.Add(-1)
	}
	a.dropTypes()
}

// dropTypes lets go of the attempt's DuckDB types.
func (a *attempt) dropTypes() {
	for i := range a.types {
		mapping.DestroyLogicalType(&a.types[i])
	}
	a.types = nil
}
