# Oracle dates keep their printed date

Oracle labels days before 1582-10-15 with the Julian calendar; DuckDB and SQL Server use the Gregorian calendar throughout. The `oracle_scanner` extension carries the day across, so every earlier Oracle date arrives with a different printed date, between 2 days earlier and 10 days later, and Oracle `0001-01-01` arrives in 1 BC, which SQL Server refuses. No extension setting changes this. Scoot relabels every date and timestamp column of an Oracle extract in DuckDB so that the target shows the date Oracle prints. Dates this early are nearly always placeholders or typing errors, where the printed date is the meaning and the astronomical day is not.

The alternative was to keep the day, which is what the extension does unaided. It loads silently different dates and makes the commonest placeholder, `0001-01-01`, unloadable.

## Consequences

- Relabelling is unconditional: every Oracle source, every date and timestamp column, whether the pipeline reads a table or a query, with no setting to turn it off. Changing this later would change the dates in targets already loaded.
- Twelve Oracle dates have no Gregorian label: 29 February of the years 100, 200, 300, 500, 600, 700, 900, 1000, 1100, 1300, 1400 and 1500. Scoot treats them like any value the target column cannot hold and fails the pipeline run before writing.
- A target date before 1582-10-15 is not the same day as the Oracle value by day count. Arithmetic across that boundary differs from Oracle's by up to 10 days.
- ~~A filter that the extension pushes down to an attached Oracle table compares against the unrelabelled value.~~ No longer applies: extracts are read through a generated query, not the attached catalog (ADR 0008). A date filter scoot writes into Oracle SQL compares against Oracle's own value, which is the printed date.
- Every Oracle pipeline run pays for the relabel on its date columns. The cost at volume has not been measured.

## Amendment: when Go reads Oracle

*Decided with the owner on 20 December 2026, for the Oracle source read through `sijms/go-ora` (ADR 0015). The decision above stands; how it is carried out changes.*

go-ora builds a date from the year, month and day Oracle prints, so its dates already carry Oracle's label and the relabel must not run on them: run again, it moves every early date a second time. But a Go time value cannot hold the twelve dates with no Gregorian label, and go-ora turns each into 1 March with no error. It also stamps the server's clock offset on every date. So scoot does not take go-ora's time values. It registers a decoder of its own for `DATE` and `TIMESTAMP` result columns, which reads Oracle's bytes and writes the printed date's fields straight into the extract table.

- A value the target cannot hold, one of the twelve dates or a date before year 1, is not written as a timestamp. Its printed text goes into a companion text column beside the date column, which is NULL for every other row. The check before writing reads the companion column, reports the value as Oracle prints it and fails the pipeline run before writing, as before, and the column never reaches the target. A row with companion text holds a value, and is not also reported as NULL.
- The decoder works on whatever the statement returns, so a query pipeline's dates are guarded as a table pipeline's are.
- The alternatives were reading every date as `TO_CHAR` text, which took about 5.4 times the extension's time on a table of dates against 2.3 unguarded, and a hidden text column in the generated SELECT for values before 1582-10-15, which took 3.4, cannot be added to a query pipeline's SQL, still needs go-ora told that the server is at UTC, and names a date before year 1 differently from Oracle.
- The decoder is registered on the driver, so it holds for every Oracle connection of the process. It depends on a call go-ora has only from v3.
- Its speed has not been measured. It was chosen on condition that a run on a runner shows it no slower than the hidden text column; if it is slower, the hidden text column is the fallback.
- The session time zone is still set to +00:00, and a `TIMESTAMP WITH LOCAL TIME ZONE` is still read through `SYS_EXTRACT_UTC` (ADR 0008).

### What later tickets settled

*Added 21 December 2026. This replaces the two bullets above on how the decoder is registered and on its speed.*

- The decoder is no longer registered on the driver as a coder for dates. Scoot carries a fork of go-ora with a raw sink, which hands every column's bytes as the server sent them to scoot's own decoders (ADR 0015's amendment). The date decoder is one of them, and the companion text column is unchanged.
- Its speed was measured twice on 4-core GitHub runners: a table of dates, each with its companion column, landed in 0.93 to 0.96 of the extension's time, against 3.86 and 4.27 for the hidden text column. The condition above is met and the hidden text column is no longer the fallback on speed.
- *Added 22 December 2026 (#218).* The relabel of the decision above no longer runs, and the day-carrying extension is gone. The companion column is `<column>__PRINTED` in the stage, with underscores added until no column has the name; the check reads it and it never reaches the target. The twelve dates and a date before year 1 reach it through the sink, on XE 21, so the next bullet's "not yet run" is closed.
- Not yet run through the sink: the twelve dates and a date before year 1 reaching the companion column. The decoders are conditional on a round trip of every mapped Oracle type against `oracle_scanner` (#192). If it fails, the fallback is go-ora's own decoding with the hidden text column.
