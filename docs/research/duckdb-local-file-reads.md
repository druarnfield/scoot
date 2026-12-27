# What scoot's pinned DuckDB reads from a local file with no extension loaded

Research for issue #334, on map #333. Done 26 December 2026 against `main` at `11b5e1a`.

Every claim is marked **Run** (seen in a statement run for this note) or **Read** (taken from a file named beside it, not run). Nothing here was taken from DuckDB's web documentation; where the docs would be the next place to look, the claim is listed under "Not established".

## How it was run

- `go.mod` pins `github.com/duckdb/duckdb-go/v2 v2.20001.0`, which reports **DuckDB v2.0.1 on linux_amd64** (Run).
- The probe opens DuckDB through scoot's own `duck.Open` (`internal/duck/duck.go`), so `autoinstall_known_extensions` and `autoload_known_extensions` are false, as the probe printed (Run). The probe uses one connection.
- The probe, its statements (`q1.sql` to `q7.sql`) and the script that writes the test files are in `research-probe/` on this branch. `go run ./research-probe research-probe/q2.sql research-probe/files` re-runs a set. The files are a few rows each, with made-up names, plus a 300,000-row CSV and a 1,000,000-row Parquet file.
- The `httpfs` tests ran in **a separate DuckDB of my own** (`research-probe/httpfs`, `research-probe/loadpath`): same DuckDB version, opened with `sql.Open` directly, not through `duck.Open`, with `httpfs` installed into a scratch extension directory outside the repo. Nothing was installed for scoot's DuckDB.

## The answer in short

- The CSV reader, the Parquet reader, gzip and zstd are all built in. Nothing in the local CSV or Parquet reads below asked for an extension (Run).
- An extension is asked for by: any `http://`, `https://` or `s3://` path (`httpfs`), `read_xlsx` (`excel`), and any CSV encoding other than UTF-8, UTF-16 and Latin-1 (`encodings`) (Run). With auto-load off each is a clean error naming the extension; nothing is fetched and nothing new is loaded (Run: the loaded set was the same before and after).
- An author can declare everything the question lists, but three behaviours matter for "the author declares; scoot does not guess": declared `columns` are matched **by position, not by header name**; a dialect declared with the sniffer still on can fail **before reading** on a file with bad rows; and a **half-written CSV reads without error**.
- Against a local copy, `httpfs` adds only that DuckDB fetches byte ranges instead of the whole file. Reading part of a Parquet file (one column, skipped row groups) already happens locally. Unlike the community extensions in ADR 0007, `httpfs` loaded by path and from a copied directory with signature checks on.

## What is built in

`duckdb_extensions()` on scoot's DuckDB (Run):

| Loaded, statically linked | Known but not installed (sample) |
| --- | --- |
| `parquet`, `json`, `icu`, `core_functions`, `autocomplete`, `tpch`, `tpcds` | `httpfs`, `aws`, `azure`, `excel`, `encodings`, `avro`, `delta`, `iceberg`, `spatial`, `sqlite_scanner`, `postgres_scanner`, ... |

- The CSV reader is not an extension at all; it is in DuckDB's core (Run: `read_csv` works and no `csv` row is listed).
- On this dev machine `duckdb_extensions()` also lists `mssql`, `oracle_scanner`, `malloy` and `polyglot` as installed but not loaded, because they sit in the user's default extension directory (`~/.duckdb/extensions/v2.0.1/linux_amd64`). Scoot never loads them (Run). A target machine would not have them.
- **gzip:** `read_csv('x.csv.gz')` reads it (Run). Compression is chosen by the file name: a gzip file with no `.gz` ending failed with "Invalid unicode ... This file is not utf-8 encoded", and read cleanly with `compression='gzip'` declared (Run). So a fetched copy should keep its ending, or scoot should declare the compression.
- **zstd:** `read_csv('x.csv.zst')` reads it, with or without `compression='zstd'` (Run).
- **Parquet codecs:** snappy, zstd, gzip, brotli and lz4 Parquet files were all written by `COPY` and read back (Run).
- A `.txt` or `.tsv` ending is read as CSV by `read_csv`; `SELECT * FROM 'x.csv'` and `FROM 'x.parquet'` also work (Run).

## CSV: options an author might need

All Run unless marked.

| Need | Option | What happened |
| --- | --- | --- |
| Delimiter | `delim=';'` | Works. The sniffer also found `;` and tab on its own. |
| Quote and escape | `quote='"'`, `escape='"'` | Works; `"O""Brien"` reads as `O"Brien`, `"Smith; J"` keeps its `;`. |
| Header | `header=true` | Works. |
| Rows above the header | `skip=2` | Works. The sniffer also found 2 skipped rows unprompted. |
| Null words | `nullstr='NA'` or `nullstr=['-','NA']` | Works, several words allowed. Without it `-` keeps the column VARCHAR. |
| Decimal comma, thousands | `decimal_separator=','`, `thousands='.'` | `1.234,50` read as 1234.50 only with both set. `thousands=','` alone read `"1,234"` as 1234. |
| Date and timestamp format | `dateformat='%d/%m/%Y'`, `timestampformat=...` | Works, but **one format per read** for all date columns. A second format means reading as VARCHAR and `strptime` per column, which fails with `Could not parse string "..." according to format specifier "%d/%m/%Y"`. |
| Encoding | `encoding='latin-1'` or `'utf-16'` | Works. `windows-1252` and `shift_jis` are refused: "The CSV Reader does not support the encoding ... It is possible that the encoding exists in the encodings extension". |
| Comment lines | `comment='#'` | Accepted. |
| Declared types | `columns={...}` (all) or `types={...}` (some, by name) | See below. |
| Everything as text | `all_varchar=true` | Works. |
| No guessing at all | `auto_detect=false` with `columns`, `delim`, `header` | Works, and changes what bad rows do (below). |
| Line length | `max_line_size=` | Accepted. |

Leading and trailing spaces in a value are kept (`" a "` stays `" a "`) (Run).

### Declared types against sniffed ones

- `columns={...}` names and types every column **by position**. The header's names are not checked: a file headed `id,name,amount` read under `columns={'a':...,'b':...,'c':...}` came back as `a, b, c` with no error. A file whose header was `name,id,amount` read under `columns={'id':INTEGER, 'name':VARCHAR, ...}` failed only because `" a "` is not an integer; the error then added "Header mismatch at position: 0. Expected name: "id", Actual name: "name"" as a note. Had the types fitted, it would have loaded columns under the wrong names (Run).
- `types={...}` matches **by header name**, for the named columns only; the rest are sniffed. A reordered header read correctly under `types=`. A name that is not in the file fails: `COLUMN_TYPES error: Columns with names: "nosuch" do not exist in the CSV File` (Run).
- So "find columns by header name" is `types=` (or reading the header first, with `sniff_csv` or `DESCRIBE`, and checking it in Go), not `columns=`.
- A value that does not fit a declared type fails the read with the line, the original line, the column and the value:
  `Conversion Error: CSV Error on Line: 250001 / Original Line: 250000,n250000,oops / Error when converting column "amount". Could not convert string "oops" to 'INTEGER'` followed by `file = big.csv` and the dialect, and (with the sniffer on) a list of where set types differ from sniffed ones (Run). The line number was right at row 250,000 of 300,000, beyond the sniffer's sample of 20,480 rows (Run).
- A sniffed type can be wrong past the sample: the same file sniffed `amount` as BIGINT and then failed at line 250001 (Run). Declaring the types is what avoids that.
- **Only columns that are read are converted.** `count(*)` and `SELECT id` over a file with a bad `amount` succeeded; `count(amount)`, `SELECT *` and `CREATE TABLE AS SELECT *` failed (Run). Scoot filling an extract table with every column is safe; a row count or preview that skips columns is not a check.

## CSV: several files, file name, differing columns

All Run.

- A list (`read_csv(['a.csv','b.csv'])`) or a glob (`read_csv('m*.csv')`) reads several files in one statement. `glob('*.csv')` lists matches.
- `filename=true` adds a `filename` column with the path as given; `filename='source_file'` names that column.
- Files whose columns differ fail without `union_by_name`: `Failed to read file "m3.csv": schema mismatch in glob: column "name" was read from the original file "m1.csv", but could not be found in file "m3.csv". Candidate names: id, amount, extra`.
- `union_by_name=true` lines columns up by header name, fills missing ones with NULL and keeps extra ones. With `types={...}` by name it worked. With `columns={...}` it applied the positions to every file and failed on the file that differed.
- No file found and a missing file give the same error: `IO Error: No files found that match the pattern "missing.csv"`.

## CSV: bad rows

Test file (header plus): a good row, a value that is not a number, a row with an extra field, a short row, an unterminated quote, a good row. All Run.

- **Sniffer on, dialect declared** (`delim`, `quote`, `escape`, `header`, `columns`): the read fails before any row with "Error when sniffing file ... It was not possible to automatically detect the CSV parsing dialect" and a list of possible fixes. It does not say which line. `strict_mode=false` did not help.
- **Sniffer on, nothing declared**, on a file with an extra field and an unterminated quote: the sniffer gave up on the delimiter and read every line as **one VARCHAR column** named `id,name,amount`, with no error. Silent and wrong.
- **`auto_detect=false`, fully declared:** the read fails at the first bad row with its line: `CSV Error on Line: 5 / Original Line: 4,d,40,99 / Expected Number of Columns: 3 Found: 4`, or the conversion error above. This is the mode that fits "fails and names the row".
- **`ignore_errors=true`** drops bad rows silently.
- **`store_rejects=true`** drops bad rows and records them in two temporary tables, `reject_scans` (file, dialect, the user's arguments) and `reject_errors`, or tables named by `rejects_table=` and `rejects_scan=`. With `auto_detect=false` the four bad rows came back as:

  | line | column_name | error_type | csv_line |
  | --- | --- | --- | --- |
  | 3 | amount | CAST | `2,b,notanumber` |
  | 5 | (none) | TOO MANY COLUMNS | `4,d,40,99` |
  | 6 | amount | MISSING COLUMNS | `5,e` |
  | 7 | name | UNQUOTED VALUE | `6,"unterminated,60` and the next line |

  The unterminated quote swallowed the next, good row (`7,g,70`), which appears neither in the result nor as its own reject. `reject_errors` also gives `byte_position`, `column_idx` and `error_message`.
- `rejects_limit=1` did not stop a read of a file with two rejects (Run, with `count(*)`, so perhaps only because no column was converted; not established).
- `null_padding=true` pads a short row with NULLs instead of failing.
- **Encoding errors** give the right line number but the wrong "Original Line": a bad byte on line 3 was reported as "Line: 3, Original Line: 1,café", which is line 2's text; a Latin-1 file was reported at line 2 showing the header (Run). The file name is given.
- **A half-written CSV** (a 300,000-row file cut at byte 1000, in the middle of a row) read without error: the last, partial row `101,n101,` loaded with `amount` NULL (Run). DuckDB cannot tell a cut file from a whole one; scoot has to (by size settling, a marker file, or the location's own signal).

## Parquet

All Run.

- `read_parquet` takes a list or a glob, `filename=true`, `file_row_number=true` and `union_by_name=true`, as CSV does. The schema-mismatch error has the same wording as CSV's.
- Types come from the file. With `union_by_name`, an INTEGER and a BIGINT `id` became BIGINT; an integer `amount` in one file and a string in another became VARCHAR, silently. Without `union_by_name`, INTEGER and BIGINT across files were also widened to BIGINT.
- To hold a declared type, cast in the SELECT: `Conversion Error: Could not convert string 'nine' to INT32 when casting from source column amount`. That names the column but not the file or the row. `TRY_CAST` turns it into NULL.
- The `schema=` option maps by Parquet field id. On files DuckDB wrote (which have no field ids), it returned **NULL for every column, with no error**. It is not a way to declare columns by name.
- `parquet_metadata`, `parquet_schema` and `parquet_file_metadata` read the footer: row groups, per-column statistics, codec, the writer (`created_by`) and row count, without reading data.
- **Reading part of a file is local too:** a filter on `id` over the 10-row-group file scanned "Row Groups Scanned: 1 / 10" and read 418.7 kB of 8.8 MB, by `EXPLAIN ANALYZE`.
- A file that is not Parquet, and a Parquet file cut short, both fail: `No magic bytes found at end of file 'trunc.parquet'`. A half-written Parquet file fails cleanly, unlike CSV.

## What `httpfs` offers over a fetched local copy

Run in my own DuckDB (not scoot's), same version, `httpfs` version `f71cfdb4bf`, against a local HTTP server that supports byte ranges and logs them. The Parquet file was 8,779,007 bytes.

| Read | Requests | Bytes fetched |
| --- | --- | --- |
| `count(*)` of the Parquet file | 2 HEAD, 1 GET of the last 17,663 bytes | 17,663 (the footer) |
| `sum(amount)`, one column of three | 2 HEAD, 10 ranged GETs | 192,512 |
| `count(*) WHERE id BETWEEN 100 AND 200` | 2 HEAD, 1 ranged GET | 405,504 (one row group) |
| `count(*)` of a 6.3 MB CSV | 1 HEAD, 3 ranged GETs | 6,266,698 (all of it) |
| Glob over plain HTTP | none | refused: "Globs (`*`) for generic HTTP file is are not supported" |

- So the gain is network bytes for Parquet when only some columns or row groups are wanted. A CSV is fetched whole either way. Over plain HTTP there is no listing; S3 globbing was not tried.
- For scoot, which reads every column of every row into the extract table, the gain is small: a full read fetches the whole file anyway. It matters for a watermark or filter on a sorted Parquet column, or for reading only the footer (row count, schema) before deciding to fetch.
- **What loading it would take under ADR 0007.** ADR 0007 (Read) found that a *community-signed* extension is accepted only when loaded by name from a directory `INSTALL` wrote; byte-identical copies and loading by path were refused. `httpfs` is a core extension signed by DuckDB. In my DuckDB, with `allow_unsigned_extensions` false (its default, Run), the `httpfs` file that `INSTALL` wrote loaded by name from that directory, **by path**, by name from a **copied** directory, and by path with its `.info` file left behind (Run). So shipping it as a file with the binary looks possible without turning signature checks off. It is 26 MB for linux_amd64 (Run). It would still reopen the standing rule that scoot's DuckDB never loads an extension, and it would be one more file to match to the DuckDB version on every upgrade, per platform.

## Not established

- Whether DuckDB's docs promise the behaviours above (positional `columns`, sniff failures, the swallowed row after an unterminated quote) or they are accidents of v2.0.1. A DuckDB upgrade should re-run `research-probe`.
- `rejects_limit`'s real effect, and whether `store_rejects` can be told to fail instead of drop.
- Other `httpfs` features: S3 listing and globbing, credentials through secrets, retries, and the external file cache. A repeat read of the same URL fetched no bytes, which looked like a cache but was not checked.
- Whether `httpfs` loads by path on Windows and macOS, and whether a later DuckDB tightens the signature rule for core extensions.
- Speed: no timings were taken beyond `EXPLAIN ANALYZE` of one filter.
- Windows paths, files on a mounted share, and file names with spaces or non-ASCII characters.
- CSV with Windows line endings, a byte-order mark, or embedded newlines in quoted values.
- Parquet nested types, decimals, timestamps with time zones, and dictionary-encoded strings.
