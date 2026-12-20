# Prototype: how the slices of a load are read

Throwaway, for the ticket [How should the slices of a load be read so they do not contend on DuckDB's threads, and does that hold the write floor at eight connections?](https://github.com/druarnfield/scoot/issues/175). Never merged. It extends the encoder of [`README-encoder.md`](README-encoder.md); read that first.

## Answer

**One scan handing its chunks to the connections, accepted provisionally by the owner on 20 December 2026.** It was the only read within the write floor (1.25 times the extension's time) on all three tables on the dev machine, on one busy set of five runs; on a GitHub runner every read was within it and none stood apart. A thread cap set around the load and restored did not hold the floor on the text table at 1, 2 or 4 threads.

Encoder time over the extension's at eight connections, medians of five runs, 16 K packets, into a typed bare heap. Bold is over the floor.

| Read | Machine | fact | wide | text |
|---|---|---|---|---|
| A query a slice, as scoot cuts today | dev machine | 0.88 | 0.79 | **2.71** |
| | GitHub runner | 1.05 | 1.09 | 1.05 |
| | GitHub runner, DuckDB at 16 threads | 1.01 | 1.01 | 0.99 |
| A query a slice, 1 thread around the load | dev machine | 0.75 | 1.07 | **1.32** |
| | GitHub runner | 1.03 | 1.00 | 1.03 |
| A query a slice, 2 threads around the load | dev machine | 0.88 | 0.64 | **1.70** |
| | GitHub runner | 1.11 | 0.99 | 1.03 |
| A query a slice, 4 threads around the load | dev machine | 0.65 | 0.91 | **1.52** |
| One scan handing out chunks | dev machine | 0.76 | 0.59 | 1.18 |
| | GitHub runner | 1.00 | 0.91 | 1.03 |
| | GitHub runner, DuckDB at 16 threads | 0.91 | 0.96 | 0.98 |

The dev machine is the shared 16-vCPU VM, against the compose SQL Server 2019; its 1-minute load ran from 5.6 to 23.4 over the set, the extension alone took 2.8 to 5.5 s on text and 6.1 to 14.0 s on wide, and single runs of a candidate spread up to five times. The runner is a 4-core `ubuntu-24.04` with SQL Server 2019 in a container (run 50607038669), load 2.0 to 5.3, ranges mostly within 15%. Runs were interleaved with the extension, the order turning each round. Raw runs, each with its load average: `results-slices.jsonl` (dev machine), `results-gha-slices.jsonl` (runner); `./summ.py <file>` prints the full tables.

- **Rows a second through the one scan:** fact 1,300,000, wide 367,000, text about 510,000 on the dev machine; 2,000,000 to 2,200,000, 450,000 to 470,000 and 760,000 to 800,000 on the runner.
- **The one scan's fetch is serial.** One writer at a time is inside DuckDB's fetch: about 1.0 s of the fact load and 3.2 to 3.4 s of the wide and text loads on the dev machine. That is a ceiling more connections do not lift (about 600,000 wide rows a second there).
- **The one scan is steadier.** On the dev machine its runs took 5.1 to 7.9 s on wide and 3.2 to 6.4 s on text; the capped reads had runs of 8 to 17 s on both.
- **CPU in the scoot process on text, dev machine:** today's read 95 s (52 of it kernel), the caps 13 to 24 s, the one scan 13 s (4 kernel), the extension 8 s. On the runner every encoder read used 2.3 to 2.7 s against the extension's 1.9.
- **Peak memory is level across the encoder reads:** 736 to 780 MiB on text and 917 to 979 on wide on the dev machine, against the extension's 642 and 841.
- **The landed data is the same:** one distinct checksum a table across the extension and every read, on both machines.
- **Forcing 16 threads on the 4-core runner did not reproduce the miss,** so the dev machine's contention is not only more threads than slices. Its cause is still not known.

## What each read does to the rest

Read from the code, not measured.

- **A thread cap around the load.** The extract is untouched: the cap is set after it and restored after the load (every capped run ended back at 16 threads). `SET threads` is one setting for the DuckDB instance, so anything else DuckDB ran during the load would be capped; a pipeline run does nothing else in DuckDB while it loads today.
- **One scan.** Nothing else in DuckDB is affected and no setting changes. Which rows go down which connection is decided as the load runs, so a connection's row count is not known beforehand: the count scoot checks a slice today becomes a check on the total. Each connection is still one atomic copy, and one failure stops the others at their next chunk.

## Not done

- **A rerun on a quiet dev machine.** The owner accepted the figures above provisionally instead.
- **The one scan at one and four connections,** and on a machine with more than 4 cores other than the dev machine.
- **The side-query probe** (`-side`: an aggregate over the staged table run again and again during the load) is built and was not run.
- **Cancel during the scan,** and a reader of its own feeding a queue in place of the lock.

## What was built

- **`slices.go`**: `loadEncScan`, one streaming query of the whole staged table on one DuckDB connection; each writer takes the next chunk under a lock, encodes it and sends it on its own SQL Server connection.
- **`main.go`**: `-slicing query|scan`, `-loadthreads N` (set just before the load, inside the measured time, and restored), `-duckthreads N` (set before staging and left), `-side`.
- **`run.sh slice8 [REPS]`**: the set above.

```sh
./patch-driver.sh && go build -o bulkwrite . && . ./env.sh
OUT=results-slices.jsonl ./run.sh slice8 5
./summ.py results-slices.jsonl
```

Run one set at a time: every run uses the one table `scoot_spike.probe`.
