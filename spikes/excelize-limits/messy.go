package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

// The report sheet, laid out for a human reader. Cell XML is written by
// hand so it holds what Excel saves (error cells, saved formula values).
const reportSheet = `
<row r="1"><c r="A1" t="s"><v>%[1]d</v></c></row>
<row r="2"><c r="A2" t="s"><v>%[2]d</v></c></row>
<row r="4"><c r="B4" t="s"><v>%[3]d</v></c><c r="D4" t="s"><v>%[4]d</v></c></row>
<row r="5"><c r="B5" t="s"><v>%[5]d</v></c><c r="C5" t="s"><v>%[6]d</v></c><c r="D5" t="s"><v>%[7]d</v></c><c r="E5" t="s"><v>%[8]d</v></c><c r="F5" t="s"><v>%[9]d</v></c><c r="G5" t="s"><v>%[10]d</v></c></row>
<row r="6"><c r="B6" t="s"><v>%[11]d</v></c><c r="C6" s="1"><v>45657</v></c><c r="D6" s="3"><v>1234.5</v></c><c r="E6" s="6"><v>0.125</v></c><c r="F6"><f>D6*2</f><v>2469</v></c><c r="G6" t="b"><v>1</v></c></row>
<row r="7" hidden="1"><c r="C7" s="5"><v>45658.75</v></c><c r="D7" t="e"><v>#DIV/0!</v></c><c r="E7" t="e"><f>NA()</f><v>#N/A</v></c><c r="F7"><f>D7+1</f></c><c r="G7" t="str"><f>"x"&amp;"y"</f><v>xy</v></c></row>
<row r="8"><c r="B8" t="s"><v>%[12]d</v></c><c r="C8" s="2"><v>45659.5</v></c><c r="D8" s="4" t="s"><v>%[13]d</v></c><c r="E8" t="s"><v>%[14]d</v></c><c r="F8" t="e"><f>#REF!+1</f><v>#REF!</v></c><c r="G8" t="inlineStr"><is><t>inline</t></is></c></row>
<row r="9"><c r="C9" s="1"><v>1</v></c><c r="D9"><v>1E+20</v></c><c r="E9"><v>0.1</v></c><c r="F9"><v>12345678901234567890</v></c><c r="G9" t="s"><v>%[15]d</v></c></row>
<row r="10"><c r="B10" t="s"><v>%[16]d</v></c><c r="D10"><f>SUM(D6:D9)</f><v>1E+20</v></c></row>
<row r="12"><c r="B12" t="s"><v>%[17]d</v></c></row>`

func messyBook(date1904 bool) rawBook {
	strs := []string{
		"Monthly report", "Prepared for a human reader", "Region", "Figures",
		"Region", "Date", "Amount", "Rate", "Double", "Flag",
		"North", "South", "00123", "12/03/2026", "  padded  ",
		"Total", "Footer: figures are provisional",
	}
	return rawBook{
		date1904: date1904,
		definedNames: `<definedName name="DataRange">Report!$B$5:$G$10</definedName>` +
			`<definedName name="LocalName" localSheetId="0">Report!$C$6</definedName>` +
			`<definedName name="Broken">#REF!</definedName>` +
			`<definedName name="_xlnm._FilterDatabase" localSheetId="0" hidden="1">Report!$B$5:$G$10</definedName>`,
		sheets: []rawSheet{
			{
				name: "Report",
				cols: `<cols><col min="5" max="5" width="9" hidden="1" customWidth="1"/></cols>`,
				body: func(w io.Writer, sst *sstBuilder) error {
					ids := make([]interface{}, len(strs))
					for i, s := range strs {
						ids[i] = sst.id(s)
					}
					_, err := fmt.Fprintf(w, reportSheet, ids...)
					return err
				},
				extra: `<mergeCells count="3"><mergeCell ref="A1:G1"/><mergeCell ref="B4:C4"/><mergeCell ref="B6:B7"/></mergeCells>`,
			},
			{name: "Hidden", state: "hidden", body: func(w io.Writer, s *sstBuilder) error {
				_, err := fmt.Fprintf(w, `<row r="1"><c r="A1" t="s"><v>%d</v></c></row>`, s.id("in a hidden sheet"))
				return err
			}},
			{name: "VeryHidden", state: "veryHidden", body: func(w io.Writer, s *sstBuilder) error { return nil }},
		},
	}
}

func messy(args []string) error {
	fs := flag.NewFlagSet("messy", flag.ExitOnError)
	dir := fs.String("dir", "out", "output dir")
	big := fs.String("big", "", "a big workbook to truncate and corrupt")
	fs.Parse(args)
	os.MkdirAll(*dir, 0o755)
	p := func(n string) string { return filepath.Join(*dir, n) }

	if err := writeRawBook(p("messy.xlsx"), messyBook(false)); err != nil {
		return err
	}
	if err := writeRawBook(p("messy1904.xlsx"), messyBook(true)); err != nil {
		return err
	}
	fmt.Println("== messy.xlsx (1900 date system)")
	inspect(p("messy.xlsx"), excelize.Options{})
	fmt.Println("\n== messy1904.xlsx (1904 date system), formatted vs raw")
	inspect(p("messy1904.xlsx"), excelize.Options{})

	fmt.Println("\n== tables.xlsx, an Excel table made by excelize")
	if err := tables(p("tables.xlsx")); err != nil {
		return err
	}

	fmt.Println("\n== password")
	if err := password(p("secret.xlsx")); err != nil {
		return err
	}

	fmt.Println("\n== broken files")
	broken(*dir, p("messy.xlsx"), *big)
	return nil
}

func inspect(path string, opts excelize.Options) {
	f, err := excelize.OpenFile(path, opts)
	if err != nil {
		fmt.Println("open:", err)
		return
	}
	defer f.Close()
	props, _ := f.GetWorkbookProps()
	d1904 := props.Date1904 != nil && *props.Date1904
	fmt.Printf("Date1904 pointer nil=%v value=%v sheets=%q\n", props.Date1904 == nil, d1904, f.GetSheetList())
	for _, s := range f.GetSheetList() {
		v, _ := f.GetSheetVisible(s)
		fmt.Printf("  sheet %q visible=%v\n", s, v)
	}
	for _, raw := range []bool{false, true} {
		rows, _ := f.Rows("Report")
		fmt.Printf("Rows iterator, RawCellValue=%v:\n", raw)
		i := 0
		for rows.Next() {
			i++
			cols, err := rows.Columns(excelize.Options{RawCellValue: raw})
			fmt.Printf("  next#%d opts=%+v cols=%q err=%v\n", i, rows.GetRowOpts(), cols, err)
		}
		rows.Close()
	}
	fmt.Println("Cell by cell (loads the sheet whole):")
	for _, c := range []string{"C6", "C7", "C8", "C9", "D6", "D7", "E6", "E7", "F6", "F7", "F8", "G6", "G7", "G8", "D8", "F9", "D9", "B7", "Z99"} {
		v, _ := f.GetCellValue("Report", c)
		rv, _ := f.GetCellValue("Report", c, excelize.Options{RawCellValue: true})
		t, _ := f.GetCellType("Report", c)
		fo, _ := f.GetCellFormula("Report", c)
		st, _ := f.GetCellStyle("Report", c)
		numFmt := -1
		if xf, err := f.GetStyle(st); err == nil && xf != nil {
			numFmt = xf.NumFmt
			if xf.CustomNumFmt != nil {
				numFmt = -2
			}
		}
		fmt.Printf("  %-4s value=%q raw=%q type=%d formula=%q style=%d numFmt=%d\n", c, v, rv, t, fo, st, numFmt)
	}
	if t, err := excelize.ExcelDateToTime(45657, d1904); err == nil {
		fmt.Printf("ExcelDateToTime(45657, date1904=%v) = %s\n", d1904, t)
	}
	m, err := f.GetMergeCells("Report")
	fmt.Printf("GetMergeCells err=%v:", err)
	for _, mc := range m {
		fmt.Printf(" %s:%s=%q", mc.GetStartAxis(), mc.GetEndAxis(), mc.GetCellValue())
	}
	fmt.Println()
	for _, dn := range f.GetDefinedName() {
		fmt.Printf("  defined name %+v\n", dn)
	}
	for _, r := range []int{6, 7, 8} {
		v, _ := f.GetRowVisible("Report", r)
		fmt.Printf("  row %d visible=%v;", r, v)
	}
	for _, c := range []string{"D", "E"} {
		v, _ := f.GetColVisible("Report", c)
		fmt.Printf(" col %s visible=%v;", c, v)
	}
	fmt.Println()
	if _, err := f.Rows("VeryHidden"); err != nil {
		fmt.Println("  Rows(VeryHidden):", err)
	} else {
		fmt.Println("  Rows(VeryHidden) opened")
	}
	if _, err := f.Rows("NoSuch"); err != nil {
		fmt.Printf("  Rows(NoSuch): %v (ErrSheetNotExist=%v)\n", err, errors.As(err, new(excelize.ErrSheetNotExist)))
	}
}

func tables(path string) error {
	f := excelize.NewFile()
	f.SetSheetRow("Sheet1", "C3", &[]interface{}{"Name", "Qty"})
	f.SetSheetRow("Sheet1", "C4", &[]interface{}{"a", 1})
	f.SetSheetRow("Sheet1", "C5", &[]interface{}{"b", 2})
	if err := f.AddTable("Sheet1", &excelize.Table{Range: "C3:D5", Name: "Orders"}); err != nil {
		return err
	}
	if err := f.SaveAs(path); err != nil {
		return err
	}
	f.Close()
	g, err := excelize.OpenFile(path)
	if err != nil {
		return err
	}
	defer g.Close()
	ts, err := g.GetTables("Sheet1")
	fmt.Printf("GetTables(Sheet1) err=%v:", err)
	for _, t := range ts {
		fmt.Printf(" name=%s range=%s header=%v;", t.Name, t.Range, t.ShowHeaderRow)
	}
	fmt.Println()
	for _, dn := range g.GetDefinedName() {
		fmt.Printf("  defined name %+v\n", dn)
	}
	return nil
}

func password(path string) error {
	f := excelize.NewFile()
	f.SetCellValue("Sheet1", "A1", "secret")
	if err := f.SaveAs(path, excelize.Options{Password: "pw"}); err != nil {
		return err
	}
	f.Close()
	try := func(label string, o excelize.Options) {
		g, err := excelize.OpenFile(path, o)
		if err != nil {
			fmt.Printf("  %s: open error %v (ErrWorkbookPassword=%v ErrWorkbookFileFormat=%v)\n", label, err,
				errors.Is(err, excelize.ErrWorkbookPassword), errors.Is(err, excelize.ErrWorkbookFileFormat))
			return
		}
		v, _ := g.GetCellValue("Sheet1", "A1")
		fmt.Printf("  %s: opened, A1=%q\n", label, v)
		g.Close()
	}
	try("no password", excelize.Options{})
	try("wrong password", excelize.Options{Password: "nope"})
	try("right password", excelize.Options{Password: "pw"})
	return nil
}

func copyPrefix(src, dst string, frac float64) {
	b, _ := os.ReadFile(src)
	os.WriteFile(dst, b[:int(float64(len(b))*frac)], 0o644)
}

func broken(dir, small, big string) {
	try := func(label, path string) {
		f, err := excelize.OpenFile(path)
		if err != nil {
			fmt.Printf("  %s: open error: %v\n", label, err)
			return
		}
		defer f.Close()
		sheet := f.GetSheetList()[0]
		rows, err := f.Rows(sheet)
		if err != nil {
			fmt.Printf("  %s: Rows error: %v\n", label, err)
			return
		}
		n := 0
		var colErr error
		for rows.Next() {
			if _, err := rows.Columns(); err != nil {
				colErr = err
				break
			}
			n++
		}
		fmt.Printf("  %s: opened; iterated %d rows; Columns err=%v; rows.Error=%v; Close=%v\n", label, n, colErr, rows.Error(), rows.Close())
	}
	for _, frac := range []float64{0, 0.5, 0.99} {
		dst := filepath.Join(dir, fmt.Sprintf("trunc-%02.0f.xlsx", frac*100))
		copyPrefix(small, dst, frac)
		try(fmt.Sprintf("small file cut to %.0f%%", frac*100), dst)
	}
	// A zip whose central directory is whole but whose sheet XML stops
	// mid-row: what a writer that produced bad XML would leave.
	cut := filepath.Join(dir, "cut-xml.xlsx")
	writeRawBook(cut, rawBook{sheets: []rawSheet{{name: "S", body: func(w io.Writer, s *sstBuilder) error {
		for r := 1; r <= 1000; r++ {
			fmt.Fprintf(w, `<row r="%d"><c r="A%d"><v>%d</v></c></row>`, r, r, r)
		}
		_, err := io.WriteString(w, `<row r="1001"><c r="A1001"><v>10`)
		return err
	}, extra: "<!--"}}})
	try("sheet XML cut mid-row, zip whole", cut)
	if big == "" {
		return
	}
	for _, frac := range []float64{0.5, 0.999} {
		dst := filepath.Join(dir, fmt.Sprintf("big-trunc-%.1f.xlsx", frac*100))
		copyPrefix(big, dst, frac)
		try(fmt.Sprintf("big file cut to %.1f%%", frac*100), dst)
		os.Remove(dst)
	}
	// Flip bytes inside the compressed sheet, central directory intact.
	dst := filepath.Join(dir, "big-corrupt.xlsx")
	b, _ := os.ReadFile(big)
	zr, _ := zip.NewReader(bytesReaderAt(b), int64(len(b)))
	for _, zf := range zr.File {
		if zf.Name == "xl/worksheets/sheet1.xml" {
			off, _ := zf.DataOffset()
			mid := off + int64(zf.CompressedSize64)/2
			for i := int64(0); i < 64; i++ {
				b[mid+i] ^= 0xFF
			}
		}
	}
	os.WriteFile(dst, b, 0o644)
	try("big file, bytes flipped mid-sheet", dst)
	os.Remove(dst)
}

func bytesReaderAt(b []byte) io.ReaderAt { return bytes.NewReader(b) }
