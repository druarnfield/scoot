// PROTOTYPE for issue #381. Throwaway code, not product code.

package main

// convert.go: the reader and ADR 0026's conversion together, on one sheet,
// with a declaration too small to be the real one: a type for each column
// from A on, the first data row, and a prefix that column A must have for a
// row to be a data row. It stands in for the declared read of the pipeline
// file, which this prototype does not build.

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"scoot-prototype/workbookreader/cell"
	"scoot-prototype/workbookreader/conv"
	"scoot-prototype/workbookreader/numfmt"
	"scoot-prototype/workbookreader/ooxmlcrypt"
	"scoot-prototype/workbookreader/xlsx"
)

const batch = 2048

func convert(args []string) error {
	fs := flag.NewFlagSet("convert", flag.ExitOnError)
	types := fs.String("types", "", "a SQL Server type for each column from A, separated by ';'")
	first := fs.Int("first", 1, "the first data row")
	prefix := fs.String("prefix", "", "column A of a data row begins with this")
	sheet := fs.Int("sheet", 0, "the sheet, from 0")
	csv := fs.String("csv", "", "write the converted table here")
	nulls := fs.String("nulls", "", "null words, separated by ';'")
	pw := fs.String("password", "", "")
	fs.Parse(args)
	t0 := time.Now()
	b, err := xlsx.Open(fs.Arg(0), xlsx.Options{Password: *pw, Decrypt: ooxmlcrypt.Decrypt})
	if err != nil {
		return err
	}
	defer b.Close()
	formats := map[string]*numfmt.Format{}
	var shownBuf []byte
	shown := 0
	book := conv.Book{Date1904: b.Date1904, Shown: func(raw []byte, format string) (string, error) {
		shown++
		f, ok := formats[format]
		if !ok {
			var err error
			if f, err = numfmt.Parse(format); err != nil {
				return "", err
			}
			formats[format] = f
		}
		v, err := strconv.ParseFloat(string(raw), 64)
		if err != nil {
			return "", err
		}
		if shownBuf, err = f.Render(shownBuf[:0], v, b.Date1904); err != nil {
			return "", err
		}
		return string(shownBuf), nil
	}}
	var cols []*conv.Column
	var nw []string
	if *nulls != "" {
		nw = strings.Split(*nulls, ";")
	}
	for _, t := range strings.Split(*types, ";") {
		c, err := conv.NewColumn(conv.Spec{Type: t, NullWords: nw}, book)
		if err != nil {
			return err
		}
		cols = append(cols, c)
	}
	var out *bufio.Writer
	if *csv != "" {
		f, err := os.Create(*csv)
		if err != nil {
			return err
		}
		defer f.Close()
		out = bufio.NewWriterSize(f, 1<<20)
		defer out.Flush()
	}
	rows, n := 0, 0
	rowOf := make([]int32, 0, batch)
	flush := func() {
		if out != nil {
			writeCSV(out, cols, n)
		}
		for _, c := range cols {
			c.Reset()
		}
		n = 0
		rowOf = rowOf[:0]
	}
	pre := []byte(*prefix)
	_, err = b.ReadSheet(*sheet, func(r *xlsx.Row) error {
		if int(r.N) < *first || r.Cells[0].Col != 1 || !bytes.HasPrefix(r.Cells[0].Raw, pre) {
			return nil
		}
		k := 0
		for i, c := range cols {
			v := cell.Value{}
			if k < len(r.Cells) && int(r.Cells[k].Col) == i+1 {
				x := r.Cells[k]
				v = cell.Value{Kind: x.Kind, Raw: x.Raw, Format: b.Format(x.Style)}
				k++
			}
			c.Add(v, r.N)
		}
		rows++
		if n++; n == batch {
			flush()
		}
		return nil
	})
	if err != nil {
		return err
	}
	flush()
	total := time.Since(t0)
	failed := int64(0)
	for i, c := range cols {
		failed += c.Failed
		for _, f := range c.Failures {
			fmt.Printf("  %s: %q is not %s: %s", xlsx.CellName(f.Row, int32(i+1)), f.Value, c.Type(), f.Reason)
			if f.Key != "" {
				fmt.Printf(" (would fit with %s)", f.Key)
			}
			fmt.Println()
		}
		if c.Failed > int64(len(c.Failures)) {
			fmt.Printf("  column %d: %d more\n", i+1, c.Failed-int64(len(c.Failures)))
		}
	}
	fmt.Printf("total %.2fs | %d rows by %d columns | %d values did not fit | %d shown through a number format | %.2f M cells/s | peak %d MB\n",
		total.Seconds(), rows, len(cols), failed, shown, float64(rows*len(cols))/total.Seconds()/1e6, peakMB())
	return nil
}

func writeCSV(out *bufio.Writer, cols []*conv.Column, n int) {
	var buf []byte
	for r := 0; r < n; r++ {
		for i, c := range cols {
			if i > 0 {
				out.WriteByte(',')
			}
			if c.Null(r) {
				continue
			}
			buf = buf[:0]
			typ := c.Type()
			switch c.Storage() {
			case conv.Text:
				t := c.TextAt(r)
				if bytes.ContainsAny(t, "\",\n\r") {
					buf = append(buf, '"')
					buf = append(buf, bytes.ReplaceAll(t, []byte(`"`), []byte(`""`))...)
					buf = append(buf, '"')
				} else {
					buf = append(buf, t...)
				}
			case conv.Float64:
				buf = strconv.AppendFloat(buf, c.Floats[r], 'g', -1, 64)
			case conv.Boolean:
				buf = strconv.AppendBool(buf, c.Bools[r])
			case conv.Int64:
				v := c.Ints[r]
				switch {
				case typ == "date":
					buf = time.Unix(v*86400, 0).UTC().AppendFormat(buf, "2006-01-02")
				case strings.HasPrefix(typ, "datetime"), typ == "smalldatetime":
					buf = time.UnixMicro(v).UTC().AppendFormat(buf, "2006-01-02 15:04:05.999999")
				case strings.HasPrefix(typ, "time"):
					buf = time.UnixMicro(v).UTC().AppendFormat(buf, "15:04:05.999999")
				case strings.HasPrefix(typ, "decimal"), strings.HasPrefix(typ, "numeric"), strings.Contains(typ, "money"):
					scale := 4
					if i := strings.IndexByte(typ, ','); i >= 0 {
						scale, _ = strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(typ[i+1:]), ")"))
					} else if strings.HasPrefix(typ, "decimal") || strings.HasPrefix(typ, "numeric") {
						scale = 0
					}
					neg := v < 0
					if neg {
						v = -v
					}
					s := strconv.FormatInt(v, 10)
					for len(s) <= scale {
						s = "0" + s
					}
					if scale > 0 {
						s = strings.TrimRight(strings.TrimRight(s[:len(s)-scale]+"."+s[len(s)-scale:], "0"), ".")
					}
					if neg && s != "0" {
						buf = append(buf, '-')
					}
					buf = append(buf, s...)
				default:
					buf = strconv.AppendInt(buf, v, 10)
				}
			default:
				buf = append(buf, "?wide"...)
			}
			out.Write(buf)
		}
		out.WriteByte('\n')
	}
}
