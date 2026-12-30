# Parquet files

For the person who writes a project's files: what each type a Parquet file states lands as, and what `columns` does for a pipeline that reads Parquet files.

```yaml
# pipelines/sales/events.yaml
source: sales_share
files: events/{month}/*.parquet
format: parquet
target: staging.events
strategy: append
```

A Parquet file states its columns and their types, so the pipeline need not. **With no `columns`, every column of the files loads,** in the order the first file has them, each under the type its file states:

| The file states | The target column is |
|---|---|
| BOOLEAN | `bit` |
| INT8, INT16 | `smallint` |
| INT32 | `int` |
| INT64 | `bigint` |
| UINT8 | `tinyint` |
| UINT16 | `int` |
| UINT32 | `bigint` |
| UINT64 | `decimal(20,0)` |
| FLOAT16, FLOAT | `real` |
| DOUBLE | `float` |
| DECIMAL(p,s) of at most 38 digits | `decimal(p,s)` |
| DATE | `date` |
| TIME | `time(6)`, or `time(7)` from nanoseconds |
| TIMESTAMP | `datetime2(3)`, `(6)` or `(7)` by its unit; an INT96 timestamp as `(6)` |
| TIMESTAMP adjusted to UTC | `datetimeoffset` of the same precision, at `+00:00` |
| STRING, ENUM, JSON | `nvarchar(4000)`, with the warning `unknown_string_length` |
| BYTE_ARRAY with no other type | `varbinary(8000)`, with the same warning |
| FIXED_LEN_BYTE_ARRAY(n) | `binary(n)`, or `varbinary(max)` past 8,000 bytes |
| UUID | `uniqueidentifier` |

```yaml
# part of a pipeline file
columns:
  id: {nullable: false}
  net: "decimal(18,2)"
  note: {type: nvarchar(200), optional: true}
  region: {optional: true}
  placed_at:
```

- **Where `columns` is given it is the whole table,** as for any data file: a column of the files that is not listed is not loaded, and the target has the listed columns in the listed order.
- An entry may leave its type off, as `placed_at:` does, and the column then lands under the type its file states.
- **A `type` is a [column override](target.md#column-overrides).** The file's value is converted to it as a database pipeline's is, not as CSV text is: a `DOUBLE` under `decimal(18,2)` is rounded, and a timestamp under `date` drops its time.
- A value that does not convert fails the pipeline run, naming the data file, the record counted from 1 and the value.
- A value too long for a declared `nvarchar(200)` fails the check before writing.
- **Every column may be NULL,** unless its entry says `nullable: false`. Whether the file marks a column REQUIRED is ignored: the next file may not.
- **`optional: true` lets a file lack the column,** which is then NULL for that file's rows. Without it a listed column a file lacks fails the pipeline run.
- An optional column listed with no type must be in at least one file of the run, or nothing says what type it is.
- **[File columns](file-columns.md) are declared as for any data file,** and stand after the file's own. A name part needs no `columns`. An entry with `from` needs it, and `columns` is then the whole table: list the columns of the data too, each by its name alone where its file's type will do.
- The row's number is the record's place in its file, from 1.
- **`header`, `column` and the keys of how a value is written are refused:** they are for a file that states no types.
- **A column is found by its name whatever the case.** Any name may be loaded, `file_row_number` included.
- Two columns of one file whose names differ only by case fail the pipeline run if the name would be loaded; leave it out of `columns` and it is in nobody's way.
- **The files of one run must agree.** Before any row is read scoot compares the footers of the run's files by column name. A column that some files lack, or whose type differs between two files, fails the pipeline run and blocks `plan` (`files_differ`), naming the column and two files. Scoot widens nothing: an `INT32` in one file and an `INT64` in the next differ. List the column as `optional` where files lack it, give it a `type` where the files state different ones, or leave it out of `columns`.
- A column with a `type` is not compared.
- **A type with no SQL Server type is refused** by `plan` and `run` (`refused_type`), naming the column: a list, a struct, a map, an interval, a time adjusted to UTC, a decimal of more than 38 digits and any type not in the table. Giving it a `type` does not help. Write `columns` and leave it out. **A file with a BSON column cannot be read at all,** whatever `columns` lists, and the failure names the file.
- **Text and bytes have no length in a Parquet file.** They land as `nvarchar(4000)` and `varbinary(8000)` with the warning `unknown_string_length`, and a longer value fails the check before writing. Declare a `type` to give the column its own length, or `nvarchar(max)`.
- **A timestamp adjusted to UTC lands as `datetimeoffset` at `+00:00`.** Scoot reads the file with its DuckDB's time zone set to UTC, so the machine's zone changes nothing. Under a declared `datetime2` it lands as the UTC time.
- A timestamp not adjusted to UTC is a `datetime2` with the digits the file has.
- **A nanosecond value finer than 100 ns is cut to 100 ns,** since `datetime2(7)` and `time(7)` hold no more: `05:06:07.123456789` lands as `05:06:07.1234567`, as a fraction is cut in every other read.
- A coarser `type` that is declared is converted to, and rounds.
- **`plan` reads the footers and no row.** When every listed column has a `type`, it reads no file at all, and then only a run meets a file that lacks a column. Otherwise it reads the footers of every file a run would read, and its header says how many files and bytes it read.
- **`scoot preview <pipeline>` shows one file's columns and types beside what the pipeline declares:** the newest matching file, or the one `--file` names. [File columns](file-columns.md) are marked as from the file, with what its name gives them. With `--all-files` it compares the footers of every matching file. It needs only the source: no environment is connected to, and nothing is written.

## Files written by Spark

Spark's settings choose how it writes a file, and two files of the same columns may state different types:

| The column in Spark | Written with | Lands as |
|---|---|---|
| `TIMESTAMP` | Spark's defaults: INT96 | `datetime2(6)` |
| `TIMESTAMP` | `spark.sql.parquet.outputTimestampType` set to `TIMESTAMP_MICROS` | `datetimeoffset(6)` |
| `TIMESTAMP` | the same set to `TIMESTAMP_MILLIS` | `datetimeoffset(3)` |
| `TIMESTAMP_NTZ` | any of these | `datetime2(6)` |
| `DECIMAL(p,s)` | the defaults, or `spark.sql.parquet.writeLegacyFormat` set to `true` | `decimal(p,s)` |
| `INTERVAL ... DAY TO SECOND` | the defaults | `bigint`, a number of microseconds |
| `INTERVAL ... YEAR TO MONTH` | the defaults | `int`, a number of months |

- **A `TIMESTAMP` holds the UTC time under either type.** An INT96 does not say that it is adjusted to UTC, so the `datetime2(6)` column holds UTC times, whatever the time zone of the Spark session was.
- **Files written under different settings of the timestamp differ,** and in one run they fail it (`files_differ`). Declare a `type` for the column: under `datetime2(6)` each loads as the UTC time.
- A column that is NULL in every row lands under its type. One that was never given a type, as `SELECT NULL AS note` makes in Spark, states none and is refused (`refused_type`).
- An interval in a file that states it as one is refused. Spark states its intervals as plain numbers, so they load.

Tested in part: [what is tested](what-is-tested.md#parquet-files).
