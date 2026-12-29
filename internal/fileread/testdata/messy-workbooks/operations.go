package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

func hm(h, m int) time.Duration {
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
}

// refusal says why no table can be read, in place of the table.
func refusal(dir, name string, lines ...string) {
	must(os.WriteFile(filepath.Join(dir, name+".expected-failure.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

// operationsDashboard is one sheet holding several tables: two side by side of
// different heights, one below them, and three blocks of one layout, a region
// each. An Excel table and a named range on the same sheet are left out, since
// a person who had them would not need to say where a table is.
func operationsDashboard(dir string) {
	const s = "Week 45"
	b := newBook(s)
	h := b.head()
	b.put(s, 2, 1, styled{"Operations, week 45 (2 to 8 November 2026)", b.title()})
	stem := filepath.Join(dir, "operations-dashboard-week-45")

	b.put(s, 2, 3, styled{"Depot performance", b.bold()})
	b.row(s, 2, 4, heads(h, "Depot", "Orders", "Picked on time", "Late")...)
	pct := b.num("0.0%")
	depots := expect("depot", "orders", "picked_on_time", "late")
	for i, d := range []struct {
		name         string
		orders, late int
		ontime       float64
	}{{"Kelso Street", 1412, 31, 0.978}, {"Tarn Road", 906, 44, 0.9514}, {"Pier Nine", 377, 0, 1}} {
		b.row(s, 2, 5+i, d.name, d.orders, styled{d.ontime, pct}, d.late)
		depots.add(d.name, d.orders, d.ontime, d.late)
	}
	b.row(s, 2, 8, styled{"All depots", b.bold()}, formula{"SUM(C5:C7)", 2695}, nil, formula{"SUM(E5:E7)", 75})
	depots.write(stem + ".depots.expected.csv")

	b.put(s, 7, 3, styled{"Open incidents", b.bold()})
	b.row(s, 7, 4, heads(h, "Ref", "Raised", "Depot", "What happened")...)
	incidents := expect("ref", "raised", "depot", "what_happened")
	day := b.num("d mmm")
	for i, r := range []struct {
		ref         string
		raised      time.Time
		depot, what string
	}{
		{"INC-0871", date(2026, 10, 29), "Tarn Road", "Dock leveller stuck half way"},
		{"INC-0874", date(2026, 11, 2), "Kelso Street", "Scanner battery swelling"},
		{"INC-0875", date(2026, 11, 3), "Tarn Road", "Pallet dropped, no injury"},
		{"INC-0879", date(2026, 11, 4), "Pier Nine", "Gate left open overnight"},
		{"INC-0880", date(2026, 11, 6), "Kelso Street", "Water under racking in aisle 4"},
		{"INC-0882", date(2026, 11, 7), "Kelso Street", "Water under racking in aisle 4 again"},
	} {
		b.row(s, 7, 5+i, r.ref, styled{r.raised, day}, r.depot, r.what)
		incidents.add(r.ref, r.raised, r.depot, r.what)
	}
	incidents.write(stem + ".incidents.expected.csv")

	b.put(s, 2, 13, styled{"Carrier spend by region", b.bold()})
	carriers := expect("region", "carrier", "parcels", "cost")
	row := 15
	for _, block := range []struct {
		region string
		rows   []struct {
			carrier string
			parcels int
			cost    float64
		}
	}{
		{"North", []struct {
			carrier string
			parcels int
			cost    float64
		}{{"Swiftway", 410, 2050.5}, {"Ferrant Freight", 32, 1180}}},
		{"South", []struct {
			carrier string
			parcels int
			cost    float64
		}{{"Swiftway", 268, 1340}, {"Ferrant Freight", 11, 402.75}, {"Own van", 90, 0}}},
		{"East", []struct {
			carrier string
			parcels int
			cost    float64
		}{{"Own van", 145, 0}}},
	} {
		b.put(s, 2, row, styled{block.region, b.bold()})
		b.row(s, 2, row+1, heads(h, "Carrier", "Parcels", "Cost")...)
		row += 2
		for _, r := range block.rows {
			b.row(s, 2, row, r.carrier, r.parcels, r.cost)
			carriers.add(block.region, r.carrier, r.parcels, r.cost)
			row++
		}
		row++
	}
	carriers.write(stem + ".carriers.expected.csv")
	b.width(s, "B", "J", 17)
	save(dir, "operations-dashboard-week-45.xlsx", b.bytes())
}

// priceList was first made on a Mac, so its dates count from 1904. It holds an
// Excel table with a totals row, a named range, and a hidden sheet of old
// prices that looks just like the live one.
func priceList(dir string) {
	b := newBook("Price list", "Rates", "Price list (old)")
	yes := true
	must(b.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: &yes}))
	day, money := b.num("dd/mm/yyyy"), b.num("#,##0.00")
	items := []struct {
		sku, name string
		price     float64
		from      time.Time
	}{
		{"TW-500", "Twine, 500 m", 5.3, date(2026, 7, 1)}, {"HS-001", "Hessian sack", 2.95, date(2026, 7, 1)},
		{"GP-010", "Galvanised pail", 12.49, date(2026, 9, 14)}, {"RP-012", "Rope, 12 mm", 46.5, date(2025, 2, 28)},
		{"TT-LIN", "Tea towel, linen", 5.95, date(2024, 2, 29)},
	}
	want := expect("sku", "description", "price", "effective_from")
	for _, s := range []string{"Price list", "Price list (old)"} {
		b.put(s, 1, 1, styled{"Trade price list", b.title()})
		b.row(s, 1, 3, "SKU", "Description", "Price", "Effective from")
		for i, it := range items {
			price := it.price
			if s != "Price list" {
				price = round2(price * 0.9)
			} else {
				want.add(it.sku, it.name, it.price, it.from)
			}
			b.row(s, 1, 4+i, it.sku, it.name, styled{price, money}, styled{it.from, day})
		}
		b.width(s, "A", "D", 18)
	}
	b.row("Price list", 1, 9, "Items", nil, formula{"SUBTOTAL(103,PriceList[Price])", 5})
	must(b.AddTable("Price list", &excelize.Table{Range: "A3:D9", Name: "PriceList", StyleName: "TableStyleMedium2"}))
	// excelize has no way to say that a table's last row is its totals row.
	b.replace["xl/tables/table1.xml"] = [][2]string{
		{`displayName="PriceList" ref="A3:D9"`, `displayName="PriceList" ref="A3:D9" totalsRowCount="1"`},
		{`<autoFilter ref="A3:D9"`, `<autoFilter ref="A3:D8"`},
		{`name="SKU"`, `name="SKU" totalsRowLabel="Items"`},
		{`name="Price"`, `name="Price" totalsRowFunction="count"`},
	}
	must(b.SetSheetVisible("Price list (old)", false))

	b.put("Rates", 2, 2, "Freight rates, used by the quote sheet")
	b.row("Rates", 2, 4, "Zone", "Up to kg", "Rate")
	rates := expect("zone", "up_to_kg", "rate")
	for i, r := range []struct {
		zone string
		kg   int
		rate float64
	}{{"A", 5, 6.2}, {"A", 25, 11.4}, {"B", 5, 8.9}, {"B", 25, 17.25}} {
		b.row("Rates", 2, 5+i, r.zone, r.kg, r.rate)
		rates.add(r.zone, r.kg, r.rate)
	}
	b.put("Rates", 2, 9, "Zone C by quotation")
	must(b.SetDefinedName(&excelize.DefinedName{Name: "FreightRates", RefersTo: "Rates!$B$4:$D$8"}))
	save(dir, "price-list-1904.xlsx", b.bytes())
	want.write(filepath.Join(dir, "price-list-1904.price-list.expected.csv"))
	rates.write(filepath.Join(dir, "price-list-1904.freight-rates.expected.csv"))
}

// stockCount is a count sheet printed an aisle at a time: a heading over each
// aisle, the header again on each page, subtotals and a grand total. Beside it
// are the files a folder holds that are not, or not yet, a workbook.
func stockCount(dir string) {
	const s = "Count"
	b := newBook(s)
	b.put(s, 2, 1, styled{"Stock count, Kelso Street, 31 October 2026", b.title()})
	want := expect("aisle", "bin", "item", "counted", "system", "difference")
	aisles := []struct {
		name string
		rows []struct {
			bin, item       string
			counted, system any
		}
	}{
		{"Aisle 01 - Ambient", []struct {
			bin, item       string
			counted, system any
		}{{"01-A-1", "Twine, 500 m", 118, 120}, {"01-A-2", "Hessian sack", 940, 940}, {"01-B-1", "Tea towel, linen", 0, 6}}},
		{"Aisle 02 - Hardware", []struct {
			bin, item       string
			counted, system any
		}{{"02-A-1", "Galvanised pail", 77, 75}, {"02-A-2", "Total Clean degreaser", 31, 31}, {"02-C-4", "Rope, 12 mm", nil, 14}}},
		{"Aisle 03 - Returns", []struct {
			bin, item       string
			counted, system any
		}{{"03-A-1", "Hessian sack", 12, 0}}},
	}
	row, all, allSystem := 3, 0, 0
	for _, a := range aisles {
		b.put(s, 2, row, styled{a.name, b.bold()})
		b.merge(s, at(2, row), at(6, row))
		b.row(s, 2, row+1, heads(b.head(), "Bin", "Item", "Counted", "System", "Difference")...)
		row += 2
		first, sum, sumSystem := row, 0, 0
		for _, r := range a.rows {
			var diff, wantDiff any = formula{"D" + itoa(row) + "-E" + itoa(row), 0}, nil
			if n, ok := r.counted.(int); ok {
				wantDiff = n - r.system.(int)
				diff = formula{"D" + itoa(row) + "-E" + itoa(row), wantDiff}
				sum += n
			} else {
				diff = nil // not counted yet
			}
			sumSystem += r.system.(int)
			b.row(s, 2, row, r.bin, r.item, r.counted, r.system, diff)
			want.add(a.name, r.bin, r.item, r.counted, r.system, wantDiff)
			row++
		}
		b.row(s, 3, row, styled{"Total", b.bold()},
			formula{"SUM(D" + itoa(first) + ":D" + itoa(row-1) + ")", sum},
			formula{"SUM(E" + itoa(first) + ":E" + itoa(row-1) + ")", sumSystem})
		all, allSystem = all+sum, allSystem+sumSystem
		row += 2
	}
	b.row(s, 2, row, styled{"Grand total", b.bold()}, nil, all, allSystem)
	b.put(s, 2, row+2, "Counted by: ____________________   Checked by: ____________________")
	b.width(s, "C", "C", 24)
	whole := b.bytes()
	save(dir, "stock-count-2026-10.xlsx", whole)
	want.write(filepath.Join(dir, "stock-count-2026-10.expected.csv"))

	save(dir, "stock-count-truncated.xlsx", whole[:len(whole)*6/10])
	refusal(dir, "stock-count-truncated", "The file is not whole: its first 60% only, as if it were still being copied.")
	save(dir, "stock-count-empty.xlsx", nil)
	refusal(dir, "stock-count-empty", "The file is empty: created, nothing written yet.")
	// Excel leaves this beside a workbook while someone has it open, and
	// *.xlsx matches it: 165 bytes, the user's name first.
	owner := bytes.Repeat([]byte{0x20}, 165)
	owner[0] = 12
	copy(owner[1:], "A. Trevanion")
	save(dir, "~$stock-count-2026-10.xlsx", owner)
	refusal(dir, "~$stock-count-2026-10", "Not a workbook: the lock file Excel keeps while stock-count-2026-10.xlsx is open.")
	save(dir, "stock-count-really-html.xlsx", []byte("<html><body><table>\n<tr><th>Bin</th><th>Item</th><th>Counted</th></tr>\n<tr><td>01-A-1</td><td>Twine, 500 m</td><td>118</td></tr>\n</table></body></html>\n"))
	refusal(dir, "stock-count-really-html", "Not a workbook: a web page saved by a report tool under the name of one.")
}

// rebates was written by a program that never calculated it, so its formulas
// have no saved value and scoot, which never calculates, has nothing to read.
func rebates(dir string) {
	const s = "Rebates"
	b := newBook(s)
	b.row(s, 1, 1, "Customer", "Sales", "Rate", "Rebate")
	for i, r := range []struct {
		name  string
		sales float64
		rate  float64
	}{{"Quill & Sons", 18400, 0.02}, {"Bramble Hardware", 9120.5, 0.015}} {
		n := itoa(i + 2)
		b.row(s, 1, i+2, r.name, r.sales, r.rate, formula{"B" + n + "*C" + n, nil})
	}
	save(dir, "rebates-never-calculated.xlsx", b.bytes())
	refusal(dir, "rebates-never-calculated", "Rebates!D2: a formula with no saved value. Open the file in Excel and save it.")
}
