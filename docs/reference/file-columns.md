# File columns

For the person who writes a project's files: the columns that hold a part of a file's name, the file's name, a row's number or a sheet's name. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

| File column | Declared by | Type |
|---|---|---|
| A name part | `{month}` in `files` | `nvarchar(450)`, exactly as matched, unless `columns` has an entry under its name |
| The file's name | An entry with `from: file_name` | `nvarchar(450)`, or any text type. The whole name under the root, with `/` between folders, as the list of loaded files has it |
| The row's number | An entry with `from: row_number` | `int`, or `bigint`. The record's place in its file from 1, the header not counted. Each file is numbered on its own |

What a file's name says, and which row of which file a row came from, are not in the rows. A file column holds it. Scoot adds none that you do not declare, and puts no load time and no run on a target's rows.

```yaml
# part of a pipeline file
files: "{region}/sales-{month}.csv"
format: csv
columns:
  month: {type: date, format: yyyy-MM}
  order_no: nvarchar(20)
  units: int
  source_file: {from: file_name}
  source_row: {from: row_number}
```

`from: sheet_name` is for `format: excel`, and `validate` refuses it for any other format. It holds the name of the sheet the row was on, exactly as the workbook has it, as `nvarchar(31)` where its entry gives no type. In a workbook `from: row_number` is the row's own number on its sheet, as Excel shows it down the side: a title above the table and a row that was dropped are counted, so the numbers have gaps.

- **The entry of a name part takes `type`, `format` and `nullable`,** and no other key. The type is a text type; a whole number (`tinyint`, `smallint`, `int` or `bigint`), of digits alone, where `007` is 7; or `date`.
- **A `date` needs `format`,** one way the date is written in the name, in [the letters of `formats`](column-values.md) without a time. It may leave out the day, which is then the first of the month, or the day and the month, which is then 1 January: under `yyyy-MM`, `2026-11` is 2026-11-01. It is taken only as written there: ISO text beside it is not.
- **A name whose text does not fit fails the pipeline run** before anything is read, and blocks `plan` (`invalid_name_part`), naming the data file and the text. Every matching file is held to it, those already loaded included. Correct the name, or leave the file out with `except`.
- **An entry with `from` takes `type` and `nullable`,** and no other key.
- A file's name longer than its column fails the check before writing.
- **In the target** the data's columns come first, as listed, then the name parts in the pattern's order, and then the entries with `from`, as listed. Where an entry stands among the others changes nothing else.
- A file column may be NULL unless its entry says `nullable: false`.
- **The name must not be that of a column of the data.** `validate` refuses it where the pipeline lists both, and a file with a header of that name, listed or not, fails the pipeline run. Give the file column another name.
- **At least one column of the data is needed** beside them.
- **`clustered_index` may name any file column, and so may the `key` of a merge.** Of the file columns a `watermark` may name only a name part that is a date or a whole number. `group_by` may name any but the row's number, and a name part or the file's name there also [decides which files are read](loaded-files.md#groups-of-files). `validate` refuses the rest.
- **`key: [source_file, source_row]`,** the file's name and the row's number, is a key for files that have none of their own. A changed file then replaces its rows by position: its third row takes the place of the third row it had, whatever order it is in. **The rows it no longer has stay in the target:** a file that comes again two rows shorter leaves its last two rows there. Where a corrected file must replace exactly its own rows, [`group_replace` by the file's name](loaded-files.md#groups-of-files) is the strategy.
- **A file column added to an `append` pipeline later is NULL on the rows of loaded files,** and a changed pattern or `format` changes the value only for the files read from then on.
