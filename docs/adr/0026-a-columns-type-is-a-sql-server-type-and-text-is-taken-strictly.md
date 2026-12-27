# A column's type is a SQL Server type for every pipeline, and a value that arrives as text is taken strictly

An Excel cell or a CSV field often reaches scoot as text: `1,200`, `(9.00)`, `03/04/2026`, `Y`. ADR 0025 has scoot convert such text itself, since DuckDB's conversions were seen to give the year 26 for `03/01/26`, 123.50 for `1.2.3,5` and 2 for `1.6` into an integer. This says how a type is written and what each type takes. It holds for every value that arrives as text, and for an Excel cell's stored value.

**A pipeline that reads data files writes a column's type as a database pipeline does:** a SQL Server type as in T-SQL, from the same fixed list, with `nullable:` beside it. There are no plain words such as `number` or `yes_no`. The type's family says what is taken from the value:

- `char`, `varchar`, `nchar`, `nvarchar`: text.
- The integer types, `decimal`, `numeric`, `money`, `smallmoney`, `float`, `real`: a number.
- `date`, `datetime2(n)`, `datetime`, `smalldatetime`, `time(n)`: a date or a time.
- `bit`: yes or no.

**With nothing more declared, each family takes only what can be read one way.**

- **A number** is digits, a leading `-` or `+`, one `.` as the decimal mark and an exponent (`1.5E-7`). Anything else needs a key on the column: `decimal_mark`, `thousands_mark` (taken only in groups of three), `negative: [brackets, trailing_minus]`, `symbols` (removed from either end) and `percent: true`, which takes `15%` as 0.15, as Excel stores it, and still takes `0.15`.
- **A date or time** is ISO text (`2026-12-27`, `2026-12-27 14:05:00`, `T` allowed, `14:05`). Anything else needs `formats:`, a list written in the letters of T-SQL's `FORMAT()`: `d/M/yyyy HH:mm:ss`. A value that fits two listed formats with different results fails; the order of the list never decides.
- **Yes or no** is `true`/`false`, `yes`/`no`, `y`/`n` or `1`/`0`, whatever the case. `yes:` and `no:` lists on the column replace that set.
- **A duration** is a number column with `duration: hours` (or `minutes`, `seconds`, `days`). It converts a stored duration to that unit and reads text as `h:mm` or `h:mm:ss`.

`decimal_mark`, `thousands_mark`, `negative`, `symbols` and `formats` may also be given once in the `csv:` or `excel:` block. A column's own key replaces the block's and does not add to it.

**A value that does not fit fails the pipeline run with the target untouched.** Scoot converts every column of the whole file set before it fails, then reports for each column how many values did not fit and the first five in file order. Each is named by data file, sheet and cell, or by record number in a CSV file, with the value, the declared type and the reason. Where a key would have made the value fit, the message names the key.

Turned down:

- **Plain words (`text`, `number`, `date`, `yes_no`, `hours`),** alone or beside SQL Server types. Each needs a second decision about what it lands as, a project would hold two vocabularies, and `text` is already a SQL Server type that means something else.
- **Taking `1,200`, `(9.00)` or `£124.00` unasked.** `1,200` is 1.2 in half of Europe.
- **Excel's own format letters.** `mm` is a month or a minute by where it stands.
- **strptime letters (`%d/%m/%Y`).** The authors write T-SQL.
- **Trying a list of formats in order and taking the first that fits.** `03/04/2026` would load as whichever was listed first, with nothing said.
- **Failing on the first value that does not fit.** A month's file would cost a run for each mistake.
- **Landing a duration as Excel's fraction of a day and leaving the rest to dbt.** The text `36:30` in a CSV file could then load only as text.

## Consequences

- **A narrower scale rounds, half away from zero,** as it does in a database pipeline, and is not a failure. An integer type takes only a whole value: `1.6` fails, and `1.0` and `1E3` fit.
- **An Excel stored number is first rounded to 15 significant digits,** which is what Excel shows, so `3.0000000000000004` is 3.
- **A stored number in a date column is a date serial, whatever the cell's number format.** It is also tried as its digits against `formats:`, under the rule for two fits, so `20261227` loads under `yyyyMMdd` and `261227` under `yyMMdd` fails.
- **A `date` column drops a time,** stored or written. A `time` column takes a stored number only from 0 up to 1, so a stored date with a time fails there, and so does a duration of a day or more.
- **The workbook's date system is honoured.** Serial 60 in the 1900 system, a day that never was, fails, and so do 0 and negative serials. A stored date and time is rounded to the nearest millisecond before it is fitted to the type.
- **In a format, `d`, `M`, `H`, `m` and `s` take one or two digits and the doubled letters exactly two.** `yy` follows SQL Server's default: 00 to 49 are 20xx, 50 to 99 are 19xx. Month names and `tt` are English and ignore case. A time zone offset is refused.
- **A name part's `format:` (ADR 0024) uses the same letters.**
- **A null word is matched before anything else,** against the whole value as shown, trimmed, ignoring case, for every type.
- **An Excel cell of spaces only is empty text in a text column and NULL in any other,** as a quoted empty CSV value is.
- **An Excel boolean cell fits `bit` and text only.** A stored number in a `bit` column fits only as 1 or 0. A date-formatted cell in a number column lands its serial. A formula with no saved value fails, whatever the type.
- **A number, a date and a yes or no ignore the spaces around them.** A symbol, a thousands mark or a bracket that is not declared is never removed.
- **The checks scoot already makes before it writes** (lengths, NULLs in `nullable: false` columns, ranges) follow the conversion and name the cell in the same way.
- **A Parquet column's `type:` is written the same way** and is a column override: the file's own typed value is converted as a database pipeline's is, not by these rules.
- **The format reader must give, for each cell,** its stored value, its kind (number, text, boolean, error, blank, or a formula with no saved value), its number format (for a text column, which reads the cell as shown), and the workbook's date system.
