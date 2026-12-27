package main

import "path/filepath"

// financePack is a month-end pack: titles above, a header over three rows with
// merged cells, an empty column inside the table, section headings, subtotals,
// a line worked out between sections, and footnotes.
func financePack(dir string) {
	const s = "P&L"
	b := newBook("Cover", s, "Balance sheet", "Lookups")
	b.put("Cover", 2, 2, styled{"Marlow & Finch Distribution Ltd", b.title()})
	b.put("Cover", 2, 3, "Group finance pack, October 2026")
	b.put("Cover", 2, 5, "Prepared by Group Finance. Draft for the board, 12 November 2026.")
	b.row("Balance sheet", 2, 2, styled{"Balance sheet at 31 October 2026", b.title()})
	b.row("Balance sheet", 2, 4, "Fixed assets", 4120.5)
	b.row("Balance sheet", 2, 5, "Net current assets", 1877.25)
	b.row("Lookups", 1, 1, "Code", "Section")
	must(b.SetSheetVisible("Lookups", false))

	b.put(s, 2, 2, styled{"Marlow & Finch Distribution Ltd", b.title()})
	b.merge(s, "B2", "L2")
	b.put(s, 2, 3, "Profit and loss account, October 2026")
	b.merge(s, "B3", "L3")
	b.put(s, 2, 4, "£000 unless stated")

	h := b.head()
	b.row(s, 2, 6, heads(h, "Code", "Account", "October 2026", "", "", "", "", "Year to date")...)
	b.row(s, 4, 7, heads(h, "Actual", "Budget", "Variance", "", "", "Actual", "Budget", "Variance")...)
	b.row(s, 4, 8, heads(h, "£000", "£000", "£000", "%", "", "£000", "£000", "£000", "%")...)
	for _, m := range [][2]string{{"B6", "B8"}, {"C6", "C8"}, {"D6", "G6"}, {"I6", "L6"}, {"F7", "G7"}, {"K7", "L7"}} {
		b.merge(s, m[0], m[1])
	}
	b.width(s, "A", "A", 3)
	b.width(s, "C", "C", 34)
	b.width(s, "H", "H", 2)

	money, pct := b.num(`#,##0;(#,##0);"-"`), b.num(`0.0%;(0.0%)`)
	want := expect("section", "code", "account",
		"october_actual", "october_budget", "october_variance", "october_variance_pct",
		"ytd_actual", "ytd_budget", "ytd_variance", "ytd_variance_pct")

	type line struct {
		code, name                 string
		actual, budget, ytd, ytdBu float64
	}
	sections := []struct {
		name  string
		lines []line
		after string // a line worked out from the sections so far
	}{
		{"Revenue", []line{
			{"4000", "Wholesale", 1284.615, 1250, 12410.2, 12500},
			{"4010", "Retail counters", 312.48, 340, 3207.75, 3400},
			{"4090", "Carriage recharged *", 41.07, 0, 388.9, 0},
		}, ""},
		{"Cost of sales", []line{
			{"5000", "Goods for resale", -802.33, -790, -7911.04, -7900},
			{"5010", "Freight inwards", -96.5, -88, -915.625, -880},
			{"5050", "Stock written off", 0, -5, -61.2, -50},
		}, "Gross profit"},
		{"Overheads", []line{
			{"6000", "Wages and salaries", -318.904, -325, -3190.41, -3250},
			{"6100", "Rent, rates and service charge", -74.25, -74.25, -742.5, -742.5},
			{"6200", "Vehicle leases", -38.115, -36, -371.8, -360},
			{"6900", "Bad debts **", 12.75, 0, -4.1, -20},
		}, "Operating profit"},
	}

	row := 9
	// figures writes the eight numbers of a row; the variances are formulas.
	figures := func(row int, actual, budget, ytd, ytdBudget float64, sum func(col string) string) []any {
		var saved []any
		for i, pair := range [][2]float64{{actual, budget}, {ytd, ytdBudget}} {
			first := 4 + 5*i
			a, bu := at(first, row), at(first+1, row)
			for j, v := range pair {
				var cell any = v
				if sum != nil {
					name := at(first+j, row)
					cell = formula{sum(name[:1]), v}
				}
				b.put(s, first+j, row, styled{cell, money})
			}
			diff := round4(pair[0] - pair[1])
			b.put(s, first+2, row, styled{formula{a + "-" + bu, diff}, money})
			var ratio any = errCell("#DIV/0!")
			var wantRatio any
			if pair[1] != 0 {
				ratio = round4(diff / abs(pair[1]))
				wantRatio = ratio
			}
			b.put(s, first+3, row, styled{formula{at(first+2, row) + "/ABS(" + bu + ")", ratio}, pct})
			saved = append(saved, pair[0], pair[1], diff, wantRatio)
		}
		return saved
	}

	var run [4]float64
	var parts []int // the rows a line between sections adds up
	for _, sec := range sections {
		b.put(s, 2, row, styled{sec.name, b.bold()})
		row++
		first := row
		var sub [4]float64
		for _, l := range sec.lines {
			b.row(s, 2, row, l.code, l.name)
			saved := figures(row, l.actual, l.budget, l.ytd, l.ytdBu, nil)
			want.add(append([]any{sec.name, l.code, l.name}, saved...)...)
			for i, v := range []float64{l.actual, l.budget, l.ytd, l.ytdBu} {
				sub[i] = round4(sub[i] + v)
			}
			row++
		}
		b.put(s, 3, row, styled{"Total " + lower(sec.name), b.bold()})
		last := row - 1
		figures(row, sub[0], sub[1], sub[2], sub[3], func(c string) string {
			return "SUM(" + c + itoa(first) + ":" + c + itoa(last) + ")"
		})
		parts = append(parts, row)
		for i := range run {
			run[i] = round4(run[i] + sub[i])
		}
		row += 2
		if sec.after != "" {
			b.put(s, 3, row, styled{sec.after, b.bold()})
			figures(row, run[0], run[1], run[2], run[3], func(c string) string {
				return c + itoa(parts[0]) + "+" + c + itoa(parts[1])
			})
			parts = []int{row}
			row += 2
		}
	}
	b.put(s, 2, row, "* Restated from September. See note 4.")
	b.put(s, 2, row+1, "** A credit in October: a balance written off in 2025 was paid.")
	b.put(s, 2, row+3, "Source: general ledger, run 11/11/2026 17:42. Unaudited.")

	save(dir, "finance-pack-2026-10.xlsx", b.bytes())
	want.write(filepath.Join(dir, "finance-pack-2026-10.expected.csv"))
}
