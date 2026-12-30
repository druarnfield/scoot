# The pipeline file

For the person who writes a project's files: every key of a pipeline file, `pipelines/**/<name>.yaml`.

| Key | Rule |
|---|---|
| `source` | Required; must match a file in `sources/` |
| `table`, `query`, `query_file`, `files` | Exactly one. `table` is the source object; `query` is inline SQL; `query_file` is a path under `queries/` ending `.sql`; `files` is the data file a pipeline reads from a file source, and no other source takes it. See [Files](data-files.md) |
| `format` | Required with `files`, an error otherwise: `csv`, `parquet` or `excel` |
| `except` | Optional, needs `files`: a list of patterns of data files to leave out. [Picking files by a pattern](file-patterns.md#picking-files-by-a-pattern) |
| `no_files` | Optional, needs `files`: `ok` has a pipeline run succeed when no file matches. Left out, the pipeline run fails |
| `settled_for` | Optional, needs `files`: how long a file must have gone unmodified before it is read, such as `15m`. [A file still being written](file-patterns.md#a-file-still-being-written) |
| `csv` | Optional, `format: csv` only: how the files are written. [The csv block](csv-files.md#the-csv-block) |
| `excel` | Required with `format: excel`, an error otherwise: which sheet is read and which of its rows are data. [How a workbook is read](workbooks.md) |
| `target` | Required: `schema.table`, or `database.schema.table` used as written in every environment. A two-part name uses the environment's default database |
| `strategy` | Required, no default: `full`, `append`, `group_replace` or `merge` |
| `group_by` | Required for group replace, an error otherwise |
| `key` | Required for merge, an error otherwise: the list of columns that identify one row |
| `watermark` | Optional, merge only: the column each extract reads on from. Not on an `ssas` source |
| `overlap` | Optional, needs `watermark`: how far below the watermark each extract starts. `2 hours`, or a plain number such as `100` where the watermark is a number. [Catch late rows](watermark.md#catch-late-rows-with-an-overlap) |
| `duplicate_keys` | Optional, merge only: `fail`, the default, or `newest`, which needs `watermark`. [What to do with two rows of one key](merge.md#keep-the-newest-row-of-a-key) |
| `tags` | Optional list |
| `protected` | Optional, default false |
| `allow_empty` | Optional, default false; full only |
| `clustered_index` | Optional ordered list of extract columns |
| `columns` | Optional [column overrides](target.md#column-overrides). For a pipeline that reads `files` it is the list of every column loaded, and required: [Parquet files](parquet-files.md) alone may leave it out |
| `depends_on` | Reserved for a later version: it must be absent or empty |

Each part of a target name is a letter or underscore followed by letters, digits and underscores. A table name starting `scoot_load_` is refused, and no two pipelines may share a target, ignoring case, in any environment. The names `scoot_load_<target table>` and `scoot_load_<target table>$keys` are reserved in every schema scoot loads into: a pipeline run that loads drops a table of either name beside its target, whoever made it.

A `query` is sent to the source exactly as written, with two exceptions. A query whose pipeline declares a [watermark](watermark.md#a-query-past-a-watermark) is sent wrapped in a `SELECT` of scoot's. So is, on Oracle, a query whose result has a `CLOB`, `NCLOB`, `BLOB`, `ROWID`, `UROWID`, `JSON` or `TIMESTAMP WITH LOCAL TIME ZONE` column: that `SELECT` adds a hidden column for each LOB so scoot can tell NULL from empty, and reads a local-time-zone column at UTC, through `SYS_EXTRACT_UTC`. Every other query is still sent as written. A `table` is read through a `SELECT` scoot generates that names every column.

## On an SSAS source

A pipeline on an SSAS source takes step 1's keys with these differences. `table` is an error: an SSAS source has no source objects. `query` or `query_file` (exactly one) is sent as written; a `query_file` ends `.dax` or `.mdx`. `language` is `dax` or `mdx`: with a `query_file` and no `language` it is the file's extension, with both they must agree, and with an inline `query` it is required. `rename` maps a server column name to a target name. `time_limit_minutes` overrides the source's.

**A sweep has nothing to do on an SSAS source.** No pipeline there can declare a `watermark`, so each run reads all that its statement returns and no row is later than an overlap. Under `--sweep` such a pipeline runs as on any run, and `plan` and the log say that the sweep has no effect on it. To read only recent periods there, use `group_replace` with [`chunks`](ssas-statements.md#chunks).

```yaml
# pipelines/finance/fact_sales.yaml
source: sales_cube
query_file: finance/fact_sales.dax     # contains <<chunk>>
chunks:
  type: date
  values: [2026-01-01, 2026-02-01]
target: stg.fact_sales
strategy: group_replace
group_by: [Month]
```
