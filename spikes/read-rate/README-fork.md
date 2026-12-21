# Can minor changes to go-ora in a fork bring an Oracle read within 1.25 times oracle_scanner's time?

A throwaway prototype for ticket #188 (map #152), on the harness of ticket #161 (`README.md`). Never merged.

**Answer.** Yes on two of three tables and at the line on the third, with a 92-line addition to go-ora and scoot decoding every value itself. Three smaller changes alone (32 lines) about halve the time and do not get there. The floor and whether to carry the fork are the owner's to decide.

## The figures

Two runs of the hand-triggered workflow on 21 December 2026, each on a 4-core `ubuntu-24.04` runner with Oracle XE 21 in a container on the same machine: runs 50789470209 and 50793086112, three repetitions each, the extension and every variant back to back in each repetition. Each figure is a variant's time to land the table over the extension's in the same repetition, the median of three, through the table function as built; first run, second run. Full tables are in `summary-gha-fork-1.md` and `summary-gha-fork-2.md`, raw runs in `results-gha-fork-*.jsonl`.

| Table | go-ora v3 at `827975e` | Three small changes | Raw sink, default fetch | Raw sink, `PREFETCH_ROWS=1000` | Raw sink, 10,000 |
|---|---|---|---|---|---|
| fact, 5,000,000 x 10 | 7.60, 8.75 | 4.36, 4.86 | 1.24, 1.25 | 1.13, 1.09 | 0.86, 0.89 |
| wide, 2,000,000 x 30 | 6.15, 7.39 | 3.29, 3.60 | 1.52, 1.46 | 1.19, 1.28 | 1.20, 1.27 |
| dates, 2,000,000 x 9 | 4.40, 5.26 | 2.83, 3.29 | 0.95, 0.93 | 0.96, 0.96 | 0.91, 0.90 |
| LOB, 100,000 rows | 1.04, 1.18 | 0.98, 1.12 | not built | not built | not built |

The first two columns read dates as binary with no leap-day guard. The raw sink columns carry the guard's option C: scoot's decoder and a companion text column beside every date. With guard B (the hidden text column) the small changes land at 4.70, 5.38 on fact, 3.49, 3.79 on wide and 3.86, 4.27 on dates.

Every table landed is the extension's: row count, column types and a checksum of every row, in both runs.

- **The wide table is at the line, not inside it:** 1.19 and 1.28 at 1,000 rows a fetch. With its rows decoded and dropped it is already at 1.29, 1.33 where the fetch alone is 1.04, 0.92: the cost is scoot's side, a Go string for each of eight VARCHAR2 values and a RAW a row, and the hand-off of each string. Nothing was tried on that.
- **The fetch size matters to the raw sink** and hardly to the driver's own path. go-ora sizes a fetch at about 128 KiB of declared row width, which is few rows of a wide table.
- **Unchanged v3 is further from the extension than v2 was** on ticket #161 (4.2 on fact, 3.1 on wide, 2.3 on dates). The extension was also faster on these runners, so the two tickets' ratios do not compare.
- **Allocations a row:** 55, 160 and 38 unchanged; 34, 75 and 19 with the small changes; 0, 11 and 0 through the raw sink.
- **Hand-offs over the raw sink:** the parallel table function equals the one as built; Arrow in 122,880-row batches is ahead on fact (1.14, 1.10), level on wide, at up to twice the memory.

## Where the time went

Profiled on the dev machine's 100,000-row tables, unchanged v3, rows dropped in Go; shares of CPU samples, indicative only. About 45% was the Go runtime collecting what the driver allocates, about 5 objects a value. The largest cause was a coder of about 190 bytes copied for every value (67 to 78% of bytes allocated, 18% of CPU). Converting values was about 10%, reading value bytes about 8% with a slice for every value and every single byte, an error built and dropped for every string value 6% on the wide table, the network about 10%. The hand-off into DuckDB was 9 to 12% of a landed read.

## The changes

The copy is `go-ora-v3/`: go-ora v3 at master commit `827975e` without its tests and examples, a `replace` directive in `go.mod` pointing at it. Its first commit (`4265835`) is the source unchanged; each change is a commit of its own.

| Change | Lines | Upstream | What scoot takes on |
|---|---|---|---|
| `GetStringCoder` builds its error only when it returns it | +6 -3 | As it stands | Nothing |
| One coder a result column, where one was copied for every value | +22 | Probably | A list of the types whose coder keeps no state |
| One byte read from the input buffer without a slice | +4 | As it stands | Nothing |
| A raw sink: `Connection.SetRawSink`, `DataSet.DrainRaw`, `GetClrView` | +92 | Uncertain: a new public interface | Decoding every value: `rawbytes.go`, 424 lines here |

The raw sink hands each column's bytes as the server sent them, valid for the call, and the driver keeps no row. It is ticket #180's mechanism (scoot's own decoder on a date's bytes) widened to every type, by another door: #180 registers a coder with `AddParameterCoder`, which still copies a coder and boxes a value for each one.

## Not built or measured

- A database character set other than UTF-8: the sink's strings are taken as UTF-8. The code-page Oracle was not run.
- LOB columns through the sink. The driver's own path is level with the extension on them.
- The twelve leap days and a date before year 1 through the companion column: built, not exercised.
- `NUMBER` as infinity (refused), an unconstrained `NUMBER` and `FLOAT`; `BINARY_FLOAT`, `NCHAR`, `ROWID`, intervals: no decoder.
- A 19c, a database on another machine, a query pipeline, more than one stream.

## Running it

    make extensions
    spikes/read-rate/build-fork.sh
    cd spikes/read-rate
    ./readrate -db ora -shape fact -rows 100000 -setup
    ./run-fork.sh fact 1 && ./summ.py

The workflow is `.github/workflows/spike-bulk-encoder.yml` on this branch, started by hand.
