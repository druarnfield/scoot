package mssql

import (
	"context"
	"fmt"
)

// RawRowSink takes a result set's rows as SQL Server sent them: each value's
// bytes off the wire, with no Go value made of it and no row sent to
// Rows.Next. The driver calls it on the goroutine that reads the response,
// so a sink that blocks holds the read. A sink's error ends the read and is
// returned by Rows.Next.
type RawRowSink interface {
	// RawColumns is called once a result set, before its first row.
	RawColumns(cols []RawColumn) error
	// RawValue is one value of the current row, columns in order. The bytes
	// are the driver's and good only until the call returns; a value of a
	// (max) type arrives whole. null is true for NULL, and b is then empty.
	RawValue(col int, b []byte, null bool) error
	// RawRowEnd follows a row's last value.
	RawRowEnd() error
}

// RawColumn is what a sink needs of a result column to decode its values.
type RawColumn struct {
	Name   string
	TypeID uint8 // the TDS type token, as in [MS-TDS] 2.2.5.4
	Size   int
	Prec   uint8
	Scale  uint8
}

type rawRowsKey struct{}

// WithRawRows returns a context under which a query hands its rows to sink
// and Rows.Next returns io.EOF once the last has gone.
func WithRawRows(ctx context.Context, sink RawRowSink) context.Context {
	return context.WithValue(ctx, rawRowsKey{}, sink)
}

// The four ways a value's length is sent.
const (
	rawFixed uint8 = iota
	rawByteLen
	rawShortLen
	rawPLP
)

// rawRows is the state of one response read into a sink.
type rawRows struct {
	sink  RawRowSink
	class []uint8
	pres  []byte // a row's null bitmap
	long  []byte // a (max) value, gathered from its chunks
}

func newRawRows(ctx context.Context) *rawRows {
	if sink, ok := ctx.Value(rawRowsKey{}).(RawRowSink); ok {
		return &rawRows{sink: sink}
	}
	return nil
}

func (rr *rawRows) columns(columns []columnStruct) error {
	cols := make([]RawColumn, len(columns))
	rr.class = make([]uint8, len(columns))
	for i := range columns {
		c := &columns[i]
		cols[i] = RawColumn{Name: c.ColName, TypeID: c.ti.TypeId, Size: c.ti.Size, Prec: c.ti.Prec, Scale: c.ti.Scale}
		switch c.ti.TypeId {
		case typeNull, typeInt1, typeBit, typeInt2, typeInt4, typeDateTim4, typeFlt4, typeMoney, typeDateTime, typeFlt8, typeMoney4, typeInt8:
			rr.class[i] = rawFixed
		case typeBigVarBin, typeBigVarChar, typeBigBinary, typeBigChar, typeNVarChar, typeNChar:
			rr.class[i] = rawShortLen
			if c.ti.Size == 0xffff {
				rr.class[i] = rawPLP
			}
		case typeXml, typeUdt:
			rr.class[i] = rawPLP
		case typeText, typeImage, typeNText, typeVariant:
			return fmt.Errorf("mssql: column %s has a type with no raw read (TDS type %#x)", c.ColName, c.ti.TypeId)
		default:
			rr.class[i] = rawByteLen
		}
		if c.isEncrypted() {
			return fmt.Errorf("mssql: column %s is encrypted and has no raw read", c.ColName)
		}
	}
	return rr.sink.RawColumns(cols)
}

// row reads one ROW or NBCROW token's values into the sink.
func (rr *rawRows) row(r *tdsBuffer, columns []columnStruct, nbc bool) error {
	if nbc {
		rr.pres = append(rr.pres[:0], r.rawBytes((len(columns)+7)/8, rr.pres)...)
	}
	for i := range columns {
		ti := &columns[i].ti
		var b []byte
		null := nbc && rr.pres[i/8]&(1<<(uint(i)%8)) != 0
		if !null {
			switch rr.class[i] {
			case rawFixed:
				b = r.rawBytes(ti.Size, ti.Buffer)
			case rawByteLen:
				n := int(r.byte())
				null = n == 0
				b = r.rawBytes(n, ti.Buffer)
			case rawShortLen:
				n := int(r.uint16())
				if null = n == 0xffff; !null {
					b = r.rawBytes(n, ti.Buffer)
				}
			case rawPLP:
				size := r.uint64()
				if null = size == _PLP_NULL; !null {
					rr.long = rr.long[:0]
					for n := r.uint32(); n != 0; n = r.uint32() {
						rr.long = append(rr.long, r.rawBytes(int(n), nil)...)
					}
					b = rr.long
				}
			}
		}
		if err := rr.sink.RawValue(i, b, null); err != nil {
			return err
		}
	}
	return rr.sink.RawRowEnd()
}

// rawBytes is the next n bytes of the response: a slice of the packet when
// they are all in it, good until the next read, and otherwise scratch, or a
// new slice when scratch is too small, filled across packets.
func (r *tdsBuffer) rawBytes(n int, scratch []byte) []byte {
	if n <= r.rsize-r.rpos {
		b := r.rbuf[r.rpos : r.rpos+n]
		r.rpos += n
		return b
	}
	if cap(scratch) < n {
		scratch = make([]byte, n)
	}
	r.ReadFull(scratch[:n])
	return scratch[:n]
}
