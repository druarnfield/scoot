# The types of a SQL Server source

For the person who writes a project's files: what each type of a SQL Server source lands as, and what to cast in a query. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

Types map to themselves, with these exceptions: `datetime2(7)` and `time(7)` become `(6)`, `rowversion` becomes `binary(8)`, and `text`, `ntext`, `image` and `xml` become `varchar(max)` (in the source collation), `nvarchar(max)`, `varbinary(max)` and `nvarchar(max)`.

**`datetimeoffset` is refused**, and a column override does not lift it. Cast it in the query:

```sql
CAST(col AS datetime2(n))                   -- the local wall clock
CAST(col AT TIME ZONE 'UTC' AS datetime2(n)) -- the instant, in UTC
DATEPART(tz, col)                           -- the offset, in minutes, as a second column
```

`sql_variant`, `hierarchyid`, `geography` and `geometry` are refused too: cast or drop them.

A `table` pipeline reads every `char`, `varchar` and `text` column through a cast to `nchar`/`nvarchar` (`CAST(col AS nvarchar(n))` for `varchar(n)`, `CAST(col AS nchar(n))` for `char(n)`, `CAST(col AS nvarchar(max))` for longer ones) whatever its collation, and the target keeps the source type and collation. A `query` is sent as written.

In a `query` or `query_file`, a `char`, `varchar` or `text` column in a collation that is not `_UTF8` is refused, with a message naming each column and the cast to write. The cast makes the column `nvarchar(n)`; a column override is the way back to `varchar(n)`.
