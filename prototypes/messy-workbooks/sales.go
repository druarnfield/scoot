package main

import (
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

// orderExport is a system export that people have worked on since: rows
// filtered out of sight, dates and numbers of every kind in one column, error
// cells pasted from a lookup, two columns of one name, a column with none, an
// empty column, a sum under the table and a note beside it.
func orderExport(dir string) {
	const s = "Export"
	names := []string{"Order No", "Order Date", "Despatched", "Customer ", "", "Qty", "Unit\nPrice", "Amount", "Amount", "Paid", "EAN", ""}
	columns := []string{"order_no", "order_date", "despatched", "customer", "qty", "unit_price", "amount", "amount_gbp", "paid", "ean", "region"}

	write := func(file string, spoil bool) *table {
		b := newBook(s, "Pivot")
		b.row("Pivot", 1, 3, "Row Labels", "Sum of Amount")
		b.row(s, 1, 1, heads(b.bold(), names...)...)
		want := expect(columns...)
		day, stamp := b.num("dd/mm/yyyy"), b.num("dd/mm/yyyy hh:mm")
		padded, euro := b.num("0000000"), b.num(`[$€-2] #,##0.00`)
		// Each row: what is in the cells, then what a person reads there.
		type pair struct{ cell, read any }
		p := func(cell, read any) pair { return pair{cell, read} }
		as := func(v any) pair { return pair{v, v} }
		none := pair{}
		serial := func(y, m, d int) int { return int(date(y, m, d).Sub(date(1899, 12, 30)).Hours() / 24) }
		d := func(n int) pair { return p(styled{date(2026, 11, n), day}, date(2026, 11, n)) }
		at1 := func(n, h, m int) pair {
			t := date(2026, 11, n).Add(hm(h, m))
			return p(styled{t, stamp}, t)
		}
		rows := [][]pair{
			// The order number is text with its noughts, or a number shown with them.
			{as("0010441"), d(2), at1(3, 9, 15), as("Bramble Hardware"), as(12), as(4.5), as(54.0), as(54.0), p(true, "true"), p(9312350001234, "9312350001234"), as("South")},
			{p(styled{10442, padded}, "0010442"), d(2), at1(3, 9, 40), as("Quill & Sons"), as(3), as(18.99), as(56.97), as(56.97), p("Yes", "true"), p(9312350004518, "9312350004518"), as("North")},
			{p(styled{10443, padded}, "0010443"), p("03/11/2026", date(2026, 11, 3)), at1(4, 14, 5), p("Oakhaven Stores  ", "Oakhaven Stores"), p("20", 20), p("1.25", 1.25), p("25.00", 25), as(25.0), p("Y", "true"), p("9312350007777", "9312350007777"), p(errCell("#N/A"), nil)},
			{as("0010444"), p("2026-11-03", date(2026, 11, 3)), p("2026-11-05 08:30:00", date(2026, 11, 5).Add(hm(8, 30))), as("Quill & Sons"), p("1,200", 1200), as(0.85), p("1,020.00", 1020), as(1020.0), p(false, "false"), p(9312350004518, "9312350004518"), as("North")},
			// A date that lost its format, and an empty lookup shown as 00/01/1900.
			{as("0010445"), p(serial(2026, 11, 4), date(2026, 11, 4)), p(styled{0, stamp}, nil), as("Pemberley Garden Centre"), as(6), as(22.0), as(132.0), as(132.0), p("No", "false"), p(9312350009993, "9312350009993"), as("East")},
			{as("0010446"), d(4), none, as("Bramble Hardware"), as(-2), as(4.5), p("(9.00)", -9), as(-9.0), p("N", "false"), p(9312350001234, "9312350001234"), as("South")},
			{as("0010447"), d(5), at1(6, 11, 0), as("O'Dowd Électrique"), as(40), as(3.1), p("£124.00", 124), as(124.0), p(true, "true"), none, p(errCell("#N/A"), nil)},
			{as("0010448"), d(5), at1(6, 11, 20), p("\u00a0Tidewater Chandlery", "Tidewater Chandlery"), as(1), as(310.0), p("310.00-", -310), as(-310.0), p("Yes", "true"), p("NULL", nil), as("West")},
			{as("0010449"), p("5 Nov 2026", date(2026, 11, 5)), none, as("Quill & Sons"), p("-", nil), as(18.99), p(errCell("#VALUE!"), nil), p(errCell("#REF!"), nil), none, p(9312350004518, "9312350004518"), as("North")},
			{as("0010450"), d(6), at1(9, 7, 55), as("Fennimore Café"), as(15), as(12.0), p(styled{180.0, euro}, 180), as(155.7), p(true, "true"), p(9312350002224, "9312350002224"), as("East")},
		}
		if spoil {
			rows[6][4] = p("forty", nil)
			rows[3][1] = p("31/11/2026", nil)
		}
		for i, r := range rows {
			row := i + 2
			var read []any
			for j, c := range r {
				col := j + 1
				if col >= 5 {
					col++ // past the empty column
				}
				b.put(s, col, row, c.cell)
				read = append(read, c.read)
			}
			want.add(read...)
		}
		// Quill & Sons is filtered out of sight. The rows are still orders.
		must(b.AutoFilter(s, "A1:L11", []excelize.AutoFilterOptions{{Column: "D", Expression: `x != "Quill & Sons"`}}))
		for _, row := range []int{3, 5, 10} {
			must(b.SetRowVisible(s, row, false))
		}
		b.put(s, 9, 14, formula{"SUM(I2:I11)", errCell("#REF!")})
		b.put(s, 14, 4, "ask Priya about this one")
		b.put(s, 14, 5, "??")
		b.width(s, "B", "D", 20)
		b.width(s, "E", "E", 2)
		save(dir, file+".xlsx", b.bytes())
		return want
	}
	write("order-export-touched", false).write(filepath.Join(dir, "order-export-touched.expected.csv"))
	write("order-export-bad-cells", true)
	refusal(dir, "order-export-bad-cells",
		"Two cells do not fit once every date, number and null word is declared:",
		"Export!B5: 31/11/2026 is not a date.",
		"Export!F8: forty is not a number.")
}

// regionalSales is one report over four months. October gains a column and its
// header sits a row lower. November renames two columns, moves them about and
// renames the sheet. December has lost a column, so no table can come of it.
func regionalSales(dir string) {
	type sale struct {
		region, no, customer, product, channel string
		units                                  int
		net                                    float64
		day                                    int
	}
	base := []sale{
		{"North", "C0114", "Quill & Sons", "Twine, 500 m", "Counter", 40, 212, 3},
		{"North", "C0114", "Quill & Sons", "Hessian sack", "Online", 120, 354, 9},
		{"North", "C0190", "Larkfield Mills", "Twine, 500 m", "Counter", 15, 79.5, 14},
		{"South", "C0022", "Bramble Hardware", "Galvanised pail", "Phone", 24, 299.76, 4},
		{"South", "C0022", "Bramble Hardware", "Hessian sack", "Phone", 60, 177, 17},
		{"East", "C0301", "Pemberley Garden Centre", "Galvanised pail", "Online", 48, 599.52, 21},
		{"East", "C0318", "Fennimore Café", "Tea towel, linen", "Online", 200, 1190, 22},
		{"West", "C0407", "Tidewater Chandlery", "Rope, 12 mm", "Counter", 9, 418.5, 27},
	}
	columns := []string{"region", "customer_no", "customer", "product", "channel", "units", "net_sales", "invoice_date"}
	reports := []struct {
		month  int
		sheet  string
		head   int
		names  []string // as printed, left to right
		fields []string // the column each one is
	}{
		{9, "Sales", 4,
			[]string{"Region", "Cust No", "Customer", "Product", "Units", "Net Sales", "Invoice Date"},
			[]string{"region", "customer_no", "customer", "product", "units", "net_sales", "invoice_date"}},
		{10, "Sales", 5,
			[]string{"Region", "Cust No", "Customer", "Product", "Channel", "Units", "Net Sales", "Invoice Date"},
			columns},
		{11, "Sales Nov-26", 5,
			[]string{"Invoice Date", "Region", "Customer Number", "Customer", "Channel", "Product", "Net Sales (£)", "Units"},
			[]string{"invoice_date", "region", "customer_no", "customer", "channel", "product", "net_sales", "units"}},
		{12, "Sales Dec-26", 5,
			[]string{"Invoice Date", "Region", "Customer Number", "Customer", "Channel", "Product", "Net Sales (£)"},
			[]string{"invoice_date", "region", "customer_no", "customer", "channel", "product", "net_sales"}},
	}
	for _, r := range reports {
		b := newBook(r.sheet)
		s := r.sheet
		month := date(2026, r.month, 1).Format("January 2006")
		b.put(s, 1, 1, styled{"Regional sales", b.title()})
		b.put(s, 1, 2, "Month: "+month)
		if r.head == 5 {
			b.put(s, 1, 3, "Excludes staff sales from October 2026")
		}
		b.row(s, 1, r.head, heads(b.head(), r.names...)...)
		want := expect(columns...)
		day, money := b.num("d-mmm-yy"), b.num("#,##0.00")
		row, total := r.head+1, 0.0
		for i, sl := range base {
			units := sl.units + (r.month-9)*(i%3)
			net := round2(sl.net / float64(sl.units) * float64(units))
			when := date(2026, r.month, sl.day)
			channel := any(sl.channel)
			if r.month == 9 {
				channel = nil
			}
			values := map[string]any{"region": sl.region, "customer_no": sl.no, "customer": sl.customer,
				"product": sl.product, "channel": channel, "units": units,
				"net_sales": styled{net, money}, "invoice_date": styled{when, day}}
			for j, f := range r.fields {
				b.put(s, 1+j, row, values[f])
			}
			want.add(sl.region, sl.no, sl.customer, sl.product, channel, units, net, when)
			total = round2(total + net)
			row++
		}
		b.put(s, 1, row, styled{"Total", b.bold()})
		for j, f := range r.fields {
			if f == "net_sales" {
				b.put(s, 1+j, row, styled{formula{"SUM(" + at(1+j, r.head+1) + ":" + at(1+j, row-1) + ")", total}, money})
			}
		}
		b.width(s, "A", "H", 18)
		name := "regional-sales-2026-" + date(2026, r.month, 1).Format("01")
		save(dir, name+".xlsx", b.bytes())
		if r.month == 12 {
			refusal(dir, name, "The Units column of the other months is not in the header on Sales Dec-26, row 5.")
			continue
		}
		want.write(filepath.Join(dir, name+".expected.csv"))
	}
}
