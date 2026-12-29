# Load a workbook

For the author who's been sent a workbook laid out for people to read: a pipeline that loads its table and leaves out its title, its subtotals and its total row.

You'll need:

- A scoot project whose [environment](../reference/project-file.md) connects to your SQL Server.
- A folder that the machine scoot runs on can read, with its path in the variable `SALES_SHARE_ROOT`. Here it is the folder that holds `workbooks`.
- The workbooks in it. Here they are Adventure Works' sales by territory, one `.xlsx` file for each year: `workbooks/sales-by-territory-2022.xlsx` to `workbooks/sales-by-territory-2025.xlsx`. They were made from Microsoft's Adventure Works for this guide; yours are your own.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

Each of these has one sheet. A title, two lines and an empty row stand above the header, a subtotal row follows each territory, and a row `Grand total` ends the sheet.

## Write the source

```yaml
# sources/sales_share.yaml
type: local
root: {env: SALES_SHARE_ROOT}
```

## Have scoot draft the pipeline

Give `scoot suggest` the path of one workbook. It needs no project and writes no file: it prints a draft, and under it what a run would read through that draft. Your shell fills in `SALES_SHARE_ROOT` here, so set it there as well as where the project reads it.

```sh
scoot suggest "$SALES_SHARE_ROOT/workbooks/sales-by-territory-2024.xlsx" --table
```

The draft comes first:

```text
$ scoot suggest "$SALES_SHARE_ROOT/workbooks/sales-by-territory-2024.xlsx" --table
# A draft by scoot suggest from sales-by-territory-2024.xlsx, sheet "Sales by territory".
# Every line is a guess, made once: check it against the preview below.
source:
files: sales-by-territory-2024.xlsx
format: excel
excel:
  every_row_has: [territory]  # filled on every row of data in this file
  drop_rows: [Grand total]
columns:
  territory: nvarchar(30)
  month: date
  orders: int
  subtotal: float
  tax: float
  freight: float
  total_due: float
target:
strategy:
```

## Check the draft against its preview

The draft is a guess, and the only one scoot makes, so read the preview under it before you keep a line. It found the header in row 5 and dropped the grand total. Then look at the last row it read:

```text
    135  United Kingdom total  NULL        1535  3.6416197164e+06  331898.5073  103718.3166  4.0772365403e+06
```

That's a subtotal, read as a row of data, and there's one for each territory: the preview says `130 rows of data read` where the sheet has 120. A summary row that doesn't say exactly `Total` is what a draft most often gets wrong. [Drafting a pipeline for a workbook](../reference/drafting-a-workbook.md) lists the others.

## Write the pipeline

Copy the draft into a pipeline file, fill in its three blank lines and put right what it got wrong:

```yaml
# pipelines/sales/sales_by_territory.yaml
source: sales_share
files: workbooks/sales-by-territory-{year}.xlsx
format: excel
excel:
  every_row_has: [territory, month]
  drop_rows: ["* total"]
columns:
  territory: nvarchar(50)
  month: date
  orders: int
  subtotal: "decimal(19,4)"
  tax: "decimal(19,4)"
  freight: "decimal(19,4)"
  total_due: "decimal(19,4)"
  year: int
target: staging.sales_by_territory
strategy: group_replace
group_by: [year]
```

Four things changed, and here's why:

- **`drop_rows: ["* total"]`** drops every row with a cell that ends in ` total`, the grand total among them. The `*` is Excel's wildcard.
- **`month` joined `every_row_has`.** A subtotal has no month, so one that slips past `drop_rows` in next year's file fails the run instead of loading.
- **The money columns are `decimal(19,4)`,** where the draft said `float`, and `territory` has room for a longer name than this file's.
- **`{year}` in `files` reads every year's workbook,** and makes the year a column. Under `group_replace` by `year`, a workbook that comes again with more months in it replaces that year's rows and no others.

## Preview the pipeline

```sh
scoot preview sales_by_territory --table
```

It reads the newest matching workbook, here 2025's, through the pipeline as you wrote it. Look for these two lines:

```text
Sheet "Sales by territory": 58 rows of data read. The header is row 5. The table ends at row 74, where the sheet ends.
Rows dropped, by rule: drop_rows: * total 11.
```

Ten subtotals and one grand total are 11. Under the rows of data, `Rows not read, by reason` gives the row number of each, so you can see that no row of data went with them. To preview another year's workbook, add `--file workbooks/sales-by-territory-2024.xlsx`.

## Run it

```sh
scoot run --select sales_by_territory
```

The run logs a line for each workbook with the rows it read and the rows it dropped, and the pipeline's closing line says how many rows the target has. To check it against the sheet, add up `orders` for 2024 in the target. It comes to 14,244, the workbook's own grand total:

```sql
SELECT SUM(orders) FROM staging.sales_by_territory WHERE year = 2024;
```

Run it again when a workbook arrives or comes again. A new year's file loads, a changed one replaces its year, and with neither the run says `no new data file` and changes nothing.

## If your workbook isn't quite like this

- **The draft looked at the wrong sheet or the wrong rows.** `scoot suggest` takes `--sheet`, `--range` and `--header` to say where the sheet table is: [scoot suggest](../reference/scoot-suggest.md).
- **A note or a sign-off stands below the sheet table.** End it with `ends_at` or `ends_at_blank_row`: [How a workbook is read](../reference/workbooks.md).
- **The workbook asks for a password.** [Load an encrypted workbook](load-an-encrypted-workbook.md).
- **It's an `.xls` or `.xlsb` file.** Scoot reads `.xlsx` and `.xlsm` only, so save it as one of those.
