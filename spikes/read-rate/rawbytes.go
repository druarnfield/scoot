//go:build !pristine

package main

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The raw-bytes read (ticket #188): the go-ora copy hands each column's
// bytes as Oracle sent them to a sink, and the decoders here write them
// straight into a batch's typed columns. No driver value, no row, and for
// a date scoot's own decoder with a companion text column (ticket #180's
// option C).

type rawKind uint8

const (
	rInt     rawKind = iota // NUMBER as an int64 scaled by 10^scale
	rNumText                // NUMBER as decimal text, for more than 18 digits
	rString                 // VARCHAR2 and CHAR, the database character set taken as UTF-8
	rDate                   // DATE and TIMESTAMP: a value column and a companion text column
	rDouble                 // BINARY_DOUBLE
	rBytes                  // RAW
)

type rawColumn struct {
	kind  rawKind
	scale int
	out   int // the batch column it fills; a date's companion is out+1
}

var decimalType = regexp.MustCompile(`^DECIMAL\((\d+),(\d+)\)$`)

// oraRawPlan is the SELECT the raw read sends, the select list DuckDB runs
// over its rows, and how each result column is decoded.
func oraRawPlan(obj source.OracleObject, cols []source.Column, types []string) (query, selected string, names []string, kinds []kind, plan []rawColumn, err error) {
	var items, exprs []string
	add := func(name string, k kind) int {
		names, kinds = append(names, name), append(kinds, k)
		return len(names) - 1
	}
	for i, c := range cols {
		q := `"` + c.Name + `"`
		dq := sqltext.DuckName(c.Name)
		t := plain(types[i])
		cast := func(expr string) string { return "CAST(" + expr + " AS " + t + ") AS " + dq }
		digits, local, isTS := source.OracleTimestamp(c.Type)
		switch {
		case (c.Type == "DATE" || isTS) && digits <= 6:
			inner := q
			if local {
				inner = "SYS_EXTRACT_UTC(" + q + ")"
			}
			items = append(items, inner+" AS "+q)
			out := add(c.Name, kTime)
			add(c.Name+"__P", kString)
			expr := fmt.Sprintf("CASE WHEN %s IS NULL THEN %s END", sqltext.DuckName(c.Name+"__P"), dq)
			if local {
				expr = "timezone('UTC', " + expr + ")"
			}
			exprs = append(exprs, cast(expr))
			plan = append(plan, rawColumn{kind: rDate, out: out})
		case strings.HasPrefix(c.Type, "NUMBER") || strings.HasPrefix(c.Type, "FLOAT"):
			items = append(items, q)
			m := decimalType.FindStringSubmatch(t)
			switch {
			case t == "BIGINT" || t == "INTEGER" || t == "SMALLINT" || t == "TINYINT":
				plan = append(plan, rawColumn{kind: rInt, out: add(c.Name, kInt64)})
				exprs = append(exprs, cast(dq))
			case m != nil && atoi(m[1]) <= 18:
				scale := atoi(m[2])
				plan = append(plan, rawColumn{kind: rInt, scale: scale, out: add(c.Name, kInt64)})
				if scale == 0 {
					exprs = append(exprs, cast(dq))
				} else {
					exprs = append(exprs, cast(dq+" * 0."+strings.Repeat("0", scale-1)+"1"))
				}
			default:
				plan = append(plan, rawColumn{kind: rNumText, out: add(c.Name, kString)})
				exprs = append(exprs, cast(dq))
			}
		case c.Type == "BINARY_DOUBLE":
			items = append(items, q)
			plan = append(plan, rawColumn{kind: rDouble, out: add(c.Name, kFloat64)})
			exprs = append(exprs, cast(dq))
		case strings.HasPrefix(c.Type, "VARCHAR2") || strings.HasPrefix(c.Type, "CHAR"):
			items = append(items, q)
			plan = append(plan, rawColumn{kind: rString, out: add(c.Name, kString)})
			exprs = append(exprs, cast(dq))
		case strings.HasPrefix(c.Type, "RAW"):
			items = append(items, q)
			plan = append(plan, rawColumn{kind: rBytes, out: add(c.Name, kBytes)})
			exprs = append(exprs, cast(dq))
		default:
			return "", "", nil, nil, nil, fmt.Errorf("column %s: %s has no raw decoder in this spike", c.Name, c.Type)
		}
	}
	return "SELECT " + strings.Join(items, ", ") + " FROM " + obj.Quoted(), strings.Join(exprs, ", "), names, kinds, plan, nil
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// rawSink is the go-ora copy's RawSink over a stream.
type rawSink struct {
	ctx  context.Context
	s    *stream
	plan []rawColumn
	m    mode
	b    *batch
	last [][]byte // each column's bytes in the previous row, for a repeat
	rows int64
	text []byte
}

func (k *rawSink) RawValue(col int, b []byte) error {
	k.last[col] = append(k.last[col][:0], b...)
	if k.m == modeDiscard {
		return nil
	}
	return k.put(col, b)
}

func (k *rawSink) RawRepeat(col int) error {
	if k.m == modeDiscard {
		return nil
	}
	return k.put(col, k.last[col])
}

func (k *rawSink) put(col int, b []byte) error {
	p := &k.plan[col]
	c := &k.b.cols[p.out]
	r := k.b.n
	null := len(b) == 0
	c.null[r] = null
	if p.kind == rDate {
		k.b.cols[p.out+1].null[r] = true
	}
	if null {
		if c.end != nil {
			c.end[r] = uint32(len(c.buf))
		}
		return nil
	}
	if c.end != nil {
		// Packed: the value's bytes go on the column's buffer, no Go string.
		if p.kind == rNumText {
			var err error
			if c.buf, err = numberText(c.buf, b); err != nil {
				return fmt.Errorf("column %d: %w", col+1, err)
			}
		} else {
			c.buf = append(c.buf, b...)
		}
		c.end[r] = uint32(len(c.buf))
		return nil
	}
	switch p.kind {
	case rInt:
		v, err := numberScaled(b, p.scale)
		if err != nil {
			return fmt.Errorf("column %d: %w", col+1, err)
		}
		c.i64[r] = v
	case rNumText:
		var err error
		if k.text, err = numberText(k.text[:0], b); err != nil {
			return fmt.Errorf("column %d: %w", col+1, err)
		}
		c.str[r] = string(k.text)
	case rString:
		c.str[r] = string(b)
	case rBytes:
		c.byt[r] = append([]byte(nil), b...)
	case rDouble:
		if len(b) < 8 {
			return fmt.Errorf("column %d: a BINARY_DOUBLE of %d bytes", col+1, len(b))
		}
		u := binary.BigEndian.Uint64(b)
		if u&(1<<63) != 0 {
			u &^= 1 << 63
		} else {
			u = ^u
		}
		c.f64[r] = math.Float64frombits(u)
	case rDate:
		us, ok, err := dateMicros(b)
		if err != nil {
			return fmt.Errorf("column %d: %w", col+1, err)
		}
		if !ok {
			// A date the target cannot hold: Oracle's printed text goes in
			// the companion column, for the check before writing.
			c.null[r] = true
			tw := &k.b.cols[p.out+1]
			tw.null[r], tw.str[r] = false, datePrinted(b)
			return nil
		}
		c.tm[r] = time.UnixMicro(us).UTC()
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
	if k.m == modeBatches || k.b.n == 0 {
		k.b.reset()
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
func (s *stream) startRaw(ctx context.Context, conn *sql.Conn, query string, names []string, kinds []kind, plan []rawColumn, m mode) {
	s.names, s.kinds = names, kinds
	close(s.ready)
	go func() {
		defer close(s.queue)
		sink := &rawSink{ctx: ctx, s: s, plan: plan, m: m, last: make([][]byte, len(plan))}
		if m != modeDiscard {
			sink.b = s.get()
		}
		err := conn.Raw(func(dc any) error {
			oc, ok := dc.(*go_ora.Connection)
			if !ok {
				return errors.New("not a go-ora connection")
			}
			oc.SetRawSink(sink)
			defer oc.SetRawSink(nil)
			rows, err := oc.QueryContext(ctx, query, nil)
			if err != nil {
				return err
			}
			defer rows.Close()
			ds, ok := rows.(*go_ora.DataSet)
			if !ok {
				return fmt.Errorf("go-ora returned a %T", rows)
			}
			if err := ds.DrainRaw(); err != nil {
				return err
			}
			if m == modeQueue {
				return sink.flush()
			}
			return nil
		})
		s.rows.Add(sink.rows)
		s.fail(err)
	}()
}

var pow10 = [...]int64{1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000, 1000000000,
	10000000000, 100000000000, 1000000000000, 10000000000000, 100000000000000, 1000000000000000,
	10000000000000000, 100000000000000000, 1000000000000000000}

// numberDigits is an Oracle NUMBER's base-100 digits and sign, and the
// power of 100 its first digit stands for. A zero has no digits.
func numberDigits(b []byte) (digits []byte, exp int, neg bool, err error) {
	if len(b) == 1 && b[0] == 0x80 {
		return nil, 0, false, nil
	}
	if len(b) < 2 || len(b) > 22 || (len(b) == 2 && b[0] == 255 && b[1] == 101) {
		return nil, 0, false, fmt.Errorf("a NUMBER this spike does not decode: %x", b)
	}
	neg = b[0]&0x80 == 0
	digits = b[1:]
	if neg {
		exp = int(^b[0]&0x7F) - 65
		if digits[len(digits)-1] == 102 {
			digits = digits[:len(digits)-1]
		}
	} else {
		exp = int(b[0]&0x7F) - 65
	}
	return digits, exp, neg, nil
}

func digit(d byte, neg bool) int64 {
	if neg {
		return 101 - int64(d)
	}
	return int64(d) - 1
}

// numberScaled is a NUMBER times 10^scale as an int64. It fails when the
// value has more decimals than scale or does not fit.
func numberScaled(b []byte, scale int) (int64, error) {
	digits, exp, neg, err := numberDigits(b)
	if err != nil || digits == nil {
		return 0, err
	}
	if len(digits) > 10 {
		return 0, fmt.Errorf("a NUMBER of more than 20 digits where 18 were expected: %x", b)
	}
	var m uint64
	for _, d := range digits {
		m = m*100 + uint64(digit(d, neg))
	}
	// m is the digits as one integer: the value is m * 100^(exp-len+1).
	p := 2*(exp-len(digits)+1) + scale
	switch {
	case p > 18:
		return 0, fmt.Errorf("a NUMBER too large for an int64: %x", b)
	case p > 0:
		if m > uint64(math.MaxInt64)/uint64(pow10[p]) {
			return 0, fmt.Errorf("a NUMBER too large for an int64: %x", b)
		}
		m *= uint64(pow10[p])
	case p < -19:
		return 0, fmt.Errorf("a NUMBER with more than %d decimals: %x", scale, b)
	case p < 0:
		div := uint64(10)
		if -p < 19 {
			div = uint64(pow10[-p])
		} else {
			div = uint64(pow10[18]) * 10
		}
		if m%div != 0 {
			return 0, fmt.Errorf("a NUMBER with more than %d decimals: %x", scale, b)
		}
		m /= div
	}
	if m > math.MaxInt64 {
		return 0, fmt.Errorf("a NUMBER too large for an int64: %x", b)
	}
	if neg {
		return -int64(m), nil
	}
	return int64(m), nil
}

// numberText appends a NUMBER as plain decimal text.
func numberText(dst, b []byte) ([]byte, error) {
	digits, exp, neg, err := numberDigits(b)
	if err != nil {
		return dst, err
	}
	if digits == nil {
		return append(dst, '0'), nil
	}
	if neg {
		dst = append(dst, '-')
	}
	if exp < 0 {
		dst = append(dst, '0', '.')
		for i := exp + 1; i < 0; i++ {
			dst = append(dst, '0', '0')
		}
	}
	for i, d := range digits {
		if exp >= 0 && i == exp+1 {
			dst = append(dst, '.')
		}
		v := digit(d, neg)
		dst = append(dst, byte('0'+v/10), byte('0'+v%10))
	}
	for i := len(digits); i <= exp; i++ {
		dst = append(dst, '0', '0')
	}
	return dst, nil
}

// dateMicros is Oracle's DATE or TIMESTAMP bytes as microseconds from
// 1970-01-01 on the calendar Oracle prints, which is the proleptic Gregorian
// one from 1582-10-15. ok is false for a value a timestamp column cannot
// hold as printed: a year before 1, or a 29 February of a year that has
// none in the Gregorian calendar.
func dateMicros(b []byte) (us int64, ok bool, err error) {
	if len(b) < 7 || len(b) > 11 {
		return 0, false, fmt.Errorf("a date of %d bytes: %x", len(b), b)
	}
	y := (int(b[0])-100)*100 + int(b[1]) - 100
	mo, d := int(b[2]), int(b[3])
	if y < 1 || (mo == 2 && d == 29 && !(y%4 == 0 && (y%100 != 0 || y%400 == 0))) {
		return 0, false, nil
	}
	// Days from civil, after Howard Hinnant.
	yy := y
	if mo <= 2 {
		yy--
	}
	era := yy / 400
	yoe := yy - era*400
	mp := (mo + 9) % 12
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	days := int64(era*146097+doe) - 719468
	us = ((days*24+int64(b[4])-1)*60+int64(b[5])-1)*60 + int64(b[6]) - 1
	us *= 1_000_000
	if len(b) >= 11 {
		us += int64(binary.BigEndian.Uint32(b[7:11]) / 1000)
	}
	return us, true, nil
}

// datePrinted is the bytes as TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS[.FF9]').
func datePrinted(b []byte) string {
	y := (int(b[0])-100)*100 + int(b[1]) - 100
	sign := " "
	if y < 0 {
		sign, y = "-", -y
	}
	s := fmt.Sprintf("%s%04d-%02d-%02d %02d:%02d:%02d", sign, y, b[2], b[3], b[4]-1, b[5]-1, b[6]-1)
	if len(b) >= 11 {
		s += fmt.Sprintf(".%09d", binary.BigEndian.Uint32(b[7:11]))
	}
	return s
}
