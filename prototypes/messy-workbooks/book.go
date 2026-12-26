package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// book is a workbook being written. excelize cannot write an error cell, and
// it saves a formula's numeric result as text, so those cells are noted here
// and put right in the saved file by patch.
type book struct {
	*excelize.File
	parts   map[string]string            // sheet name -> its part in the zip
	kinds   map[string]map[string]string // part -> cell -> "e:#N/A" (that error) or "n" (a number)
	replace map[string][][2]string       // part -> literal replacements
	styles  map[string]int
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func newBook(first string, more ...string) *book {
	b := &book{File: excelize.NewFile(), parts: map[string]string{},
		kinds: map[string]map[string]string{}, replace: map[string][][2]string{}, styles: map[string]int{}}
	must(b.SetSheetName("Sheet1", first))
	for i, name := range append([]string{first}, more...) {
		if i > 0 {
			_, err := b.NewSheet(name)
			must(err)
		}
		b.parts[name] = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
	}
	return b
}

func at(col, row int) string {
	name, err := excelize.CoordinatesToCellName(col, row)
	must(err)
	return name
}

type (
	// errCell is a cell holding an Excel error, such as #N/A.
	errCell string
	// formula is a formula with the result Excel saved beside it. A nil saved
	// value is a formula no program has ever calculated.
	formula struct {
		text  string
		saved any
	}
	// styled is a value with a number format or a look.
	styled struct {
		value any
		style int
	}
)

// put writes one cell.
func (b *book) put(sheet string, col, row int, v any) {
	cell := at(col, row)
	switch v := v.(type) {
	case nil:
	case styled:
		b.put(sheet, col, row, v.value)
		must(b.SetCellStyle(sheet, cell, cell, v.style))
	case errCell:
		must(b.SetCellInt(sheet, cell, 0))
		b.kind(sheet, cell, "e:"+string(v))
	case formula:
		switch s := v.saved.(type) {
		case errCell:
			must(b.SetCellInt(sheet, cell, 0))
			must(b.SetCellFormula(sheet, cell, v.text))
			b.kind(sheet, cell, "e:"+string(s))
		case string:
			panic("a formula that saves text is not needed yet")
		case nil:
			must(b.SetCellFormula(sheet, cell, v.text))
		default:
			must(b.SetCellValue(sheet, cell, s))
			must(b.SetCellFormula(sheet, cell, v.text))
			b.kind(sheet, cell, "n")
		}
	default:
		must(b.SetCellValue(sheet, cell, v))
	}
}

func (b *book) kind(sheet, cell, k string) {
	part := b.parts[sheet]
	if b.kinds[part] == nil {
		b.kinds[part] = map[string]string{}
	}
	b.kinds[part][cell] = k
}

// row writes values rightwards from one cell. A nil is left empty.
func (b *book) row(sheet string, col, row int, values ...any) {
	for i, v := range values {
		b.put(sheet, col+i, row, v)
	}
}

func (b *book) merge(sheet, from, to string) { must(b.MergeCell(sheet, from, to)) }

func (b *book) width(sheet, from, to string, w float64) { must(b.SetColWidth(sheet, from, to, w)) }

// num is a number format; the looks below are the few a person would use.
func (b *book) num(format string) int {
	return b.style("num:"+format, &excelize.Style{CustomNumFmt: &format})
}

func (b *book) style(key string, s *excelize.Style) int {
	if id, ok := b.styles[key]; ok {
		return id
	}
	id, err := b.NewStyle(s)
	must(err)
	b.styles[key] = id
	return id
}

func (b *book) title() int {
	return b.style("title", &excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})
}

func (b *book) bold() int {
	return b.style("bold", &excelize.Style{Font: &excelize.Font{Bold: true}})
}

func (b *book) head() int {
	return b.style("head", &excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F3864"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
}

func (b *book) headNum(format string) int {
	return b.style("head:"+format, &excelize.Style{
		CustomNumFmt: &format,
		Font:         &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:         excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F3864"}},
		Alignment:    &excelize.Alignment{Horizontal: "center"},
	})
}

func heads(style int, names ...string) []any {
	out := make([]any, len(names))
	for i, n := range names {
		if n != "" {
			out[i] = styled{n, style}
		}
	}
	return out
}

// bytes is the finished file, patched where excelize falls short.
func (b *book) bytes() []byte {
	var raw bytes.Buffer
	must(b.Write(&raw))
	must(b.Close())
	if len(b.kinds) == 0 && len(b.replace) == 0 {
		return raw.Bytes()
	}
	in, err := zip.NewReader(bytes.NewReader(raw.Bytes()), int64(raw.Len()))
	must(err)
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, part := range in.File {
		r, err := part.Open()
		must(err)
		body, err := io.ReadAll(r)
		must(err)
		if cells := b.kinds[part.Name]; cells != nil {
			body = patchCells(body, cells)
		}
		for _, pair := range b.replace[part.Name] {
			if bytes.Count(body, []byte(pair[0])) != 1 {
				panic(fmt.Sprintf("%s: %q is not there exactly once in %s", part.Name, pair[0], body))
			}
			body = bytes.Replace(body, []byte(pair[0]), []byte(pair[1]), 1)
		}
		w, err := zw.Create(part.Name)
		must(err)
		_, err = w.Write(body)
		must(err)
	}
	must(zw.Close())
	return out.Bytes()
}

var (
	cellXML  = regexp.MustCompile(`<c r="([A-Z]+[0-9]+)"([^>]*)>(.*?)</c>`)
	typeAttr = regexp.MustCompile(` t="[a-zA-Z]*"`)
	valueXML = regexp.MustCompile(`<v[^>]*>.*?</v>`)
)

func patchCells(body []byte, cells map[string]string) []byte {
	done := 0
	body = cellXML.ReplaceAllFunc(body, func(m []byte) []byte {
		p := cellXML.FindSubmatch(m)
		kind, ok := cells[string(p[1])]
		if !ok {
			return m
		}
		done++
		attrs := typeAttr.ReplaceAllString(string(p[2]), "")
		inner := string(p[3])
		if text, isErr := strings.CutPrefix(kind, "e:"); isErr {
			attrs += ` t="e"`
			inner = valueXML.ReplaceAllString(inner, "") + "<v>" + text + "</v>"
		}
		return []byte(fmt.Sprintf(`<c r="%s"%s>%s</c>`, p[1], attrs, inner))
	})
	if done != len(cells) {
		panic(fmt.Sprintf("patched %d cells of %d", done, len(cells)))
	}
	return body
}

// table is what a person would expect scoot to load.
type table struct {
	header []string
	rows   [][]string
}

func expect(columns ...string) *table { return &table{header: columns} }

func (t *table) add(values ...any) {
	if len(values) != len(t.header) {
		panic(fmt.Sprintf("%d values for %d columns: %v", len(values), len(t.header), values))
	}
	row := make([]string, len(values))
	for i, v := range values {
		switch v := v.(type) {
		case nil:
		case string:
			row[i] = v
		case int:
			row[i] = strconv.Itoa(v)
		case float64:
			row[i] = strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			row[i] = strconv.FormatBool(v)
		case time.Time:
			if v.Equal(v.Truncate(24 * time.Hour)) {
				row[i] = v.Format(time.DateOnly)
			} else {
				row[i] = v.Format(time.DateTime)
			}
		default:
			panic(fmt.Sprintf("no way to write %T", v))
		}
	}
	t.rows = append(t.rows, row)
}

func (t *table) write(path string) {
	f, err := os.Create(path)
	must(err)
	w := csv.NewWriter(f)
	must(w.Write(t.header))
	must(w.WriteAll(t.rows))
	must(f.Close())
}

func save(dir, name string, body []byte) {
	must(os.WriteFile(filepath.Join(dir, name), body, 0o644))
}

func date(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }

func round2(v float64) float64 {
	r, err := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 2, 64), 64)
	must(err)
	return r
}
