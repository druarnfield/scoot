package local_test

// The proof of scoot suggest (file sources spec #394, section 22; issue
// #420): a draft and its preview for every generated messy workbook, each
// set against the declaration messy_workbooks_test.go holds for it and
// against the table that declaration gives. The drafts are files, in
// testdata/suggest-drafts, so that a pull request shows each one and a
// change to the guess shows as a change to them.
//
// A draft that is wrong stays wrong here: the files say which and how. The
// guess is not to be tuned until these pass.
//
//	go test ./internal/engine/local -run TestADraftAndItsPreviewForEveryMessyWorkbook -update-drafts
//
// writes the files again. No database is needed.

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"text/tabwriter"

	"github.com/druarnfield/scoot/internal/engine"
)

const draftsDir = "testdata/suggest-drafts"

var updateDrafts = flag.Bool("update-drafts", false, "write the drafts of the messy workbooks again")

// messyDraft is one draft asked for of one messy workbook, and the pipeline
// of messyPipelines whose declaration it is set against.
type messyDraft struct {
	workbook string
	// sheet and cells are what the person asking says of where the table
	// is, and why says why they would say it.
	sheet, cells, why string
	// against is the pipeline; empty where no declaration is of what the
	// draft was asked of.
	against string
	// locked says the workbook is encrypted, so the draft is asked for by a
	// pipeline that declares its password.
	locked bool
}

func (d messyDraft) file() string {
	name := strings.TrimSuffix(strings.TrimSuffix(d.workbook, ".xlsx"), ".xlsm")
	if d.sheet != "" {
		name += ".sheet-" + d.sheet
	}
	if d.cells != "" {
		name += ".range-" + strings.ReplaceAll(d.cells, ":", "-")
	}
	return strings.ReplaceAll(name, "~$", "lock-file-of-") + ".txt"
}

func (d messyDraft) command() string {
	command := "scoot suggest " + d.workbook
	if d.locked {
		command = "scoot suggest " + d.against + "   (a pipeline with files: " + d.workbook + " and excel.password)"
	}
	if d.sheet != "" {
		command += " --sheet " + d.sheet
	}
	if d.cells != "" {
		command += " --range " + d.cells
	}
	return command
}

// messyDrafts are the drafts of the proof: one of each workbook with nothing
// said of where its table is, and one more for each table that needs saying.
func messyDrafts() []messyDraft {
	const dashboard = "operations-dashboard-week-45.xlsx"
	return []messyDraft{
		{workbook: "regional-sales-2026-09.xlsx", against: "sales_09"},
		{workbook: "regional-sales-2026-10.xlsx", against: "sales_10"},
		{workbook: "regional-sales-2026-11.xlsx", against: "sales_11"},
		{workbook: "regional-sales-2026-12.xlsx", against: "sales_12"},
		{workbook: "stock-count-2026-10.xlsx", against: "stock"},
		{workbook: "stock-count-truncated.xlsx", against: "stock_truncated"},
		{workbook: "stock-count-empty.xlsx", against: "stock_empty"},
		{workbook: "stock-count-really-html.xlsx", against: "stock_html"},
		{workbook: "~$stock-count-2026-10.xlsx", against: "stock_lock_file"},
		{workbook: "rebates-never-calculated.xlsx", against: "rebates"},
		{workbook: "order-export-touched.xlsx", against: "export_touched"},
		{workbook: "order-export-bad-cells.xlsx", against: "export_bad_cells"},
		{workbook: "price-list-1904.xlsx", against: "price_list"},
		{workbook: "price-list-1904.xlsx", sheet: "Rates", against: "freight_rates", why: "the first draft names the sheet: Other sheets look like tables too: Rates"},
		{workbook: "payroll-2026-10-protected.xlsx", against: "payroll", locked: true},
		{workbook: "payroll-2026-10-protected-agile.xlsx", against: "payroll_agile", locked: true},
		{workbook: "supplier-invoices-2026-11.xlsx", against: "invoices_11"},
		{workbook: "supplier-invoices-2026-12.xlsx", against: "invoices_12"},
		{workbook: "finance-pack-2026-10.xlsx", against: "finance_pack"},
		{workbook: "depot-roster-2026-11.xlsx", against: "depot_roster"},
		{workbook: "department-budgets-2027.xlsm", against: "department_budgets"},
		// Three tables on one sheet. With nothing said the draft is of no
		// table the tests declare, and its notes say which ranges to give.
		{workbook: dashboard},
		{workbook: dashboard, cells: "B:E", against: "depots", why: "the first draft says: Column F is empty. If there is a table on each side of it, give --range, such as B:E"},
		{workbook: dashboard, cells: "G:J", against: "incidents", why: "the other side of the empty column F"},
		{workbook: dashboard, cells: "B15:D28", against: "carriers", why: "the first draft says: Another table seems to start on row 16. For that one, give --range B15:D28"},
	}
}

// How a draft stands against its declaration.
const (
	draftRight     = "RIGHT"
	draftAsRefused = "AS THE DECLARATION"
	draftSaysSo    = "WRONG, AND IT SAYS SO"
	draftSilent    = "WRONG, WITHOUT SAYING SO"
	draftAlone     = "NOT COMPARED"
)

// agrees says a value of an expected table is the value a draft's preview
// gives, whatever type the draft guessed: text for text, a number for a
// number, true and false for 1 and 0, and a date for that date at midnight.
func agrees(want string, became *string) bool {
	if became == nil {
		return want == ""
	}
	got := *became
	if got == want || strings.TrimSuffix(got, " 00:00:00") == want {
		return true
	}
	if want == "true" || want == "false" {
		return got == map[string]string{"true": "1", "false": "0"}[want]
	}
	a, errA := strconv.ParseFloat(want, 64)
	b, errB := strconv.ParseFloat(got, 64)
	return errA == nil && errB == nil && a == b
}

// drawn is a draft's preview as the proof writes it: where the header and
// the end are, the table, and what a run would fail on.
func drawn(p *engine.PreviewResult) (text string, rows [][]*string, names []string) {
	var b strings.Builder
	for _, sheet := range p.Sheets {
		fmt.Fprintf(&b, "Sheet %q", sheet.Sheet)
		if sheet.Cells != nil {
			fmt.Fprintf(&b, ", within %s", *sheet.Cells)
		}
		fmt.Fprintf(&b, ": %d rows of data read.", sheet.RowsRead)
		if sheet.HeaderFirst != nil {
			fmt.Fprintf(&b, " Header: rows %d to %d.", *sheet.HeaderFirst, *sheet.HeaderLast)
		}
		if sheet.Ended != nil {
			fmt.Fprintf(&b, " Ended by: %s, after row %d.", *sheet.Ended, *sheet.EndedAfter)
		}
		fmt.Fprintf(&b, "\nRows dropped: %s.\n", droppedLine(sheet.Dropped))
		w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		headed := false
		for _, row := range sheet.Rows {
			if row.What != engine.PreviewRowRead {
				if row.What == engine.PreviewRowLacks {
					fmt.Fprintf(w, "  %d\thas no %s: a run fails\n", row.Row, row.Rule)
				}
				continue
			}
			if !headed {
				headed, names = true, nil
				line := "  ROW"
				for _, v := range row.Values {
					line += "\t" + v.Column
					names = append(names, v.Column)
				}
				fmt.Fprintln(w, line)
			}
			line := fmt.Sprintf("  %d", row.Row)
			var values []*string
			for _, v := range row.Values {
				switch {
				case v.Misfit != "":
					line += "\tDOES NOT FIT"
				case v.Became == nil:
					line += "\tNULL"
				default:
					line += "\t" + strconv.Quote(*v.Became)
				}
				values = append(values, v.Became)
			}
			fmt.Fprintln(w, line)
			rows = append(rows, values)
		}
		w.Flush()
	}
	for i, problem := range p.Problems {
		if i == 0 {
			b.WriteString("A run would fail:\n")
		}
		fmt.Fprintf(&b, "  %s\n", problem)
	}
	var lines []string
	for line := range strings.Lines(b.String()) {
		lines = append(lines, strings.TrimRight(line, " \n"))
	}
	return strings.Join(lines, "\n") + "\n", rows, names
}

// againstTable sets a draft's rows against an expected table: the same
// number of rows, in the sheet's order, and for each column of the table a
// column of the draft that holds its values. extra are the draft's columns
// that are none of the table's, and absent the table's that hold nothing.
func againstTable(t *testing.T, expected string, rows [][]*string, names []string) (wrong, extra, absent []string) {
	t.Helper()
	f, err := os.Open(filepath.Join(messyWorkbooks, expected))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := records[1:]
	if len(rows) != len(want) {
		// Its columns are not set against a table of other rows.
		return []string{fmt.Sprintf("it reads %d rows of data, and the table has %d", len(rows), len(want))}, nil, nil
	}
	taken := map[int]bool{}
	var lost []string
	for at, column := range records[0] {
		// A column the table holds nothing in is one the declaration marks
		// optional and this workbook has not: no draft of the one workbook
		// could hold it.
		if !slices.ContainsFunc(want, func(row []string) bool { return row[at] != "" }) && len(want) > 0 {
			absent = append(absent, column)
			continue
		}
		found := -1
		for i := range names {
			same := !taken[i]
			for r := 0; same && r < len(want); r++ {
				same = agrees(want[r][at], rows[r][i])
			}
			if same {
				found = i
				break
			}
		}
		if found < 0 {
			lost = append(lost, column)
		} else {
			taken[found] = true
		}
	}
	if len(lost) > 0 {
		wrong = append(wrong, fmt.Sprintf("no column of the draft holds the table's %s", strings.Join(lost, ", ")))
	}
	for i, name := range names {
		if !taken[i] {
			extra = append(extra, name)
		}
	}
	return wrong, extra, absent
}

// suggested asks for one draft: by the workbook's path, or for an encrypted
// workbook by a pipeline that declares its password.
func (d messyDraft) suggested(t *testing.T) (engine.SuggestResult, error) {
	t.Helper()
	req := engine.SuggestRequest{Of: filepath.Join(messyWorkbooks, d.workbook), Sheet: d.sheet, Range: d.cells}
	vars := map[string]string{}
	if d.locked {
		s := newPreviewed(t, "")
		writeIn(t, s.dir, map[string]string{
			"pipelines/orders.yaml":            "source: share\nfiles: unused-*.csv\nformat: csv\ntarget: dbo.orders\nstrategy: full\ncolumns:\n  id: int\n",
			"pipelines/" + d.against + ".yaml": "source: share\nfiles: \"" + d.workbook + "\"\nformat: excel\nexcel:\n  password: {env: PAYROLL_PASSWORD}\n",
		})
		content, err := os.ReadFile(filepath.Join(messyWorkbooks, d.workbook))
		if err != nil {
			t.Fatal(err)
		}
		s.put(t, d.workbook, string(content))
		req.ProjectDir, req.Of = s.dir, d.against
		vars = map[string]string{"SHARE_ROOT": s.root, "PAYROLL_PASSWORD": "Harbour-Lane-26"} // made up, as the generator's is
	}
	return suggester(vars).Suggest(context.Background(), req)
}

// proved is one draft's file of the proof, and its verdict.
func (d messyDraft) proved(t *testing.T, declared map[string]messyPipeline) (text, verdict, how string) {
	t.Helper()
	r, err := d.suggested(t)
	m, compared := declared[d.against]
	var preview string
	var rows [][]*string
	var names []string
	if err == nil && r.Preview != nil {
		preview, rows, names = drawn(r.Preview)
	}
	switch {
	case !compared:
		verdict, how = draftAlone, "the tests hold no declaration of the whole sheet: it holds three tables, drafted below by their ranges"
	case err != nil && m.expected == "":
		verdict, how = draftSaysSo, "no draft, and not in the words the declaration fails in: "+err.Error()
		if said := slices.ContainsFunc(m.fails, func(want string) bool { return !strings.Contains(err.Error(), want) }); !said {
			verdict, how = draftAsRefused, "no draft: the workbook is refused in the words a run through the declaration fails in"
		}
	case err != nil:
		verdict, how = draftSaysSo, "no draft: "+err.Error()
	case r.Preview == nil:
		verdict, how = draftSaysSo, "the draft is no pipeline file: "+strings.Join(r.Unread, "; ")
	case m.expected == "":
		verdict, how = m.refusedToo(r.Preview)
	case len(r.Preview.Problems) > 0:
		verdict, how = draftSaysSo, "the declaration gives its table, and a run through the draft would fail"
	default:
		wrong, extra, absent := againstTable(t, m.expected, rows, names)
		verdict, how = draftRight, fmt.Sprintf("its preview is the expected table: %d rows, every column", len(rows))
		if len(wrong) > 0 {
			verdict, how = draftSilent, strings.Join(wrong, "; ")
		}
		if len(absent) > 0 {
			how += "; not looked for, as the table holds nothing in it and the workbook has no such column: " + strings.Join(absent, ", ")
		}
		if len(extra) > 0 {
			how += "; it drafts columns the table has not: " + strings.Join(extra, ", ")
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", d.command())
	if d.why != "" {
		fmt.Fprintf(&b, "Asked for so because %s.\n", d.why)
	}
	fmt.Fprintf(&b, "\n%s: %s\n", verdict, how)
	if compared {
		fmt.Fprintf(&b, "\n---- The declaration the tests hold (%s, messy_workbooks_test.go)", m.name)
		if m.expected != "" {
			fmt.Fprintf(&b, ", which gives %s: %d rows", m.expected, m.rows)
		} else {
			fmt.Fprintf(&b, ", through which a run fails: %s", strings.Join(m.fails, " ... "))
		}
		fmt.Fprintf(&b, "\nexcel:\n%scolumns:\n  %s\n", m.excel, strings.Join(m.columns, "\n  "))
	}
	b.WriteString("\n---- The draft\n")
	if err != nil {
		fmt.Fprintf(&b, "None: %v\n", err)
		return b.String(), verdict, how
	}
	b.WriteString(r.Draft)
	b.WriteString("\n---- The draft's preview: what a pipeline run would read through it\n")
	if r.Preview == nil {
		fmt.Fprintf(&b, "None: the draft is no pipeline file. %s\n", strings.Join(r.Unread, "; "))
	} else {
		b.WriteString(preview)
	}
	return b.String(), verdict, how
}

// refusedToo sets a draft's preview against a declaration through which a
// run fails.
func (m messyPipeline) refusedToo(p *engine.PreviewResult) (verdict, how string) {
	if len(p.Problems) == 0 {
		return draftSilent, "a run through the declaration fails, and the draft reads the workbook with nothing said"
	}
	all := strings.Join(p.Problems, "\n")
	for _, want := range m.fails {
		if !strings.Contains(all, want) {
			return draftSaysSo, "a run through the draft would fail, and not as one through the declaration does"
		}
	}
	return draftAsRefused, "a run through the draft would fail as one through the declaration does"
}

func TestADraftAndItsPreviewForEveryMessyWorkbook(t *testing.T) {
	declared := map[string]messyPipeline{}
	for _, m := range messyPipelines() {
		declared[m.name] = m
	}
	drafts := messyDrafts()
	// Every workbook the generator writes is drafted from, and every
	// declaration the tests hold has a draft set against it.
	workbooks, against := map[string]bool{}, map[string]bool{}
	for _, d := range drafts {
		workbooks[d.workbook], against[d.against] = true, true
	}
	files, err := os.ReadDir(messyWorkbooks)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if name := file.Name(); (strings.HasSuffix(name, ".xlsx") || strings.HasSuffix(name, ".xlsm")) && !workbooks[name] {
			t.Errorf("no draft is asked for of %s", name)
		}
	}
	for name := range declared {
		if !against[name] {
			t.Errorf("no draft is set against the declaration %s", name)
		}
	}

	var index strings.Builder
	index.WriteString("# The drafts of `scoot suggest` for the generated messy workbooks\n\n")
	index.WriteString("Written by `TestADraftAndItsPreviewForEveryMessyWorkbook` (`internal/engine/local/suggest_messy_test.go`), which fails when a draft changes; `-update-drafts` writes them again. ")
	index.WriteString("Each file holds the command, the declaration the tests hold for the workbook, the draft as `scoot suggest` prints it, and the draft's preview. ")
	index.WriteString("A draft is RIGHT when a run through it would read the table the declaration gives, row for row and column for column, whatever names and types it guessed.\n\n")
	index.WriteString("| Draft | Set against | Verdict | How |\n|---|---|---|---|\n")
	counts := map[string]int{}
	for _, d := range drafts {
		text, verdict, how := d.proved(t, declared)
		counts[verdict]++
		against := d.against
		if against == "" {
			against = "-"
		}
		fmt.Fprintf(&index, "| [`%s`](%s) | `%s` | %s | %s |\n", strings.TrimPrefix(d.command(), "scoot suggest "), strings.ReplaceAll(d.file(), "$", "%24"), against, verdict, strings.ReplaceAll(how, "|", "\\|"))
		golden(t, d.file(), text)
		t.Logf("%-70s %s", d.command(), verdict)
	}
	index.WriteString("\n")
	for _, verdict := range []string{draftRight, draftAsRefused, draftSaysSo, draftSilent, draftAlone} {
		fmt.Fprintf(&index, "- %s: %d\n", verdict, counts[verdict])
	}
	fmt.Fprintf(&index, "\n%d drafts of %d workbooks, set against %d declarations.\n", len(drafts), len(workbooks), len(declared))
	golden(t, "README.md", index.String())
}

// golden holds a file of the proof to what the test made, or with
// -update-drafts writes it.
func golden(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join(draftsDir, name)
	if *updateDrafts {
		if err := os.MkdirAll(draftsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	held, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("%s: %v; run the test with -update-drafts to write it", path, err)
		return
	}
	if string(held) != text {
		t.Errorf("%s is no longer what scoot suggest gives; run the test with -update-drafts and read the change. It gives:\n%s", path, text)
	}
}
