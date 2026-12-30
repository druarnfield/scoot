# Load an encrypted workbook

For the author whose workbook asks for a password when it's opened: the key that gives scoot the password, and how to draft, preview and run with it.

You'll need:

- A scoot project whose [environment](../reference/project-file.md) connects to your SQL Server.
- A folder that the machine scoot runs on can read, with its path in the variable `SALES_SHARE_ROOT`. Here it is the folder that holds `workbooks`.
- The workbook in it. Here it is Adventure Works' pay rates, `workbooks/pay-rates.xlsx`: one sheet, with a title, a line and an empty row above the header.
- The workbook's password in the variable `PAY_RATES_PASSWORD`, exactly as it is typed into Excel. A line break or a space at its end counts as part of it. With the image, `PAY_RATES_PASSWORD` goes in the env file, since scoot reads it inside the container.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

## Write the source

```yaml
# sources/sales_share.yaml
type: local
root: {env: SALES_SHARE_ROOT}
```

## Have scoot draft the pipeline

`scoot suggest` opens the workbook when you name the variable that holds its password. The password itself never goes on the command line. Your shell fills in `SALES_SHARE_ROOT` here, so set it there as well as where the project reads it.

```sh
scoot suggest "$SALES_SHARE_ROOT/workbooks/pay-rates.xlsx" --password-env PAY_RATES_PASSWORD --table
```

The draft already has the key, as a reference to your variable:

```text
$ scoot suggest "$SALES_SHARE_ROOT/workbooks/pay-rates.xlsx" --password-env PAY_RATES_PASSWORD --table
# A draft by scoot suggest from pay-rates.xlsx, sheet "Pay rates".
# Every line is a guess, made once: check it against the preview below.
source:
files: pay-rates.xlsx
format: excel
excel:
  password: {env: PAY_RATES_PASSWORD}
  every_row_has: [employee]  # filled on every row of data in this file
columns:
  employee: int
  rate_change_date: date
  hourly_rate: float
  pay_frequency: int
target:
strategy:
```

Check it against the preview under it, as for any workbook: [Load a workbook](load-a-workbook.md#check-the-draft-against-its-preview). Here the preview says `316 rows of data read`, and its last row is row 320 of the sheet.

## Write the pipeline

Give the password in the `excel` block, as a reference to an environment variable. Scoot refuses a password written in the file.

```yaml
# pipelines/people/pay_rates.yaml
source: sales_share
files: workbooks/pay-rates.xlsx
format: excel
excel:
  password: {env: PAY_RATES_PASSWORD}
  every_row_has: [employee, rate_change_date]
columns:
  employee: int
  rate_change_date: date
  hourly_rate: "decimal(19,4)"
  pay_frequency: tinyint
target: staging.pay_rates
strategy: full
```

This workbook is the whole table each time it comes, so the strategy is `full`: every run replaces the target with what the file holds.

## Preview it, then run it

```sh
scoot preview pay_rates --table
scoot run --select pay_rates
```

The preview says `Sheet "Pay rates": 316 rows of data read. The header is row 4.` The pipeline's closing line says it created the target with 316 rows, from 1 data file.

The run also logs a line you won't see for other workbooks: it holds the rows of a pipeline with `excel.password` in memory and never writes them to disk. A large encrypted workbook therefore needs memory for all its rows: [An encrypted workbook](../reference/workbooks.md#an-encrypted-workbook).

## If the workbook doesn't open

- **`the environment variable PAY_RATES_PASSWORD must be set and not empty`.** The run stopped before it read anything. Set the variable where scoot runs; `scoot doctor` checks that it's set.
- **`the declared password does not open it`.** The value isn't the workbook's password, or it ends in a line break or a space, as a secret mounted from a file often does. Take the ending off where the variable is set.
- **`no password is declared for it`.** The pipeline has no `excel.password`, or you gave `scoot suggest` a path without `--password-env`.

`scoot preview` reports these in the same words, so you can sort them out before a run. [An encrypted workbook](../reference/workbooks.md#an-encrypted-workbook) has every rule of the password, and what else a workbook that doesn't open says.
