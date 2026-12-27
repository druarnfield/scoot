package main

// What the rough tokenizer of tok.go, and fast.go beside it, do with a cut or
// hostile shared string table, and what archive/zip does with a part that
// lies about its size.

import (
	"archive/zip"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func book(t *testing.T, sst, sheet string) string {
	p := filepath.Join(t.TempDir(), "x.xlsx")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	for n, b := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Data" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   sheet, "xl/sharedStrings.xml": sst} {
		w, _ := z.Create(n)
		io.WriteString(w, b)
	}
	z.Close()
	f.Close()
	return p
}

func try(name string, f func() error) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("  %-4s PANIC %v\n", name, r)
		}
	}()
	fmt.Printf("  %-4s error: %v\n", name, f())
}

func TestHostile(t *testing.T) {
	sheet := `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c></row></sheetData></worksheet>`
	for _, c := range []struct{ what, sst, sheet string }{
		{"table cut between strings, the lost ones not used by the sheet", `<sst uniqueCount="3"><si><t>a</t></si>`, sheet},
		{"uniqueCount of 10^15", `<sst uniqueCount="1000000000000000"><si><t>a</t></si></sst>`, sheet},
		{"uniqueCount of -1", `<sst uniqueCount="-1"><si><t>a</t></si></sst>`, sheet},
		{"an empty <si/> before the string used", `<sst><si/><si><t>a</t></si></sst>`, strings.Replace(sheet, "<v>0", "<v>1", 1)},
		{"an empty <si/>, and more strings after the one used", `<sst><si/><si><t>a</t></si><si><t>b</t></si></sst>`, strings.Replace(sheet, "<v>0", "<v>1", 1)},
		{"a '>' inside an attribute", `<sst><si><t>a</t></si></sst>`, strings.Replace(sheet, `<c `, `<c x="a>b" `, 1)},
		{"a comment holding a cell", `<sst><si><t>a</t></si></sst>`, strings.Replace(sheet, `<c `, `<!-- <c r="B1"><v>9</v></c> --><c `, 1)},
		{"a column of 40 letters", `<sst><si><t>a</t></si></sst>`, strings.Replace(sheet, `A1`, strings.Repeat("Z", 40)+"1", 1)},
	} {
		p := book(t, c.sst, c.sheet)
		fmt.Println(c.what)
		try("tok", func() error {
			return readOwnTok(p, "", func(r, c int, v string) { fmt.Printf("  tok  row %d column %d %q\n", r, c, v) })
		})
		try("fast", func() error {
			return readFast(p, opts{}, func(r, c int, v []byte) { fmt.Printf("  fast row %d column %d %q\n", r, c, v) })
		})
	}
}

// A part whose central directory says it is small, holding 64 MB.
func TestLyingSize(t *testing.T) {
	p := book(t, `<sst>`+strings.Repeat(" ", 64<<20)+`</sst>`, "<worksheet/>")
	b, _ := os.ReadFile(p)
	fmt.Printf("64 MB of spaces makes a workbook of %d kB\n", len(b)>>10)
	z, _ := zip.OpenReader(p)
	defer z.Close()
	for _, f := range z.File {
		if f.Name == "xl/sharedStrings.xml" {
			f.UncompressedSize64 = 1000
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			n, err := io.Copy(io.Discard, rc)
			fmt.Printf("declared 1000 bytes: read %d bytes, then: %v\n", n, err)
		}
	}
}

func TestShortFloat(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	took := 0
	for range 2_000_000 {
		s := strconv.FormatFloat(r.Float64()*math.Pow10(r.IntN(9)), 'f', r.IntN(8), 64)
		if r.IntN(4) == 0 {
			s = "-" + s
		}
		if f, ok := shortFloat([]byte(s)); ok {
			took++
			if want, _ := strconv.ParseFloat(s, 64); math.Float64bits(f) != math.Float64bits(want) {
				t.Fatalf("%s: %v, want %v", s, f, want)
			}
		}
	}
	fmt.Printf("shortFloat agreed with strconv on %d numbers\n", took)
}
