// Compares the rows two readers wrote as tab-separated text (#550): the
// reference's file, which is ADO's GetString, and scoot's. Cell by cell and
// in order; a cell agrees when its text is the same, or when both read as
// the same number to 12 digits, the same moment, or the same boolean. Beside
// it a digest of each file that does not depend on the rows' order, made
// from the cells as they were normalised, which says whether rows that
// differ in order are the same rows. The reference writes a null as nothing,
// so a null and an empty text cannot be told apart here.
//
//	compare -reference a.tsv -scoot b.tsv -json verdict.json
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

type verdict struct {
	Rows          [2]int64 `json:"rows"` // the reference's, scoot's
	Same          bool     `json:"same"` // every cell agrees, in order
	SameRows      bool     `json:"same_rows_in_any_order"`
	CellsDiffer   int64    `json:"cells_that_differ"`
	ByColumn      []int64  `json:"cells_that_differ_by_column,omitempty"`
	First         string   `json:"first_difference,omitempty"`
	AsText        int64    `json:"cells_equal_as_text"`
	AsNumber      int64    `json:"cells_equal_as_numbers"`
	AsTime        int64    `json:"cells_equal_as_times"`
	AsBool        int64    `json:"cells_equal_as_booleans"`
	ColumnsDiffer int64    `json:"rows_with_another_column_count"`
}

var timeLayouts = []string{
	"2006-01-02 15:04:05", "2006-01-02", "1/2/2006 3:04:05 PM", "1/2/2006", "2006-01-02T15:04:05", "1/2/2006 15:04:05", "2/1/2006 15:04:05", "2/1/2006 3:04:05 PM",
}

func asTime(s string) (time.Time, bool) {
	if len(s) < 8 || len(s) > 24 {
		return time.Time{}, false
	}
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func asBool(s string) (bool, bool) {
	switch strings.ToLower(s) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// adoBool reads the -1 and 0 that GetString writes for a boolean.
func adoBool(s string) (bool, bool) {
	switch s {
	case "-1":
		return true, true
	case "0":
		return false, true
	}
	return asBool(s)
}

// normal is the cell in the one form both sides are brought to.
func normal(s string) string {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return strconv.FormatFloat(f, 'e', 11, 64)
	}
	if t, ok := asTime(s); ok {
		return t.Format("2006-01-02 15:04:05")
	}
	if b, ok := asBool(s); ok {
		// As the number GetString writes, so that both sides' digests meet.
		if b {
			return normal("-1")
		}
		return normal("0")
	}
	return s
}

// agree says whether two cells hold the same value, and as what.
func agree(a, b string, v *verdict) bool {
	if a == b {
		v.AsText++
		return true
	}
	if x, err := strconv.ParseFloat(a, 64); err == nil {
		if y, err := strconv.ParseFloat(b, 64); err == nil && (x == y || math.Abs(x-y) <= 1e-12*math.Max(math.Abs(x), math.Abs(y))) {
			v.AsNumber++
			return true
		}
	}
	if x, ok := asTime(a); ok {
		if y, ok := asTime(b); ok && x.Equal(y) {
			v.AsTime++
			return true
		}
	}
	if x, ok := adoBool(a); ok {
		if y, ok := asBool(b); ok && x == y {
			v.AsBool++
			return true
		}
	}
	return false
}

// rowDigest is a row's hash from its normalised cells.
func rowDigest(cells []string) uint64 {
	h := fnv.New64a()
	for _, c := range cells {
		io.WriteString(h, normal(c))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

type side struct {
	sc       *bufio.Scanner
	rows     int64
	sum, xor uint64
}

func open(path string) (*side, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	sc := bufio.NewScanner(bufio.NewReaderSize(f, 4<<20))
	sc.Buffer(nil, 64<<20)
	return &side{sc: sc}, func() { f.Close() }, nil
}

func (s *side) next() ([]string, bool) {
	if !s.sc.Scan() {
		return nil, false
	}
	cells := strings.Split(strings.TrimSuffix(s.sc.Text(), "\r"), "\t")
	d := rowDigest(cells)
	s.rows++
	s.sum += d
	s.xor ^= d
	return cells, true
}

func compare(reference, scoot string) (verdict, error) {
	var v verdict
	a, closeA, err := open(reference)
	if err != nil {
		return v, err
	}
	defer closeA()
	b, closeB, err := open(scoot)
	if err != nil {
		return v, err
	}
	defer closeB()
	for {
		x, okA := a.next()
		y, okB := b.next()
		if !okA && !okB {
			break
		}
		if !okA || !okB {
			continue // the longer file is read to its end for its digest
		}
		if len(x) != len(y) {
			v.ColumnsDiffer++
			if v.First == "" {
				v.First = fmt.Sprintf("row %d: %d columns against %d", a.rows, len(x), len(y))
			}
			continue
		}
		for i := range x {
			if agree(x[i], y[i], &v) {
				continue
			}
			v.CellsDiffer++
			for len(v.ByColumn) <= i {
				v.ByColumn = append(v.ByColumn, 0)
			}
			v.ByColumn[i]++
			if v.First == "" {
				v.First = fmt.Sprintf("row %d, column %d: %q against %q", a.rows, i+1, x[i], y[i])
			}
		}
	}
	if err := a.sc.Err(); err != nil {
		return v, err
	}
	if err := b.sc.Err(); err != nil {
		return v, err
	}
	v.Rows = [2]int64{a.rows, b.rows}
	v.Same = a.rows == b.rows && v.CellsDiffer == 0 && v.ColumnsDiffer == 0
	v.SameRows = a.rows == b.rows && a.sum == b.sum && a.xor == b.xor
	return v, nil
}

func main() {
	reference := flag.String("reference", "", "the reference's file")
	scoot := flag.String("scoot", "", "scoot's file")
	jsonOut := flag.String("json", "", "the file the verdict is written to")
	flag.Parse()
	v, err := compare(*reference, *scoot)
	if err != nil {
		fmt.Fprintln(os.Stderr, "compare:", err)
		os.Exit(1)
	}
	out, _ := json.Marshal(v)
	if *jsonOut != "" {
		if err := os.WriteFile(*jsonOut, out, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "compare:", err)
			os.Exit(1)
		}
	}
	fmt.Println(string(out))
}
