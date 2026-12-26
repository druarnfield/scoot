// Throwaway spike for issue #353: do excelize's row iterator and the two
// rough readers of the reader speed research (own.go and tok.go, copied
// unchanged) read the same cells from real workbooks?
// Not part of scoot; never merged.
//
//	spike dump -out DIR [-password P] FILE
//	spike meta FILE [PASSWORD]
//
// dump writes, for every sheet and reader, DIR/<sheet number>.<reader>.tsv with
// one line per non-empty cell (row, column, quoted value), and a summary
// line per sheet and reader on standard output as JSON. compare.py does the
// comparing. A panic in a reader is caught and reported as its error.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/xuri/excelize/v2"
)

// own.go and tok.go read the sheet named here.
var sheetName string

type emit func(row, col int, v string)

type line struct {
	Sheet   int     `json:"sheet"`
	Name    string  `json:"name"`
	Visible bool    `json:"visible"`
	Reader  string  `json:"reader"`
	Cells   int     `json:"cells"`
	Err     string  `json:"err,omitempty"`
	Seconds float64 `json:"seconds"`
}

func guard(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("PANIC: %v", p)
		}
	}()
	return f()
}

func main() {
	if len(os.Args) > 2 && os.Args[1] == "meta" {
		password := ""
		if len(os.Args) > 3 {
			password = os.Args[3]
		}
		if err := guard(func() error { return meta(os.Args[2], password) }); err != nil {
			json.NewEncoder(os.Stdout).Encode(map[string]string{"err": err.Error()})
		}
		return
	}
	if len(os.Args) < 2 || os.Args[1] != "dump" {
		fmt.Fprintln(os.Stderr, "usage: spike dump -out DIR [-password P] FILE")
		os.Exit(2)
	}
	fs := flag.NewFlagSet("dump", flag.ExitOnError)
	out := fs.String("out", "", "directory for the dumps")
	password := fs.String("password", "", "password to open")
	names := fs.String("sheets", "", "sheet names to read, as a JSON list; default is excelize's own list")
	fs.Parse(os.Args[2:])
	path := fs.Arg(0)
	enc := json.NewEncoder(os.Stdout)

	var f *excelize.File
	err := guard(func() (err error) {
		f, err = excelize.OpenFile(path, excelize.Options{RawCellValue: true, Password: *password})
		return err
	})
	var list []string
	if err != nil {
		enc.Encode(line{Sheet: -1, Reader: "excelize", Err: "open: " + err.Error()})
	} else {
		defer f.Close()
		list = f.GetSheetList()
		b, _ := json.Marshal(list)
		enc.Encode(line{Sheet: 0, Name: string(b), Reader: "excelize"})
	}
	if *names != "" {
		if err := json.Unmarshal([]byte(*names), &list); err != nil {
			panic(err)
		}
	}
	for i, name := range list {
		vis := false
		if f != nil {
			vis, _ = f.GetSheetVisible(name)
		}
		sheetName = name
		readers := []struct {
			name string
			read func(emit) error
		}{
			{"excelize", func(e emit) error { return iterate(f, name, e) }},
			{"own-xml", func(e emit) error { return readOwnXML(path, "", e) }},
			{"own-tok", func(e emit) error { return readOwnTok(path, "", e) }},
		}
		for _, r := range readers {
			if f == nil && r.name == "excelize" {
				continue
			}
			if *password != "" && r.name != "excelize" {
				continue // neither rough reader can decrypt
			}
			l := line{Sheet: i + 1, Name: name, Visible: vis, Reader: r.name}
			w, err := os.Create(filepath.Join(*out, fmt.Sprintf("%d.%s.tsv", i+1, r.name)))
			if err != nil {
				panic(err)
			}
			b := bufio.NewWriterSize(w, 1<<20)
			start := time.Now()
			err = guard(func() error {
				return r.read(func(row, col int, v string) {
					l.Cells++
					b.WriteString(strconv.Itoa(row))
					b.WriteByte('\t')
					b.WriteString(strconv.Itoa(col))
					b.WriteByte('\t')
					q, _ := json.Marshal(v)
					b.Write(q)
					b.WriteByte('\n')
				})
			})
			l.Seconds = time.Since(start).Seconds()
			if err != nil {
				l.Err = err.Error()
			}
			b.Flush()
			w.Close()
			enc.Encode(l)
		}
	}
}

// iterate is readExcelize of the reader speed research, on an open file.
func iterate(f *excelize.File, sheet string, e emit) error {
	rows, err := f.Rows(sheet)
	if err != nil {
		return err
	}
	r := 0
	for rows.Next() {
		r++
		cols, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return err
		}
		for i, v := range cols {
			if v != "" {
				e(r, i+1, v)
			}
		}
	}
	if err := rows.Error(); err != nil {
		return err
	}
	return rows.Close()
}

// meta prints what excelize says about a workbook beside its cells: the date
// system, defined names, and each sheet's visibility, merges and Excel
// tables. GetMergeCells and GetTables load the sheet whole.
func meta(path, password string) error {
	f, err := excelize.OpenFile(path, excelize.Options{RawCellValue: true, Password: password})
	if err != nil {
		return err
	}
	defer f.Close()
	out := map[string]any{"names": len(f.GetDefinedName())}
	if p, err := f.GetWorkbookProps(); err == nil {
		out["date1904"] = p.Date1904 != nil && *p.Date1904
	}
	if a, err := f.GetAppProps(); err == nil {
		out["app"] = a.Application + " " + a.AppVersion
	}
	var sheets []map[string]any
	for _, s := range f.GetSheetList() {
		m := map[string]any{"name": s}
		m["visible"], _ = f.GetSheetVisible(s)
		if mc, err := f.GetMergeCells(s, true); err != nil {
			m["merge_err"] = err.Error()
		} else {
			refs := []string{}
			for _, c := range mc {
				refs = append(refs, c.GetStartAxis()+":"+c.GetEndAxis())
			}
			m["merges"] = refs
		}
		if ts, err := f.GetTables(s); err != nil {
			m["table_err"] = err.Error()
		} else {
			refs := []string{}
			for _, t := range ts {
				refs = append(refs, t.Name+"="+t.Range)
			}
			m["tables"] = refs
		}
		sheets = append(sheets, m)
	}
	out["sheets"] = sheets
	return json.NewEncoder(os.Stdout).Encode(out)
}
