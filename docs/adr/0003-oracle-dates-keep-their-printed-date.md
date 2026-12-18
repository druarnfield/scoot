# Oracle dates keep their printed date

Oracle labels days before 1582-10-15 with the Julian calendar; DuckDB and SQL Server use the Gregorian calendar throughout. The `oracle_scanner` extension carries the day across, so every earlier Oracle date arrives with a different printed date, between 2 days earlier and 10 days later, and Oracle `0001-01-01` arrives in 1 BC, which SQL Server refuses. No extension setting changes this. Scoot relabels every date and timestamp column of an Oracle extract in DuckDB so that the target shows the date Oracle prints. Dates this early are nearly always placeholders or typing errors, where the printed date is the meaning and the astronomical day is not.

The alternative was to keep the day, which is what the extension does unaided. It loads silently different dates and makes the commonest placeholder, `0001-01-01`, unloadable.

## Consequences

- Relabelling is unconditional: every Oracle source, every date and timestamp column, whether the pipeline reads a table or a query, with no setting to turn it off. Changing this later would change the dates in targets already loaded.
- Twelve Oracle dates have no Gregorian label: 29 February of the years 100, 200, 300, 500, 600, 700, 900, 1000, 1100, 1300, 1400 and 1500. Scoot treats them like any value the target column cannot hold and fails the pipeline run before writing.
- A target date before 1582-10-15 is not the same day as the Oracle value by day count. Arithmetic across that boundary differs from Oracle's by up to 10 days.
- ~~A filter that the extension pushes down to an attached Oracle table compares against the unrelabelled value.~~ No longer applies: extracts are read through a generated query, not the attached catalog (ADR 0008). A date filter scoot writes into Oracle SQL compares against Oracle's own value, which is the printed date.
- Every Oracle pipeline run pays for the relabel on its date columns. The cost at volume has not been measured.
