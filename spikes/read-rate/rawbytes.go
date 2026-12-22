//go:build rawsink

package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	mssql "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// The raw read (ticket #231, change 5): the go-mssqldb copy hands each
// value's bytes as SQL Server sent them to a sink, and the decoders here
// write them straight into a batch's typed columns. No driver value and no
// row are made, and nothing crosses the driver's token channel but the end.

const hasRawSink = true

type rawKind uint8

const (
	rInt      rawKind = iota // tinyint to bigint
	rBit                     // bit
	rFloat                   // real and float
	rDecimal                 // decimal of up to 18 digits, as an int64 scaled by 10^scale
	rDecText                 // a wider decimal, as text
	rDateTime                // datetime2, as microseconds since 1970
	rDate                    // date, as days since 1970
	rUCS2                    // nchar and nvarchar
	rBytes                   // binary and varbinary
)

// The TDS type tokens the three tables use, as in [MS-TDS] 2.2.5.4.
const (
	tdsInt1, tdsBit, tdsInt2, tdsInt4, tdsFlt4, tdsFlt8, tdsInt8 = 0x30, 0x32, 0x34, 0x38, 0x3b, 0x3e, 0x7f
	tdsIntN, tdsBitN, tdsFltN, tdsDecimalN, tdsNumericN          = 0x26, 0x68, 0x6d, 0x6a, 0x6c
	tdsDateN, tdsDateTime2N                                      = 0x28, 0x2a
	tdsBigVarBin, tdsBigBinary, tdsNVarChar, tdsNChar            = 0xa5, 0xad, 0xe7, 0xef
)

type rawColumn struct {
	kind  rawKind
	scale int
}

var decimalType = regexp.MustCompile(`^DECIMAL\((\d+),(\d+)\)$`)

// rawSink is the go-mssqldb copy's RawRowSink over a stream.
type rawSink struct {
	ctx   context.Context
	s     *stream
	types []string // the DuckDB types the extension staged
	plan  []rawColumn
	m     mode
	b     *batch
	rows  int64
	text  []byte
}

// RawColumns plans each column's decoder from the driver's description of
// it and gives the stream its columns and the select list DuckDB runs.
func (k *rawSink) RawColumns(cols []mssql.RawColumn) error {
	if k.plan != nil {
		return errors.New("a second result set")
	}
	names, kinds, exprs := make([]string, len(cols)), make([]kind, len(cols)), make([]string, len(cols))
	k.plan = make([]rawColumn, len(cols))
	for i, c := range cols {
		p := &k.plan[i]
		dq := sqltext.DuckName(c.Name)
		t := plain(k.types[i])
		expr := dq
		switch c.TypeID {
		case tdsInt1, tdsInt2, tdsInt4, tdsInt8, tdsIntN:
			p.kind, kinds[i] = rInt, kInt64
		case tdsBit, tdsBitN:
			p.kind, kinds[i] = rBit, kBool
		case tdsFlt4, tdsFlt8, tdsFltN:
			p.kind, kinds[i] = rFloat, kFloat64
		case tdsDecimalN, tdsNumericN:
			p.scale = int(c.Scale)
			if m := decimalType.FindStringSubmatch(t); m != nil && c.Prec <= 18 && m[2] == strconv.Itoa(p.scale) {
				p.kind, kinds[i] = rDecimal, kInt64
				if p.scale > 0 {
					expr = dq + " * 0." + strings.Repeat("0", p.scale-1) + "1"
				}
			} else {
				p.kind, kinds[i] = rDecText, kString
			}
		case tdsDateTime2N:
			if c.Scale > 6 {
				return fmt.Errorf("column %s: datetime2(%d) has no raw decoder in this spike", c.Name, c.Scale)
			}
			p.kind, p.scale, kinds[i] = rDateTime, int(c.Scale), kInt64
			expr = "make_timestamp(" + dq + ")"
		case tdsDateN:
			p.kind, kinds[i] = rDate, kInt64
			expr = "DATE '1970-01-01' + CAST(" + dq + " AS INTEGER)"
		case tdsNVarChar, tdsNChar:
			p.kind, kinds[i] = rUCS2, kString
		case tdsBigVarBin, tdsBigBinary:
			p.kind, kinds[i] = rBytes, kBytes
		default:
			return fmt.Errorf("column %s: TDS type %#x has no raw decoder in this spike", c.Name, c.TypeID)
		}
		names[i] = c.Name
		exprs[i] = "CAST(" + expr + " AS " + t + ") AS " + dq
	}
	k.s.once.Do(func() {
		k.s.names, k.s.kinds, k.s.selected = names, kinds, strings.Join(exprs, ", ")
		close(k.s.ready)
	})
	if k.m != modeDiscard {
		k.b = k.s.get()
	}
	return nil
}

var pow10 = [...]int64{1, 10, 100, 1000, 10000, 100000, 1000000}

const daysTo1970 = 719162 // from 0001-01-01

func (k *rawSink) RawValue(col int, b []byte, null bool) error {
	if k.m == modeDiscard {
		return nil
	}
	p := &k.plan[col]
	c := &k.b.cols[col]
	r := k.b.n
	c.null[r] = null
	if null {
		return nil
	}
	bad := func() error { return fmt.Errorf("column %d: a value of %d bytes", col+1, len(b)) }
	switch p.kind {
	case rInt:
		switch len(b) {
		case 1:
			c.i64[r] = int64(b[0])
		case 2:
			c.i64[r] = int64(int16(binary.LittleEndian.Uint16(b)))
		case 4:
			c.i64[r] = int64(int32(binary.LittleEndian.Uint32(b)))
		case 8:
			c.i64[r] = int64(binary.LittleEndian.Uint64(b))
		default:
			return bad()
		}
	case rBit:
		if len(b) != 1 {
			return bad()
		}
		c.bl[r] = b[0] != 0
	case rFloat:
		switch len(b) {
		case 4:
			c.f64[r] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
		case 8:
			c.f64[r] = math.Float64frombits(binary.LittleEndian.Uint64(b))
		default:
			return bad()
		}
	case rDecimal:
		// A sign byte (0 is negative) and a little-endian magnitude.
		var v uint64
		switch len(b) {
		case 5:
			v = uint64(binary.LittleEndian.Uint32(b[1:]))
		case 9:
			v = binary.LittleEndian.Uint64(b[1:])
		default:
			return bad()
		}
		c.i64[r] = int64(v)
		if b[0] == 0 {
			c.i64[r] = -int64(v)
		}
	case rDecText:
		if n := len(b) - 1; n != 4 && n != 8 && n != 12 && n != 16 {
			return bad()
		}
		var w [16]byte
		copy(w[:], b[1:])
		k.text = appendDecimal(k.text[:0], binary.LittleEndian.Uint64(w[:8]), binary.LittleEndian.Uint64(w[8:]), b[0] == 0, p.scale)
		c.str[r] = string(k.text)
	case rDateTime:
		// The time in units of 10^-scale seconds in 3 to 5 bytes, then the
		// days since 0001-01-01 in 3.
		n := len(b) - 3
		if n < 3 || n > 5 {
			return bad()
		}
		var w [8]byte
		copy(w[:], b[:n])
		days := int64(b[n]) | int64(b[n+1])<<8 | int64(b[n+2])<<16
		c.i64[r] = (days-daysTo1970)*86400e6 + int64(binary.LittleEndian.Uint64(w[:]))*pow10[6-p.scale]
	case rDate:
		if len(b) != 3 {
			return bad()
		}
		c.i64[r] = (int64(b[0]) | int64(b[1])<<8 | int64(b[2])<<16) - daysTo1970
	case rUCS2:
		if len(b)%2 != 0 {
			return bad()
		}
		k.text = appendUCS2(k.text[:0], b)
		c.str[r] = string(k.text)
	case rBytes:
		c.byt[r] = append([]byte(nil), b...)
	}
	return nil
}

func (k *rawSink) RawRowEnd() error {
	k.rows++
	if k.m == modeDiscard {
		return nil
	}
	k.b.n++
	if k.b.n < k.s.size {
		return nil
	}
	return k.flush()
}

func (k *rawSink) flush() error {
	if k.m != modeQueue || k.b == nil || k.b.n == 0 {
		if k.b != nil {
			k.b.n = 0
		}
		return nil
	}
	select {
	case k.s.queue <- k.b:
	case <-k.ctx.Done():
		return context.Cause(k.ctx)
	}
	k.b = k.s.get()
	return nil
}

// startRaw reads one query through the raw sink on its own goroutine and
// closes the queue at its end.
func (s *stream) startRaw(ctx context.Context, conn *sql.Conn, query string, types []string, m mode) {
	go func() {
		defer close(s.queue)
		sink := &rawSink{ctx: ctx, s: s, types: types, m: m}
		err := conn.Raw(func(dc any) error {
			p, ok := dc.(driver.ConnPrepareContext)
			if !ok {
				return errors.New("the driver connection cannot query")
			}
			stmt, err := p.PrepareContext(ctx, query)
			if err != nil {
				return err
			}
			defer stmt.Close()
			rows, err := stmt.(driver.StmtQueryContext).QueryContext(mssql.WithRawRows(ctx, sink), nil)
			if err != nil {
				return err
			}
			defer rows.Close()
			// Every row goes to the sink; Next returns at the end.
			if err := rows.Next(make([]driver.Value, len(rows.Columns()))); err != io.EOF {
				if err == nil {
					err = errors.New("a row came through Rows.Next")
				}
				return err
			}
			return sink.flush()
		})
		s.rows.Add(sink.rows)
		s.fail(err)
		s.once.Do(func() { close(s.ready) })
	}()
}

// appendDecimal prints hi*2^64+lo, under 10^38, with a point before its last
// scale digits, as the driver prints a decimal.
func appendDecimal(out []byte, lo, hi uint64, negative bool, scale int) []byte {
	var d [40]byte
	i := len(d)
	if hi != 0 {
		var rem uint64
		lo, rem = bits.Div64(hi, lo, 1e19)
		for range 19 {
			i--
			d[i] = byte('0' + rem%10)
			rem /= 10
		}
	}
	for lo != 0 {
		i--
		d[i] = byte('0' + lo%10)
		lo /= 10
	}
	if negative && i < len(d) {
		out = append(out, '-')
	}
	for len(d)-i < scale+1 {
		i--
		d[i] = '0'
	}
	point := len(d) - scale
	out = append(out, d[i:point]...)
	if scale > 0 {
		out = append(out, '.')
		out = append(out, d[point:]...)
	}
	return out
}

// appendUCS2 appends UTF-16LE text as UTF-8; a surrogate with no partner
// becomes U+FFFD, as the driver makes it.
func appendUCS2(out, b []byte) []byte {
	for i := 0; i < len(b); i += 2 {
		u := uint16(b[i]) | uint16(b[i+1])<<8
		if u < 0x80 {
			out = append(out, byte(u))
			continue
		}
		r := rune(u)
		if utf16.IsSurrogate(r) {
			r = utf8.RuneError
			if i+3 < len(b) {
				if pair := utf16.DecodeRune(rune(u), rune(uint16(b[i+2])|uint16(b[i+3])<<8)); pair != utf8.RuneError {
					r = pair
					i += 2
				}
			}
		}
		out = utf8.AppendRune(out, r)
	}
	return out
}
