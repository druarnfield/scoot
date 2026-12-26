package main

// Copied unchanged from spikes/excelize-limits on branch research/excelize-limits.

// rawxlsx writes workbooks by hand, in the layout Excel itself saves:
// strings in a shared string table, dates as serial numbers with a date
// number format, a formula's saved value in <v>. excelize's own StreamWriter
// writes inline strings instead, which Excel does not, so the big files are
// made here to read the way a real file would.

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"math/rand"
	"os"
	"strings"
)

type rawSheet struct {
	name  string
	state string // "", "hidden", "veryHidden"
	body  func(w io.Writer, sst *sstBuilder) error
	extra string // XML after </sheetData>, e.g. <mergeCells>
	cols  string // <cols> element, e.g. hidden columns
}

type rawBook struct {
	date1904     bool
	definedNames string
	sheets       []rawSheet
}

type sstBuilder struct {
	idx   map[string]int
	items []string
	count int
}

func newSST() *sstBuilder { return &sstBuilder{idx: map[string]int{}} }

func (s *sstBuilder) id(v string) int {
	s.count++
	if i, ok := s.idx[v]; ok {
		return i
	}
	i := len(s.items)
	s.idx[v] = i
	s.items = append(s.items, v)
	return i
}

func xmlEsc(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// Styles: 0 general, 1 numFmt 14 (built-in short date), 2 custom
// "yyyy-mm-dd hh:mm", 3 numFmt 2 "0.00", 4 numFmt 49 text "@",
// 5 custom "dd/mm/yyyy", 6 numFmt 10 "0.00%".
const stylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<numFmts count="2"><numFmt numFmtId="164" formatCode="yyyy-mm-dd hh:mm"/><numFmt numFmtId="165" formatCode="dd/mm/yyyy"/></numFmts>
<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>
<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>
<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>
<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>
<cellXfs count="7">
<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
<xf numFmtId="14" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>
<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>
<xf numFmtId="2" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>
<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>
<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>
<xf numFmtId="10" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>
</cellXfs>
<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>
</styleSheet>`

func writeRawBook(path string, b rawBook) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	put := func(name, body string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, body)
		return err
	}
	var ct, wbSheets, wbRels strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>
`)
	sst := newSST()
	for i, s := range b.sheets {
		n := i + 1
		fmt.Fprintf(&ct, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`+"\n", n)
		state := ""
		if s.state != "" {
			state = fmt.Sprintf(` state="%s"`, s.state)
		}
		fmt.Fprintf(&wbSheets, `<sheet name="%s" sheetId="%d"%s r:id="rId%d"/>`, xmlEsc(s.name), n, state, n)
		fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n)
		w, err := zw.Create(fmt.Sprintf("xl/worksheets/sheet%d.xml", n))
		if err != nil {
			return err
		}
		bw := bufio.NewWriterSize(w, 1<<20)
		fmt.Fprint(bw, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
		fmt.Fprint(bw, s.cols)
		fmt.Fprint(bw, `<sheetData>`)
		if err := s.body(bw, sst); err != nil {
			return err
		}
		fmt.Fprint(bw, `</sheetData>`, s.extra, `</worksheet>`)
		if err := bw.Flush(); err != nil {
			return err
		}
	}
	ct.WriteString(`</Types>`)
	n := len(b.sheets)
	fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, n+1)
	fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>`, n+2)
	pr := `<workbookPr/>`
	if b.date1904 {
		pr = `<workbookPr date1904="1"/>`
	}
	dn := ""
	if b.definedNames != "" {
		dn = "<definedNames>" + b.definedNames + "</definedNames>"
	}
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", ct.String()},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` + pr + `<sheets>` + wbSheets.String() + `</sheets>` + dn + `</workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + wbRels.String() + `</Relationships>`},
		{"xl/styles.xml", stylesXML},
	}
	for _, p := range parts {
		if err := put(p.name, p.body); err != nil {
			return err
		}
	}
	w, err := zw.Create("xl/sharedStrings.xml")
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(w, 1<<20)
	fmt.Fprintf(bw, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, sst.count, len(sst.items))
	for _, it := range sst.items {
		fmt.Fprintf(bw, `<si><t xml:space="preserve">%s</t></si>`, xmlEsc(it))
	}
	fmt.Fprint(bw, `</sst>`)
	if err := bw.Flush(); err != nil {
		return err
	}
	return zw.Close()
}

func colName(c int) string {
	s := ""
	for c > 0 {
		c--
		s = string(rune('A'+c%26)) + s
		c /= 26
	}
	return s
}

var words = strings.Fields("north south east west alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november oscar papa quebec romeo sierra tango uniform victor whiskey xray yankee zulu")

// bigBody writes rows of 30 mixed columns. uniqueText sets how many columns
// hold text that is new on every row (which is what makes a shared string
// table big); the rest of the text columns repeat from a small pool.
func bigBody(rows, cols, uniqueText int, seed int64) func(io.Writer, *sstBuilder) error {
	return func(w io.Writer, sst *sstBuilder) error {
		rnd := rand.New(rand.NewSource(seed))
		// header row
		fmt.Fprint(w, `<row r="1">`)
		for c := 1; c <= cols; c++ {
			fmt.Fprintf(w, `<c r="%s1" t="s"><v>%d</v></c>`, colName(c), sst.id(fmt.Sprintf("Column %d", c)))
		}
		fmt.Fprint(w, `</row>`)
		names := make([]string, cols+1)
		for c := 1; c <= cols; c++ {
			names[c] = colName(c)
		}
		for r := 2; r <= rows+1; r++ {
			fmt.Fprintf(w, `<row r="%d">`, r)
			for c := 1; c <= cols; c++ {
				ref := names[c]
				switch {
				case c == 1:
					fmt.Fprintf(w, `<c r="%s%d"><v>%d</v></c>`, ref, r, r-1)
				case c == 2:
					fmt.Fprintf(w, `<c r="%s%d" s="1"><v>%d</v></c>`, ref, r, 40000+rnd.Intn(8000))
				case c == 3:
					fmt.Fprintf(w, `<c r="%s%d" s="2"><v>%.6f</v></c>`, ref, r, 40000+rnd.Float64()*8000)
				case c == 4:
					fmt.Fprintf(w, `<c r="%s%d" s="3"><v>%.2f</v></c>`, ref, r, rnd.Float64()*100000)
				case c >= 5 && c < 5+uniqueText:
					s := fmt.Sprintf("%s %s %d-%06d", words[rnd.Intn(len(words))], words[rnd.Intn(len(words))], r, rnd.Intn(1000000))
					fmt.Fprintf(w, `<c r="%s%d" t="s"><v>%d</v></c>`, ref, r, sst.id(s))
				case c < 15:
					s := words[rnd.Intn(len(words))] + " " + words[rnd.Intn(len(words))]
					fmt.Fprintf(w, `<c r="%s%d" t="s"><v>%d</v></c>`, ref, r, sst.id(s))
				default:
					fmt.Fprintf(w, `<c r="%s%d"><v>%.4f</v></c>`, ref, r, rnd.NormFloat64()*1000)
				}
			}
			fmt.Fprint(w, `</row>`)
		}
		return nil
	}
}
