# Parquet files Spark wrote

Small Parquet files written by Apache Spark 4.3.0 (parquet-mr 1.17.0), which scoot's tests read as a file from a lake would be read (issue #434; file sources spec #394, section 9). Every value is made up. Every other Parquet file of the tests is written by DuckDB, or is a footer written by hand.

They are committed because a pull request's tests have no JVM. They were written once, on 30 December 2026:

```
uv run write.py      # needs a JVM, 17 or later; it was run on OpenJDK 21
```

`internal/fileread/spark_parquet_test.go` reads each file and compares every type and value with what `write.py` states, written out again there by hand. `internal/engine/local/spark_parquet_test.go` loads two of them into SQL Server. The tests hold to what the files say and not to their bytes, so files written again pass.

## The files

Spark runs with its defaults but for what the table gives, in a session whose time zone is Australia/Perth, so that a time wrongly taken as the session's would show.

| File | Spark's settings | What it is for |
|---|---|---|
| `defaults` | none | Every type below, with timestamps as INT96 and decimals as INT32, INT64 or fixed-length bytes by their digits |
| `timestamp-micros` | `spark.sql.parquet.outputTimestampType` = `TIMESTAMP_MICROS` | The same rows, timestamps as microseconds adjusted to UTC |
| `timestamp-millis` | the same = `TIMESTAMP_MILLIS` | The same rows, timestamps as milliseconds, to which Spark cuts them |
| `legacy-format` | `spark.sql.parquet.writeLegacyFormat` = `true` | The same rows, every decimal as fixed-length bytes, as Spark 1.4 and earlier wrote them |
| `behind-a-setting` | `spark.sql.timeType.enabled` and `spark.sql.timestampNanosTypes.enabled` = `true` | TIME to the microsecond and the nanosecond, and timestamps to the nanosecond, with and without UTC. Spark 4.3.0 has these types off by default |
| `no-type-of-its-own` | none | A column of NULL that was never given a type, and the two kinds of interval, which Spark writes as plain numbers |

The first four hold four rows: an ordinary one, the two ends of what the columns hold, and NULLs. Two of their columns, `nothing` and `never`, are NULL in every row.

## What Spark cannot write

Of the types in the type table, Spark has none that it writes as these, by its [data types](https://spark.apache.org/docs/4.3.0/sql-ref-datatypes.html) and its schema converter (`ParquetSchemaConverter.scala`, tag v4.3.0):

- an unsigned integer: UINT8, UINT16, UINT32, UINT64
- FLOAT16
- UUID, ENUM and JSON
- bytes of a fixed length that are not a decimal
- TIME in milliseconds, and a timestamp in milliseconds that is not adjusted to UTC

## Not covered

- Another version of Spark. A Spark 2 states a timestamp by its converted type only: a footer written by hand covers that in `parquet_test.go`, with no row.
- Dates and times so old that the Julian and Gregorian calendars differ on them, which Spark by default refuses to write.
- Lists, maps, structs, variants and the spatial types, which have no SQL Server type.
