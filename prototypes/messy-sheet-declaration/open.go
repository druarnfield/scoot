package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

type grid struct {
	sheet       string
	raw, shown  [][]string
	date1904    bool
	unsaved     []string // formulas with no saved value
	formulas    map[string]string
	asText      map[string]bool // cells stored as text, whatever they look like
	c1, r1      int             // bounds, 1-based, inclusive
	c2, r2      int
	boundsLabel string
}

func (g *grid) at(rows [][]string, r, c int) string {
	if r < 1 || r > len(rows) || c < g.c1 || c > g.c2 || c > len(rows[r-1]) {
		return ""
	}
	return tidy(rows[r-1][c-1])
}
func (g *grid) show(r, c int) string  { return g.at(g.shown, r, c) }
func (g *grid) store(r, c int) string { return g.at(g.raw, r, c) }

func tidy(s string) string { return strings.Trim(s, " \t\r\n\u00a0") }

func openBook(file, password string) (*excelize.File, []byte, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case len(b) == 0:
		return nil, nil, fmt.Errorf("the file is empty. It may still be being written")
	case bytes.HasPrefix(b, []byte{0xD0, 0xCF, 0x11, 0xE0}):
		if password == "" {
			return nil, nil, fmt.Errorf("the workbook is locked with a password. Give it under excel: as password: {env: NAME}")
		}
		if b, err = excelize.Decrypt(b, &excelize.Options{Password: password}); err != nil || !bytes.HasPrefix(b, []byte("PK")) {
			return nil, nil, fmt.Errorf("the password does not open the workbook")
		}
	case !bytes.HasPrefix(b, []byte("PK")):
		if t := bytes.ToLower(b[:min(len(b), 500)]); bytes.Contains(t, []byte("<html")) || bytes.Contains(t, []byte("<table")) {
			return nil, nil, fmt.Errorf("this is a web page saved under the name of a workbook. Open it in Excel and save it as .xlsx")
		}
		return nil, nil, fmt.Errorf("this is not a workbook")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, nil, fmt.Errorf("the workbook is not whole: its end is missing. It may still be being copied")
	}
	for _, e := range z.File {
		r, err := e.Open()
		if err == nil {
			_, err = io.Copy(io.Discard, r)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("the workbook is damaged (%s: %v)", e.Name, err)
		}
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	return f, b, err
}

func readGrid(f *excelize.File, b []byte, sheet string) (*grid, error) {
	g := &grid{sheet: sheet, c1: 1, r1: 1, c2: 16384, r2: 1 << 20}
	for _, raw := range []bool{true, false} {
		rs, err := f.Rows(sheet)
		if err != nil {
			return nil, err
		}
		var out [][]string
		for rs.Next() {
			c, err := rs.Columns(excelize.Options{RawCellValue: raw})
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
		if raw {
			g.raw = out
		} else {
			g.shown = out
		}
	}
	if p, err := f.GetWorkbookProps(); err == nil && p.Date1904 != nil {
		g.date1904 = *p.Date1904
	}
	g.unsaved, g.formulas, g.asText = scan(b, sheet)
	return g, nil
}

func (g *grid) bound(ref string) error {
	ref = strings.ReplaceAll(ref, "$", "")
	if i := strings.LastIndex(ref, "!"); i >= 0 {
		ref = ref[i+1:]
	}
	g.boundsLabel = ref
	from, to, ok := strings.Cut(ref, ":")
	if !ok {
		return fmt.Errorf("range %q is not like B:E or B4:E20", ref)
	}
	for i, s := range []string{from, to} {
		letters := strings.TrimRight(s, "0123456789")
		c, err := excelize.ColumnNameToNumber(letters)
		if err != nil {
			return fmt.Errorf("range %q is not like B:E or B4:E20", ref)
		}
		row := 0
		fmt.Sscan(s[len(letters):], &row)
		if i == 0 {
			g.c1 = c
			g.r1 = max(1, row)
		} else {
			g.c2 = c
			if row > 0 {
				g.r2 = row
			}
		}
	}
	return nil
}

// scan reads the sheet's XML for its formulas, and those with no value beside
// them, which excelize's iterator returns as blank cells.
func scan(b []byte, sheet string) (cells []string, formulas map[string]string, asText map[string]bool) {
	formulas, asText = map[string]string{}, map[string]bool{}
	z, _ := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	var book struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		R []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	get := func(name string, v any) {
		if r, err := z.Open(name); err == nil {
			xml.NewDecoder(r).Decode(v)
		}
	}
	get("xl/workbook.xml", &book)
	get("xl/_rels/workbook.xml.rels", &rels)
	file := ""
	for _, s := range book.Sheets {
		for _, r := range rels.R {
			if s.Name == sheet && r.ID == s.ID {
				file = strings.TrimPrefix(path.Join("xl", r.Target), "xl/xl/")
				if strings.HasPrefix(r.Target, "/") {
					file = r.Target[1:]
				}
			}
		}
	}
	r, err := z.Open(file)
	if err != nil {
		return
	}
	d := xml.NewDecoder(r)
	ref, formula, value, inF := "", false, false, false
	for {
		t, err := d.Token()
		if err != nil {
			return
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "c":
				formula, value = false, false
				for _, a := range t.Attr {
					if a.Name.Local == "r" {
						ref = a.Value
					}
				}
				for _, a := range t.Attr {
					if a.Name.Local == "t" && (a.Value == "s" || a.Value == "inlineStr") {
						asText[ref] = true
					}
				}
			case "f":
				formula, inF = true, true
			case "v":
				value = true
			}
		case xml.CharData:
			if inF {
				formulas[ref] += string(t)
			}
		case xml.EndElement:
			inF = false
			if t.Name.Local == "c" && formula && !value {
				cells = append(cells, ref)
			}
		}
	}
}

// matching is the pattern's files, less the lock files Excel leaves.
func matching(root, pattern string) (files, locks []string) {
	all, _ := filepath.Glob(filepath.Join(root, pattern))
	for _, f := range all {
		if strings.HasPrefix(filepath.Base(f), "~$") {
			locks = append(locks, f)
		} else {
			files = append(files, f)
		}
	}
	return
}
