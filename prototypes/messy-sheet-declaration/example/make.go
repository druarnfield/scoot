//go:build ignore

// Writes example/branch-sales-2026-10.xlsx, for example/branch-sales.yaml.
package main

import "github.com/xuri/excelize/v2"

func main() {
	f := excelize.NewFile()
	s := "Sales Oct-26"
	f.SetSheetName("Sheet1", s)
	for a, row := range map[string][]any{
		"B1":  {"Branch sales, October 2026"},
		"B2":  {"Region:", "North"},
		"B4":  {"Rep", "Order No", "Order Date", "October 2026", nil, "Paid", "Refund", "Refund"},
		"E5":  {"Units", "Net (£)"},
		"C6":  {"Shop Leeds"},
		"B7":  {"A. Reed", 10441, 46297, 12, 54.125, "Yes", 0, 0, "Counter"},
		"B8":  {nil, 10442, "03/10/2026", "1,200", "(9.00)", "N", "-", "-", "Online"},
		"C9":  {"Total Leeds", nil, 1212, 45.125},
		"C11": {"Shop Hull"},
		"B12": {"B. Shaw", 10443, 46300, 7, 31.5, true, 4.5, 0.9, "#N/A"},
		"C13": {"Total Hull", nil, 7, 31.5},
		"B15": {"All shops", nil, nil, 1219, 76.625},
		"B17": {"Unaudited. Queries to finance."},
	} {
		f.SetSheetRow(s, a, &row)
	}
	f.MergeCell(s, "E4", "F4")
	noughts, day := "0000000", "dd/mm/yyyy"
	a, _ := f.NewStyle(&excelize.Style{CustomNumFmt: &noughts})
	b, _ := f.NewStyle(&excelize.Style{CustomNumFmt: &day})
	for _, r := range []string{"7", "8", "12"} {
		f.SetCellStyle(s, "C"+r, "C"+r, a)
		f.SetCellStyle(s, "D"+r, "D"+r, b)
	}
	if err := f.SaveAs("example/branch-sales-2026-10.xlsx", excelize.Options{Password: "Harbour-Lane-26"}); err != nil {
		panic(err)
	}
}
