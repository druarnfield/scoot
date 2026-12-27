package main

// own.go: a rough reader of scoot's own, archive/zip plus encoding/xml. It
// streams the sheet XML from the zip and holds the shared strings in memory.
// It reads stored values only: a shared string's text, an inline string's
// text, and the <v> of every other cell as written. It is a measurement aid.

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// sheetPart finds the zip part of a sheet by name, through workbook.xml and
// its relationships.
func sheetPart(z *zip.Reader, name string) (*zip.File, error) {
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		R []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := unmarshalPart(z, "xl/workbook.xml", &wb); err != nil {
		return nil, err
	}
	if err := unmarshalPart(z, "xl/_rels/workbook.xml.rels", &rels); err != nil {
		return nil, err
	}
	for _, s := range wb.Sheets {
		if s.Name != name {
			continue
		}
		for _, r := range rels.R {
			if r.ID == s.RID {
				p := r.Target
				if strings.HasPrefix(p, "/") {
					p = p[1:]
				} else {
					p = path.Join("xl", p)
				}
				return findPart(z, p)
			}
		}
	}
	return nil, fmt.Errorf("no sheet %q", name)
}

func findPart(z *zip.Reader, name string) (*zip.File, error) {
	for _, f := range z.File {
		if f.Name == name {
			return f, nil
		}
	}
	return nil, fmt.Errorf("no part %s", name)
}

func unmarshalPart(z *zip.Reader, name string, v any) error {
	f, err := findPart(z, name)
	if err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	return xml.NewDecoder(rc).Decode(v)
}

// colIndex turns the letters of a reference like "AB12" into 28.
func colIndex(ref string) int {
	n := 0
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c >= 'A' && c <= 'Z' {
			n = n*26 + int(c-'A'+1)
		} else {
			break
		}
	}
	return n
}

// sharedStringsXML reads the whole shared string table into memory. Rich
// text runs are joined; phonetic runs (<rPh>) are left out.
func sharedStringsXML(z *zip.Reader) ([]string, error) {
	f, err := findPart(z, "xl/sharedStrings.xml")
	if err != nil {
		return nil, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	d := xml.NewDecoder(rc)
	var out []string
	var sb strings.Builder
	inT, inPh := false, false
	for {
		tok, err := d.RawToken()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("shared strings: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sst":
				for _, a := range t.Attr {
					if a.Name.Local == "uniqueCount" {
						n, _ := strconv.Atoi(a.Value)
						out = make([]string, 0, n)
					}
				}
			case "si":
				sb.Reset()
			case "t":
				inT = true
			case "rPh":
				inPh = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				out = append(out, sb.String())
			case "t":
				inT = false
			case "rPh":
				inPh = false
			}
		case xml.CharData:
			if inT && !inPh {
				sb.Write(t)
			}
		}
	}
}

func readOwnXML(p, _ string, e emit) error {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return err
	}
	defer zr.Close()
	sst, err := sharedStringsXML(&zr.Reader)
	if err != nil {
		return err
	}
	part, err := sheetPart(&zr.Reader, sheetName)
	if err != nil {
		return err
	}
	rc, err := part.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	d := xml.NewDecoder(rc)
	row, col := 0, 0
	var typ string
	var val []byte
	have, inV, inIsT, sawEnd := false, false, false, false
	for {
		tok, err := d.RawToken()
		if err == io.EOF {
			// RawToken does not check that elements are closed, so a sheet
			// cut short between two tags ends with io.EOF and no error.
			if !sawEnd {
				return fmt.Errorf("sheet XML ends near row %d before </sheetData>", row)
			}
			return nil
		}
		if err != nil {
			// Unlike excelize and xlsxreader, a broken sheet is an error.
			return fmt.Errorf("sheet XML near row %d: %w", row, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				row++
				for _, a := range t.Attr {
					if a.Name.Local == "r" {
						row, _ = strconv.Atoi(a.Value)
					}
				}
				col = 0
			case "c":
				col++
				typ = ""
				have = false
				val = val[:0]
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "r":
						col = colIndex(a.Value)
					case "t":
						typ = a.Value
					}
				}
			case "v":
				inV, have = true, true
			case "t":
				if typ == "inlineStr" {
					inIsT, have = true, true
				}
			}
		case xml.CharData:
			if inV || inIsT {
				val = append(val, t...)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "sheetData":
				sawEnd = true
			case "v":
				inV = false
			case "t":
				inIsT = false
			case "c":
				if have && len(val) > 0 {
					v, err := cellValue(typ, val, sst)
					if err != nil {
						return fmt.Errorf("row %d column %d: %w", row, col, err)
					}
					e(row, col, v)
				}
			}
		}
	}
}

func cellValue(typ string, val []byte, sst []string) (string, error) {
	if typ == "s" {
		i, err := strconv.Atoi(string(val))
		if err != nil || i < 0 || i >= len(sst) {
			return "", fmt.Errorf("bad shared string index %q", val)
		}
		return sst[i], nil
	}
	return string(val), nil
}
