package main

// The sink mode of the round trip, for ticket #192: every statement the
// program reads through go-ora goes through the go-ora copy's raw sink and
// scoot's own decoders (decode.go) in place of the driver's values.
// Throwaway, as the rest is.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	go_ora "github.com/sijms/go-ora/v3"
	"github.com/sijms/go-ora/v3/converters"
)

var sinkMode = flag.Bool("sink", false, "read through the go-ora copy's raw sink and scoot's own decoders")

// unloadable is a date the target cannot hold as Oracle prints it: the text
// that goes in the companion column, for the check before writing.
type unloadable string

// sinkStats counts what a run's sink reads did.
type sinkStats struct {
	raw, repeats, driver int64
	numBoth, numDiffer   int64 // NUMBERs decoded by both number decoders
	utf8Both, utf8Differ int64 // strings scoot decodes itself (UTF-8, UTF-16) also converted by go-ora's converter
}

func (s sinkStats) minus(o sinkStats) sinkStats {
	return sinkStats{s.raw - o.raw, s.repeats - o.repeats, s.driver - o.driver, s.numBoth - o.numBoth, s.numDiffer - o.numDiffer, s.utf8Both - o.utf8Both, s.utf8Differ - o.utf8Differ}
}

func (s sinkStats) String() string {
	return fmt.Sprintf("%d values as raw bytes, %d more not resent by the server (the previous row's), %d through the driver's own coder; %d NUMBERs decoded by both number decoders, %d disagree; %d strings also converted by go-ora's converter, %d disagree",
		s.raw, s.repeats, s.driver, s.numBoth, s.numDiffer, s.utf8Both, s.utf8Differ)
}

// collector is the RawDriverSink the harness uses: it keeps every row's
// bytes, since the first rows arrive before the columns are known here.
// Scoot knows its columns before it reads, so it need keep nothing.
type collector struct {
	ctx       context.Context
	stopAt    int // return the context's error from this row on, when the context is done
	cols      int
	row       [][]byte
	last      [][]byte
	rows      [][][]byte
	drv       []map[int]driver.Value
	flushed   int
	sawDriver bool
	repeats   int64
}

func (k *collector) grow(col int) {
	for len(k.row) <= col {
		k.row = append(k.row, nil)
		k.last = append(k.last, nil)
	}
}

func (k *collector) RawValue(col int, b []byte) error {
	k.grow(col)
	if b == nil {
		k.last[col] = nil
	} else {
		k.last[col] = append([]byte{}, b...)
	}
	k.row[col] = k.last[col]
	return nil
}

func (k *collector) RawRepeat(col int) error {
	k.grow(col)
	k.repeats++
	k.row[col] = k.last[col]
	return nil
}

func (k *collector) RawRowEnd() error {
	if k.sawDriver {
		k.flushed, k.sawDriver = len(k.rows), false
	}
	k.rows = append(k.rows, append([][]byte(nil), k.row...))
	k.drv = append(k.drv, nil)
	for i := range k.row {
		k.row[i] = nil
	}
	if k.ctx != nil && k.ctx.Err() != nil {
		return context.Cause(k.ctx)
	}
	return nil
}

func (k *collector) DriverValue(row, col int, v driver.Value) error {
	k.sawDriver = true
	i := k.flushed + row
	if i >= len(k.rows) {
		return fmt.Errorf("a driver value for row %d of a fetch that gave %d", row, len(k.rows)-k.flushed)
	}
	if k.drv[i] == nil {
		k.drv[i] = map[int]driver.Value{}
	}
	k.drv[i][col] = v
	return nil
}

// Oracle's type codes, as in go-ora's types package.
const (
	tVarchar, tNumber, tFloat, tLong, tDate, tRaw, tLongRaw, tChar = 1, 2, 4, 8, 12, 23, 24, 96
	tBFloat, tBDouble, tIBFloat, tIBDouble                         = 21, 22, 100, 101
	tTimestampDTY, tTimestampTZDTY, tTimestamp, tTimestampTZ       = 180, 181, 187, 188
	tLTZDTY, tLTZ, tBoolean                                        = 231, 232, 0xFC
	tIntervalYMDTY, tIntervalDSDTY, tIntervalYM, tIntervalDS       = 182, 183, 189, 190
	tXMLType, tOCIXMLType                                          = 109, 108
	tLongVarChar, tLongVarRaw                                      = 94, 95
)

// sinkQuery reads a statement through the raw sink.
func (r *runner) sinkQuery(opts map[string]string, query string) (*goRows, error) {
	conn, err := r.goDB(opts).Conn(r.ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	g := &goRows{}
	err = conn.Raw(func(dc any) error {
		oc, ok := dc.(*go_ora.Connection)
		if !ok {
			return errors.New("not a go-ora connection")
		}
		k := &collector{}
		oc.SetRawSink(k)
		defer oc.SetRawSink(nil)
		rows, err := oc.QueryContext(r.ctx, query, nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		ds, ok := rows.(*go_ora.DataSet)
		if !ok {
			return fmt.Errorf("go-ora returned a %T", rows)
		}
		cols := ds.RawColumns()
		// What scoot refuses when a query is opened, by type (ticket #181).
		for _, c := range cols {
			switch c.DataType {
			case tIntervalYMDTY, tIntervalDSDTY, tIntervalYM, tIntervalDS, tXMLType, tOCIXMLType:
				return fmt.Errorf("column %s: %s is refused when the query is opened, before any row is read", c.Name, c.TypeName)
			}
		}
		if err := ds.DrainRaw(); err != nil {
			return err
		}
		r.stats.repeats += k.repeats
		return r.decodeRows(oc, cols, k, g)
	})
	return g, err
}

// decodeRows turns the collected bytes into the values scoot would stage.
func (r *runner) decodeRows(oc *go_ora.Connection, cols []go_ora.RawColumn, k *collector, g *goRows) error {
	convs := make([]converters.IStringConverter, len(cols))
	seen := make([]map[string]bool, len(cols))
	g.dateCols = make([]bool, len(cols))
	for i, c := range cols {
		g.names = append(g.names, c.Name)
		g.meta = append(g.meta, fmt.Sprintf("%s (type code %d, precision %d, scale %d, length %d, character set %d form %d)", c.TypeName, c.DataType, c.Precision, c.Scale, c.MaxLen, c.CharsetID, c.CharsetForm))
		seen[i] = map[string]bool{}
		switch c.DataType {
		case tVarchar, tChar, tLong, tLongVarChar:
			conv, err := oc.GetStringCoder(c.CharsetID, c.CharsetForm)
			if err != nil {
				return fmt.Errorf("column %s: %w", c.Name, err)
			}
			convs[i] = conv
		case tDate, tTimestampDTY, tTimestamp, tLTZDTY, tLTZ:
			g.dateCols[i] = true
		}
	}
	var text []byte
	for ri, raw := range k.rows {
		row := make([]any, len(cols))
		for i, c := range cols {
			if !c.Raw {
				r.stats.driver++
				v := k.drv[ri][i]
				switch x := v.(type) {
				case nil:
				case []byte:
					if x != nil {
						row[i] = x
					}
				case string, bool, int64, float64, float32, time.Time:
					row[i] = x
				default:
					row[i] = fmt.Sprint(x)
				}
				if row[i] != nil {
					seen[i][fmt.Sprintf("%T", row[i])] = true
				}
				continue
			}
			r.stats.raw++
			b := raw[i]
			if len(b) == 0 {
				continue
			}
			fail := func(err error) error {
				return fmt.Errorf("column %s, row %d: %w", c.Name, ri+1, err)
			}
			switch c.DataType {
			case tNumber, tFloat:
				var err error
				if text, err = numberText(text[:0], b); err != nil {
					return fail(err)
				}
				row[i] = string(text)
				// The int64 decoder, where the column's declared size lets scoot use it.
				if scale := max(c.Scale, 0); c.TypeName == "NUMBER" && c.Precision > 0 && c.Precision-c.Scale <= 18 && c.Precision <= 18 && scale <= 18 && c.Scale > -100 {
					r.stats.numBoth++
					v, err := numberScaled(b, scale)
					if err != nil || scaledText(v, scale) != string(text) {
						r.stats.numDiffer++
						r.note("NUMBER decoders disagree on %s (%x): text %s, scaled %d at scale %d, %v", c.Name, b, text, v, scale, err)
					}
				}
			case tVarchar, tChar, tLong, tLongVarChar:
				s := convs[i].Decode(b)
				switch convs[i].GetLangID() {
				case 873:
					// AL32UTF8: the fork spike takes the bytes as they are.
					r.stats.utf8Both++
					if string(b) != s {
						r.stats.utf8Differ++
						r.note("string(b) and go-ora's converter differ on %s: %x", c.Name, b)
					}
					s = string(b)
				case 2000:
					// AL16UTF16: scoot's own, which refuses half a pair as today's read does.
					own, err := utf16Text(b)
					if err != nil {
						return fail(err)
					}
					r.stats.utf8Both++
					if own != s {
						r.stats.utf8Differ++
						r.note("utf16Text and go-ora's converter differ on %s, row %d", c.Name, ri+1)
					}
					s = own
				}
				row[i] = s
			case tRaw, tLongRaw, tLongVarRaw:
				row[i] = b
			case tBFloat, tIBFloat:
				v, err := binaryFloat(b)
				if err != nil {
					return fail(err)
				}
				row[i] = v
			case tBDouble, tIBDouble:
				v, err := binaryDouble(b)
				if err != nil {
					return fail(err)
				}
				row[i] = v
			case tDate, tTimestampDTY, tTimestamp, tLTZDTY, tLTZ:
				us, ok, err := dateMicros(b)
				if err != nil {
					return fail(err)
				}
				if ok {
					row[i] = time.UnixMicro(us).UTC()
				} else {
					row[i] = unloadable(datePrinted(b, c.DataType != tDate))
				}
			case tTimestampTZDTY, tTimestampTZ:
				s, err := zonedText(b)
				if err != nil {
					return fail(err)
				}
				row[i] = s
			case tBoolean:
				row[i] = b[len(b)-1] != 0
			default:
				return fail(fmt.Errorf("%s has no decoder (%x)", c.TypeName, b))
			}
			seen[i][fmt.Sprintf("%T", row[i])] = true
		}
		g.rows = append(g.rows, row)
	}
	for i, m := range seen {
		var ts []string
		for t := range m {
			if t != "main.unloadable" {
				ts = append(ts, t)
			}
		}
		if g.dateCols[i] {
			ts = []string{"time.Time"}
		}
		g.goTypes = append(g.goTypes, strings.Join(ts, "+"))
	}
	return nil
}

// scaledText is an int64 scaled by 10^scale as numberText writes a NUMBER.
func scaledText(v int64, scale int) string {
	neg := v < 0
	u := uint64(v)
	if neg {
		u = uint64(-v)
	}
	s := fmt.Sprint(u)
	if scale > 0 {
		for len(s) <= scale {
			s = "0" + s
		}
		s = s[:len(s)-scale] + "." + s[len(s)-scale:]
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	if neg {
		s = "-" + s
	}
	return s
}

func (r *runner) note(format string, args ...any) {
	if len(r.notes) < 40 {
		r.notes = append(r.notes, fmt.Sprintf(format, args...))
	}
}

// expandDates gives every date column its companion text column, as scoot
// stages them: the value where the target can hold it, else the text.
func expandDates(g *goRows) *goRows {
	if g.dateCols == nil {
		return g
	}
	out := &goRows{}
	for i, n := range g.names {
		out.names = append(out.names, n)
		out.goTypes = append(out.goTypes, g.goTypes[i])
		if g.dateCols[i] {
			out.names = append(out.names, n+"__P")
			out.goTypes = append(out.goTypes, "string")
		}
	}
	for _, row := range g.rows {
		var o []any
		for i, v := range row {
			if !g.dateCols[i] {
				o = append(o, v)
				continue
			}
			if u, bad := v.(unloadable); bad {
				o = append(o, nil, string(u))
			} else {
				o = append(o, v, nil)
			}
		}
		out.rows = append(out.rows, o)
	}
	return out
}

// sinkOnly are the sections only a sink run has.
func (r *runner) sectionSinkSweep() error {
	r.p("## Every day from 0001-01-01 to 1600-01-01, through the sink\n")
	r.p("Each day as a `DATE`, a `TIMESTAMP` and a `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is (session time zone +00:00), decoded by scoot from the raw bytes, beside the date Oracle prints. No `SERVER LOCATION` option. Nothing is created on the server.\n")
	g, err := r.goQuery(optNone, `SELECT D, CAST(D AS TIMESTAMP) T, CAST(FROM_TZ(CAST(D AS TIMESTAMP), '+00:00') AS TIMESTAMP WITH LOCAL TIME ZONE) TL, TO_CHAR(D, 'YYYY-MM-DD') FROM (SELECT DATE '0001-01-01' + (LEVEL - 1) AS D FROM DUAL CONNECT BY DATE '0001-01-01' + (LEVEL - 1) <= DATE '1600-01-01')`)
	if err != nil {
		return err
	}
	for c, name := range []string{"DATE", "TIMESTAMP", "TIMESTAMP WITH LOCAL TIME ZONE, as it is"} {
		var bad, caught []string
		for _, row := range g.rows {
			want := fmt.Sprint(row[3])
			switch v := row[c].(type) {
			case time.Time:
				if got := fmt.Sprintf("%04d-%02d-%02d", v.Year(), int(v.Month()), v.Day()); got != want || v.Hour()+v.Minute()+v.Second()+v.Nanosecond() != 0 {
					bad = append(bad, want+"→"+v.Format(time.RFC3339Nano))
				}
			case unloadable:
				if s := string(v); len(s) < 11 || s[1:11] != want {
					bad = append(bad, want+"→"+s)
				} else {
					caught = append(caught, want)
				}
			default:
				bad = append(bad, fmt.Sprintf("%s→%v", want, v))
			}
		}
		r.p("- `%s`: %d days read. Not the date Oracle prints: %d %s. Given to the companion column, with Oracle's own text: %d (%s).", name, len(g.rows), len(bad), strings.Join(bad[:min(len(bad), 20)], ", "), len(caught), strings.Join(caught, ", "))
	}
	r.p("")
	return nil
}

// sectionSinkExtra holds the cases the fork spike left out that no other
// section reaches.
func (r *runner) sectionSinkExtra() error {
	r.p("## Cases added for the sink\n")

	// The column the server does not resend.
	r.p("### A value the server does not resend\n")
	r.p("Rows in the order `ORDER BY ID` gives, with each column holding a value twice running, then NULL twice, then another value, then the first again. The counts say how many values the sink was told to take from the previous row.\n")
	rep := func(a, b string) []string { return []string{a, a, "NULL", "NULL", b, a, a, a} }
	t := tableSpec{name: "REPEAT", probes: []probe{
		{name: "VC", typ: "VARCHAR2(20)", values: rep("'é€ same'", "'other'")},
		{name: "NVC", typ: "NVARCHAR2(10)", values: rep("N'Ωé€'", "N'x'")},
		{name: "CH", typ: "CHAR(5)", values: rep("'ab'", "'cd'")},
		{name: "N", typ: "NUMBER", values: rep("1.5", "-42")},
		{name: "I10", typ: "NUMBER(10)", values: rep("7", "8")},
		{name: "F", typ: "FLOAT", values: rep("1/3", "2")},
		{name: "BF", typ: "BINARY_FLOAT", values: rep("1.1f", "2f")},
		{name: "BD", typ: "BINARY_DOUBLE", values: rep("1.1d", "2d")},
		{name: "D", typ: "DATE", values: rep("DATE '2020-02-29'", "DATE '1000-01-01'")},
		{name: "DX", typ: "DATE", values: rep("TO_DATE('0100-02-29', 'YYYY-MM-DD')", "DATE '2020-01-01'")},
		{name: "T6", typ: "TIMESTAMP(6)", values: rep("TIMESTAMP '2020-06-15 01:02:03.123456'", "TIMESTAMP '2020-06-15 00:00:00'")},
		{name: "T9", typ: "TIMESTAMP(9)", values: rep("TIMESTAMP '2020-06-15 01:02:03.123456789'", "TIMESTAMP '2020-06-15 00:00:00'")},
		{name: "TL", typ: "TIMESTAMP(6) WITH LOCAL TIME ZONE", values: rep("TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'", "TIMESTAMP '2020-01-02 00:00:00 +00:00'")},
		{name: "R", typ: "RAW(16)", values: rep("HEXTORAW('00FF')", "HEXTORAW('01')")},
		{name: "CL", typ: "CLOB", values: rep("TO_CLOB('same é')", "EMPTY_CLOB()")},
		{name: "BL", typ: "BLOB", values: rep("HEXTORAW('00FF')", "EMPTY_BLOB()")},
	}}
	before := r.stats
	if err := r.roundTrip(t, mainVariants); err != nil {
		return err
	}
	r.p("In those reads: %s.\n", r.stats.minus(before))
	// The same without the LOBs: a LOB column changes how the server sends rows.
	t2 := tableSpec{name: "REPEAT2", probes: t.probes[:len(t.probes)-2]}
	before = r.stats
	if err := r.roundTrip(t2, mainVariants); err != nil {
		return err
	}
	r.p("In those reads: %s.\n", r.stats.minus(before))

	// NUMBER at its edges.
	r.p("### `NUMBER` at its edges\n")
	nines := strings.Repeat("9", 38)
	for _, t := range []tableSpec{
		{name: "NUMX5", probes: []probe{{name: "N", typ: "NUMBER", values: []string{nines + "E88", "-" + nines + "E88"}}}},
		{name: "NUMX6", probes: []probe{{name: "F", typ: "FLOAT", values: []string{nines + "E88", "-" + nines + "E88", "1E-130", "-1E-130"}}}},
		{name: "NUMX7", probes: []probe{{name: "N", typ: "NUMBER", values: []string{"UTL_RAW.CAST_TO_NUMBER(HEXTORAW('FF65'))"}}}},
		{name: "NUMX8", probes: []probe{{name: "N", typ: "NUMBER", values: []string{"UTL_RAW.CAST_TO_NUMBER(HEXTORAW('00'))"}}}},
		{name: "NUMX9", probes: []probe{{name: "F", typ: "FLOAT", values: []string{"UTL_RAW.CAST_TO_NUMBER(HEXTORAW('FF65'))", "UTL_RAW.CAST_TO_NUMBER(HEXTORAW('00'))"}}}},
		{name: "NUMX10", probes: []probe{
			{name: "N38", typ: "NUMBER(38)", values: []string{nines, "-" + nines, "1", "-1", "100", "1E37"}},
			{name: "N18_9", typ: "NUMBER(18,9)", values: []string{"999999999.999999999", "-999999999.999999999", "0.000000001", "-0.000000001", "100", "0.1"}},
			{name: "N18_18", typ: "NUMBER(18,18)", values: []string{"0.999999999999999999", "-0.999999999999999999", "0.000000000000000001", "0.1", "0.01", "-0.1"}},
			{name: "N1", typ: "NUMBER(1)", values: []string{"9", "-9", "0", "1", "-1", "5"}},
			{name: "NS", typ: "NUMBER(*,0)", values: []string{nines, "-" + nines, "10", "1000", "100000", "-1000000"}},
			{name: "N", typ: "NUMBER", values: []string{"10", "100", "1000", "0.1", "0.01", "-100.001"}},
		}},
	} {
		if err := r.roundTrip(t, mainVariants); err != nil {
			return err
		}
	}
	for _, q := range []string{"NUMX7", "NUMX8"} {
		g, err := r.goQuery(optNone, "SELECT TO_CHAR(N), RAWTOHEX(UTL_RAW.CAST_FROM_NUMBER(N)) FROM "+prefix+q+" WHERE ID = 1")
		if err == nil && len(g.rows) > 0 {
			r.p("- %s row 1: Oracle prints `%v`, bytes `%v`.", q, g.rows[0][0], g.rows[0][1])
		}
	}
	r.p("")

	// NULLs of the types whose NULL v3 gets wrong, and LONG.
	r.p("### NULL `ROWID`, `UROWID`, `RAW` and LOBs through the sink\n")
	if err := r.sectionV3(); err != nil {
		return err
	}

	// TIMESTAMP WITH LOCAL TIME ZONE selected as it is, and a region-named zone.
	r.p("### `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is, and a region-named `TIMESTAMP WITH TIME ZONE`\n")
	r.p("Ticket #181, points 6 and 7. A local-time-zone column read with no `SYS_EXTRACT_UTC`, session time zone +00:00, decoded from its raw bytes, against `TO_CHAR(SYS_EXTRACT_UTC(col))` read as text.\n")
	for _, tc := range []struct{ table, col, format string }{
		{"DATES", "TL", "'SYYYY-MM-DD HH24:MI:SS.FF9'"}, {"DATES", "TL9", "'SYYYY-MM-DD HH24:MI:SS.FF9'"},
		{"UNLOADABLE", "TL", "'SYYYY-MM-DD HH24:MI:SS.FF9'"}, {"UNLOADABLE", "TL9", "'SYYYY-MM-DD HH24:MI:SS.FF9'"},
	} {
		g, err := r.goQuery(optNone, fmt.Sprintf(`SELECT ID, %[1]s, TO_CHAR(SYS_EXTRACT_UTC(%[1]s), %[2]s) FROM %[3]s ORDER BY ID`, tc.col, tc.format, prefix+tc.table))
		if err != nil {
			r.p("- `%s.%s`: fails: %s", tc.table, tc.col, firstLine(err))
			continue
		}
		same, caught := 0, 0
		var bad []string
		for _, row := range g.rows {
			want := ""
			if row[2] != nil {
				want = fmt.Sprint(row[2])
			}
			got := ""
			switch v := row[1].(type) {
			case time.Time:
				got = " " + v.Format("2006-01-02 15:04:05.000000") + "000"
				if len(want) > 27 {
					want = want[:27] + "000" // digits past the sixth are cut
				}
			case unloadable:
				got = string(v)
				caught++
			}
			if got == want {
				same++
			} else {
				bad = append(bad, fmt.Sprintf("ID %v: Oracle `%s`, sink `%s`", row[0], want, got))
			}
		}
		r.p("- `%s.%s`: %d rows, %d as Oracle prints (to six digits), %d of them given to the companion column as unloadable. Different: %d %s", tc.table, tc.col, len(g.rows), same, caught, len(bad), strings.Join(bad, "; "))
	}
	r.p("")
	r.p("A `TIMESTAMP WITH TIME ZONE` whose zone is a region name, selected as it is. The decoder recognises a region by the high bit of the twelfth byte and fails the read; an offset decodes.\n")
	zt := prefix + "ZONES"
	_ = r.goExec("DROP TABLE " + zt + " PURGE")
	if err := r.goExec("CREATE TABLE " + zt + " (ID NUMBER(4), TZ TIMESTAMP(6) WITH TIME ZONE, WANT VARCHAR2(60))"); err != nil {
		return err
	}
	r.made = append(r.made, zt)
	zones := []string{
		"TIMESTAMP '2020-06-15 12:00:00 Europe/London'", "TIMESTAMP '2020-01-15 12:00:00 Europe/London'", "TIMESTAMP '2020-06-15 12:00:00 UTC'",
		"TIMESTAMP '2020-06-15 12:00:00 Australia/Sydney'", "TIMESTAMP '2020-06-15 12:00:00 America/St_Johns'", "TIMESTAMP '2020-06-15 12:00:00 Etc/GMT+5'",
		"TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'", "TIMESTAMP '2020-01-02 03:04:05 -08:00'", "TIMESTAMP '2020-01-02 03:04:05.5 -03:30'",
		"TIMESTAMP '2020-01-02 03:04:05 +14:00'", "TIMESTAMP '2020-01-02 03:04:05 -12:00'", "TIMESTAMP '2020-01-02 03:04:05 -00:30'",
		"TIMESTAMP '2020-01-01 00:30:00 +05:45'", "TIMESTAMP '2019-12-31 23:30:00 -05:45'", "TIMESTAMP '2020-03-01 00:00:00 +01:00'",
		"TIMESTAMP '2100-03-01 00:00:00 +01:00'", "TIMESTAMP '1582-10-15 00:30:00 +01:00'", "TIMESTAMP '1500-03-01 00:30:00 +01:00'",
		"TIMESTAMP '0001-01-01 00:00:00 +00:00'", "TIMESTAMP '9999-12-31 23:59:59.999999 -00:00'", "TIMESTAMP '2020-01-02 03:04:05 +00:00'",
		"TIMESTAMP '1500-06-01 00:30:00 +01:00'", "TIMESTAMP '1500-06-01 12:00:00 +05:00'", "TIMESTAMP '1000-02-28 23:30:00 -01:00'",
		"TIMESTAMP '1000-03-01 12:00:00 +05:00'", "TIMESTAMP '1582-10-04 23:30:00 -01:00'", "TIMESTAMP '1582-10-16 12:00:00 +05:00'",
	}
	for i, z := range zones {
		if err := r.goExec(fmt.Sprintf("INSERT INTO %s VALUES (%d, %s, TO_CHAR(%s, 'YYYY-MM-DD HH24:MI:SS.FF9TZH:TZM') || ' / ' || TO_CHAR(%s, 'TZR'))", zt, i+1, z, z, z)); err != nil {
			return fmt.Errorf("zone %s: %w", z, err)
		}
	}
	var zrows [][]string
	for i, z := range zones {
		row := []string{fmt.Sprint(i + 1), strings.TrimPrefix(z, "TIMESTAMP ")}
		q := fmt.Sprintf("SELECT ID, TZ FROM %s WHERE ID = %d", zt, i+1)
		w, _ := r.goQuery(optNone, fmt.Sprintf("SELECT WANT FROM %s WHERE ID = %d", zt, i+1))
		want := ""
		if w != nil && len(w.rows) > 0 {
			want = fmt.Sprint(w.rows[0][0])
		}
		row = append(row, want)
		ext := "fails: "
		if qc, err := r.ext.QueryColumns(r.ctx, q); err != nil {
			ext += firstLine(err)
		} else {
			_, _ = r.db.ExecContext(r.ctx, "DROP TABLE IF EXISTS ez")
			if _, err := r.ext.StageQuery(r.ctx, "ez", q, qc); err != nil {
				ext += firstLine(err)
			} else {
				var s sql.NullString
				_ = r.db.QueryRowContext(r.ctx, `SELECT CAST("TZ" AS VARCHAR) FROM ez`).Scan(&s)
				ext = s.String
			}
		}
		row = append(row, ext)
		sink := ""
		if g, err := r.goQuery(optNone, q); err != nil {
			sink = "fails: " + firstLine(err)
		} else {
			sink = fmt.Sprint(g.rows[0][1])
		}
		verdict := "same"
		if strings.HasPrefix(ext, "fails") != strings.HasPrefix(sink, "fails") || (!strings.HasPrefix(ext, "fails") && ext != sink) {
			verdict = "DIFFERENT"
		}
		zrows = append(zrows, append(row, sink, verdict))
	}
	r.table([]string{"ID", "stored", "Oracle prints (and its zone name)", "extension (today)", "sink", ""}, zrows)
	return nil
}

// sectionSinkCancel cancels a read through the sink part way.
func (r *runner) sectionSinkCancel() error {
	r.p("## Cancel during a fetch through the sink\n")
	const q = `SELECT a.N * 2000 + b.N AS N, RPAD('x', 200, 'x') AS PAD FROM (SELECT LEVEL AS N FROM DUAL CONNECT BY LEVEL <= 1500) a, (SELECT LEVEL AS N FROM DUAL CONNECT BY LEVEL <= 2000) b`
	r.p("The statement returns 3,000,000 rows of about 200 bytes. The context is cancelled once the sink has taken 200,000 rows.\n")
	session := func(module string) string {
		return r.goOne("SELECT COUNT(*) FROM V$SESSION WHERE MODULE = '" + module + "'")
	}
	for _, tc := range []struct {
		label  string
		module string
		heed   bool // the sink returns the context's error from RawRowEnd
		watch  bool // the drain is the go-ora copy's DrainRawContext
	}{
		{"the sink returns the context's error at the end of the next row", "gort-cancel-heed", true, false},
		{"the sink ignores the context, `DrainRaw`", "gort-cancel-ignore", false, false},
		{"the sink ignores the context, `DrainRawContext` (the driver's own interrupt)", "gort-cancel-watch", false, true},
	} {
		db, err := sql.Open("oracle", r.goURL(map[string]string{"PREFETCH_ROWS": "1000"}))
		if err != nil {
			return err
		}
		db.SetMaxOpenConns(1)
		conn, err := db.Conn(r.ctx)
		if err != nil {
			return err
		}
		if _, err := conn.ExecContext(r.ctx, "BEGIN DBMS_APPLICATION_INFO.SET_MODULE('"+tc.module+"', NULL); END;"); err != nil {
			return err
		}
		ctx, cancel := context.WithCancel(r.ctx)
		k := &countingSink{ctx: ctx, cancel: cancel, at: 200000, heed: tc.heed}
		started := time.Now()
		done := make(chan error, 1)
		go func() {
			done <- conn.Raw(func(dc any) error {
				oc := dc.(*go_ora.Connection)
				oc.SetRawSink(k)
				defer oc.SetRawSink(nil)
				rows, err := oc.QueryContext(ctx, q, nil)
				if err != nil {
					return err
				}
				defer rows.Close()
				if tc.watch {
					return oc.DrainRawContext(ctx, rows.(*go_ora.DataSet))
				}
				return rows.(*go_ora.DataSet).DrainRaw()
			})
		}()
		var readErr error
		verdict := ""
		select {
		case readErr = <-done:
			verdict = fmt.Sprintf("the read returned %s after the cancel", time.Since(k.cancelledAt).Round(time.Millisecond))
		case <-time.After(120 * time.Second):
			verdict = "the read had not returned 120 s after it began"
		}
		rowsTaken := k.rows.Load()
		r.p("- **%s**: %s (%s after it began), with %d rows taken and the error `%v`.", tc.label, verdict, time.Since(started).Round(time.Millisecond), rowsTaken, readErr)
		r.p("  - Sessions of this connection on the server straight after: %s.", session(tc.module))
		// Is the connection usable?
		pctx, pcancel := context.WithTimeout(r.ctx, 15*time.Second)
		var one sql.NullString
		perr := conn.QueryRowContext(pctx, "SELECT 'usable' FROM DUAL").Scan(&one)
		pcancel()
		r.p("  - The next statement on the same connection, with a 15 s limit: `%v` `%v`.", one.String, perr)
		closed := make(chan struct{})
		go func() { _ = conn.Close(); _ = db.Close(); close(closed) }()
		select {
		case <-closed:
			r.p("  - Closing the connection returned.")
		case <-time.After(30 * time.Second):
			r.p("  - Closing the connection had not returned after 30 s.")
		}
		gone := "still there after 20 s"
		for i := 0; i < 40; i++ {
			if session(tc.module) == "0" {
				gone = fmt.Sprintf("gone within %d ms", i*500)
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		r.p("  - Its session on the server after the close: %s.", gone)
		cancel()
	}
	r.p("")
	return nil
}
