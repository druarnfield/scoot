package main

import (
	"path/filepath"
	"time"

	"github.com/xuri/excelize/v2"
)

// depotRoster is a two-week roster printed a page per depot: cells merged
// downwards, a value given once and left blank below, a header of dates shown
// as weekday names, the header repeated on each page, and a row of formulas
// under each depot. An empty shift means not rostered, so not every blank is
// to be filled.
func depotRoster(dir string) {
	const s = "Roster"
	b := newBook(s)
	start := date(2026, 11, 2)
	b.put(s, 1, 1, styled{"Depot roster, two weeks from Monday 2 November 2026", b.title()})
	b.merge(s, "A1", "T1")
	b.put(s, 1, 2, "E = early, L = late, N = night, AL = annual leave, RDO = rostered day off")

	header := func(row int) {
		h, day := b.head(), b.headNum("ddd")
		b.row(s, 1, row, heads(h, "Depot", "Team", "Emp no", "Name", "Week 1")...)
		b.put(s, 12, row, styled{"Week 2", h})
		b.row(s, 19, row, heads(h, "Hours", "Notes")...)
		for i := range 14 {
			b.put(s, 5+i, row+1, styled{start.AddDate(0, 0, i), day})
		}
		b.merge(s, at(5, row), at(11, row))
		b.merge(s, at(12, row), at(18, row))
		for _, c := range []int{1, 2, 3, 4, 19, 20} {
			b.merge(s, at(c, row), at(c, row+1))
		}
	}

	type person struct {
		team, no, name string
		shifts         [14]string
		hours          float64
		notes          string
	}
	depots := []struct {
		name   string
		people []person
	}{
		{"Kelso Street", []person{
			{"Inbound", "00417", "A. Trevanion", [14]string{"E", "E", "E", "E", "E", "", "", "L", "L", "L", "L", "L", "", ""}, 76, ""},
			{"", "00422", "R. Oduya", [14]string{"L", "L", "RDO", "L", "L", "L", "", "E", "E", "RDO", "E", "E", "E", ""}, 76, "Forklift licence expires\n14 November"},
			{"", "00980", "M. Castellan", [14]string{"AL", "AL", "AL", "AL", "AL", "", "", "E", "E", "E", "E", "E", "", ""}, 76, ""},
			{"Outbound", "01033", "J. Whitlock", [14]string{"N", "N", "N", "N", "", "", "", "N", "N", "N", "N", "", "", ""}, 80, "Nights only"},
			{"", "01150", "S. Farrugia", [14]string{"", "", "E", "E", "E", "E", "E", "", "", "E", "E", "E", "E", "E"}, 76, ""},
		}},
		{"Tarn Road", []person{
			{"Inbound", "00388", "P. Lindqvist", [14]string{"E", "E", "E", "E", "E", "", "", "E", "E", "E", "E", "E", "", ""}, 76, ""},
			{"", "00731", "K. Abernethy", [14]string{"L", "L", "L", "L", "L", "", "", "", "", "", "", "", "", ""}, 38, "Leaves 8 November"},
			{"Outbound", "01207", "D. Moreau", [14]string{"", "L", "L", "L", "L", "L", "", "", "L", "L", "L", "L", "L", ""}, 76.5, ""},
		}},
	}

	columns := []string{"depot", "team", "emp_no", "name"}
	for w := 1; w <= 2; w++ {
		for i := range 7 {
			columns = append(columns, "week_"+itoa(w)+"_"+lower(start.AddDate(0, 0, i).Format("Mon")))
		}
	}
	want := expect(append(columns, "hours", "notes")...)

	row, clock := 4, b.num("[h]:mm")
	for _, d := range depots {
		header(row)
		row += 2
		first, team := row, ""
		for _, p := range d.people {
			if p.team != "" {
				team = p.team
				b.put(s, 2, row, p.team)
			}
			b.row(s, 3, row, p.no, p.name)
			cells := []any{d.name, team, p.no, p.name}
			for i, shift := range p.shifts {
				if shift != "" {
					b.put(s, 5+i, row, shift)
				}
				cells = append(cells, shift)
			}
			b.put(s, 19, row, styled{time.Duration(p.hours * float64(time.Hour)), clock})
			if p.notes != "" {
				b.put(s, 20, row, p.notes)
			}
			want.add(append(cells, p.hours, p.notes)...)
			row++
		}
		b.put(s, 1, first, d.name)
		b.merge(s, at(1, first), at(1, row-1))
		b.put(s, 4, row, styled{"On shift", b.bold()})
		for i := range 14 {
			n := 0
			for _, p := range d.people {
				if sh := p.shifts[i]; sh != "" && sh != "AL" && sh != "RDO" {
					n++
				}
			}
			c := at(5+i, first)
			c2 := at(5+i, row-1)
			b.put(s, 5+i, row, formula{"COUNTIF(" + c + ":" + c2 + ",\"?\")", n})
		}
		row += 3
	}
	must(b.SetColVisible(s, "C", false))
	b.width(s, "D", "D", 16)
	b.width(s, "T", "T", 26)
	save(dir, "depot-roster-2026-11.xlsx", b.bytes())
	want.write(filepath.Join(dir, "depot-roster-2026-11.expected.csv"))
}

// departmentBudgets is a template sent out and filled in by hand: a sheet per
// department, one of them with a row pushed in above the table, numbers typed
// as text, the department's cost centre above the table, and spare rows whose
// totals are nought.
func departmentBudgets(dir string) {
	b := newBook("Read me first", "Budget - Warehouse", "Budget - Transport", "Budget - IT ", "Lists")
	b.put("Read me first", 1, 1, styled{"2027 budget template", b.title()})
	b.put("Read me first", 1, 3, "Fill in the yellow cells only. Do not add rows. Return by 27 November.")
	b.row("Lists", 1, 1, "Category")
	for i, c := range []string{"People", "Premises", "Equipment", "Other"} {
		b.put("Lists", 1, 2+i, c)
	}
	must(b.SetSheetVisible("Lists", false, true))

	type line struct {
		category, item, owner string
		months                [12]any
	}
	same := func(v any) (m [12]any) {
		for i := range m {
			m[i] = v
		}
		return
	}
	with := func(m [12]any, change map[int]any) [12]any {
		for i, v := range change {
			m[i] = v
		}
		return m
	}
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	sheets := []struct {
		name, department, centre string
		extra                    string
		lines                    []line
	}{
		{"Budget - Warehouse", "Warehouse", "CC-210", "", []line{
			{"People", "Agency staff", "R. Oduya", with(same(4200), map[int]any{10: "6,300", 11: "7,150.50"})},
			{"", "Training", "R. Oduya", with(same(nil), map[int]any{2: 1500, 8: 1500})},
			{"Equipment", "Racking repairs", "", with(same(350.25), map[int]any{5: " 900 "})},
			{"", "Shrink wrap and pallets", "A. Trevanion", same("1,100")},
		}},
		{"Budget - Transport", "Transport", "CC-340", "Returned late: agreed with Finance 30/11", []line{
			{"People", "Overtime", "D. Moreau", with(same(2750), map[int]any{6: "n/a", 7: "n/a"})},
			{"Equipment", "Tyres", "D. Moreau", with(same(610), map[int]any{0: "tbc"})},
			{"", "Tail lift inspection", "D. Moreau", with(same("-"), map[int]any{3: 1840, 9: 1840})},
		}},
		{"Budget - IT ", "IT", "CC-905", "", []line{
			{"Other", "Handheld scanners", "K. Abernethy", with(same(nil), map[int]any{1: 12400})},
			{"", "Licences", "K. Abernethy", same("£2,015.00")},
			{"", "Credit from old supplier", "K. Abernethy", with(same(nil), map[int]any{0: "(3,250.00)"})},
		}},
	}
	// What a person reads in each text typed where a number belongs.
	read := map[string]any{"6,300": 6300, "7,150.50": 7150.5, " 900 ": 900, "1,100": 1100,
		"n/a": nil, "tbc": nil, "-": nil, "£2,015.00": 2015, "(3,250.00)": -3250}

	columns := []string{"department", "cost_centre", "category", "item", "owner"}
	for _, m := range months {
		columns = append(columns, lower(m))
	}
	want := expect(columns...)

	yellow := b.style("yellow", &excelize.Style{Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF2CC"}}})
	for _, sh := range sheets {
		s := sh.name
		b.put(s, 1, 1, styled{"Budget 2027", b.title()})
		b.row(s, 1, 2, "Department:", sh.department)
		b.row(s, 1, 3, "Cost centre:", sh.centre)
		row := 5
		if sh.extra != "" {
			b.put(s, 1, 4, sh.extra)
			row++
		}
		head := row
		b.row(s, 1, row, heads(b.head(), append(append([]string{"Category", "Item", "Budget holder"}, months...), "Total")...)...)
		row++
		category := ""
		for i := range 12 {
			sum := 0.0
			if i < len(sh.lines) {
				l := sh.lines[i]
				if l.category != "" {
					category = l.category
					b.put(s, 1, row, category)
				}
				b.put(s, 2, row, l.item)
				if l.owner != "" {
					b.put(s, 3, row, l.owner)
				}
				cells := []any{sh.department, sh.centre, category, l.item, l.owner}
				for m, v := range l.months {
					b.put(s, 4+m, row, styled{v, yellow})
					if text, ok := v.(string); ok {
						n, known := read[text]
						if !known {
							panic(text)
						}
						cells = append(cells, n)
						continue // SUM passes over text, so the sheet's total is wrong
					}
					switch v := v.(type) {
					case int:
						sum += float64(v)
					case float64:
						sum += v
					}
					cells = append(cells, v)
				}
				want.add(cells...)
			}
			b.put(s, 16, row, formula{"SUM(" + at(4, row) + ":" + at(15, row) + ")", sum})
			row++
		}
		b.put(s, 1, row, styled{"TOTAL", b.bold()})
		must(b.SetDefinedName(&excelize.DefinedName{Name: "Budget_Lines", Scope: s,
			RefersTo: "'" + s + "'!$A$" + itoa(head) + ":$P$" + itoa(row-1)}))
		b.width(s, "B", "C", 24)
		// A protected sheet, not a locked file: it opens with no password.
		must(b.ProtectSheet(s, &excelize.SheetProtectionOptions{SelectLockedCells: true, SelectUnlockedCells: true}))
	}
	// The name decides the content type excelize writes for a macro workbook.
	b.Path = "department-budgets-2027.xlsm"
	save(dir, "department-budgets-2027.xlsm", b.bytes())
	want.write(filepath.Join(dir, "department-budgets-2027.expected.csv"))
}

// payroll needs a password to open.
func payroll(dir string) {
	const s = "Payroll"
	b := newBook(s)
	b.put(s, 1, 1, styled{"Payroll summary, October 2026. Confidential.", b.title()})
	b.row(s, 1, 3, heads(b.head(), "Emp no", "Name", "Pay date", "Gross", "Deductions", "Net")...)
	want := expect("emp_no", "name", "pay_date", "gross", "deductions", "net")
	paid, day, money := date(2026, 10, 30), b.num("dd/mm/yyyy"), b.num("#,##0.00")
	row := 4
	var gross, deductions float64
	for _, p := range []struct {
		no, name string
		g, d     float64
	}{
		{"00417", "A. Trevanion", 3120.4, 702.18}, {"00422", "R. Oduya", 3480, 811.95},
		{"00980", "M. Castellan", 2755.1, 588.02}, {"01033", "J. Whitlock", 3902.66, 990.4},
		{"01207", "D. Moreau", 3310, 764.33},
	} {
		net := round2(p.g - p.d)
		b.row(s, 1, row, p.no, p.name, styled{paid, day}, styled{p.g, money}, styled{p.d, money},
			styled{formula{"D" + itoa(row) + "-E" + itoa(row), net}, money})
		want.add(p.no, p.name, paid, p.g, p.d, net)
		gross, deductions = round2(gross+p.g), round2(deductions+p.d)
		row++
	}
	b.row(s, 1, row, "Total", nil, nil, formula{"SUM(D4:D" + itoa(row-1) + ")", gross},
		formula{"SUM(E4:E" + itoa(row-1) + ")", deductions}, formula{"SUM(F4:F" + itoa(row-1) + ")", round2(gross - deductions)})
	// Encrypted after the patch: excelize would encrypt the unpatched file.
	locked, err := excelize.Encrypt(b.bytes(), &excelize.Options{Password: payrollPassword})
	must(err)
	save(dir, "payroll-2026-10-protected.xlsx", locked)
	want.write(filepath.Join(dir, "payroll-2026-10-protected.expected.csv"))
}

// payrollPassword is made up, like the people it protects.
const payrollPassword = "Harbour-Lane-26"
