# Drafting a pipeline for a workbook

For the person who writes a pipeline that reads a workbook: what `scoot suggest` drafts, what it most often gets wrong, and the flags that say where the sheet table is.

| Flag | Described |
|---|---|
| `--sheet`, `--range`, `--header` | Below, under "Where the sheet table is", and on [`scoot suggest`](scoot-suggest.md) |

`scoot suggest` reads a workbook and prints a draft of its pipeline file, and under it the preview of what a pipeline run would read through that draft. It writes no file: copy the draft from the terminal, or send it to a file yourself.

```
$ scoot suggest branch-sales-11.xlsx --table
# A draft by scoot suggest from branch-sales-11.xlsx, sheet "Sales".
# Every line is a guess, made once: check it against the preview below.
source:
files: branch-sales-11.xlsx
format: excel
excel:
  every_row_has: [customer]  # filled on every row of data in this file
  drop_rows: [Total]
columns:
  order_no: nvarchar(10)
  customer: nvarchar(30)
  units: int
  net_sales: float
  ordered: date
target:
strategy:

What a pipeline run would read through this draft, once its source, target and strategy are filled in:

Preview of draft: the excel file branch-sales-11.xlsx on the source folder.

  COLUMN     DECLARED      LANDS AS
  order_no   nvarchar(10)  nvarchar(10)
  customer   nvarchar(30)  nvarchar(30)
  units      int           int
  net_sales  float         float
  ordered    date          date

Sheet "Sales": 2 rows of data read. The header is row 3. The table ends at row 6, where the sheet ends.
Rows dropped, by rule: drop_rows: Total 1.

  Where its columns are:
    order_no   A  "Order No"
    customer   B  "Customer"
    units      C  "Units"
    net_sales  D  "Net Sales"
    ordered    E  "Ordered"

  The table:
    ROW  order_no  customer         units  net_sales  ordered
    4    A-1001    Quill & Sons     40     212        2026-11-02
    5    A-1002    Larkfield Mills  15     79.5       2026-11-03

  Rows not read, by reason:
    above the header             row 1
    dropped by drop_rows: Total  row 6  A6 "Total"  C6 55  D6 291.5 (#,##0.00, shown as "291.50")
```

**The draft is a guess, and the only one scoot makes.** A run never guesses: it reads what the pipeline file declares ([why](../explanation/why-scoot-never-guesses-a-data-file.md#a-workbook-is-laid-out-for-a-person)). So check the draft against its preview before you keep it, and correct it by hand. On the generated workbooks scoot is tested with, about half the drafts of a sheet table read it wrongly. What it most often gets wrong:

- **A summary row that does not say "Total"** is read as a row of data: a row of counts, a subtotal with a name of its own, a last row for all of something. So is a row that does say "Total" where it fills every column of the sheet table, since a row of data can begin with that word. Add its text to `drop_rows`, or end the sheet table there with `ends_at`.
- **Rows below the sheet table**, such as a note or a sign-off, with no end guessed. The preview then says a run would fail on a row that lacks the `every_row_has` column: add `ends_at_blank_row: true` or `ends_at`.
- **Numbers with a decimal comma** are not guessed: declare `decimal_mark` and `thousands_mark`.
- **A column that is whole numbers in this file** is drafted as `int` though next month's file may hold a fraction, a number with decimals is drafted as `float` where you may want `decimal`, and a text column is as wide as this file's longest value, rounded up.
- **What other files hold.** The draft is of one workbook. A column that only other months' files have, a header that is spelled another way there, and a sheet name that changes are yours to add, with `optional`, a list under `header`, and a wildcard in `sheet`.

The comments in the draft say where a guess is weak: a column with no header, two columns of one header, a date that could be day first or month first, a value that does not fit its column, another table on the sheet. The names of the columns come from the headers; rename them freely, and add `header:` with the sheet's text when you do.

**What to give it.** `scoot suggest FILE` takes the path of an `.xlsx` or `.xlsm` file and needs no project. `scoot suggest PIPELINE` takes a pipeline that has a `source`, `files` and `format: excel` and need have no more: it drafts from the newest matching workbook, as preview reads it, and keeps the pipeline's `files` and its `except`, so a workbook the pipeline leaves out is not drafted from. An argument with a file extension or a folder in it is a path; any other is a pipeline's name, which holds no dot and no slash. The draft of a file given by its path is of that file and no other: a `*`, `?`, `~`, `{` or `}` in its name is written with `~` before it in the draft's `files`, so that it stands for itself, and a file whose name is not UTF-8, which no pipeline file can spell, is refused. An encrypted workbook is drafted from through a pipeline with its [`excel.password`](workbooks.md#an-encrypted-workbook) declared, or by its path with `--password-env NAME`, the name of the environment variable that holds its password: either way the variable must be set, the password itself is never given on the command line, and the draft declares the key.

**Where the sheet table is,** when the guess looks in the wrong place:

| Flag | What it says |
|---|---|
| `--sheet NAME` | The sheet to draft from. Without it, the first sheet that seems to hold a table; the draft's comments name the others. |
| `--range CELLS` | The cells to look in, as `B:J` or `B15:D28`, for a sheet that holds several sheet tables. The draft declares it as `range`. |
| `--header ROW` or `--header FIRST:LAST` | The header's row on the sheet, as `3`, or its first and last rows, as `3:4`, when the guess takes a title or a row of data for the header. |

The preview under the draft shows the values of the first 10 rows of data and of the last 5 of each sheet, so that a summary row at the foot of a long sheet table is in sight: the draft drops a row only where it is told apart from data, and the foot is where a total that was not stands. `--records N` shows the first N in place of 10, `--all-records` every row, and `--table` shows the table, as on `scoot preview`. The guess is made from the first 1,000 rows of each sheet that hold a cell; the preview reads the whole workbook.

**The draft's `source`, `target` and `strategy` are blank,** so `validate` refuses it as it stands, with one problem for each. Fill them in, and the draft is a pipeline file.

[Load a workbook](../how-to/load-a-workbook.md) has the steps from a draft to a run.
