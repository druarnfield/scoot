# A file column is declared by the author, and scoot puts no run or load-time column on target rows

Rows from a data file often lack what the file itself says: the month in its name, the sheet a row sat on, which file a row came from. Most loaders answer with columns of their own on every row, a file name and a load time, added unasked. Scoot's targets hold the extract and nothing else, and ADR 0022 needs a value from the file's name to be known before the file is fetched.

**A file column is a column of the extract whose value scoot takes from the data file or the sheet, not from a row's cells.** There are four, declared the same way for CSV, Parquet and Excel:

- **A name part.** Writing `{month}` in the file pattern or the sheet pattern (ADR 0023) is the declaration: every name part is a column of that name. It is text unless `columns:` gives it a type under the same name.
- **`from: file_name`,** the data file's whole name under the root, as the list of loaded files records it.
- **`from: sheet_name`,** for Excel only.
- **`from: row_number`,** where the row sits in its file as a person would count it: the sheet's row number in a workbook, and the record's position from 1, the header not counted, in CSV and Parquet.

The last three are entries in `columns:` under a name the author chooses. Scoot adds none that is not declared.

**Scoot puts no run, load-time, hash or modified-time column on target rows.** The list of loaded files (ADR 0021) already records which pipeline run loaded each data file, and its SHA-256. An author who wants to trace a row declares a `file_name` column and looks the file up there.

Turned down:

- **A file name and load time on every row, unasked.** A target would no longer be exactly the extract, and a pipeline that reads a database has no such columns.
- **`from: run` or `from: loaded_at` for those who ask.** After a merge reads a changed file again, the value says when a row was last written and not when it first came, and reads as either. A column that says which run wrote a row is a matter for every pipeline or none, not for file pipelines.
- **A name part that is a column only when `columns:` lists it.** Two places would have to agree on one name, and `*` already matches text without keeping it.
- **Separate columns for the base name, the folder and the extension.** A name part gives any of them.

## Consequences

- **What a name part can be.** Text, a whole number or a date. A number is digits only, and leading zeros are allowed. A date needs one `format:`; a format with no day gives the first of the month, and one with no month 1 January, so a month in a name can be a `watermark`. Text lands exactly as matched.
- **Where each may be used.** A name part of the file pattern and a `file_name` column may be named in `group_by`, and are what group replace picks its file set by; a sheet's name and a name part of the sheet pattern group as ordinary columns. All but `row_number` may be in `group_by`, and all may be in `key` and `clustered_index`. Only a name part that is a date or a number may be a `watermark`. None may be named in a rule about a sheet's rows.
- **`key: [file, row]` under `merge` is allowed** for a file with no key of its own. A changed file then replaces its rows by position, and rows it no longer has stay in the target. Group replace by the file's name does not leave them.
- **A file column's name must not be a column of the data.** `validate` refuses where the columns are listed, and the run fails otherwise.
- **`columns:` for CSV and Parquet may name a column the data lacks** in these two cases only: a name part, and an entry with `from:`.
- **A changed pattern or format changes the value for data files read from then on.** Rows of loaded files keep what they were given until a reread.
- **A file column added later is NULL on the rows of loaded files,** as any new column is (ADR 0022), so a file column is nullable unless the author says otherwise.
- **A CSV row number rests on the order DuckDB reads records in,** which held on 3 million rows with the parallel reader on and off but is not a documented promise. A test holds DuckDB to it. Numbering by file inside one read of several files came out wrong, so each file is numbered on its own. Parquet has a row number built in.

## Amendment: a CSV row number is scoot's own count

*Added 28 December 2026. It records what ADR 0025's amendment (#432) changed here; nothing an author declares or meets is another.*

The last consequence above has a CSV row number rest on the order DuckDB reads records in, and a test hold DuckDB to it. Scoot now reads a CSV file with a tokenizer of its own and counts the records itself, so the number rests on nothing of DuckDB's, and that test is gone. What the number is stays as decided: the record's position in its own file from 1, the header not counted. A Parquet file's row number is still DuckDB's, plus 1.
