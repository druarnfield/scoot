# A CSV file is read as text against the columns the author lists, and a Parquet file's types are the file's own

A CSV file says nothing about its columns but a header, and a Parquet file states each column's name and type. DuckDB's readers will guess at the first and reconcile the second, and both were seen to go wrong without a word on the DuckDB scoot pins (v2.0.1). The sniffer read a file with bad rows as one text column. Declared columns are matched by position, so a reordered file loads under the wrong names. Several Parquet files in one read took the first file's columns: `12345678.1234` became `12345678.12` and an extra column vanished.

**For every format the columns listed are the whole table.** `columns:` on a pipeline that reads data files names every column it loads, as the Excel declaration already has it. A column of the data that is not listed is not loaded. A listed column the data lacks fails the pipeline run and names the data file, unless the entry is `optional`, which gives NULL. The only entries the data need not hold are file columns (ADR 0024).

**A CSV file is read as text, with nothing sniffed.** `columns:` is compulsory and every entry gives a type. Each data file is matched to the list by its header's names, never by position, under the rule Excel headers follow, so the order may differ from file to file. Scoot reads every field as text with DuckDB's sniffer off and converts each column itself, by the rules that hold for an Excel cell of text. One column may then be day first and another ISO, which DuckDB's one date format a read cannot do.

**A Parquet file's types are the file's.** `columns:` may be left out, and every column then loads under the type the file states. Where it is given, an entry may leave its type off. The files of one file set are compared with each other by column name, from their footers, before any row is read. A column some of them lack, or whose type differs between them, fails the pipeline run and names the column and two of the files, unless `columns:` lists it as `optional` or gives it a type. Nothing is widened quietly, not `int` to `bigint`.

Turned down:

- **Sniffing a CSV's types, or its dialect.** A sniffed type was wrong past the sample, and a sniff of a file with bad rows failed without naming a line or read one text column.
- **DuckDB's own conversion of declared types.** It takes one date format and one decimal mark for a whole read, and would give CSV and Excel two sets of type rules. Reading as text cost nothing that could be measured: 3 million rows by 20 columns took 3.6 to 5.3 s as text and 2.8 to 5.8 s converted by DuckDB, on a busy machine, and converting afterwards took 0.6 to 1.6 s.
- **`columns:` as overrides only for Parquet,** as in a pipeline that reads a database. It leaves no way to leave out a nested column that cannot be loaded.
- **DuckDB's union of files by name.** It turns an integer column and a text one into text, and fills a missing column with NULL, with nothing said.
- **Setting bad CSV rows aside, dropping them or padding a short one.** DuckDB's table of rejected rows swallowed the good row after an unterminated quote.
- **Trusting a Parquet column marked as required.** DuckDB's own writer marks a column so whenever the rows written held no NULL, so the mark changes from one night's file to the next.

## Consequences

- **A malformed CSV row fails the pipeline run** before the target is touched: too many or too few fields, an unterminated quote, a byte that is not in the encoding. The error names the data file and the record, counted as a `row_number` column counts it, since DuckDB's line number is wrong below a quoted line break. There is no CSV twin of Excel's `drop_rows`.
- **The `csv:` keys each have a fixed default,** so leaving one out is not a guess: `delimiter` (`,`), `quote` (`"`), `escape` (the quote, doubled), `header_rows` (`1`; `0` reads by position), `skip_rows` (`0`), `encoding` (`utf-8`; `utf-16` and `latin-1` besides, since any other needs an extension) and `null_words` (none). Compression goes by the file's ending.
- **An empty value with no quotes is NULL. A quoted empty value is empty text in a text column and NULL in any other.** Text lands as written, spaces kept, where Excel text is trimmed; a number or a date ignores the spaces around it.
- **Empty fields beyond the last header are passed over,** as DuckDB does even in its strict mode. Blank lines are passed over, a byte-order mark is dropped, and LF and CRLF are both read. A file that mixes the two fails.
- **`plan` fetches no data file to learn a CSV pipeline's target definition,** nor a Parquet pipeline's where every column is listed with a type. Otherwise it fetches the whole file set, since one file cannot show that the set agrees. A header that lacks a column is found by the run or by `preview`.
- **The target definition comes from the files of this run only.** A nightly file that lacks a column the target has is a removed column, and fails as it does for any pipeline. A column expected to come and go is listed with a type and `optional`.
- **Every column from a CSV or Parquet file is nullable unless its entry says otherwise.**
- **Parquet types that have no SQL Server type are refused,** by `plan` and by `run`, until `columns:` leaves the column out: a list, a struct, a map, an interval, a time adjusted to UTC, and a decimal of more than 38 digits, which DuckDB reads as an inexact `double`. A file with a BSON column cannot be read at all.
- **A Parquet timestamp adjusted to UTC lands as `datetimeoffset` at `+00:00`,** and scoot sets its DuckDB's time zone to UTC for the read. Left alone the zone is the machine's, and mixing the two kinds of timestamp was seen to shift values by it.
- **A Parquet text column has no length** and lands as `nvarchar(4000)` with the `unknown_string_length` warning, as an Oracle string of unknown length does.
- **A run with an empty file set changes nothing and creates no target,** for CSV as for Parquet, though a CSV pipeline's definition is known without a file.
- **Scoot does several things DuckDB will not.** It reads each CSV file's header in a first read of one row. It refuses a UTF-16 file that is big-endian with no byte-order mark, which DuckDB read as no rows. It converts from a filled table and not in the read, because a `TRY_CAST` over `read_csv` is pushed into the reader and fails the read.
- **How a type is written, and what each takes from text, is not decided here.** It is the same for CSV as for an Excel cell of text.
- Nothing here was run on a file written by Spark, pandas or pyarrow, or on Windows.
