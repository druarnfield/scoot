package main

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"

	"github.com/xuri/excelize/v2"
)

// ledger is one sheet at the design size: 400,000 rows of 30 columns, with
// titles above, a total below and a blank row at each month's end.
func ledger(dir string, rows int) {
	const s = "Ledger"
	f := excelize.NewFile()
	must(f.SetSheetName("Sheet1", s))
	sw, err := f.NewStreamWriter(s)
	must(err)
	dateFormat := "dd/mm/yyyy"
	day, err := f.NewStyle(&excelize.Style{CustomNumFmt: &dateFormat})
	must(err)

	names := []any{"Entry", "Posted", "Period", "Company", "Account", "Cost centre", "Supplier", "Document", "Line text", "Debit", "Credit", "Net"}
	columns := []string{"entry", "posted", "period", "company", "account", "cost_centre", "supplier", "document", "line_text", "debit", "credit", "net"}
	for i := 1; i <= 12; i++ {
		names = append(names, "Analysis "+itoa(i))
		columns = append(columns, "analysis_"+itoa(i))
	}
	for i := 1; i <= 6; i++ {
		names = append(names, "Quantity "+itoa(i))
		columns = append(columns, "quantity_"+itoa(i))
	}

	out, err := os.Create(filepath.Join(dir, "ledger-2026.expected.csv"))
	must(err)
	buffered := bufio.NewWriterSize(out, 1<<20)
	want := csv.NewWriter(buffered)
	must(want.Write(columns))

	must(sw.SetRow("A1", []any{"General ledger, all companies, 2026"}))
	must(sw.SetRow("A2", []any{"Run 11/11/2026 17:42"}))
	must(sw.SetRow("A4", names))
	rng := rand.New(rand.NewPCG(2026, 340))
	words := []string{"freight", "pallets", "agency", "rent", "fuel", "repairs", "twine", "refund", "carriage", "leases"}
	row, month, total := 5, 0, int64(0)
	cells, record := make([]any, len(columns)), make([]string, len(columns))
	for i := range rows {
		if m := i * 12 / rows; m != month {
			month = m
			row++ // a blank row
		}
		posted := date(2026, month+1, 1+rng.IntN(28))
		cents := rng.Int64N(5_000_000)
		debit, credit := cents, int64(0)
		if rng.IntN(2) == 0 {
			debit, credit = 0, cents
		}
		total += debit - credit
		text := func(col int, v string) { cells[col], record[col] = v, v }
		money := func(col int, c int64) {
			v := float64(c) / 100
			cells[col], record[col] = v, strconv.FormatFloat(v, 'f', -1, 64)
		}
		text(0, fmt.Sprintf("GL%09d", i+1))
		cells[1], record[1] = excelize.Cell{StyleID: day, Value: posted}, posted.Format("2006-01-02")
		cells[2], record[2] = month+1, itoa(month+1)
		text(3, "MF"+itoa(10+rng.IntN(6)))
		text(4, itoa(4000+rng.IntN(3000)))
		text(5, fmt.Sprintf("CC-%03d", rng.IntN(400)))
		text(6, fmt.Sprintf("S%05d", rng.IntN(20000)))
		text(7, fmt.Sprintf("INV-%08X", rng.Uint32()))
		text(8, words[rng.IntN(10)]+" "+words[rng.IntN(10)]+" "+fmt.Sprintf("%016X", rng.Uint64()))
		money(9, debit)
		money(10, credit)
		money(11, debit-credit)
		cells[11] = excelize.Cell{Formula: "J" + itoa(row) + "-K" + itoa(row), Value: float64(debit-credit) / 100}
		for c := 12; c < 24; c++ {
			if rng.IntN(3) == 0 {
				cells[c], record[c] = nil, ""
				continue
			}
			text(c, fmt.Sprintf("%c-%08X", 'A'+rune(c-12), rng.Uint32()))
		}
		for c := 24; c < 30; c++ {
			money(c, rng.Int64N(1_000_000))
		}
		must(sw.SetRow("A"+itoa(row), cells))
		must(want.Write(record))
		row++
	}
	must(sw.SetRow("A"+itoa(row+1), []any{"Total", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, float64(total) / 100}))
	must(sw.Flush())
	want.Flush()
	must(want.Error())
	must(buffered.Flush())
	must(out.Close())
	path := filepath.Join(dir, "ledger-2026.xlsx")
	must(f.SaveAs(path))
	must(f.Close())
	info, err := os.Stat(path)
	must(err)
	fmt.Printf("%s: %d rows, %d MB\n", path, rows, info.Size()/1_000_000)
}
