# How a workbook is read

For the person who writes a project's files: every key of the `excel` block and of a workbook's columns, how a sheet's rows and cells are read, what an encrypted workbook needs, and the number as shown. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

| Key of `excel` | Meaning |
|---|---|
| `sheet` | A sheet's name, or a pattern that exactly one sheet fits. Without it the sheet read is the one sheet of cells that is not hidden; hidden sheets are not counted, as a pattern does not count them. A workbook whose only sheet of cells is hidden reads that one. Two or more in sight, or none in sight and two or more hidden, fail the read: name the sheet |
| `sheets` | A pattern: every sheet that fits it is read, each as a sheet table of the same columns, and their rows are one file's. It may hold name parts, as `Budget - {department}`. Not with `sheet` |
| `excel_table` | The name of an Excel table (one made with Insert, Table): its cells are where scoot looks. The name is one in its whole workbook, so it says the sheet too, and `sheet` and `sheets` are not given with it |
| `named_range` | A defined name of the workbook: the cells it refers to are where scoot looks. It must refer to one block of one sheet's cells |
| `range` | Where on the sheet scoot looks: columns, as `B:J`, rows, as `4:20`, or cells, as `B4:J20`. At most one of `excel_table`, `named_range` and `range` is given |
| `password` | The password of an encrypted workbook, only ever as `{env: NAME}`. See [an encrypted workbook](#an-encrypted-workbook) |
| `header_rows` | How many rows the header is: 1 unless given, up to 10. `0` says the sheet table has no header, and every column is found by `column:` |
| `every_row_has` | Compulsory: a list of columns that every row of data holds. A row below the header with one of them blank fails the pipeline run, by its row number and the column, unless `drop_rows` drops it. An optional column cannot be listed |
| `drop_rows` | A list of texts. A row with a cell that reads like one is dropped, whichever column the cell is in, listed or not |
| `ends_at` | A text. The first row below the header with a cell that reads like it ends the table: that row and all below are not read. A sheet that never holds it fails the pipeline run |
| `ends_at_blank_row: true` | The table ends at the first blank row below a row of data. Not with `ends_at`. With neither, the table runs to the sheet's last row |
| `null_words`, `decimal_mark`, `thousands_mark`, `negative`, `symbols`, `formats` | As in the `csv` block ([How a column's values are written](column-values.md)) |
| `short_date` | How a text column shows a cell under Excel's short date, written in the letters of `formats` with a day, a month and a year and no time: `dd/MM/yyyy`. See [the number as shown](#the-number-as-shown) |

| Key of a column | Meaning |
|---|---|
| `header` | The column's header where it is not the column's name: a text, a pattern in Excel's wildcards, or a list of them for a header that changes from file to file |
| `column` | The column's letter on the sheet, as Excel names it: `H`, `AB`. With `header`, or the column's name, both must hold, which tells two columns of one header apart. On a column whose header cell is empty, or under `header_rows: 0`, the letter alone finds it |
| `optional: true` | A workbook whose header lacks the column still loads, and the column is NULL for its rows |
| `fill_down: true` | A blank cell takes the value of the nearest row of data above it that has one, as a sheet that writes a group's name once is read. A new value in a column clears those filled down to its right on the sheet: where a row starts a new region and its depot is blank, the depot is NULL and not the last region's |
| `heading_in` | The column is no cell of its row: it is the heading above the row's block. A heading is a row whose only filled cell, among the listed columns, is in the column named here. With `like`, only a text that fits that pattern is a heading. Without it every such row is one, a row of data that lost its other cells too: it is counted as a heading and `every_row_has` is never asked of it, so give `like` wherever the headings have a shape |
| `right_of` | The column is no cell of its row: it is the first filled cell to the right of the cell that reads like this text, in a row above the header. Every row of the sheet takes it |
| `serials: false` | On a date or a time: no stored number of the column is a date serial, so a number is read only as digits under `formats`, or fails |
| `short_date` | On a text column: the same as the block's, which it replaces for this column |

`format: excel` reads a sheet table from each `.xlsx` or `.xlsm` workbook: a header and the rows of data below it, wherever on the sheet they start. The `excel` block says which sheet or sheets, where on them to look, how deep the header is, and which rows are data. A workbook is laid out for a person, so scoot takes nothing for a row of data unasked.

```yaml
# part of a pipeline file
source: sales_share
files: branch-sales-*.xlsx
format: excel
excel:
  sheet: Sales ???-??
  every_row_has: [order_no, units]
  drop_rows: [Total *]
  ends_at: All shops
  null_words: ["-", "#N/A"]
columns:
  order_no: nvarchar(20)
  order_date: date
  channel: {type: nvarchar(20), optional: true}
  units: int
  net_sales: "decimal(18,2)"
target: staging.branch_sales
strategy: append
```

- **A text of `sheet`, `drop_rows` and `ends_at` is written in Excel's wildcards:** `*` is any run of characters, `?` is one, and `~` before either makes it that character. It must fit the whole of a cell's text or a sheet's name. Case does not count, nor the spaces around the text, and a run of spaces inside it is one space. So `Total` drops a row with a cell that reads `Total` and keeps an item called `Total Clean degreaser`, which `Total *` would drop.
- **A sheet named exactly is read even when hidden.** A pattern passes over hidden sheets, chart sheets and macro sheets, and must fit exactly one of the rest: none or two fails the pipeline run, listing the workbook's sheets.
- Naming a chart sheet or a macro sheet fails as not a sheet a pipeline can read.
- **The header is the first row that holds every listed column that is not optional,** each found by its header's name as [a CSV column is](data-files.md). Rows above it, titles and notes, are passed over. Where no row holds them all, the pipeline run fails, naming the columns that are lost and the row nearest to a header.
- A header cell that holds a number, as a year or a date over its column does, is read as the cell shows it ([the number as shown](#the-number-as-shown)): `2026`, `Nov-26`, `Mon`. A cell scoot does not show, an error and a boolean are no header.
- Where every column is found by its letter alone no row can be told to be the header, and `validate` asks for a header on one of them or for `header_rows: 0`.
- **A header over several rows is read as one text for each column,** its rows joined top to bottom with ` / ` between them: `Year to date / Actual / £000`. A merged cell counts for every column it covers, once, and an empty cell adds nothing, so a column whose header is one cell merged down three rows is found by that cell's text alone. Write the joined text in `header`, with wildcards for what changes: `"* 20?? / Actual / £000"`. The header is `header_rows` rows together that hold every listed column, and where rows just below would do as well the lowest such rows are taken, so a title that repeats the header's top row is not mistaken for it.
- Scoot reads the sheet's merged cells in a pass of its own before the rows, only when `header_rows` is above 1.
- **`excel_table`, `named_range` and `range` narrow where scoot looks.** The header is still found, rows are still dropped by `drop_rows` and the table still ends by `ends_at`, inside those cells; a cell outside them is not there.
- One row is left out unasked: the totals row of an Excel table read by `excel_table`, which the workbook itself marks and Excel does not treat as data. It is counted as a dropped row under the rule `totals_row`. The same cells read by `range` or `named_range` have no totals row, since nothing says which row is one: drop it there by name.
- A `column:` letter is the sheet's own, not counted from the range's first column, and one outside the range fails.
- A named range that is local to a sheet is found when `sheet` names that sheet, or when the workbook holds one name of it.
- **Several tables on one sheet load as several pipelines,** each with its own `range`, Excel table or named range, and its own target.
- **Every workbook must satisfy the sheet rule on its own.** A workbook with no sheet that `sheets` fits fails the pipeline run by name, listing its sheets, as one does where `sheet` fits none or two.
- `sheets` passes over hidden sheets, chart sheets and macro sheets, and a sheet it fits must hold the table: each needs its header.
- **A name part of `sheets` is a column,** declared as [a name part of `files`](file-columns.md) is: `nvarchar(450)` unless its entry gives a `type`, a `format` for a date and `nullable`. It stands in the target after the name parts of `files`. It is a row's, not a file's, so it never decides which files a `group_replace` reads.
- One name is used in `files` or in `sheets`, not both, and `sheet` takes no name part.
- A sheet's name that fits the pattern two ways fails, naming both readings.
- **A heading row is dropped unasked** and counted under `heading`. The heading above the first block may stand above the header. Rows take the heading nearest above them, and rows above the first heading take NULL.
- `fill_down` takes its value only from a row of data, never from a row that was dropped.
- **A rule about a sheet's rows looks at their cells,** so `every_row_has` and `heading_in` name columns found in the row: no file column, no name part, and no column of `heading_in` or `right_of`. `validate` says which it was.
- A `right_of` label that no row above the header holds fails the pipeline run.
- **Blank rows are dropped unasked, and so is the header where it is repeated,** as a sheet laid out for printing repeats it. A row is blank when every listed column is blank in it, and a cell is blank when it is not there or holds empty text or only spaces. A note beside the table does not make a blank row a row of data.
- **A row can take the name of its sheet and its own row number on it,** as [file columns](file-columns.md): an entry with `from: sheet_name` or `from: row_number`.
- A header of the sheet that is the name of a file column of the pipeline fails the pipeline run.
- **A hidden row, a row a filter has hidden and a hidden column are loaded.** How a sheet is shown is not what it holds. [`scoot preview`](previewing-a-data-file.md#preview-a-workbook) says which were.
- **The rows dropped are counted** on each file's log line, in all and for each rule: `blank`, `repeated_header`, `heading` where a column has `heading_in`, `drop_rows: <text>` for each text, and `totals_row` where an Excel table has a totals row.
- Rows above the header and below the table's end are not counted, and the counts of a workbook's sheets are added together.

A cell holds a stored value of a kind, and scoot converts that, not what the cell shows:

| A cell that holds | Loads as |
|---|---|
| Text | The text, converted as a CSV field of the same text is, by the same keys. In a text column the spaces around it are dropped |
| A number, in a number column | The number, as Excel would show it in full: its first 15 significant digits. A whole-number or `decimal` column refuses a number of 16 digits or more, which Excel itself cannot hold |
| A number, in a date or time column | A date serial, counted in the workbook's own date system, 1900 or 1904. Day 0 and day 60 of the 1900 system, which are no dates, fail. `serials: false` turns this off. A number of digits that fits one of the column's `formats`, such as `20261227` under `yyyyMMdd`, is read that way, and a number that is both a serial and such digits, with different results, fails |
| A number, in a column with `duration` | The stored fraction of a day in the column's unit, where the cell has a time format such as `[h]:mm`. Any other number fails |
| A number, in a `bit` column | 1 or 0, nothing else |
| A number, in a text column | [The number as shown](#the-number-as-shown): the text the number makes under its cell's number format, such as `0010442` for 10442 under `0000000` |
| TRUE or FALSE | A `bit`, or the text `TRUE` or `FALSE` in a text column. It fails in any other |
| A date written as ISO text by a strict workbook | A date or a time. In a text column, the date as its cell's number format shows it |
| An error, such as `#N/A` | A failure, unless the error is one of `null_words`, where it is NULL |
| A formula | The value Excel saved with it, as any other cell. A formula with no saved value fails: open the workbook in Excel and save it |
| Nothing | NULL |

- **A null word is matched against a number as its plain digits,** so `null_words: ["0"]` makes a stored 0 NULL in every column. It is never matched against the number as shown: a 0 that an accounting format shows as `-` loads as the text `-` in a text column, and is not NULL where `-` is a null word.
- The words are the whole block's, and no column has null words of its own.
- **A file that is no workbook fails the pipeline run,** and so does one that is cut short and an `.xls` or `.xlsb` file, each by name. The target is untouched.

## An encrypted workbook

A workbook that asks for a password when it is opened is encrypted.

[Load an encrypted workbook](../how-to/load-an-encrypted-workbook.md) has the key in a pipeline file.

- **The password is a secret, like a source's.** A literal is refused. `scoot validate` lists the variable with the project's others, `scoot doctor` checks that it is set (`env_var_set`), and its value is replaced with `***` in everything scoot prints. It is never written to scoot's records.
- **The value is used to the byte.** A space or a line break at its end is part of the password, and the workbook then does not open. A secret read from a mounted file often ends in a line break: take it off where the variable is set.
- **A run refuses the variable unset or empty before it reads anything,** as it does a source's: `the environment variable PAYROLL_WORKBOOK_PASSWORD must be set and not empty`.
- Only a selected pipeline's variable is needed.
- **One password opens every workbook of the file set.** A workbook it does not open fails the pipeline run.
- **A workbook that is not encrypted is read as it is,** with a password declared or without.
- **With no `password`, scoot tries the fixed password Excel itself uses** for a workbook that is encrypted and opens without a prompt, which is what protecting a workbook's structure can leave. Such a workbook needs no key.
- A declared password that does not open a workbook is followed by that fixed password before the run fails, so a file set under one `password` may hold such a workbook too.
- **Both of Excel's schemes are read:** the one Excel 2007 writes and the one every later Excel writes, Excel for Mac included.
- The workbook is decrypted in memory and never written to disk, so an encrypted workbook takes about twice its size in memory. One over 1 GiB is refused. **Its rows are not written to disk either:** a pipeline that declares `excel.password` is run, previewed and drafted with nothing spilled to `SCOOT_TEMP_DIR`, so its rows must fit in memory with the load, and a pipeline run they do not fit in fails with `extract_failed`, or at the stage that ran out, with a message that says to raise `SCOOT_MEMORY_LIMIT`.
- What the operating system writes to its swap is outside scoot.
- A pipeline that declares no `password` and whose workbook opens with Excel's fixed one is run as any other: its rows may be spilled.
- **Protecting a sheet or a workbook's structure is not encryption** where the workbook still opens without a password: it is read like any other.

A workbook that does not open fails the pipeline run with `extract_failed`, and the target is untouched. There are four ways, each with its own sentence after the data file's name:

| What is wrong | The failure says |
|---|---|
| The pipeline declares no password | `the workbook is encrypted, and no password is declared for it: excel.password declares one, as {env: NAME}` |
| The password is not the workbook's, or the variable's value ends in a line break or a space, as a secret mounted from a file often does | `the workbook is encrypted, and the declared password does not open it: the value of excel.password's variable is used as it is, and a line break or a space at its end is part of it` |
| The workbook is encrypted some way scoot does not read, such as rights management or the RC4 of old Office versions | `the workbook is encrypted by a scheme scoot does not read:` and the scheme's name |
| The file is damaged or cut short | `the encrypted workbook is damaged, in` the place, and what was found there |

`scoot preview` reports each of the four in the same words, and opens a workbook with the same password, also where the pipeline declares no columns yet.

## The number as shown

A text column loads, from a cell that holds a number, the text the number makes under the cell's number format. Excel has no single answer for what a cell shows: the same workbook shows `12/27/2026` on one machine and `27/12/2026` on another. Scoot renders the number itself, one fixed way, so a pipeline run loads the same text wherever it runs, and it fails where the workbook leaves the reading to the machine that opens it.

| The cell's number format | A text column loads |
|---|---|
| A format with a code, such as `0000000`, `#,##0.00` or `d mmm yyyy` | The number as the code is written, with `.` and `,` as the code has them and month and weekday names in English: `0010442`, `1,200.50`, `2 Nov 2026` |
| General, or none | The stored number in plain digits, at its first 15 significant digits, whatever the column's width: `9312350001234`, where a narrow cell shows `9.31235E+12`. An exponent appears only for a number of more than 20 digits before or after the point |
| Excel's short date, the built-in formats 14 and 22 | A failure that names the cell, until `short_date` says how the date is written. Format 14 is then shown as `short_date`, and format 22 as that date, a space and the time as `H:mm` |
| Excel's long date or time, a format with the tag `[$-F800]` or `[$-F400]` | A failure that names the cell, with `short_date` or without |
| A format scoot cannot show exactly | A failure that names the cell and the format: a fraction (`# ?/?`), a `[DBNum]` format, an era year, a month or weekday name under a tag of a language other than English, and a built-in format that Excel shows by the viewer's language or currency (ids 5 to 8, 27 to 36, 42, 44 and 50 to 58) |

```yaml
# part of a pipeline file
excel:
  every_row_has: [order_no]
  short_date: dd/MM/yyyy
columns:
  order_no: nvarchar(10)                               # 10442 under 0000000 loads as 0010442
  raised: nvarchar(10)                                 # a short date loads as 02/11/2026
  logged: {type: nvarchar(20), short_date: d.M.yyyy}   # this column's own: 2.11.2026 12:00
  despatched: date                                     # a date column takes the cell whatever its format
```

- **A date column takes the cell whatever its format,** and a number column the stored number. `short_date` is for a column you want as text. Only a text column takes it, and `validate` refuses it on any other, on a CSV column, and where it holds a time or lacks a day, a month or a year.
- **A format the workbook defines itself is shown as its code is written,** even when the code is the one a built-in format has: a custom `mm-dd-yy` loads `11-02-26`. Only the built-in formats 14 and 22 are the short date of whoever opens the workbook.
- **Padding and fill show nothing, and the text is trimmed.** The `_` and `*` of an accounting format add no character, so a cell that shows ` $1 ` loads `$1`.
- **A format that hides the value loads empty text,** not NULL: a zero under `0;;;@`.
- **A negative number that rounds to zero keeps its sign,** `-0.00`, and serial 60 of the 1900 date system shows `29/02/1900` under a date format.
- A negative number under a date format fails, where Excel shows `########`.
- Tested in part: [what is tested](what-is-tested.md#the-number-as-shown). Look at a column of an unusual format with `scoot preview` before you rely on it.
- **Only a number is shown through its format.** A cell of text loads its text, and TRUE or FALSE loads as that word.
- **The texts of `drop_rows`, `ends_at`, `like` and `right_of` are matched against a cell of text, and against a boolean and an error as shown** (`TRUE`, `#N/A`), as a null word is, so `drop_rows: ["#N/A"]` drops a row that holds that error. They are not matched against a number or a date, which is not read as its cell shows it.
- **[`scoot preview`](previewing-a-data-file.md#preview-a-workbook) shows each number as a run would load it,** and marks a cell under Excel's short date, long date or time.
