package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/xuri/excelize/v2"
)

const months = "../messy-workbooks/workbooks/"

// extra writes three more months of the regional report, each with one thing changed.
func extra() {
	for name, change := range map[string]func(f *excelize.File){
		"no-customer-number": func(f *excelize.File) { f.SetCellValue("Sales", "B9", nil) },
		"grand-total":        func(f *excelize.File) { f.SetCellValue("Sales", "A14", "Grand total") },
		"new-column": func(f *excelize.File) {
			f.SetCellValue("Sales", "I5", "Discount")
			for r := 6; r < 14; r++ {
				f.SetCellValue("Sales", fmt.Sprintf("I%d", r), 0.05)
			}
		},
	} {
		f, err := excelize.OpenFile(months + "regional-sales-2026-10.xlsx")
		if err != nil {
			panic(err)
		}
		change(f)
		if err := f.SaveAs("extra/sales-" + name + ".xlsx"); err != nil {
			panic(err)
		}
	}
}

func gallery() {
	os.Setenv("PAYROLL_PASSWORD", "Harbour-Lane-26")
	var b bytes.Buffer
	b.WriteString("# PROTOTYPE: each messy workbook, its declaration and its preview (#347)\n\nWritten by `go run . gallery`. The settings and what they mean are in the README.\n\n| Declaration | Lines under `excel:` | Columns listed |\n|---|---|---|\n")
	type entry struct{ name, title string }
	list := []entry{
		{"finance-pack", "Finance pack: titles above, a header three rows deep, section headings, totals, footnotes"},
		{"finance-pack-strict", "Finance pack again, with every dropped row declared"},
		{"depot-roster", "Depot roster: merged cells to fill down, two header rows, the header repeated"},
		{"department-budgets", "Department budgets: a sheet each, numbers as text, cells above the table"},
		{"order-export", "Order export: mixed types, errors, two columns of one name, columns with none. One file loads and one fails"},
		{"regional-sales", "Regional sales: three months that drift, and a fourth that has lost a column"},
		{"regional-sales-strict", "Regional sales again, with every dropped row declared"},
		{"stock-count", "Stock count: aisle headings, headers repeated, and the files that are not workbooks"},
		{"stock-count-strict", "Stock count again, with every dropped row declared"},
		{"depots", "Dashboard, first table of three on one sheet"},
		{"incidents", "Dashboard, second table"},
		{"carriers", "Dashboard, third table: a block for each region"},
		{"price-list", "Price list: a table Excel knows by name"},
		{"freight-rates", "Freight rates: a named range"},
		{"payroll", "Payroll: locked with a password"},
		{"rebates", "Rebates: formulas never calculated"},
	}
	for _, e := range list {
		p, err := load("pipelines/" + e.name + ".yaml")
		if err != nil {
			panic(err)
		}
		_, x, _ := strings.Cut(p.Text, "excel:\n")
		x, _, _ = strings.Cut(x, "columns:")
		fmt.Fprintf(&b, "| [%s](#%s) | %d | %d |\n", e.name, e.name, strings.Count(x, "\n"), len(p.Columns))
	}
	block := func(name string, table bool, only ...string) {
		var o bytes.Buffer
		preview(&o, "pipelines/"+name+".yaml", table, only...)
		fmt.Fprintf(&b, "```\n%s```\n\n", o.String())
	}
	b.WriteString("\n")
	for _, e := range list {
		p, _ := load("pipelines/" + e.name + ".yaml")
		fmt.Fprintf(&b, "## %s\n\n%s.\n\n```yaml\n%s```\n\n", e.name, e.title, p.Text)
		block(e.name, false)
	}
	b.WriteString("## The other preview: the table alone\n\n`go run . preview finance-pack -table`\n\n")
	block("finance-pack", true)
	b.WriteString("## What the two rules for rows do when a file changes\n\n")
	for _, c := range [][2]string{
		{"no-customer-number", "A real sale arrives with no customer number"},
		{"grand-total", "The total row is now called Grand total"},
		{"new-column", "A new column, Discount, appears"},
	} {
		for _, n := range []string{"regional-sales", "regional-sales-strict"} {
			if c[0] == "new-column" && n == "regional-sales-strict" {
				continue
			}
			fmt.Fprintf(&b, "### %s: `%s`\n\n", c[1], n)
			block(n, false, "extra/sales-"+c[0]+".xlsx")
		}
	}
	os.WriteFile("GALLERY.md", b.Bytes(), 0o644)
}
