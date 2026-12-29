# A pipeline that reads data files

For the person who writes a project's files: the keys of a pipeline file that reads data files, and the page that describes each. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

| Key | Described |
|---|---|
| `source` | [A local source](local-source.md), [an sftp source](sftp-source.md), [an ftp source](ftp-source.md), [an s3 source](s3-source.md) |
| `files`, `format`, `columns` | [The file](#the-file) |
| `files`, `except`, `no_files` | [Picking files by a pattern](file-patterns.md#picking-files-by-a-pattern) |
| `settled_for` | [A file still being written](file-patterns.md#a-file-still-being-written) |
| `csv` | [The csv block](csv-files.md#the-csv-block) |
| `excel` | [How a workbook is read](workbooks.md) |
| `columns` | [File columns](file-columns.md), [How a column's values are written](column-values.md), [Parquet files](parquet-files.md) |
| `strategy`, `key`, `watermark`, `duplicate_keys`, `group_by` | [Loaded files](loaded-files.md) |

A file source is a place where data files live, and a pipeline that reads one loads a file's rows as it would a table's. This much is built: a `local` source, an [`sftp` source](sftp-source.md), an [`ftp` source](ftp-source.md) and an [`s3` source](s3-source.md), the CSV or [Parquet](parquet-files.md) files or the workbooks a pattern picks, under any of the four [strategies](strategies.md).

## The file

```yaml
# pipelines/sales/orders.yaml
source: sales_share
files: 2026/orders.csv
format: csv
target: staging.orders
strategy: full
columns:
  order_no: nvarchar(20)
  units: int
  net: {type: "decimal(18,2)", nullable: false}
  ordered_on: date
```

- **`files` is the file's name under the root,** or a pattern that picks several ([Picking files by a pattern](file-patterns.md#picking-files-by-a-pattern)), with `/` between folders on every machine, and its case counts.
- A listed name that fits only when case is ignored is not read, and `plan` and the run warn of it (`file_name_case`).
- A backslash is a character of a name and no folder's end, on Windows too: `in\orders-*.csv` matches nothing under a folder `in`, and where files would fit the pattern with each backslash read as `/`, `plan` and the run warn (`file_pattern_backslash`), counting them and giving the pattern as it should be written. It never starts with `/` and never holds `..`.
- Each run reads every matching file whole, and under `full` what they hold is what the target holds afterwards.
- **`format` is compulsory** and is never taken from the file's ending.
- **`columns` is every column the pipeline loads,** in the order the target has them. Each entry gives a type from [the list a column override takes](target.md#column-overrides), as the type alone or as `{type: ..., nullable: false}`. A column is nullable unless it says otherwise. `binary` and `varbinary` are refused. An entry may also say how the column's values are written ([How a column's values are written](column-values.md)). [File columns](file-columns.md), which come from a file's name or a row's place, stand after them.
- **A column is found by its header's name,** so a file whose columns move still loads. A name matches its header whatever the case, with a space, a line break, `-` and `/` in either read as `_`: `order_no` finds `Order No` and `ORDER-NO`.
- A column of the file that is not listed is not loaded.
- A listed column the file lacks fails the pipeline run, naming the data file, and so does a listed name that two of the file's columns have.
- [Finding a column](csv-files.md#finding-a-column-in-a-csv-file) has the keys for a file these rules do not suit.
