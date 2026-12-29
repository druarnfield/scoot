# Previewing a data file

For the person who writes a pipeline that reads data files: what `scoot preview` shows of a workbook and of a CSV file, before anything is loaded. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## Preview a workbook

`scoot preview <pipeline>` goes through a workbook's sheets row by row and says what became of each row, before you load anything. It reads the newest matching workbook, or the one `--file` names as scoot lists it under the root, from its fetched copy where the source is remote. It needs only the source: no environment is connected to, and nothing is written.

```
$ scoot preview branch_sales
Preview of branch_sales: the excel file branch-sales-11.xlsx on the source sales_share.

  COLUMN      DECLARED       LANDS AS
  region      nvarchar(20)   nvarchar(20)
  order_no    nvarchar(20)   nvarchar(20)
  order_date  date           date
  units       int            int
  net_sales   decimal(18,2)  decimal(18,2)
  source_row  -              int            from the file: the row's number on its sheet

Sheet "Sales Nov-26": 3 rows of data read. The header is row 3. The table ends after row 10, at the text of ends_at.
Rows dropped, by rule: blank 1, heading 2, drop_rows: Total * 1.

  Where its columns are:
    region      -  -             the heading above, in order_no
    order_no    A  "Order No"
    order_date  B  "Order Date"
    units       C  "Units"
    net_sales   D  "Net Sales"
  Headed and not loaded: "Buyer's note" (E).
  Hidden in the workbook, and loaded as any other: row 6.

  Row by row, each value as the sheet stores it and as it becomes:
    row 1: above the header
    row 3: the header
    row 4: a heading, "North", for region
    row 5: read
        region      A4  "North"             North
        order_no    A5  "S-0001"            S-0001
        order_date  B5  46328 (dd/mm/yyyy)  2026-11-02
        units       C5  12                  12
        net_sales   D5  54.505000000000003  54.51       rounded
    row 6 (hidden): read
        region      A4  "North"                      North
        order_no    A6  "S-0002"                     S-0002
        order_date  B6  46329.75 (dd/mm/yyyy hh:mm)  2026-11-03    its time was dropped
        units       C6  "three"                      does not fit  "three" is not a number written as digits, with a sign before them, one point and an exponent at most
        net_sales   D6  18.989999999999998           18.99
    row 7: dropped by drop_rows: Total *:  A7 "Total North"  C7 15  D7 73.495000000000005
    row 8: blank
    row 9: a heading, "South", for region
    row 10: read
        region      A9   "South"             South
        order_no    A10  "S-0003"            S-0003
        order_date  B10  46330 (dd/mm/yyyy)  2026-11-04
        units       C10  46330 (dd/mm/yyyy)  46330       the cell is formatted as a date, and its stored number landed
        net_sales   D10  7                   7.00
    row 11: the end, by ends_at:  A11 "All shops"  C11 16  D11 80.495000000000005
    row 12: below the end

A run would fail:
  1 value of the data file branch-sales-11.xlsx does not fit the types its columns declare. units: ...
```

- **The pipeline's columns come first,** each with its type, and the [file columns](file-columns.md) marked `from the file`. Then each sheet the pipeline reads, in the workbook's order.
- **Each sheet says where it found every column:** its letter and its header, joined ` / ` over a header more than one row deep, or that it takes the heading above, the cell beside a label, or is not on the sheet. The headed columns you do not load are named, and so are the hidden rows and hidden columns that were loaded: they load as any other.
- **Every row is said, in the sheet's order:** above the header, the header, read, dropped and by which rule, a heading and the column that takes it, blank, a row without a column of `every_row_has`, the end and why, below the end.
- Rows next to each other that became the same are one line.
- A row that is neither data nor blank shows its cells as the workbook stores them, so you can see what a `drop_rows` text matched.
- Rows above the header are not counted among the rows dropped.
- **Each value of a row of data is shown as the sheet stores it and as it becomes,** by its cell: text in quotes, a number as stored with its number format beside it. In a text column what it becomes is [the number as shown](workbooks.md#the-number-as-shown), as a run loads it: `A5  10442 (0000000)  0010442`.
- A number in a row that is not data, and in the stored cells of a workbook with no columns declared, has what its cell shows beside its format, `46328 (mmm-yy, shown as "Nov-26")`, and none where scoot does not show it.
- A value filled down, a heading and the cell beside a label show the cell they came from, on a row above.
- **Four marks:** `rounded`, `its time was dropped`, a cell formatted as a date whose stored number landed in a number column, and a cell whose format shows by the viewer's settings (Excel's short date, formats 14 and 22, and the long date and time of `[$-F800]` and `[$-F400]`).
- **A value that does not fit is worded as a run words it,** and what a run would fail on is given last in the run's own words: a lost column, a table whose end is not found, values that do not fit, and a workbook that is damaged or over a limit, with the sheet's name beside the part's, or [encrypted and not opened](workbooks.md#an-encrypted-workbook).
- The rows are shown as far as the read got.
- **The values of the first 20 rows of data are shown,** counted over the workbook. `--records 100` shows those of the first 100, and `--all-records` of every one. Every other row is still said, whatever is shown: above the header, the header, dropped, a heading, blank, the end and below it, with rows next to each other that became the same as one line. The rows of data without their values are said as `read, and not among the rows shown`, the preview ends by saying how many are shown, and the whole workbook is still read and converted. Every value shown is held in memory, so `--all-records` of a long sheet takes time and memory.
- **`--table` shows the table instead:** a line for each row of data with what its values became, what there is to say of any of them, and then the rows not read, by reason, with their row numbers. `--format json` holds both in one document, with or without it.

```
$ scoot preview branch_sales --table
...
  The table:
    ROW  region  order_no  order_date  units         net_sales
    5    North   S-0001    2026-11-02  12            54.51
    6    North   S-0002    2026-11-03  does not fit  18.99
    10   South   S-0003    2026-11-04  46330         7.00

  Of its values:
    net_sales, row 5 (D5): rounded
    order_date, row 6 (B6): its time was dropped
    units, row 6 (C6): "three" is not a number written as digits, with a sign before them, one point and an exponent at most
    units, row 10 (C10): the cell is formatted as a date, and its stored number landed

  Rows not read, by reason:
    above the header               row 1
    a heading, for region          rows 4, 9  A4 "North"
    dropped by drop_rows: Total *  row 7      A7 "Total North"  C7 15  D7 73.495000000000005
    blank                          row 8
    the end, by ends_at            row 11     A11 "All shops"  C11 16  D11 80.495000000000005
    below the end                  row 12
```

**With no `columns` in the pipeline file, preview shows the cells as the workbook stores them:** every sheet, or the ones an `excel` block with `sheet`, `sheets`, `excel_table`, `named_range` or `range` picks, each row with its cells. That is where to look before you write the declaration, and the preview ends by naming [`scoot suggest`](drafting-a-workbook.md), which drafts it from those cells. `validate` still refuses such a pipeline and no run reads it; only preview lets it through, and only for a workbook.

```
$ scoot preview branch_sales --records 4
Preview of branch_sales: the excel file branch-sales-11.xlsx on the source sales_share.

The pipeline declares no columns, so these are the cells of its sheets as the workbook stores them.

Sheet "Sales Nov-26": 10 rows hold a cell.
    row 1:  B1 "Branch sales, November 2026"
    row 3:  A3 "Order No"  B3 "Order Date"  C3 "Units"  D3 "Net Sales"  E3 "Buyer's note"
    row 4:  A4 "North"
    row 5:  A5 "S-0001"  B5 46328 (dd/mm/yyyy)  C5 12  D5 54.505000000000003  E5 "x"

The first 4 rows that hold a cell are shown, of 10. --records N shows the first N, and --all-records every one.

scoot suggest branch_sales drafts the pipeline's excel block and columns from these cells, for you to check.
```

## Preview a CSV file

`scoot preview <pipeline>` shows what scoot would read from a CSV file before you load anything. It reads the newest matching file, or the one `--file` names as scoot lists it under the root. It needs only the source: no environment is connected to, and nothing is written.

```
$ scoot preview orders
Preview of orders: the csv file exports/orders-2026-11.csv on the source share.

  COLUMN      IN THE FILE      POSITION  DECLARED      LANDS AS
  order_no    Order No         1         nvarchar(20)  nvarchar(20)
  net         Net              2         decimal(9,2)  decimal(9,2)
  ordered_on  Ordered On       3         date          date
  month       (from the file)  -         date          date          its name gives 2026-11-01
  source_row  (from the file)  -         -             int           the record's number

Not loaded, as the pipeline's columns leave it out: Comment (the 4th).

Its 2 records, each value as the file has it and as it becomes:

  record 1
    order_no    "A-0001"               A-0001
    net         "12.505"               12.51       rounded
    ordered_on  "2026-11-02 14:05:00"  2026-11-02  its time was dropped

  record 2
    order_no    "A-0002"      A-0002
    net         "1,204.50"    does not fit  "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ","
    ordered_on  "2026-11-03"  2026-11-03

A run would fail:
  1 value of the data file exports/orders-2026-11.csv does not fit the types its columns declare. net: ...
```

- **The columns come first:** each one you list, with the header and the position it was found at, then the [file columns](file-columns.md), marked `(from the file)`. A listed column the file lacks says so, and the columns not loaded are named under the table, so a renamed header is seen at once.
- **Each value is shown as the file has it, in quotes, and as it becomes.** `-` is a value that is not there, and `NULL` what becomes of it.
- A value over 60 characters is cut; `--format json` has it whole.
- **`rounded` marks a value with more digits than its type holds,** and `its time was dropped` a `date` whose text has a time other than midnight.
- **A value that does not fit is worded as a run words it,** with the key to declare where one would have made it fit.
- A malformed record is reported as a run reports it, and no record is then shown.
- **The first 20 records are shown.** `--records 100` shows the first 100, and `--all-records` every one. The whole file is still read, and what a run would fail on is still reported for all of it. Every record shown is held in memory, so `--all-records` of a large file takes time and memory.
