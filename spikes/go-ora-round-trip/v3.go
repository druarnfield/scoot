package main

// Additions for ticket #174, the same runs on go-ora v3. Throwaway, as the
// rest is.

import (
	"database/sql"
	"encoding/binary"
	"flag"
	"fmt"
	"reflect"
	"strings"

	go_ora "github.com/sijms/go-ora/v3"
	"github.com/sijms/go-ora/v3/parameter_coder"
)

var (
	// rawDates is the leap-day guard's option C: scoot's own coder takes the
	// place of go-ora's for DATE and TIMESTAMP result columns and prints the
	// value from Oracle's bytes, as TO_CHAR would, with no time.Time between.
	rawDates = flag.Bool("raw-dates", false, "option C: decode DATE and TIMESTAMP result columns from their raw bytes")
	// nilBytesNull takes a []byte(nil) from the driver as NULL. v3 gives one
	// for a NULL BLOB, RAW and LONG RAW where v2 gave an untyped nil.
	// noJSON leaves the JSON column out of the main table, as on a 19c.
	noJSON = flag.Bool("no-json", false, "leave the JSON column out of the main table")
	// fastLoginOff adds FAST LOGIN=FALSE to every go-ora connection. v3 does
	// not connect to a release 23 server without it.
	fastLoginOff = flag.Bool("fast-login-off", false, "add FAST LOGIN=FALSE to every go-ora connection")
	nilBytesNull = flag.Bool("nil-bytes-null", false, "take a nil []byte from go-ora as NULL")
)

// printedDate is go-ora's coder for a date with Decode replaced.
type printedDate struct {
	parameter_coder.DateParameter
}

func (p *printedDate) Copy() parameter_coder.OracleParameterCoder {
	c := new(printedDate)
	*c = *p
	return c
}

// Decode prints Oracle's DATE or TIMESTAMP bytes as
// TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS[.FF9]') does.
func (p *printedDate) Decode(parameter_coder.IConnection) (interface{}, error) {
	b := p.BValue
	if len(b) == 0 {
		return nil, nil
	}
	if len(b) < 7 {
		return nil, fmt.Errorf("a date of %d bytes: %x", len(b), b)
	}
	year := (int(b[0])-100)*100 + int(b[1]) - 100
	sign := " "
	if year < 0 {
		sign, year = "-", -year
	}
	s := fmt.Sprintf("%s%04d-%02d-%02d %02d:%02d:%02d", sign, year, b[2], b[3], b[4]-1, b[5]-1, b[6]-1)
	if p.DataType != 12 {
		var nanos uint32
		if len(b) >= 11 {
			nanos = binary.BigEndian.Uint32(b[7:11])
		}
		s += fmt.Sprintf(".%09d", nanos)
	}
	if len(b) > 11 {
		return nil, fmt.Errorf("a date with a time zone, %d bytes, which this coder does not print: %x", len(b), b)
	}
	return s, nil
}

// registerRawDates puts printedDate in place for DATE (12) and TIMESTAMP
// (180 and 187). The registration is the driver's, so every connection of
// this process gets it.
func registerRawDates(db *sql.DB) error {
	for i, t := range []uint16{12, 180, 187} {
		c := &printedDate{}
		c.DataType = t
		c.MaxLen = 11
		// A Go type of its own for each, so no parameter of scoot's is encoded by it.
		type k0 struct{}
		type k1 struct{}
		type k2 struct{}
		key := []reflect.Type{reflect.TypeOf(k0{}), reflect.TypeOf(k1{}), reflect.TypeOf(k2{})}[i]
		if err := go_ora.AddParameterCoder(db, key, t, c); err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) resetGo() {
	for k, db := range r.gos {
		_ = db.Close()
		delete(r.gos, k)
	}
}

// whichItems reads each item of a failed SELECT alone and says which fail.
func (r *runner) whichItems(opts map[string]string, items []string, from string) string {
	var bad []string
	for _, it := range items {
		r.resetGo()
		if _, err := r.goQuery(opts, "SELECT "+it+" FROM "+from); err != nil {
			bad = append(bad, "`"+it+"`: "+firstLine(err))
		}
	}
	r.resetGo()
	if len(bad) == 0 {
		return "every item reads when selected alone"
	}
	return fmt.Sprintf("%d of %d items fail when selected alone: %s", len(bad), len(items), strings.Join(bad, "; "))
}

// sectionV3 holds the probes the v3 run added.
func (r *runner) sectionV3() error {
	r.p("## Added for v3\n")
	t := prefix + "V3RID"
	_ = r.goExec("DROP TABLE " + t + " PURGE")
	if err := r.goExec("CREATE TABLE " + t + " (ID NUMBER(10), RID ROWID, URID UROWID, R RAW(4), BL BLOB)"); err != nil {
		return fmt.Errorf("create %s: %w", t, err)
	}
	r.made = append(r.made, t)
	for _, s := range []string{
		"INSERT INTO " + t + " SELECT 1, ROWID, ROWID, HEXTORAW('00FF'), HEXTORAW('00') FROM DUAL",
		"INSERT INTO " + t + " VALUES (2, NULL, NULL, NULL, NULL)",
		"INSERT INTO " + t + " VALUES (3, NULL, NULL, NULL, EMPTY_BLOB())",
	} {
		if err := r.goExec(s); err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
	}
	r.p("A row with values (ID 1), a row of NULLs (ID 2) and a row with an empty BLOB (ID 3), each value as the driver gives it (`%%#v`):\n")
	for _, q := range []struct{ what, sql string }{
		{"as they are", "SELECT ID, RID, URID, R, BL FROM " + t + " ORDER BY ID"},
		{"`ROWIDTOCHAR(col)` for the two row ids", "SELECT ID, ROWIDTOCHAR(RID) AS RID, ROWIDTOCHAR(URID) AS URID FROM " + t + " ORDER BY ID"},
		{"a hidden `NVL2(col, 0, 1)` beside each (1 says NULL)", "SELECT ID, RID, NVL2(RID, 0, 1) AS RID_N, URID, NVL2(URID, 0, 1) AS URID_N, R, NVL2(R, 0, 1) AS R_N, BL, NVL2(BL, 0, 1) AS BL_N FROM " + t + " ORDER BY ID"},
	} {
		g, err := r.goQuery(optUTC, q.sql)
		if err != nil {
			r.p("- %s: fails: %s", q.what, firstLine(err))
			r.resetGo()
			continue
		}
		var rows [][]string
		for _, row := range g.rows {
			var cells []string
			for _, v := range row {
				cells = append(cells, fmt.Sprintf("%#v", v))
			}
			rows = append(rows, cells)
		}
		r.p("- %s:\n", q.what)
		r.table(g.names, rows)
	}
	r.p("Column metadata for the date types, `DatabaseTypeName`, `Length`, `DecimalSize`, `ScanType`:\n")
	g, err := r.goQuery(optUTC, "SELECT CAST(NULL AS DATE) D, CAST(NULL AS TIMESTAMP(0)) T0, CAST(NULL AS TIMESTAMP(3)) T3, CAST(NULL AS TIMESTAMP(9)) T9, CAST(NULL AS TIMESTAMP(3) WITH TIME ZONE) TZ3, CAST(NULL AS TIMESTAMP(9) WITH LOCAL TIME ZONE) TL9, TO_CLOB('x') CL, TO_NCLOB('x') NCL, CAST(NULL AS CHAR(7)) CH, CAST(NULL AS NCHAR(7)) NCH FROM DUAL")
	if err != nil {
		r.p("fails: %s\n", firstLine(err))
		r.resetGo()
		return nil
	}
	var rows [][]string
	if g.types == nil {
		for i, m := range g.meta {
			rows = append(rows, []string{g.names[i], m})
		}
		r.table([]string{"column", "as the go-ora copy's RawColumns describes it"}, rows)
		return nil
	}
	for i, ct := range g.types {
		l, lok := ct.Length()
		p, s, pok := ct.DecimalSize()
		st := "nil"
		if ct.ScanType() != nil {
			st = ct.ScanType().String()
		}
		rows = append(rows, []string{g.names[i], ct.DatabaseTypeName(), fmt.Sprint(l, " ", lok), fmt.Sprint(p, " ", s, " ", pok), st})
	}
	r.table([]string{"column", "name", "length, ok", "precision, scale, ok", "scan type"}, rows)
	return nil
}
