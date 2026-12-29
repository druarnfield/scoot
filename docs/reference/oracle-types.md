# The types of an Oracle source

For the person who writes a project's files: what each type of an Oracle source lands as, what to write in a query, and how its dates are read. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

A `table` pipeline reads each column's declared type; a `query` is typed from what the driver reports for each column (type name, precision and scale), with no string lengths and no timestamp digits. Strings are always Unicode on the target (`nvarchar`, `nchar`), `NUMBER(p,0)` with p ≤ 18 is `bigint`, other `NUMBER` is `decimal`, `DATE` is `datetime2(0)`, and `TIMESTAMP(n)` is `datetime2(n)` up to 6 (7 to 9 give `datetime2(6)`, cut and not rounded). `plan` lists every mapping and warning for your pipeline.

In a `query` or `query_file`, scoot applies no read expression, so write the ones you need:

| Column | Write | Why |
|---|---|---|
| `FLOAT`, `FLOAT(p)` | `TO_BINARY_DOUBLE(col)`, or declare `{type: float}` | Scoot reads it as exact text, since a binary float cannot hold every `FLOAT`, so it lands as `nvarchar(4000)` with the warning `unknown_string_length` |
| `TIMESTAMP WITH TIME ZONE` | Convert it in the query to a type that is not text, to the zone you want stored | It is also read as text and lands as `nvarchar(4000)` with the same warning. A value with a region name instead of an offset fails the read. In a `table` pipeline it is refused |
| `TIMESTAMP WITH LOCAL TIME ZONE` | Nothing is needed | Scoot reads it through `SYS_EXTRACT_UTC(col)` for you. Selected as it is, it lands at `+00:00` as `datetimeoffset(6)`, cut to microseconds, and is checked like any other date: see Oracle dates below. |
| `TIMESTAMP(7–9)` | Nothing is needed | Selected as it is, it loads at any date, cut to microseconds |
| `XMLTYPE` | `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)` | Otherwise `plan` and `run` refuse the query when it is opened, before any row is read (`source_metadata_failed`, naming the column) |
| `INTERVAL YEAR TO MONTH`, `INTERVAL DAY TO SECOND` | Cast it, or leave it out | Selected as it is, it is refused in the same place, as `refused_type` |

A `table` pipeline gets these expressions without you writing them.

Other behaviour to know:

- A string with no known length lands as `nvarchar(4000)` and `plan` warns (`unknown_string_length`). Declare the length with an override to silence it.
- An Oracle `NUMBER` without precision, and every `SUM`, `COUNT` or arithmetic result in a query, is `decimal(38,10)` with the warning `unconstrained_number`. Past 10 decimal places a value rounds half up, and a value with 29 or more integer digits fails the read, with an error that names the column and not the value. Override the column to silence the warning.
- A `table` pipeline cannot derive a type for a `NUMBER` that can need more than 38 digits, one with a negative scale such as `NUMBER(38,-5)` or `NUMBER(*,-2)`: no decimal holds it, so `plan` and `run` refuse the column (`refused_type`) before reading a row. Declare its type under `columns`: `decimal(38,0)` where every value has at most 38 digits (a run fails, naming the column, on one that has more), or `nvarchar(n)`, with the n the message gives, to take any. In a `query` such a column is read as text and lands as `nvarchar(4000)`, like any other string.
- A `CHAR(n BYTE)` holding multi-byte text gains trailing spaces up to n characters.
- Scoot checks the extract before it writes anything: string and binary lengths (`nvarchar` counted in UTF-16 code units), NULLs in `nullable: false` columns, every conversion, every date against its target type's range, every `money` and `smallmoney` against its type's range, and every character of an overridden `char`/`varchar` against the code page.
- A violation fails the pipeline run with the target untouched.
- Loss of precision is not a violation.
- The check fails before any row is sent to the target and names the column, the bound it breaks, how many rows break it and some of their values; SQL Server's own refusal of such a value, such as error 2628, names less and comes during the load.

## Oracle dates

Oracle labels days before 1582-10-15 with the Julian calendar; DuckDB and SQL Server use the Gregorian. Scoot reads every Oracle date and timestamp under the label Oracle gives it, so that **the target shows the date Oracle prints**. This holds for every date and timestamp column of every Oracle pipeline, `table` or `query`, with no setting to turn it off, and scoot says nothing about it. `0001-01-01` therefore lands as `0001-01-01`.

- A target date before 1582-10-15 is not the same day as Oracle's by day count, so date arithmetic across that boundary differs from Oracle's by up to 10 days.
- A date filter you write into Oracle SQL compares against Oracle's own value, which is the printed date.
- Twelve Oracle dates have no Gregorian label: 29 February of 100, 200, 300, 500, 600, 700, 900, 1000, 1100, 1300, 1400 and 1500. A pipeline run that reads one fails in the check, before anything is written (`check_failed`), naming the column and printing the value as Oracle does (for example `-0044-03-15 12:34:56`, with ` +00:00` after a local-time-zone column).
- A BC date, or one outside the target type's range (before 1753-01-01 into `datetime`, outside 1900-01-01 to 2079-06-06 into `smalldatetime`), fails the check in the same way.
- Scoot has no sentinel and no clamp: handle placeholder dates in the query.
- A `TIMESTAMP(7–9)` column of a `table` pipeline is read as the text Oracle printed, parsed and cut (not rounded) to microseconds. One that a `query` selects as it is is read like any other timestamp and cut in the same way. Either way a BC value or a Julian-only 29 February fails the check, printed as Oracle prints it.
- A `TIMESTAMP WITH LOCAL TIME ZONE` column that a `query` or `query_file` selects as it is is checked like any other: each of those twelve dates fails the pipeline run in the check. The target holds the UTC wall clock, put at `+00:00` as `datetimeoffset(6)` as for any such column.
- None of this applies to a SQL Server source.
