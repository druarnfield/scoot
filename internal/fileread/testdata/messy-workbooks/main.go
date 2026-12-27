// Command messy-workbooks writes workbooks laid out for people to read, and
// beside each the table a person would expect scoot to load from it.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	out := flag.String("out", "workbooks", "the folder to write to")
	large := flag.Bool("large", false, "write only the workbook at the design size")
	rows := flag.Int("rows", 400_000, "with -large, its rows")
	flag.Parse()
	must(os.MkdirAll(*out, 0o755))
	if *large {
		ledger(*out, *rows)
		return
	}
	for _, write := range []func(string){
		financePack, depotRoster, departmentBudgets, orderExport, regionalSales,
		operationsDashboard, priceList, payroll, stockCount, rebates, supplierInvoices,
	} {
		write(*out)
	}
	files, err := os.ReadDir(*out)
	must(err)
	fmt.Println(len(files), "files in", *out)
}
