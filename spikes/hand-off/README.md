# Spike: the hand-off's write (#433)

A measurement spike. This branch never merges. The brief is a comment on
#433, and so is each step's report.

## The three writes

`SCOOT_HANDOFF_WRITE`, or `tablefunc.SetWrite` in a measurement, chooses how
`internal/tablefunc` writes a batch into DuckDB:

| Value | Write | Where |
|---|---|---|
| unset | Today's: the driver's call a value | `tablefunc.go` |
| `bulk` | Candidate A: each column copied into the vector in one pass | `spike_bulk.go` |
| `direct` | Candidate B: the batch is a DuckDB chunk and the output points at it | `spike_direct.go` |

`internal/tablefunc` also counts, for every read (`spike_times.go`):

- **write**: the time inside the function's write;
- **the function waited for a batch**: DuckDB was ready and the kind's reader
  was not, so the reader is the slower side;
- **the reader waited on a full queue**: DuckDB was the slower side.

## Where each thing is measured

| What | Test | Run by |
|---|---|---|
| The write's cost a value, for each kind of column | `TestWriteLoopByKind` in `internal/tablefunc` | `make spike-handoff-kinds`, which prints a CPU profile after it |
| A CSV read by each write | `TestCSVReadFloor`, a second table in its report | `make test-csv-read-floor` |
| An Oracle read by each write | `TestOracleReadFloor`, a second table in its report | `make test-oracle-floor` |
| A SQL Server read by each write | `TestSQLServerReadShare` in `internal/mssql`, on two tables it makes | `make spike-handoff-mssql` |
| That A and B land what today's write lands, for any select list | `spike_bulk_test.go` in `internal/tablefunc` | `go test ./internal/tablefunc` |

The workflow `Hand-off spike` runs the four measurements on a GitHub runner
at a push to this branch. Figures from a development machine are not the
spike's.

## Figures

They are in the comments on #433, with the runs they came from: step 1
(today's hand-off), then steps 2 and 3 (candidates A and B) with the
recommendation.

How much shorter each read was than through today's write, the middle of five
rounds on 4-core runners (A over three runs, B over one):

| Read | A | B |
|---|---|---|
| Oracle, fact, 10 columns | 11.5%, 7.8%, 9.6% | 1.8% |
| Oracle, wide, 30 columns | 17.9%, 21.8%, 21.3% | 11.6% |
| Oracle, dates | 14.5%, 10.7%, 15.3% | 10.5% |
| SQL Server, narrow, 10 columns | -1.1%, 3.3%, 1.1% | 3.0% |
| SQL Server, wide, 30 columns | 2.0%, 5.6%, 5.4% | 3.5% |
| CSV, 20 columns | 23.1%, 25.8%, 24.5% | 23.2% |

CSV over DuckDB's own typed read: today 2.23 to 2.37, A 1.68 to 1.78, B 1.71.

## Not done

- Go's peak memory for either candidate.
- The ceiling of writing final types: each table landed with its stage
  expressions and with `SELECT *`.
- The Oracle and SQL Server packages' own tests against either candidate.
- A second run of B.
- A database across a network.
