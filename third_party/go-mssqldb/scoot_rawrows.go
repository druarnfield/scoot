package mssql

import (
	"context"
	"fmt"
	"slices"
)

// RawRowSink takes a result set's rows as SQL Server sent them: each value's
// bytes off the wire, with no Go value made of it and no row sent to
// Rows.Next. The driver calls it on the goroutine that reads the response,
// from before the query returns, so a sink that blocks holds the read. It
// must not panic, and must stop waiting when the context WithRawRows was given
// is done.
//
// A sink's error ends the read and is returned by the query or by Rows.Next;
// the connection is closed, since the rest of the rows is still on it. Once
// that context is done any error is taken as the sink giving up with it: the
// read ends as a cancelled one does, and the connection is kept.
type RawRowSink interface {
	// RawColumns is called once a result set, before its first row.
	RawColumns(cols []RawColumn) error
	// RawValue is one value of the current row, columns in order. The bytes
	// are the driver's and good only until the call returns; a value of a
	// (max) or a legacy long type arrives whole. null is true for NULL, and
	// b is then empty.
	RawValue(col int, b []byte, null bool) error
	// RawRowEnd follows a row's last value.
	RawRowEnd() error
}

// RawColumn is what a sink needs of a result column to decode its values.
type RawColumn struct {
	Name   string
	TypeID uint8 // the TDS type token, as in [MS-TDS] 2.2.5.4
	Size   int   // in bytes; 0xffff for a (max) type
	Prec   uint8
	Scale  uint8
}

type rawRowsKey struct{}

// rawRowsValue is what WithRawRows leaves in the context: the sink, and the
// context the caller knows.
type rawRowsValue struct {
	sink RawRowSink
	ctx  context.Context
}

// WithRawRows returns a context under which a query hands its rows to sink
// and Rows.Next returns io.EOF once the last has gone.
//
// Once the context is done no further value is handed over, a row begun is
// left without its end, and Rows.Next returns an error: the context's, an
// Error that says the read was cut short, or that the server did not confirm
// the cancellation. It never returns io.EOF for a result the sink was not
// given whole. Rows.Close, which cancels too, may return the second.
func WithRawRows(ctx context.Context, sink RawRowSink) context.Context {
	return context.WithValue(ctx, rawRowsKey{}, rawRowsValue{sink, ctx})
}

// The ways a value's length is sent.
const (
	rawFixed uint8 = iota
	rawByteLen
	rawShortLen
	rawPLP
	rawLongLen
)

// rawRows is the state of one response read into a sink.
type rawRows struct {
	ctx   context.Context // the response's, derived from asked
	asked context.Context // the one WithRawRows was given
	ch    chan tokenStruct
	sink  RawRowSink
	class []uint8
	pres  []byte // a row's null bitmap
	long  []byte // a value gathered from its chunks
	// cut says the context was done with rows still to come. They are read
	// and dropped, so the server's answer to the driver's attention is found.
	cut bool
}

func newRawRows(ctx context.Context, ch chan tokenStruct) *rawRows {
	if v, ok := ctx.Value(rawRowsKey{}).(rawRowsValue); ok && v.sink != nil {
		return &rawRows{ctx: ctx, asked: v.ctx, ch: ch, sink: v.sink}
	}
	return nil
}

// done is why the read is to stop, or nil. A cancellation closes the caller's
// context before it reaches the one derived from it here, and a sink that
// waits on the caller's can answer in between, so both are asked. Rows.Close
// cancels the derived one alone.
func (rr *rawRows) done() error {
	if err := rr.asked.Err(); err != nil {
		return err
	}
	return rr.ctx.Err()
}

// end follows the response's last token. A response can end whole just as
// its context is cancelled, with rows dropped and nothing else to say so. It
// is said by a DONE token with an error: Rows.Next returns that error, and
// readCancelConfirmation passes it by and goes on to the server's answer,
// where a bare error would make it give the connection up.
func (rr *rawRows) end() {
	if rr != nil && rr.cut {
		rr.ch <- doneStruct{Status: doneError, errors: []Error{{Message: "the read was cut short: " + rr.done().Error()}}}
	}
}

func (rr *rawRows) columns(r *tdsBuffer, columns []columnStruct) error {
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
		case typeText, typeImage, typeNText:
			rr.class[i] = rawLongLen
		case typeVariant:
			return rr.fail(r, fmt.Errorf("mssql: column %s is a sql_variant and has no raw read", c.ColName))
		default:
			rr.class[i] = rawByteLen
		}
		if c.isEncrypted() {
			return rr.fail(r, fmt.Errorf("mssql: column %s is encrypted and has no raw read", c.ColName))
		}
	}
	return rr.took(r, rr.sink.RawColumns(cols))
}

// row reads one ROW or NBCROW token's values into the sink.
func (rr *rawRows) row(r *tdsBuffer, columns []columnStruct, nbc bool) error {
	if nbc {
		rr.pres = append(rr.pres[:0], r.rawBytes((len(columns)+7)/8, rr.pres)...)
	}
	rr.cut = rr.cut || rr.done() != nil
	for i := range columns {
		var b []byte
		null := nbc && rr.pres[i/8]&(1<<(uint(i)%8)) != 0
		if !null {
			b, null = rr.value(r, &columns[i].ti, rr.class[i])
		}
		if rr.cut {
			continue
		}
		if err := rr.took(r, rr.sink.RawValue(i, b, null)); err != nil {
			return err
		}
	}
	if rr.cut {
		return nil
	}
	return rr.took(r, rr.sink.RawRowEnd())
}

// took is what becomes of a sink's answer. Once the context is done any error
// is the sink giving up with it, and the rest is dropped.
func (rr *rawRows) took(r *tdsBuffer, err error) error {
	if err == nil {
		return nil
	}
	if rr.done() != nil {
		rr.cut = true
		return nil
	}
	return rr.fail(r, err)
}

// fail ends the read with the rest of the response unread. The connection is
// closed, so that no later query on it is answered with these rows.
func (rr *rawRows) fail(r *tdsBuffer, err error) error {
	_ = r.transport.Close()
	return err
}

// value is the next value's bytes, good until the next read.
func (rr *rawRows) value(r *tdsBuffer, ti *typeInfo, class uint8) (b []byte, null bool) {
	switch class {
	case rawByteLen:
		n := int(r.byte())
		return r.rawBytes(n, ti.Buffer), n == 0
	case rawShortLen:
		n := int(r.uint16())
		if n == 0xffff {
			return nil, true
		}
		return r.rawBytes(n, ti.Buffer), false
	case rawPLP:
		if r.uint64() == _PLP_NULL {
			return nil, true
		}
		rr.long = rr.long[:0]
		for n := r.uint32(); n != 0; n = r.uint32() {
			rr.gather(r, int(n))
		}
		return rr.long, false
	case rawLongLen:
		n := int(r.byte()) // of the text pointer
		if n == 0 {
			return nil, true
		}
		r.rawBytes(n, nil)
		r.uint64() // the timestamp
		size := r.int32()
		if size == -1 {
			return nil, true
		}
		if size < 0 {
			badStreamPanicf("invalid length %d of a long value", size)
		}
		rr.long = rr.long[:0]
		rr.gather(r, int(size))
		return rr.long, false
	default: // rawFixed
		return r.rawBytes(ti.Size, ti.Buffer), false
	}
}

// gather adds the next n bytes to the value being gathered, or drops them
// once the context is done. The length is the server's word, so room is made
// only as the bytes arrive.
func (rr *rawRows) gather(r *tdsBuffer, n int) {
	for n > 0 {
		if rr.cut = rr.cut || rr.done() != nil; rr.cut {
			rr.long = rr.long[:0]
		}
		step := min(n, 1<<15)
		at := len(rr.long)
		rr.long = slices.Grow(rr.long, step)[:at+step]
		r.ReadFull(rr.long[at:])
		n -= step
	}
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
