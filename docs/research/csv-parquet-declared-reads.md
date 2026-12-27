# What DuckDB does when scoot reads CSV as text and Parquet as it is typed

Research for issue #346. Done 27 December 2026 against `origin/main` at `e0c4dab`. It follows `duckdb-local-file-reads.md` and does not repeat it.

Every claim is marked **Run** (seen in a statement run for this note) or **Read** (taken from the file named beside it). It reports what happened and decides nothing.

## How it was run

- DuckDB v2.0.1 on linux_amd64, opened through scoot's own `duck.Open`, with no extension and auto-load off (Run).
- `research-probe/declared/run-small.sh` writes the small files and runs every small set of statements. `run-big.sh <directory>` writes the big files outside the repo (3 million rows; the 20-column file is 673 MB) and does the timings. All names and values are made up.
- `pyarrow` is not on the machine. The Parquet files DuckDB did not write come from Apache Arrow's Go library, already in the module cache (`research-probe/arrowfiles`, a module of its own).
- "Sniffer off" below means `auto_detect=false, delim=',', quote='"', escape='"'`, `columns={...}` all VARCHAR, and `header=` given.
- The machine was busy during every timing: 16 threads, load average 8 to 27. Treat times as rough. Peak memory is the whole process's.

## The surprises

1. **`TRY_CAST` over `read_csv` can fail the read.** DuckDB's `type_pushdown` optimizer moves a cast of a text column into the CSV reader, and loses the "try". See "Casts written over a CSV read".
2. **A wrong `new_line` with `header=true` reads no rows and gives no error.** So does a big-endian UTF-16 file.
3. **`row_number()` made the wide text read about three times slower.** The filled table's own `rowid` gave the same number for nothing.
4. **An error's line number counts records, not lines,** once a quoted value above it holds a line break.
5. **An extra empty field at the end of a row is dropped without error,** even in strict mode.
6. **Several Parquet files in one read take the first file's columns and types.** A finer decimal in a later file is rounded, and an extra column dropped, without a word.
7. **One BSON column makes a whole Parquet file unreadable,** its footer included, and the error does not name the file.
8. **REQUIRED in a file DuckDB wrote only means those rows held no NULL.**

## A1. Header names and the number of columns

All Run, sniffer off unless said.

- **`columns=` is required.** Without it, with or without `all_varchar=true` or `names=`: `Binder Error: read_csv requires columns to be specified through the 'columns' option. Use read_csv_auto or set read_csv(..., AUTO_DETECT=TRUE) to automatically guess columns.` There is no "however many columns there are, all as text" with the sniffer off.
- **Too few or too many declared fails at the first data row:** `CSV Error on Line: 2 / Original Line: 1,a,10,x / Expected Number of Columns: 3 Found: 4`. "Found" is not the true count: it stops at one more than declared (a row of 6 fields, and a row of 4 against 1 declared column, reported 4 and 2).
- **The header row is not checked at all.** A header of four names over rows of three fields read without error under three declared columns.
- **What works for reading the header, sniffer off:** `header=false`, many more columns declared than any file has, `null_padding=true`, `parallel=false`, `LIMIT 1`. It gives the names in the file's order, then NULLs.
  - With 2,000 columns declared on the 673 MB file it took 0.33 s.
  - Names holding the delimiter, a line break or outer spaces came back exact.
  - An empty name comes back NULL, as padding does, so a trailing empty name cannot be told from no column.
  - Without `parallel=false` a header with a quoted line break fails: `The parallel scanner does not support null_padding in conjunction with quoted new lines. Please disable the parallel csv reader with parallel=false`.
  - A bad row on line 4 did not disturb it. A byte that is not UTF-8 on line 4 did fail it; one on line 3,000,002 did not.
  - An empty file gives no row.
- **Then the second read** declares the names in that file's order, and the SELECT picks them by name. A file with another column order read correctly.
- **Limits on names in `columns=`:** two names that are equal, or differ only in case, are refused (`Duplicate named argument "NAME" in function call to "struct_pack"`), and so is an empty name. Quotes, spaces and braces are fine. Placeholder names (`c1`, `c2`) avoid all three.
- **Several files in one read** use one `columns=` for all, by position, with or without `union_by_name`: a reordered file's values landed under the wrong names, with no error.
- **The line as one column** (`delim=chr(31)`, `quote=''`) also works, but splits a header that has a quoted line break.
- **`sniff_csv` with the dialect given** returns the names, but refuses `auto_detect=false`, and is not exact: it trims outer spaces, renames a repeated `name` to `name_1` and an empty one to `column1`. It fails on a file with one long or short row near the top. With `header=true` and no `skip` it skipped two title lines by itself.

## A2. Odd files

All Run, sniffer off, `header=true`. "Named" says whether the error names the file and line. Every error that names a file does so as `file = x.csv` under the message.

| File | Default (`strict_mode=true`) | `strict_mode=false` |
| --- | --- | --- |
| UTF-8 byte-order mark | Removed. Not in the first name (quoted or not), nor in the first value of a file with no header | same |
| CRLF, or CR alone | Reads; no `\r` in values | same |
| LF and CRLF mixed | **Fails**, below. File named, no line | Reads all rows, no `\r` left |
| Quoted line break | Kept exactly (`\n` or `\r\n`) | same |
| Quoted delimiter, doubled quote | Kept | same |
| No newline at the end | Last row read | same |
| Blank line, middle or end | Skipped without a word; in a **one-column** file it is a NULL row | same |
| Line of spaces | `Expected Number of Columns: 3 Found: 1`, named | same |
| Too many fields | `Expected Number of Columns: 3 Found: 4`, named | **Extra field dropped, no error** |
| Extra fields that are empty (`3,c,30,` or `,,` or `,""`) | **Dropped, no error** | same |
| Too few fields | `Expected Number of Columns: 3 Found: 2`, named | same error |
| Unterminated quote | `Value with unterminated quote found.`, named, at the line where the quote opens | Same line, but `Expected Number of Columns: 3 Found: 2` |
| Text after a closing quote (`"c"x`) | `Value with unterminated quote found.`, named | Reads `c`; the `x` is lost |
| A quote inside a bare value (`5" pipe`) | Kept as it is | same |
| Byte that is not UTF-8 | `Invalid unicode (byte sequence mismatch) detected. This file is not utf-8 encoded.`, named, right line and right "Original Line" | same |
| NUL byte in a value | Kept | same |
| Header only; empty file | No rows, no error | same |

- **Mixed line endings** give `Invalid Input Error: The CSV Parser state machine reached an invalid state. This can happen when is not possible to parse your CSV File with the given options, or the CSV File is not RFC 4180 compliant`. One CRLF among 3 million LF rows is enough. `new_line=` does not help.
- **`new_line=` is better left out.** Undeclared, it is worked out per file: an LF file and a CRLF file read together correctly. Declared wrongly with `header=true`, a CRLF file under `new_line='\n'` gave **0 rows and no error**, and so did mixed files under some wrong endings (others gave the state machine error). With `header=false` the same reads failed with the state machine error.
- **A quote that opens by mistake can pair with a later one and read without error:** `2,"b,20` followed by `3,c",30` became one row whose name is `b,20\n3,c`.
- **An unterminated quote in a long file** (over 2 MB to the end) adds `Maximum line size of 2000000 bytes exceeded`, and the error quotes a long stretch of the file: hundreds of lines. Scoot would need to cut it.
- **Line numbers.** Right after blank lines, and after `skip=2`; right at line 3,000,002 of a big file. **Wrong after a quoted line break:** the number counts records plus skipped and blank lines. A bad row on line 5 below one quoted break was reported as line 4; one on line 3,600,002 below 600,000 breaks was reported as 3,000,002. The same holds for the UTF-8 error.
- **UTF-16** (`encoding='utf-16'`): little-endian reads, with or without a byte-order mark. **Big-endian with a mark gave 0 rows and no error** with `header=true`; with `header=false` it failed, showing the text as Chinese characters. UTF-8 read as UTF-16 fails with `File is not utf-16 encoded`, naming no file.
- **Latin-1** (`encoding='latin-1'`): reads. A Windows-1252 file with curly quotes or a euro sign is refused, `File is not latin-1 encoded`, naming no file or line. A UTF-8 file read as Latin-1 gives `cafÃ©` with no error.

## A3. Empty values and spaces

All Run. The value read as VARCHAR:

| Options | `x,,y` | `x,"",y` | `x,NA,y` | `x,"NA",y` |
| --- | --- | --- | --- | --- |
| none | NULL | NULL | `NA` | `NA` |
| `nullstr='NA'` | empty text | empty text | NULL | NULL |
| `nullstr=['NA','']` | NULL | NULL | NULL | NULL |
| `allow_quoted_nulls=false` | **NULL** | **empty text** | `NA` | `NA` |
| `nullstr='NA', allow_quoted_nulls=false` | empty text | empty text | NULL | `NA` |
| `nullstr=['NA',''], allow_quoted_nulls=false` | **NULL** | **empty text** | NULL | `NA` |

- So the two empties **can** be told apart, with `allow_quoted_nulls=false` and the empty string left as a null word.
- Setting `nullstr` to a word stops empty fields being NULL, unless `''` is listed too.
- `force_not_null=['b']` made both empties empty text when every column was selected, and did nothing when only `b` was selected. It looks like a DuckDB fault.
- **Spaces** in a bare value and inside quotes are kept. Spaces between the delimiter and a quote (`x, "y" ,z`) are dropped, in strict mode too.

## A4. Finding the bad cells

3 million rows by 20 columns, 673 MB, 12 of the 20 columns not text. All Run; ranges are over five runs, or four where marked *.

| Step | Time | Peak memory |
| --- | --- | --- |
| DuckDB converts through `columns=` | 2.8, 3.1, 3.2, 5.8 and 12.2 s | 1.6 GB |
| Text read, `CAST` in the same SELECT | 2.5 to 5.9 s | 1.6 GB |
| Text into a table * | 3.6 to 5.3 s | 1.9 to 2.1 GB (up to 3.1 GB in other runs) |
| Text into a table with `row_number() OVER ()` and a file name | 13 s (14 to 28 s for the file with bad cells) | 1.4 to 1.8 GB |
| Find up to 5 bad rows, one scan over all 12 columns | 0.2 to 0.7 s | no more |
| Find up to 5 for each column, `UNION ALL` | 0.2 to 0.7 s | no more |
| Convert the text table into a second, typed table | 0.6 to 1.6 s | 1.8 to 2.2 GB with both |
| Find the bad rows by reading the file again, no table | 5.6 to 9.1 s | 0.3 to 0.55 GB |

- The search found all four planted cells, at rows 17, 1,500,000, 2,000,000 and 2,999,999. The clean file, where the search must scan everything, took the same time.
- Text into a table and then converting came to about 4 to 7 s with no row number added during the read, against about 3 to 6 s for the direct read (leaving out its 12 s run).
- The direct read stops at the first bad cell with its line, column and value.
- A failed `CAST` from the text table names only the column and value: `Could not convert string "oops" to DECIMAL(18,2) when casting from source column price`.

### Casts written over a CSV read

- **DuckDB moves the cast into the reader.** `SELECT k, TRY_CAST(v AS INTEGER) FROM read_csv(...)` over `v` = `1`, `oops`, `3` **failed**: `CSV Error on Line: 3 ... Could not convert string "oops" to 'INTEGER' ... This type was auto-detected from the CSV file.` A plain `CAST` gave the same error, so it names the line (Run).
- It gave NULL for `oops`, as it should, when any of these held (Run): `v` was also selected as text; the read had `row_number() OVER ()`; the CTE was `MATERIALIZED`; the text was in a table; the cast was over an expression such as `NULLIF(v, 'NA')`; or `SET disabled_optimizers = 'type_pushdown'`.
- **The move can change the answer.** With `dateformat='%d/%m/%Y'` set, `CAST(v AS DATE)` of `03/01/2026` worked over the read and failed from a table (Run).
- `TRY_CAST` over text in a Parquet file gave NULL correctly (Run).

### What a cast accepts

`TRY_CAST` took these without complaint (Run): `' 12 '`, `1e3`, `1_000` and `0x10` as INTEGER; `1.6` as INTEGER, giving 2; `1.239` as DECIMAL(10,2), giving 1.24; `t` and `yes` as BOOLEAN; `2026-01-03 10:00` as DATE, losing the time; `infinity` as DATE. The CSV reader's own conversion took the first five the same way.

## A5. Row numbers

- Each file read on its own, 3 million records, `row_number() OVER ()` in the `CREATE TABLE AS` over the read. **The number matched the id on every record, every time** (Run): `.csv` and `.csv.gz`, with and without quoted line breaks (600,000 of them), threads 1, 4 and 16 (the default here), `parallel` true and false, six rounds: 144 checks. `nextval` of a sequence matched too, in 72 checks with `parallel=true`.
- The number is the record's position: a quoted break does not add to it, and a blank line is not counted (Run). It is therefore not the line number DuckDB's errors give, which counts the header and blank lines.
- **It is slow on a wide file.** Over the 20-column file: text alone 3.6 to 5.3 s; with `row_number()` 12.4 to 13.0 s; with a sequence 12.6 to 13.4 s; typed columns with `row_number()` 10.2 to 11.4 s (Run).
- **`rowid + 1` of the filled table** also matched the id on every record, on the same four files and the wide one, at threads 1, 4 and 16, six rounds, 90 checks (Run), and added no time. It rests on `preserve_insertion_order`, which is on by default: with it off, `rowid` was wrong on all or nearly all records of the wide file, in six runs (Run), while `row_number()` still matched on `rn.csv` (Run).
- `read_csv` has no row number of its own: `Binder Error: The file_row_number option is not supported by this reader` (Run).

## A6. Formats, column by column

All Run.

- `dateformat`, `timestampformat`, `decimal_separator` and `thousands` do **nothing** to a column read as VARCHAR and left so. (They do act if a cast is moved into the reader, above.)
- Each column can have its own rule in SQL. This worked:

  ```sql
  SELECT try_strptime(uk, '%d/%m/%Y')::DATE AS uk,
         try_strptime(stamp, '%d/%m/%Y %H:%M') AS stamp,
         TRY_CAST(replace(replace(amount, '.', ''), ',', '.') AS DECIMAL(18,2)) AS amount,
         CASE flag WHEN 'Y' THEN true WHEN 'N' THEN false END AS flag
  FROM read_csv('formats.csv', auto_detect=false, ...)
  ```

  `03/01/2026`, `1.234,50` and `Y` gave 2026-01-03, 1234.50 and true. Values that did not fit gave NULL.
- `strptime` fails instead: `Could not parse string "13/13/2026" according to format specifier "%d/%m/%Y" ... Month out of range, expected a value between 1 and 12`. It names no column, file or row.
- `try_strptime(x, ['%d/%m/%Y', '%d %b %Y'])` tries several formats.
- It gives a TIMESTAMP, or a TIMESTAMP WITH TIME ZONE when the format has `%z`.
- **It is loose:** `%d/%m/%Y` took `3/1/2026` and ` 03/01/2026 `, and read `03/01/26` as **the year 26**. It refused text left over at the end.
- The `replace` form is loose too: `1.2.3,5` became 123.50.

## B. Parquet types

All Run. The type is the one `DESCRIBE SELECT * FROM read_parquet(...)` and `parquet_schema().duckdb_type` both gave; they agreed on every column. A = written by Arrow, D = by DuckDB.

| In the file | DuckDB type | Written by |
| --- | --- | --- |
| BOOLEAN | BOOLEAN | A, D |
| INT 8, 16, 32, 64 signed; bare INT32, INT64 | TINYINT, SMALLINT, INTEGER, BIGINT; INTEGER, BIGINT | A, D |
| INT 8, 16, 32, 64 unsigned | UTINYINT, USMALLINT, UINTEGER, UBIGINT | A, D |
| FLOAT16, FLOAT, DOUBLE | FLOAT, FLOAT, DOUBLE | A (FLOAT16), A, D |
| DECIMAL to precision 38, stored as INT32, INT64, fixed or plain bytes | DECIMAL(p,s), exact | A, D |
| **DECIMAL(50,2)** | **DOUBLE**, digits lost | A |
| DATE | DATE | A, D |
| TIME ms, us / ns | TIME / TIME_NS | A, D / A |
| TIME us, adjusted to UTC | TIME WITH TIME ZONE | A, D |
| TIMESTAMP ms, us / ns, not adjusted | TIMESTAMP / TIMESTAMP_NS | A, D |
| TIMESTAMP ms, us / ns, adjusted to UTC | TIMESTAMP WITH TIME ZONE / TIMESTAMPTZ_NS | A, D (us only) |
| INT96 | TIMESTAMP, no zone | A |
| INTERVAL | INTERVAL | A, D |
| STRING; ENUM | VARCHAR | A, D; A |
| JSON; UUID | JSON; UUID | A, D |
| BYTE_ARRAY or FIXED_LEN_BYTE_ARRAY with no annotation | BLOB; VARCHAR with `binary_as_string=true` | A, D; A |
| BSON | **the whole file is refused** | A |
| LIST, STRUCT, MAP | `INTEGER[]`, `STRUCT(x INTEGER, y VARCHAR)`, `MAP(VARCHAR, INTEGER)` | D |

- Parquet has no timestamp in seconds: DuckDB's TIMESTAMP_S was written as microseconds. DuckDB's own ENUM, HUGEINT, fixed-size array and BIT were written as string, DOUBLE, list and string.
- **BSON:** `IO Error: Unsupported converted type (20)`, from `read_parquet` even for another column, and from `parquet_schema`. No file name.
- **Nullability** shows in `parquet_schema` as `repetition_type`, REQUIRED or OPTIONAL. `DESCRIBE` says `YES` for every column, REQUIRED ones too. DuckDB's own `COPY` writes REQUIRED for any column with no NULL in it: the same nullable column was REQUIRED in one file and OPTIONAL in the next.
- **Time zones.** The instant is kept (`epoch_us` was the same in every zone). It is **shown and cast in the session's zone**: noon UTC was `2026-07-01 22:00:00+10` as text here, and in `Pacific/Auckland` cast to TIMESTAMP or DATE as 2 July. `x AT TIME ZONE 'UTC'` gave noon in every zone.
- **Scoot's DuckDB takes the machine's zone:** the zone of the machine it ran on, and `Europe/Paris` with `TZ=Europe/Paris` set (Run). `duck.Open` sets no zone (Read, `internal/duck/duck.go`).

### 7. Several Parquet files in one read

All Run. "First" is the first file in the list.

| Files | Plain | `union_by_name=true` |
| --- | --- | --- |
| Names in another order, or another case | Matched by name | same |
| Column missing from a later file | **Fails**, names the file | NULL |
| Column only in a later file | **Dropped, no error** | Added, NULL in the first |
| INTEGER first, BIGINT later | INTEGER; fails if a value is too big, names the file | BIGINT |
| BIGINT first, INTEGER later | BIGINT | BIGINT |
| INTEGER first, text later | INTEGER; fails on text that is no number, names the file | VARCHAR, no error |
| Text first, INTEGER later | VARCHAR, no error | VARCHAR, no error |
| DECIMAL(10,2) first, DECIMAL(12,4) later | DECIMAL(10,2): **12345678.1234 became 12345678.12, no error** | DECIMAL(12,4) |
| TIMESTAMP first, TIMESTAMPTZ later | TIMESTAMP, the later file's values **moved to session time** | TIMESTAMPTZ, the first file's values **taken as session time** |
| TIMESTAMPTZ first, TIMESTAMP later | TIMESTAMPTZ, the later file's values taken as session time | same |

- The errors:
  - `Failed to read file "p_missing.parquet": schema mismatch in glob: column "amount" was read from the original file "p_base.parquet", but could not be found in file "p_missing.parquet".`
  - `Error while reading file "p_int64.parquet": failed to cast column "id" from type BIGINT to INTEGER: : Type INT64 with value 5000000000 can't be cast because the value is out of range for the destination type INT32`
- `duckdb-local-file-reads.md` says INTEGER and BIGINT widen without `union_by_name`. That holds only when the BIGINT file comes first.
- **Footers alone give each file's columns.** This returned one line a file, names in the file's order and case:

  ```sql
  SELECT file_name, string_agg(name || ' ' || duckdb_type, ', ' ORDER BY column_id)
  FROM parquet_schema('p_*.parquet') WHERE column_id > 0 GROUP BY file_name
  ```

  Nested columns list their inner parts as lines too, so picking the top level needs `num_children`.
- Over 500 files of 20 columns and 1,000 rows, `parquet_schema` took 0.07 to 0.31 s, and `parquet_file_metadata` (row counts) 0.04 to 0.05 s. Reading all the data took 0.9 to 1.7 s. Local disk, files just written, so probably still in memory.
- A file in the list that is not Parquet fails the call and is named: `No magic bytes found at end of file 'plain.csv'`.

### 8. A cast that fails

All Run.

- `SELECT id::INTEGER ... FROM read_parquet([three files])` gave `Conversion Error: Could not convert string 'five' to INT32 when casting from source column id`. It names no file and no row.
- This found them:

  ```sql
  SELECT filename, file_row_number, id
  FROM read_parquet([...], union_by_name=true, filename=true, file_row_number=true)
  WHERE TRY_CAST(id AS INTEGER) IS NULL AND id IS NOT NULL LIMIT 5
  ```

  | filename | file_row_number | id |
  | --- | --- | --- |
  | `p_string.parquet` | 0 | five |
  | `p_late.parquet` | 150000 | oops |
  | `p_late.parquet` | 299999 | oops |

- **`file_row_number` starts at 0.** ADR 0024 says `row_number` counts from 1.
- `filename` and `file_row_number` can be selected without asking for them with an option.
- Casts between numbers round without error: DECIMAL(18,4) to DECIMAL(18,2), 1.6 to INTEGER 2, nanoseconds to microseconds.

## Not established

- **Other writers.** No file from `pyarrow`, Spark, pandas or Polars was read. The Arrow files came from the Go library's low-level writer, so LIST, STRUCT and MAP were only tried as DuckDB writes them, and the older two-level list layout not at all.
- **Real timings.** Every time was taken on a busy machine, with the files probably in the page cache. Why one text read with `rowid` took 18.8 s against 5 s otherwise was not looked into.
- **Row order as a promise.** Neither `row_number()` nor `rowid` was wrong once with order kept, but nothing shows DuckDB promises it. Nothing was tried with a table spilling to disk under a low memory limit.
- **Whether `type_pushdown`'s treatment of `TRY_CAST`, and `force_not_null`'s, are known faults** or fixed in a later DuckDB. A DuckDB upgrade should run `run-small.sh` again.
- **Other delimiters, quotes and escapes.** Every read used a comma and a doubled quote. A backslash escape and a delimiter of several characters were not tried.
- **UTF-16** beyond four short lines, big-endian without a mark, and characters outside the basic plane.
- **Windows and macOS.** Everything ran on Linux; the default time zone there was not checked.
