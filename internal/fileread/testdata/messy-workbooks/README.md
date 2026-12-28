# Messy workbooks, and the tables they hold

Workbooks laid out for a person to read, each with the table a person would expect scoot to load from it, or a note of why none should come of it (file sources spec #394, section 24). Every company, person and figure is made up.

The workbooks in `workbooks/` are committed, and `internal/fileread/messy_test.go` reads them in the pull-request suite: each one the keys built so far can declare is compared with its expected table or its failure, and each of the rest is listed there with the key it waits on.

This folder is a Go module of its own, because the generator writes with excelize, which scoot's `go.mod` never names (ADR 0027). Nothing in scoot imports it, and no test runs it; `make test-excel-read-floor` runs it for the ledger.

```
go run .                       # writes workbooks/ again, a few seconds
go run . -large -out large     # 400,000 rows by 30 columns, 97 MB; never committed
uv run agile.py                # locks the payroll workbook again, as Excel would
```

Beside each workbook is `<name>.expected.csv`, or `<name>.<table>.expected.csv` where it holds several, or `<name>.expected-failure.txt` where no table should come of it. The same bytes come out each time, except for `payroll-2026-10-protected.xlsx` and `payroll-2026-10-protected-agile.xlsx`, whose encryption is salted: leave them as committed unless their content changes.

## The workbooks

| Workbook | Messes |
|---|---|
| `finance-pack-2026-10` | Table starts at B6 under merged titles; header over three rows, merged across and down; an empty column inside the table; section headings to turn into a column; subtotals, and lines worked out between sections; blank rows; footnotes; saved formula results; `#DIV/0!`; figures shown rounded, brackets for negatives, a dash for nought; other sheets, one hidden |
| `depot-roster-2026-11` | Depot merged down over its people, team given once and blank below, while an empty shift must stay empty; header over two rows whose cells are dates shown as weekdays; header repeated per page; count rows of formulas; hours as durations over 24 h; line break in a cell; a hidden column holding the employee number |
| `department-budgets-2027.xlsm` | A sheet per department, picked by pattern, one name with a trailing space; one sheet has a row pushed in, so its header is lower; department and cost centre in cells above the table; category to fill down; numbers typed as text (`1,200`, `(3,250.00)`, `£2,015.00`), with `n/a`, `tbc`, `-`; spare rows with noughts; a total row; a named range per sheet; a protected sheet; a very hidden sheet |
| `order-export-touched` | Dates as dates, as text in four forms, and as a bare serial number; 0 shown as 00/01/1900; numbers as text, with a trailing minus, brackets, or a currency; `#N/A`, `#REF!`, `#VALUE!`; `NULL` and `-`; order numbers as text and as numbers shown with leading noughts; EANs as numbers; TRUE mixed with Yes and Y; two columns named `Amount`, one with no name, one empty; line break and trailing space in headers; a no-break space; filtered-out rows; a stray sum below and notes beside |
| `order-export-bad-cells` | The same, with two cells that fit no declaration: **should fail, naming both** |
| `regional-sales-2026-09`, `-10`, `-11` | One report drifting: October adds a column and its header is a row lower; November renames two columns, reorders them and renames the sheet. All three should give the same columns |
| `regional-sales-2026-12` | A column has gone: **should fail, naming it** |
| `operations-dashboard-week-45` | Several tables on one sheet: two side by side of different heights, and three blocks of one layout below, a region each |
| `price-list-1904` | An Excel table with a totals row; a named range; dates counted from 1904; a hidden sheet of old prices that looks like the live one |
| `payroll-2026-10-protected`, `-agile` | Password `Harbour-Lane-26`, made up, in the older "standard" encryption and in the "agile" kind Excel writes |
| `stock-count-2026-10` | Aisle headings to turn into a column; header repeated per page; subtotals, a grand total, and an item whose name begins with "Total"; a count not yet made |
| `stock-count-truncated`, `-empty`, `-really-html`, `~$stock-count-2026-10` | Cut at 60%; nothing written yet; a web page named `.xlsx`; the lock file Excel leaves, which `*.xlsx` matches. **All should fail cleanly** (or the last be passed over) |
| `rebates-never-calculated` | Formulas with no saved value: **should fail, naming the first** |
| `supplier-invoices-2026-11` | Amounts typed as text the Continental way, a decimal comma and a full stop between thousands; invoice dates as text, British and American in one column, each with a day past the 12th, so each reads one way only |
| `supplier-invoices-2026-12` | The same, with one date that reads both ways: **should fail, naming it** |
| `ledger-2026` (`-large`) | The design size, with titles above, a blank row between months, a total below, and a formula column |

## What the expected tables assume

- A hidden or filtered-out row or column is loaded.
- An error cell and a null word (`n/a`, `tbc`, `-`, `NULL`) are null, because the author said so.
- A number keeps its stored value, not the rounded one shown. An order number shown as `0010442` and stored as 10442 is the one cell read as shown.
- A duration is a number of hours: `76:30` is 76.5.
- The cost centre in a cell above the table becomes a column.
- Empty text and null look the same in the CSV: both are empty.

## What excelize could not write

- **An error cell.** There is no call for one; `#N/A` goes in as text. The generator corrects the XML after saving (`patchCells` in `book.go`).
- **A formula with a numeric result.** `SetCellFormula` marks the saved result as text. Corrected the same way.
- **A table's totals row.** Corrected the same way.
- **Agile encryption,** the kind Excel writes. It opens such a file but writes only the older kind. `agile.py` makes one from the payroll workbook, with msoffcrypto-tool, which `uv` fetches.
- **The files that are not workbooks,** written by hand.

## Not covered

- Nothing here was saved by Excel, and none of it has been opened in Excel or LibreOffice.
- The `.xlsm` is declared a macro workbook but holds no macros: excelize can only copy in a macro project made elsewhere.
