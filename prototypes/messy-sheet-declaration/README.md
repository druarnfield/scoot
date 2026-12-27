# PROTOTYPE: declaring a messy Excel read, and seeing what scoot would read (#347)

Throwaway, for the owner to react to. A Go module of its own, so excelize stays out of scoot's `go.mod`. It reads the workbooks of `../messy-workbooks` (#340).

**Start with [GALLERY.md](GALLERY.md)**: each workbook's declaration beside what its preview prints.

```
export PAYROLL_PASSWORD=Harbour-Lane-26
go run . preview finance-pack            # the sheet in order, and what became of each row
go run . preview finance-pack -table     # the other preview: the table, then the rows not read by reason
go run . look 'finance-pack-*.xlsx'      # sheets and first rows, before anything is declared
go run . check                           # every declaration against the table expected of it
go run . extra && go run . gallery       # makes the changed files, writes GALLERY.md
```

## The idea

This is the form the owner settled on. The first commit on this branch (`82bbf8e`) also has what was turned down: `keep_rows_with`, which dropped a row silently, `header_row`, `cell` and `other_columns`.

The `columns` list is the table: each line is a column of the target and says where it comes from. The header is wherever a row (or `header_rows` of them) holds every column listed, so no row number is written and a header that moves down is still found. `excel:` says only which sheet, and which rows count.

| Under `excel:` | |
|---|---|
| `sheet` | The one sheet to read, by name or pattern; a list gives other names it may have. Two matches fail |
| `sheets` | Every sheet that matches. A pattern passes over a hidden sheet, here and in `sheet` |
| `excel_table`, `named_range`, `range` | Where to look |
| `header_rows` | How many rows deep the header is; joined top to bottom with ` / ` |
| `every_row_has` | Must be given. A row without these columns filled **fails**, unless a rule below drops it |
| `drop_rows` | Texts: a row with such a cell is dropped |
| `ends_at` | A text: its row and all below are not read. Not finding it fails |
| `ends_at_blank_row: true` | The first blank row ends the table |
| `null_words` | Texts read as null, Excel's errors included |
| `password` | `{env: NAME}` |

| On a column | |
|---|---|
| `name: type` | The header is the name: `order_no` finds `Order No`. Types here: text, number, date, datetime, yes_no, hours |
| `header` | What it is headed, where that is not its name; a list for a header that changes |
| `column` | A letter, for two columns of one name, or one with no name |
| `optional` | May be missing, and is then null |
| `fill_down` | A blank takes the value above |
| `heading_in`, `like` | The section heading above: a row where only that column is filled |
| `right_of` | The value beside a label above the table |
| `formats` | How dates typed as text are written, in Excel's words |

Texts take Excel's own wildcards: `*`, `?`, and `~` before either.

Rules nothing declares: hidden rows and columns are read, and the preview says so; a row that repeats the header is dropped; text is trimmed, and read as shown (10442 shown as 0010442 keeps its noughts); a number is read as stored; an Excel error fails unless it is a null word.

## Not in it

The cells are held in memory, so the 400,000-row ledger was not tried. The rules look only up the sheet, so a streaming read could follow them, with two exceptions excelize makes slow: where an Excel table is, and which formulas have no saved value (scanned here from the XML).

## Drafting a declaration

`go run . suggest <workbook> [--sheet S] [--range B:E] [--header 3:4]` writes a first draft for a person to check. Every guess is made then and written down; a run never guesses. What it is unsure of is a comment.

`go run . score` compares each draft with the table expected: 14 of 14 give the right rows and values, 10 from the file alone (one of them with its password) and 4 from a sheet or range as well. A column the file lacks (September's `channel`) cannot be drafted.

**It was tuned on those files**, so `unseen/` holds seven awkward sheets made afterwards:

- right at once: `running-balance`
- right after a fix they prompted: `us-dates-as-text`
- right once told `--header`: `years-as-headers`, `contacts-all-text`
- refused, as the declaration cannot read a sheet with no header: `no-header`
- **wrong without saying so:** `sum-called-something-else` (a total called "Whole estate" is loaded as a shop) and `two-rows-a-record` (delivery notes are taken for section headings)

## Every setting at once

`example/branch-sales.yaml` is commented line by line, and reads the workbook beside it: `SALES_PASSWORD=Harbour-Lane-26 go run . preview example/branch-sales.yaml example/branch-sales-2026-10.xlsx`.

Agreed and not built here: `header_rows: 0`, for a sheet with no header; `preview` choosing the newest matching file; the preview printed after a draft; what a run logs.

`example/customers.yaml` is the simplest: a clean sheet, wherever its table starts.
