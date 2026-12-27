package main

import "path/filepath"

// supplierInvoices are a month's invoices typed up from the suppliers' own
// paperwork, two months of them. The suppliers on the Continent write a
// decimal comma and a full stop between thousands, and whoever typed the
// amounts in left them as text. The invoice dates are text too, some typed
// the British way and some pasted from an American supplier's portal, in one
// column. In November every date has a day past the 12th, so each reads one
// way only. In December one date reads both ways, and no table can come of
// that workbook.
func supplierInvoices(dir string) {
	const s = "Invoices"
	type invoice struct {
		no, supplier, dated string
		day                 int
		net                 string
		read                float64
		vat                 any
		vatRead             any
	}
	months := []struct {
		month    int
		invoices []invoice
	}{
		{11, []invoice{
			{"INV-2210", "Maison Verlaine", "13/11/2026", 13, "1.204,50", 1204.5, "240,90", 240.9},
			{"INV-2211", "Harrow & Finch", "11/14/2026", 14, "89,00", 89, "17,80", 17.8},
			{"INV-2212", "Brouwerij Het Anker", "25/11/2026", 25, "12.050,00", 12050, "-", nil},
			{"INV-2213", "Kessler Werkzeug", "11/30/2026", 30, "0,5", 0.5, 0.1, 0.1},
			{"INV-2214", "Maison Verlaine", "19/11/2026", 19, "-310,25", -310.25, "-62,05", -62.05},
			{"INV-2215", "Ostrava Papier", "11/21/2026", 21, "1.000.000,00", 1000000, "200.000,00", 200000},
		}},
		{12, []invoice{
			{"INV-2301", "Maison Verlaine", "14/12/2026", 14, "950,00", 950, "190,00", 190.0},
			{"INV-2302", "Harrow & Finch", "03/04/2026", 0, "75,10", 75.1, "15,02", 15.02},
			{"INV-2303", "Kessler Werkzeug", "12/17/2026", 17, "2.480,00", 2480, "496,00", 496.0},
		}},
	}
	for _, m := range months {
		b := newBook(s)
		b.put(s, 1, 1, styled{"Supplier invoices received", b.title()})
		b.put(s, 1, 2, "Month: "+date(2026, m.month, 1).Format("January 2006"))
		b.row(s, 1, 4, heads(b.head(), "Invoice No", "Supplier", "Invoice Date", "Net", "VAT")...)
		want := expect("invoice_no", "supplier", "invoice_date", "net", "vat")
		row := 5
		for _, in := range m.invoices {
			b.row(s, 1, row, in.no, in.supplier, in.dated, in.net, in.vat)
			if in.day > 0 {
				want.add(in.no, in.supplier, date(2026, m.month, in.day), in.read, in.vatRead)
			}
			row++
		}
		b.put(s, 1, row+1, "Typed up from the paper invoices; amounts as the supplier wrote them.")
		b.width(s, "A", "E", 20)
		name := "supplier-invoices-2026-" + date(2026, m.month, 1).Format("01")
		save(dir, name+".xlsx", b.bytes())
		if m.month == 12 {
			refusal(dir, name, "Invoices!C6: 03/04/2026 is the 3rd of April read the British way and the 4th of March read the American way, and the column holds both ways.")
			continue
		}
		want.write(filepath.Join(dir, name+".expected.csv"))
	}
}
