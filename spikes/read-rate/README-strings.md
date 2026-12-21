# Can a wide table's strings reach DuckDB without a Go string for every value?

A throwaway prototype for ticket #193 (map #152), on the harness of tickets #161 and #188 (`README.md`, `README-fork.md`). Never merged.

**Answer.** Yes, and it brings the wide table inside the read floor, but only when the strings also reach DuckDB in one call a column. Packing them without Go strings is not enough on its own. Decided by the owner on 22 December 2026: the floor of 1.25 is treated as met on every table on the read as it is, and one call a column is a later improvement the spec lists and does not carry.

## The figures

Two runs of the hand-triggered workflow on 21 December 2026, each on a 4-core `ubuntu-24.04` runner with Oracle XE 21 in a container on the same machine: runs 50810512772 and 50814034879, five repetitions each, the extension and every variant back to back in each repetition. Each figure is a variant's time to land the table over the extension's in the same repetition, the median of five; first run, second run. Every variant is the go-ora copy's raw sink with `PREFETCH_ROWS=1000` and the leap-day guard's option C. Full tables are in `summary-gha-strings-1.md` and `summary-gha-strings-2.md`, raw runs in `results-gha-strings-*.jsonl`.

| Table | Go string a value (ticket #188) | Packed, a call a value | Packed, one call a column | Arrow, Go strings | Arrow, packed, 122,880 rows | Arrow, packed, 2,048 rows |
|---|---|---|---|---|---|---|
| wide, 2,000,000 x 30 | 1.18, 1.16 | 1.11, 1.16 | 0.88, 0.82 | 1.04, 1.04 | 0.87, 0.86 | 1.04, 1.01 |
| fact, 5,000,000 x 10 | 1.13, 1.09 | 1.11, 1.09 | 1.12, 1.08 | 1.03, 1.00 | 1.03, 1.01 | 1.14, 1.17 |
| dates, 2,000,000 x 9 | 0.97, 0.93 | 0.97, 0.94 | 0.98, 0.93 | 0.95, 0.93 | 0.96, 0.91 | 1.05, 1.06 |

Every table landed is the extension's: row count, column types and a checksum of every row, in all 180 landed runs.

Peak memory of the process on the wide table, MiB: the extension 864; Go strings 835; packed either way 832; Arrow at 122,880 rows 1,457 to 1,546; Arrow at 2,048 rows 912. Allocations a row on the wide table: 11 with Go strings, none packed.

- **Packing alone does not do it.** With the rows decoded and dropped the wide table goes from 0.92, 0.85 to 0.80, 0.70 of the extension's time, but landed through the table function it is 1.11, 1.16: the call into DuckDB for each value is the larger cost, not the Go string.
- **One call a column lands it at 0.88, 0.82.** The widest single repetition was 0.95.
- **Arrow gets there only in large batches,** at about 1.7 times the memory. At the table function's own 2,048 rows it is level with the extension.
- **Fact and dates did not move** under either packed variant. The dates table's companion text columns are packed too.
- **The extension was slower on these runners** than on ticket #188's (4.3 and 5.2 seconds on the wide table against 2.8), and the fetch alone was 0.69, 0.57 of its time where #188 had 1.04, 0.92. The unchanged read's ratio is about the same (1.18, 1.16 against 1.19, 1.28). Compare ratios within a job only.

## What was built

`-strings go|buf|bulk` on the raw-bytes reader, 177 lines over ticket #188's harness.

| Variant | What it is | What scoot takes on |
|---|---|---|
| `buf` | A string, `RAW` or text-`NUMBER` column's values end to end in one buffer a batch, with each row's end offset; DuckDB is given a slice of the buffer for each value through the binding's `SetChunkValue` | About 50 lines; nothing outside the public binding |
| `bulk` | The same buffer, written to DuckDB's vector by a 20-line C function in one call a column, NULLs included (`strbulk.go`) | cgo of scoot's own, the UTF-8 check the binding did for each value, and a way to the C vector the binding does not give |
| Arrow, packed | The same buffer appended to Arrow's string builder | Arrow as the hand-off, turned down on ticket #166 |

**The binding does not allow fewer calls.** duckdb-go v2.20001.0 writes a string with one cgo call a value by every public route (`SetChunkValue`, `VectorWriter.Set`) and does not expose the C vector behind a chunk's column. The spike reads the binding's unexported field by reflection (`Vector.v.vec.Ptr`), which a build cannot ship. A build needs a small addition to duckdb-go, a public accessor for the vector handle or a bulk string setter, carried as a second fork or offered upstream; or its own registration of the table function through the C API. Not tried: either.

## Decoder changes this depends on

This branch starts from the same commit as ticket #192's (`c46dec6`) and has none of its changes. It touches `rawSink.put` for strings, `RAW` and `NUMBER` as text, the batch's column layout and the hand-offs; it leaves the repeat handling, the date and number decoders and the go-ora copy alone. It holds only if #192's decoders can append a value's bytes to a column buffer:

- **A character set that is not UTF-8.** The packed path copies the sink's bytes as they are. A conversion that returns a Go string a value, as go-ora's converters do, puts the cost back; it has to append converted bytes.
- **`NCHAR` and `NVARCHAR2`,** which arrive as UTF-16 and need the same.
- **`NUMBER` as text** (more than 18 digits, unconstrained, `FLOAT`): `numberText` already appends, and must keep doing so whatever #192 changes in it.
- **`ROWID`, `UROWID`, `LONG` and intervals,** if they land as text.
- **The repeated column** keeps a copy of each column's last bytes, unchanged here.

## Not built or measured

- A string that is not ASCII: the tables are ASCII, so `bulk`'s own UTF-8 check ran only its fast path.
- A character set other than UTF-8, `NCHAR`, LOBs: as ticket #188.
- Strings longer than 100 bytes, or a table that is all strings.
- A 19c, a database on another machine, a query pipeline, more than one stream.
- The dev machine was used only to get the harness working, on tables of 100,000 rows; no compose service was started or stopped.

## Running it

    make extensions
    spikes/read-rate/build-fork.sh
    cd spikes/read-rate
    ./readrate -db ora -shape wide -rows 100000 -setup
    ./run-strings.sh wide 2 && ./summ.py

The workflow is `.github/workflows/spike-bulk-encoder.yml` on this branch, started by hand.
