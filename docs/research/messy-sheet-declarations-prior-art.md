# How other tools let an author say where the table is on a messy sheet

Research for ticket #338 on map #333. Read on 26 December 2026.

Every claim carries one of two marks:

- **[read]** I read it on the page linked beside it. Quoted words are quoted from that page.
- **[inferred]** My own conclusion from what I read. No page says it.

Where I could not find a primary source, the gap is listed in the last section. Nothing here was run.

## The short answer

1. Every tool lets the author name a **sheet**. Most let the author give a **cell range** (`A3:H5`, `Sheet1!A1:E10`). That is the one declaration all of them share. [read, see each tool below]
2. Few go further. Below the range, the declarations are thin: a header yes/no, how many rows to skip, which words mean null, a type per column. Only pandas and Power Query let the author say "the header is two rows" or "fill this column down". [read]
3. **Nobody lets the author say "the table ends where the word Total appears" or "drop the rows that say Subtotal" as a declaration.** In Power Query that is a step of code (`Table.Skip` with a condition, row filters). In pandas it is a function you pass (`skiprows=lambda ...`). In readxl it is left to R code after the read. [read for the Power Query and pandas forms; inferred that this is "left to code" for the others, because their docs list no such option]
4. **Type guessing is the main source of complaints.** Every tool that guesses does so from the first few rows or the first data row, and a column that looks right in the sample goes wrong later. [read, see "What users complain of"]
5. **What a tool shows the author is mostly a preview of the result, not a statement of what it decided.** The best examples name the cell that did not fit (readxl's warnings) or label which part of the sheet it picked (Power Query's suggested tables). [read]
6. The declarations that read best to a non-programmer are plain words and plain addresses, not functions. See "Which read best" below. [inferred, a judgment]

## What "messy" means here

The map's Notes list the messes: a table that does not start at A1, titles above and footers below, headers over several rows with merged cells, total/subtotal/section/repeated-header/blank rows inside the data, fill down, mixed types, dates as text or as serials, error cells, a formula's saved value, a sheet picked by name or pattern, a named range or an Excel table, files that drift month to month, several tables on one sheet, password-protected workbooks. Unpivoting, forms, colour and recalculation are out of scope. [read, issue #333]

## Tool by tool

### DuckDB `read_xlsx`

Source: [DuckDB Excel extension docs](https://duckdb.org/docs/2.0/core_extensions/excel.html). The page the map's tool would replace is the extension; the map excludes using it, but its declarations are the closest prior art for a DuckDB-shaped call.

What the author can declare [read]:

| Option | Meaning, from the page |
| --- | --- |
| `sheet` | The sheet to read. Default: the first sheet. |
| `range` | Cells to read, "in spreadsheet notation (e.g., `A1:B2`)". |
| `header` | Whether the first row holds column names. Default: inferred. |
| `stop_at_empty` | Stop at an empty row. Default `true` without a range, `false` with one. |
| `all_varchar` | Read every cell as text. |
| `empty_as_varchar` | Type empty cells as text, not number, when inferring. |
| `ignore_errors` | Replace cells that cannot be cast to the inferred type with NULL. |

Example, the only one on the page [read]:

```sql
SELECT * FROM read_xlsx('test.xlsx', header = true);
```

What it guesses [read]: the header; the sheet; the range; the types. Types are guessed from "the first data row after the header" (no range) or "the second row of the range" (range given). Dates, times and booleans are guessed from the cell's format. The page itself warns: "If the first data row isn't representative (e.g., it has empty cells)", work around it with `ignore_errors` or `empty_as_varchar`.

What it does not offer [read, as absent from the page's option table]: skipping rows at the top or bottom, per-column types, null words, a named range or Excel table, a password, fill down, multi-row headers.

How it shows the author what it would read [read, as absent]: the page describes no preview or dry run. A user would run the SELECT.

Complaints, all open with no maintainer reply on the page when I read them [read]:

- [#69](https://github.com/duckdb/duckdb-excel/issues/69): types come from the first data row. If it has empty cells those columns become DOUBLE, and later text fails to convert, or becomes NULL under `ignore_errors`. Workaround `all_varchar` turns every column to text.
- [#84](https://github.com/duckdb/duckdb-excel/issues/84): asks for a per-column type override, `read_xlsx(file.xlsx, columns={'Age': INTEGER, 'Name': VARCHAR})`. A commenter says forcing `all_varchar` "is not desirable when we have numeric columns".
- [#88](https://github.com/duckdb/duckdb-excel/issues/88): asks for `skip_rows_top` and `skip_rows_bottom`. The reporter calls `range` a poor workaround: it "requires you to know how many rows there are", "returns 16384 columns" and "uses extreme amounts of memory".
- [#77](https://github.com/duckdb/duckdb-excel/issues/77): `empty_as_varchar` does not work when cells have borders (the column is still typed DOUBLE).
- The issue list also shows [#112](https://github.com/duckdb/duckdb-excel/issues), [#104](https://github.com/duckdb/duckdb-excel/issues) (date serials off by one day before 1900-03-01, and the 1904 date system ignored) and #113 (a text 0.07 returned as 7.00000000000007E-2). I read the titles only, not the threads. [read, titles only]

### pandas `read_excel`

Source: [pandas.read_excel](https://pandas.pydata.org/docs/reference/api/pandas.read_excel.html).

What the author can declare [read]: `sheet_name` (name or position, or a list, or all); `header` (a row number, or a list of rows "combined into a `MultiIndex`"); `names`; `usecols` (letters like `"A:E"`, or names, or a function); `skiprows` (a number, a list of rows, or a function); `nrows`; `skipfooter`; `dtype` per column; `converters` (a function per column); `na_values` (words, per column if a dict); `keep_default_na`; `parse_dates`, `date_format`.

Example, from the page [read]:

```python
pd.read_excel("report.xlsx", sheet_name="Q3", header=[0, 1], index_col=0,
              usecols="A:E,G", skiprows=[0, 2], nrows=50,
              na_values=["-", "n/a"], parse_dates=["Date"], date_format="%Y-%m-%d")
```

What it guesses [read]: types, when `dtype` is not given. The default null words are a long list, among them `''`, `'#N/A'`, `'NA'`, `'NULL'`, `'n/a'`, `'nan'`, `'null'`. A `dtype` "does not change how missing values are parsed". Unparsable dates: "the entire column or index will be returned unaltered as an object data type", and the page's advice is "just change their type in Excel to 'Text'".

Where it is weak for a messy sheet [read]: no named range or Excel table; no stop condition except `nrows` and `skipfooter` counts; fill down only as a side effect of `index_col` on merged cells ("Missing values will be forward filled to allow roundtripping with `to_excel`"). The multi-row header comes with a trap: for a list `header`, "the row after the last header row is expected to hold the index name(s)... A file lacking this separator row can lose its first data row".

Complaints [read]: [pandas #59186](https://github.com/pandas-dev/pandas/issues/59186): a column of mixed text and dates comes back as different Python types depending on the engine (`datetime.datetime` with openpyxl, `Timestamp` with calamine). Closed as completed in December 2025. Searching also turned up a feature request that a text-typed column of digits is read as a number and loses leading zeros, and a report that a cell showing 121 is read as 121.0. I saw those only in a search summary, not the issue pages. [inferred from a search summary, unconfirmed]

How it shows the author what it read: it returns a table; the author prints it. No statement of what was decided. [inferred, nothing on the page]

### R: readxl

Sources: [read_excel](https://readxl.tidyverse.org/reference/read_excel.html), [cell specification](https://readxl.tidyverse.org/reference/cell-specification.html), [cell and column types](https://readxl.tidyverse.org/articles/cell-and-column-types.html).

What the author can declare [read]: `sheet` (name or position); `range` (takes precedence over `skip`, `n_max` and `sheet`, and is "interpreted strictly, even if the range forces the inclusion of leading or trailing empty rows or columns"); `col_names`; `col_types` (one entry per column: skip, guess, logical, numeric, date, text, list); `na` (words for missing); `trim_ws`; `skip`; `n_max`; `guess_max`; `password` (for encrypted `.xlsx`).

Examples [read]:

```r
read_excel(datasets, range = "C1:E7")
read_excel(datasets, range = "mtcars!B1:D5")       # sheet inside the range
read_excel(datasets, range = cell_rows(102:151), col_names = FALSE)
read_excel(path, col_types = c("text", "numeric", "date", "skip"), na = c("", "??"))
```

(The last line is my composition from the argument descriptions; the first three are on the pages.)

What it guesses [read]: types from the Excel cell types, not the values: "empty < boolean < numeric < text". Guessing "is fixed once it has checked `guess_max` rows" (the default is `min(1000, n_max)`). A column of empty cells becomes logical. Datetimes are read as UTC.

What it shows the author [read]: warnings that name the cell and what it found, for example `Expecting numeric in A8 / R8C1: got 'cabbage'` and `Coercing text to numeric in A6 / R6C1: '123456'`. It still coerces and carries on, so the run does not fail. The page's remedy for rows around the table is to set the data area: "Non-data rows above and below the main data rectangle are causing all the columns to import as character."

Not supported [read]: the pages do not list named ranges or Excel tables; a [Posit forum thread](https://forum.posit.co/t/excel-named-ranges/103278) says it "does not appear to support Excel 'named' ranges" and the answer there is another package.

### R: tidyxl and unpivotr

Sources: [tidyxl](https://nacnudus.github.io/tidyxl/), [unpivotr](https://nacnudus.github.io/unpivotr/).

These two tools are for sheets that are not tables. Their approach differs from the others [read]: `xlsx_cells()` returns one row per cell with its address, row, column, whether it is blank, its data type, typed value columns (`numeric`, `date`, `character`, `logical`, `error`), its formula text and its format. `xlsx_names()` lists defined names with an `is_range` flag. The author then writes R to say which cells form the table. `unpivotr` helps with that: `behead()` moves header cells into columns by compass direction, `partition()` "splits a sheet containing several tables into pieces", `rectify()` shows the cells as a grid for review.

Example from the unpivotr page [read]:

```r
y %>%
  behead("up-left", "sex") %>%
  behead("up", "life-satisfication") %>%
  behead("left-up", "qualification") %>%
  behead("left", "age-band")
```

What this says for scoot [inferred]: these tools handle several tables on a sheet and multi-level headers, but only as code. Their value is the cell-per-row model (a cell has an address, a type and a "blank" flag), not the declaration. The compass-direction idea is built for unpivoting, which the map rules out. tidyxl's page does not mention merged cells [read, as absent].

### Power Query (Excel, Power BI)

Sources: [Excel connector](https://learn.microsoft.com/en-us/power-query/connectors/excel), [Excel.Workbook](https://learn.microsoft.com/en-us/powerquery-m/excel-workbook), [Table.Skip](https://learn.microsoft.com/en-us/powerquery-m/table-skip), [Table.PromoteHeaders](https://learn.microsoft.com/en-us/powerquery-m/table-promoteheaders), [Table.FillDown](https://learn.microsoft.com/en-us/powerquery-m/table-filldown), [Table.TransformColumnTypes](https://learn.microsoft.com/en-us/powerquery-m/table-transformcolumntypes), [data profiling](https://learn.microsoft.com/en-us/power-query/data-profiling-tools), [UI](https://learn.microsoft.com/en-us/power-query/power-query-ui).

The model is a list of steps, each an M function. The author declares by adding steps, mostly by clicking buttons. The workbook function opens the file and gives a table of sheets, tables and names; the author picks one:

```powerquery
Excel.Workbook(File.Contents("C:\Book1.xlsx"), null, true){[Item="Sheet1"]}[Data]
```
[read, Excel.Workbook page]

The steps for the messes, each one a documented function [read]:

| Mess | Step |
| --- | --- |
| Titles above | `Table.Skip(table, 2)`, or `Table.Skip(table, each [Price] > 25)` which "skips rows that meet the condition until a row does not meet it" |
| Header row | `Table.PromoteHeaders(table)`. By default "only text or number values are promoted"; `PromoteAllScalars = true` promotes dates and others using a culture |
| Fill down | `Table.FillDown(table, {"Place"})`, which "propagates" the previous cell "to the null-valued cells below" |
| Types | `Table.TransformColumnTypes(Source, {{"Date", type text}, {"Value", Percentage.Type}}, "de-DE")`. A column named that does not exist "raises an error", unless `MissingField.UseNull` or `MissingField.Ignore` is given |
| Dimension wrong in the file | `Excel.Workbook(..., [DelayTypes = true, InferSheetDimensions = true])` |

The docs name the Excel connector's own item kinds (a sheet, plus tables and defined names) in the sense that `Excel.Workbook` returns a table with `Item`, `Kind` and `Data` columns. I did not find the page that lists the kinds, so which kinds exist is [inferred from the `Item` and `Data` fields used in the example]; the claim that Power Query can pick an Excel table or defined name is not established here.

What it guesses [read]: a header (on the connect step, unless `UseHeaders` is set); **suggested tables**: for a sheet with data in `A1:C5`, `D8:E10` and `C13:F16`, "the Power Query navigator creates two lists. The first list contains the entire workbook sheet, and the second list contains three suggested tables." Types: the docs I read do not say how the automatic Changed Type step picks types. The page for promote headers returned an error, so that is [not established].

How it shows the author what it would read [read]: a data preview after every step; an Applied Steps list where the author can click a step and see the table at that point; column quality bars (valid, error, empty); column distribution. "By default, Power Query performs this data profiling over the first 1,000 rows of your data", switchable to the whole set. A cell that cannot convert shows as an error in the column.

Complaints and limits, from the docs [read]:

- `UseHeaders` "converts numbers and dates to text using the current culture, and thus behaves differently when run in environments with different operating system cultures". Microsoft recommends `Table.PromoteHeaders` instead. This is a header that changes meaning between machines.
- Wrong dimension metadata in the file means "some of the data isn't loaded", with no error. The docs say to unzip the file and read the `<dimension>` tag to diagnose it.
- "If the sheet changes enough, the table might not refresh properly" for a suggested table.
- The legacy `.xls` reader looks at "the first eight rows to determine the data types" and returns null for later values that do not match. (Not relevant to `.xlsx`, but it is a clear case of a guess from a sample.)
- "Power Query Online doesn't support password-protected Excel files."
- Numbers: 0.049 shows as 0.049000000000000002 because that is what is stored in the file.

For scoot's messes [inferred]: Power Query handles every one of them, but through a sequence of steps the author builds by clicking. The steps are not a plain declaration. They run in order and cannot be read as one statement.

### Azure Data Factory (the Excel dataset)

Source: [Excel format in Azure Data Factory](https://learn.microsoft.com/en-us/azure/data-factory/format-excel). This is the closest thing I found to a data-load tool whose Excel declaration is a small set of named properties.

Example, from the page [read]:

```json
"typeProperties": {
    "location": { "type": "AzureBlobStorageLocation", "container": "containername", "folderPath": "folder/subfolder" },
    "sheetName": "MyWorksheet",
    "range": "A3:H5",
    "firstRowAsHeader": true
}
```

Declarations [read]: `sheetName` or `sheetIndex` (one required); `range`; `firstRowAsHeader` (default false); `nullValue` (default empty string); `compression`. The `range` rules are the clearest I found:

- not given: "reads the whole worksheet as a table from the first non-empty row and column"
- `A3`: "reads a table starting from the given cell, dynamically detects all the rows below and all the columns to the right"
- `A3:H5`: "reads this fixed range as a table"
- `A3:A3`: "reads this single cell"

The page gives no type declarations and says nothing about guessing types; the author maps types in a later step. [read, as absent] Files can be chosen by wildcard path, and the file name can be added as a column; files can be filtered by last-modified time. [read] Protected workbooks: "Mapping data flow doesn't support reading protected Excel files". The copy activity "must load the entire file into memory"; files over about 100 MB are a problem there. [read]

### Databricks Excel reader

Source: [Databricks Excel docs](https://docs.databricks.com/aws/en/query/formats/excel).

```python
df = (spark.read
       .option("headerRows", 1)
       .option("dataAddress", "Sheet1!A1:E10")
       .excel(<path to excel directory or file>))
```
[read]

`dataAddress` takes a sheet and a range together, `Sheet1!A1:E10`. Limits [read]: password-protected files not supported; "Only one header row is supported"; "Merged cells populate only the top-left cell; the other cells are NULL"; Strict OOXML not supported; macros in `.xlsm` do not run.

### AWS Glue DataBrew

Source: [ExcelOptions](https://docs.aws.amazon.com/databrew/latest/dg/API_ExcelOptions.html). Three declarations only [read]: `HeaderRow` (the first row is the header, else names are generated), `SheetIndexes`, `SheetNames`. No range, no skip rows, no types.

### Airbyte File source

Source: [Airbyte File source](https://docs.airbyte.com/integrations/sources/file).

The author passes "Reader Options" as a JSON string. The page says the reader is based on Pandas IO tools and the options depend on the file format. Its examples are for CSV and JSON: `{"sep": "\t", "header": null}`, `{"dtype":"string"}`, `{"dtype" : {"column name": "string"}}` [read]. For Excel the page has one line in its changelog: "Added reader options: skiprows & header for Excel files." [read] It lists Excel and Excel Binary Workbook as supported formats, gives one table per file, and says nothing on the page about picking a sheet or a range. [read, as absent]

[Inferred]: the option names for Excel are probably those of pandas `read_excel`, because the page says options come from pandas. No Airbyte page says so for Excel, so a sheet name option may or may not exist. I could not reach the Airbyte forum threads I found by search (the host did not resolve), so I report only their titles: one is about "Excel files with multiple sheets", two about skipping lines in Excel files. [read, titles only, from a search]

### Fivetran

Sources: [Google Sheets connector](https://fivetran.com/docs/connectors/files/google-sheets), and a [community post asking for an Excel connector](https://support.fivetran.com/hc/en-us/community/posts/4412998622487-New-Connector-Excel-connector-similar-to-google-sheets-connector) seen in search results.

I found no Fivetran documentation page for an Excel file connector with options (the SharePoint page I tried returned a 404). What I did read is the Google Sheets connector, because it has the nearest idea to scoot's: [read]

- It "syncs data from a specific named range in your file to a single destination table".
- "If you change the name of your named range, the connection will break."
- A column whose first cell is blank is ignored.
- Types are guessed from the whole column, and later syncs can only widen a type, not narrow it. Only ISO 8601 text becomes a date; "Everything else is interpreted as STRING".

[Inferred]: Fivetran's declaration for a messy sheet is "name the range in the source file". The author edits the workbook, not the connector.

## Which messes each tool handles

Marks: **D** = the author can declare it with an option; **C** = only with code, steps or a function; **-** = no way found in the docs I read; **?** = not established.

| Mess | DuckDB | pandas | readxl | Power Query | ADF | Databricks |
| --- | --- | --- | --- | --- | --- | --- |
| Table not at A1, titles above | D `range` | D `skiprows`, `usecols` | D `range`, `skip` | C `Table.Skip` | D `range` | D `dataAddress` |
| Footer below | D `range` (needs the end row) | D `nrows`, `skipfooter` | D `range`, `n_max` | C | D `range` | D `dataAddress` |
| Stop at a marker word | - | C function | C | C `Table.Skip` with condition | - | - |
| Multi-row header | - | D `header=[0,1]` | - | C | - | - (one row only) |
| Merged cells | ? | D forward fill via `index_col` only | ? | ? | ? | top-left only, rest NULL |
| Total, subtotal, blank, repeated-header rows inside data | - | C | C | C | - | - |
| Fill down | - | partial | C | C `Table.FillDown` | - | - |
| Types per column | - (asked, #84) | D `dtype` | D `col_types` | C `Table.TransformColumnTypes` | - | inferred |
| Null words | - | D `na_values` | D `na` | C | D `nullValue` | ? |
| Dates as text or serials | guessed from cell format | D `parse_dates`, `date_format` | D `col_types` date | C with culture | ? | ? |
| Error cells | `ignore_errors` makes them NULL | ? | read as NA | shown as error | ? | ? |
| Formula saved value | ? | ? | ? | ? | ? | ? |
| Sheet by name | D | D | D | D | D | D |
| Sheet by pattern | - | C | C | C | - | - |
| Named range, Excel table | - | - | - (forum) | ? | - | - |
| Columns by header name when files drift | - | D `usecols` names | - | C (`MissingField` option on types) | - | - |
| Several tables on one sheet | - | - | - | suggested tables (guessed) | - | - |
| Password | ? | ? | D `password` | not in the Online service | not in data flows | not supported |

("Formula saved value" is not on the pages I read for any of these tools. It is [not established]. Cells marked **-** mean the option table or parameter list I read did not have it. A tool could do it in a way I did not read.)

Scoot's map says the author declares and scoot does not guess, and a cell that does not fit its type fails the run. Of the tools read, **none works that way end to end**. The nearest are: ADF's `range` rules (fixed range, or a start cell plus "detect the rest"), Power Query's `Table.TransformColumnTypes` (errors on a missing column; shows error cells), and readxl's `col_types` plus warnings that name cells (but they coerce and carry on). [inferred, from the table above]

## What users complain of

All from sources I read unless marked.

- **Types guessed from a sample.** DuckDB #69 (first data row; empty cells become DOUBLE; later text fails or becomes NULL). readxl guesses from the first `guess_max` rows. The legacy Power Query reader looks at eight rows. Power Query profiles the first 1,000 rows by default. A guess that is right in the sample and wrong later is the common shape. [read]
- **Silent wrong values.** Power Query's wrong `<dimension>` loads only part of the sheet with no error. DuckDB `ignore_errors` turns a cell that does not fit into NULL. readxl turns text in a numeric column into `NA` with a warning, and the warning is the only trace. [read]
- **Dates.** DuckDB #112 and #104 (serial offsets); pandas hands back a different Python type per engine (#59186); Fivetran treats anything not ISO 8601 as text; pandas drops a whole column of dates to `object` if one cell does not parse. [read]
- **A header that changes between machines or files.** Power Query `UseHeaders` depends on the machine's culture; a pandas list header can eat the first data row. [read] The "moved header" case from the ticket (the title block grows by a row and every fixed address is wrong) has no complaint I found. [not established] It follows from fixed ranges, which is why DuckDB #88 asks for "skip n rows" instead of a range. [inferred]
- **Guessing that changed between files.** A named range break in Fivetran's Google Sheets connector when renamed; Power Query suggested tables that may "not refresh properly" when the sheet changes; Airbyte forum threads (titles only) about multi-sheet files and skipped lines. [read for the first two; title only for the third]
- **Missing declarations.** DuckDB users ask for per-column types (#84) and skip top/bottom rows (#88); Databricks cannot do more than one header row. [read]

## Which declarations read best to a non-programmer

This is a judgment [inferred], based on the examples above. A declaration reads well when it is a word or an address a person would write on a sticky note, with the default shown beside it.

1. **A sheet and a start cell or range as one address:** `Sheet1!A3:H20`, or ADF's `range: A3` with the rule that it "detects all the rows below and all the columns to the right". Both ADF and Databricks give one string. readxl's `"mtcars!B1:D5"` is the same. A person who has used Excel already writes this.
2. **ADF's four range rules in plain words** (not given / start cell / fixed range / single cell). They state what the tool does in each case, so there is nothing to guess.
3. **Null words as a list of words:** `nullValue` (ADF), `na = c("", "??")` (readxl), `na_values=["-", "n/a"]` (pandas). The pandas docs print the default list, which is what a person needs to see.
4. **A type per column, by header name and plain type word:** readxl's `"text"`, `"numeric"`, `"date"`, `"skip"` and DuckDB's requested `{'Age': INTEGER, 'Name': VARCHAR}`. Words, not functions.
5. **Fill down as a list of column names:** `Table.FillDown(table, {"Place"})` is code, but its content is "these columns".
6. **A warning that names the cell:** readxl's `Expecting numeric in A8 / R8C1: got 'cabbage'`. The map wants a failure instead of a warning; the wording is the useful part.
7. **A preview of what the tool picked, with the choice visible:** Power Query's suggested tables and Applied Steps; a person can click and see.

Reads badly to a non-programmer [inferred]: lambdas (`skiprows=lambda x: ...`), `each [Price] > 25`, guessed defaults that are stated nowhere (DuckDB's "Automatically inferred" header), and options that interact (`range` overrides `skip`, `n_max` and `sheet` in readxl; DuckDB's `stop_at_empty` changes default when a range is given).

## What was not established

- **Fivetran's own Excel declaration.** No primary Fivetran page found for an Excel connector with options. The Google Sheets page was read; everything on Excel is [inferred] or from a community post seen only in search results.
- **Airbyte's Excel options.** The docs name `skiprows` and `header` once, in a changelog line, and nothing on sheet or range. The forum threads were not reachable.
- **Whether Power Query can pick an Excel table or defined name,** and how it chooses types in its automatic type step. The pages needed were not read or returned an error.
- **Merged cells** in tidyxl, readxl, Power Query, DuckDB and ADF. Only pandas and Databricks say anything.
- **A formula's saved value** versus recalculation, for every tool. Not found on the pages read.
- **Error cells** (`#DIV/0!`) in most tools. Only readxl and DuckDB `ignore_errors` and Power Query's error column are touched on.
- **A moved header between files** as a user complaint. No complaint found.
- **Other tools made for messy sheets** (for example commercial prep tools, `janitor`, `xlsx2csv`, `openpyxl`, `openxlsx`). Not read. Only tidyxl and unpivotr were read as "made for messy sheets".
- **excelize's own limits** are the job of another ticket on the map; I read only the function names listed on [pkg.go.dev](https://pkg.go.dev/github.com/xuri/excelize/v2) (`GetDefinedName`, `GetTables`, `GetMergeCells`, `Rows`, `OpenFile` with options, `GetCellType`, `GetCellFormula`, `GetSheetDimension`) [read], not what any of them does.
- Behaviour was never run, so nothing here says how any tool behaves on a real messy file.
