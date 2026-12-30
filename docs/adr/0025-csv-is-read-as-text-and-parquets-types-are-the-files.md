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
- **The `csv:` keys each have a fixed default,** so leaving one out is not a guess: `delimiter` (`,`), `quote` (`"`), `escape` (the quote, doubled), `header_rows` (`1`; `0` reads by position), `skip_rows` (`0`), `encoding` (`utf-8`; `utf-16` and `latin-1` besides, since any other needs an extension) and `null_words` (none). Compression goes by the file's ending. *Added 29 December 2026, decided with the owner (#394):* `windows-1252` is a fourth encoding, which is what Excel on Windows saves a CSV file in. It needs no extension, since scoot decodes the text itself. `latin-1` stays strict, and its refusal names the other.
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

## Amendment: scoot reads a CSV file with a tokenizer of its own

*Added 28 December 2026, decided with the owner on the spike #431 and built as #432. Everything above about what an author declares and what a file may hold stands. What changes is who reads the file: DuckDB's `read_csv` is no longer called for a pipeline's rows.*

The pinned DuckDB read eight kinds of bad file without an error (a zstd file cut short, a gzip file with a wrong checksum, big-endian UTF-16, a wrong byte in a column that is not loaded, and others). So #402 had scoot scan every CSV file in Go beside DuckDB's read, by the same keys. Scoot then owned a reader of the whole dialect and threw its values away, and every file was read twice. On a 4-core GitHub runner that read took 3.1 to 3.6 times DuckDB's own typed read of 3,000,000 rows by 20 columns. The spike's tokenizer, handed back through the table function of ADR 0015 as it is, took 2.0 to 2.1.

**The scan and the tokenizer are one piece of code, and a file is read once.** The tokenizer walks every field of every record by the keys of the `csv` block, says which record is malformed, and keeps where each value is for the conversion of ADR 0026.

- **A file is cut into ranges, and each is tokenized and converted on a goroutine of its own.** Whether a range starts inside a quoted value is not known until every range before it is read, so each range is followed from each state it may start in, all ranges at once, and the ranges are then gone through in order. A count of quotes would not do: a quote opens a quoted value only where a field starts.
- **A file with no compression that is declared UTF-8 is cut where it lies.** A compressed file, and one in UTF-16 or Latin-1, is decompressed and decoded on one goroutine, and its text is cut the same way. Its read is held to the speed of that goroutine.
- **A record's number is the records of every range before its own, plus its place in its range.** It no longer rests on the order DuckDB reads in, which ADR 0024 leaned on and a test held DuckDB to. The first malformed record, and the first five values of a column that do not fit, are the first in the file's order, whichever goroutine met one first.
- **A record may hold 2,000,000 bytes,** its line break counted, as DuckDB's reader had it. The limit is scoot's own now. A quote that is never closed makes the rest of a file one record: it fails at the limit, and the rest is not read into memory.
- **What counts as a record and as a value is still DuckDB's rule.** A test reads generated files with scoot and with `read_csv`, under every key, and whatever scoot reads DuckDB must read to the same values. One difference is known and kept: the pinned DuckDB passes over one space before an opening quote and no more, so that with two the quotes become characters of the value. Scoot passes over any number, before an opening quote and after a closing one.
- **The rows still reach DuckDB through the table function of ADR 0015,** in the file's order, and the declared types are still cast from a filled table. That hand-back is one thread and is now what the read waits on. Writing DuckDB's chunks directly is #433.

What went: the `read_csv` statement, the copy of a file in UTF-8 that was made for DuckDB to read, the check that scoot's count of records and DuckDB's agree, and the rewording of DuckDB's errors. Of the consequences above, scoot no longer reads a header "in a first read of one row" apart from the file's own read, and a record is named by scoot's own count and not beside a line number of DuckDB's.

Turned down:

- **Keeping DuckDB's reader with the scan beside it.** It reads every file twice, and its hand-over of the text is one thread.
- **Counting quotes to find where a range starts.** DuckDB takes a quote in the middle of an unquoted value as a character (`5" nail`), so an odd count does not mean a value is open.
- **Finding where the ranges start in a pass of its own before any is tokenized,** as the spike did. It reads the file's bytes a second time. Each range is read once: it is followed, and then tokenized, from the same memory.
- **Following DuckDB on two spaces before a quote.** It reads as a quirk of its reader and not as a rule, and a quoted line break in such a value would then end a record.

## Amendment: what has been run on other writers' files

*Added 28 December 2026. The last consequence of the decision says that nothing was run on a file written by Spark, pandas or pyarrow, or on Windows.*

Files written by pyarrow and by pandas have since been loaded with the right types and values, INT96 timestamps among them: once, by hand, on #412. No test holds it, since the fixtures are written by the tests. The tests of the CSV and Parquet readers run on Windows in every full run. CSV files and a workbook are loaded by the `windows-amd64` binary in every full run, under `append` from a local root (`TestExeLoadsEachCSVFileOfAFolderOnce`, `TestExeLoadsAWorkbook`). Still not run: a file written by Spark, and a Parquet file read by that binary.

## Amendment: files written by Spark are read in the tests

*Added 30 December 2026 (#434). The amendment above says that a file written by Spark was still not run.*

Six files written by Spark 4.3.0 are committed as test data, with the script that wrote them, and are read with the right types and values: every type of the type table that Spark can write, INT96 timestamps and both of Spark's forms of a decimal among them. `TestAParquetFileSparkWroteIsReadAsTheScriptWroteIt` reads each one, on Windows too, and `TestAParquetFileSparkWroteLoadsUnderTheTypesOfTheTypeTable` loads two into SQL Server. Still not run: a Parquet file read by the `windows-amd64` binary.
