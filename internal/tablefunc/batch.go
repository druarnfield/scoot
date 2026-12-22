package tablefunc

import "math/big"

// Batch is up to batchRows rows on their way to DuckDB, held column by
// column, each column a typed vector of its kind. A kind's reader adds rows
// to it a row at a time: it sets every column of the row, then calls Add.
// A value is decoded once, into its column; there is no value type.
//
// Setting a column with a setter of another kind panics: that is a fault in
// the kind's reader, not in its rows.
type Batch struct {
	rows int
	cols []vector
	// err is the error that ended the rows after these.
	err error
}

// vector is one column of a batch. Only the slice of its kind is made.
type vector struct {
	kind Kind
	null []bool
	// ints holds an Integer, a Decimal as a count of its smallest units,
	// and a Timestamp as microseconds since 1970-01-01 00:00:00.
	ints   []int64
	floats []float64
	texts  []string
	bytes  [][]byte
	bools  []bool
	// wide holds a Decimal whose count does not fit 64 bits; it is made
	// the first time one arrives, and nil in a row of ints.
	wide []*big.Int
}

func newBatch(columns []Column) *Batch {
	b := &Batch{cols: make([]vector, len(columns))}
	for i, col := range columns {
		v := &b.cols[i]
		v.kind = col.Kind
		v.null = make([]bool, batchRows)
		switch col.Kind {
		case Integer, Decimal, Timestamp:
			v.ints = make([]int64, batchRows)
		case Double:
			v.floats = make([]float64, batchRows)
		case Text:
			v.texts = make([]string, batchRows)
		case Bytes:
			v.bytes = make([][]byte, batchRows)
		case Boolean:
			v.bools = make([]bool, batchRows)
		}
	}
	return b
}

// reset empties the batch for its next rows. Text and bytes are let go of.
func (b *Batch) reset() {
	b.rows, b.err = 0, nil
	for i := range b.cols {
		clear(b.cols[i].texts)
		clear(b.cols[i].bytes)
		clear(b.cols[i].wide)
	}
}

// Len is how many rows the batch holds.
func (b *Batch) Len() int { return b.rows }

// Full reports whether the batch has room for no more rows.
func (b *Batch) Full() bool { return b.rows == batchRows }

// Add ends the row whose columns were set: it is in the batch.
func (b *Batch) Add() { b.rows++ }

func (b *Batch) at(col int, kind Kind) *vector {
	v := &b.cols[col]
	if v.kind != kind {
		panic("tablefunc: a " + kind.String() + " value set in column of kind " + v.kind.String())
	}
	v.null[b.rows] = false
	return v
}

// Null sets the column of the row being added to NULL, whatever its kind.
func (b *Batch) Null(col int) {
	v := &b.cols[col]
	v.null[b.rows] = true
	if v.wide != nil {
		v.wide[b.rows] = nil
	}
}

// Int sets an Integer column.
func (b *Batch) Int(col int, value int64) { b.at(col, Integer).ints[b.rows] = value }

// Double sets a Double column. INF and NaN are DuckDB's too.
func (b *Batch) Double(col int, value float64) { b.at(col, Double).floats[b.rows] = value }

// Decimal sets a Decimal column to a count of its smallest units: 12.34 in
// a column of scale 2 is 1234.
func (b *Batch) Decimal(col int, units int64) {
	v := b.at(col, Decimal)
	v.ints[b.rows] = units
	if v.wide != nil {
		v.wide[b.rows] = nil
	}
}

// WideDecimal sets a Decimal column to a count of its smallest units that
// may not fit 64 bits. The batch keeps the value until it is handed over.
func (b *Batch) WideDecimal(col int, units *big.Int) {
	v := b.at(col, Decimal)
	if v.wide == nil {
		v.wide = make([]*big.Int, batchRows)
	}
	v.wide[b.rows] = units
}

// Text sets a Text column.
func (b *Batch) Text(col int, value string) { b.at(col, Text).texts[b.rows] = value }

// Bytes sets a Bytes column. The batch keeps the slice until it is handed
// over: the reader must not change it.
func (b *Batch) Bytes(col int, value []byte) { b.at(col, Bytes).bytes[b.rows] = value }

// Bool sets a Boolean column.
func (b *Batch) Bool(col int, value bool) { b.at(col, Boolean).bools[b.rows] = value }

// Timestamp sets a Timestamp column to microseconds since 1970-01-01
// 00:00:00, a timestamp without a time zone. It is never a Go time value, so
// nothing here can apply a zone to it.
func (b *Batch) Timestamp(col int, micros int64) { b.at(col, Timestamp).ints[b.rows] = micros }
