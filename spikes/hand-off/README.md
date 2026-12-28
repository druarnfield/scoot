# Spike: the hand-off's write (#433)

A measurement spike. This branch never merges. The brief is a comment on
#433, and so is each step's report.

## Step 1: today's hand-off, measured

Nothing of the write is changed yet. `internal/tablefunc` counts three times
for every read (`spike_times.go`):

- **write**: the time inside the function's write loop;
- **the function waited for a batch**: DuckDB was ready and the kind's reader
  was not, so the reader is the slower side;
- **the reader waited on a full queue**: DuckDB was the slower side.

Where they are reported:

| What | Test | Run by |
|---|---|---|
| The write's cost a value, for each kind of column | `TestWriteLoopByKind` in `internal/tablefunc` | `make spike-handoff-kinds`, which prints a CPU profile after it |
| Its share of a CSV read | `TestCSVReadFloor`, a second table in its report | `make test-csv-read-floor` |
| Its share of an Oracle read | `TestOracleReadFloor`, a second table in its report | `make test-oracle-floor` |
| Its share of a SQL Server read | `TestSQLServerReadShare` in `internal/mssql`, on two tables it makes | `make spike-handoff-mssql` |

The workflow `Hand-off spike` runs all four on a GitHub runner at a push to
this branch. Figures from a development machine are not the spike's.

## Figures

None yet.
