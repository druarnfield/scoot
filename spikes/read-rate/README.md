# Spike: quick wins in go-mssqldb's read (issue #231)

Throwaway. Nothing here is merged.

The question: can small changes to go-mssqldb v1.12.0 bring a one-stream SQL
Server read within 1.25 times `mssql_scan`'s time?

## What is here

- `go-mssqldb/`: v1.12.0 with five changes; `patches/` holds each as a patch
  against the released module.
- `build.sh`: builds one binary a patch set from the Go proxy's module, and
  fails unless the patches reproduce `go-mssqldb/`.
- `run.sh`, `summ.py`: the timed matrix and its summary.
- `rawbytes.go`: the decoders the harness needs over change 5.
- `results/`: the two runner jobs, raw and summarised.

## Result

Time over `mssql_scan`'s in the same repetition, median of three, landed
through the table function, 16 K packets, on a 4-core `ubuntu-24.04` runner.
First job, second job.

| Build | fact | wide | text |
|---|---|---|---|
| v1.12.0 as released | 2.79, 3.02 | 1.69, 1.68 | 1.73, 1.73 |
| 1: `ReadFull` copies from the packet | 2.71, 2.77 | 1.61, 1.61 | 1.65, 1.74 |
| 2: decimal without `math/big` | 2.08, 2.11 | 1.42, 1.49 | 1.70, 1.77 |
| 3: UCS-2 in one pass | 2.87, 2.94 | 1.69, 1.73 | 1.19, 1.22 |
| 4: token channel of 512 | 2.57, 2.67 | 1.56, 1.55 | 1.58, 1.61 |
| 1 to 4 together | 1.84, 1.85 | 1.28, 1.29 | 1.18, 1.25 |
| 5: raw row sink | 1.19, 1.17 | 1.08, 1.03 | 1.05, 1.03 |
| all five | 1.18, 1.16 | 1.08, 1.07 | 0.91, 1.03 |

Every landed read matched the extension's table by count, types and checksum.

In the first job's text table the extension's first repetition took 9.1 s
where the other two took 4.4 and 4.5, so that table's minimum ratios are
about half its medians. The medians are not moved by it.

Only the raw row sink reaches 1.25 on all three tables. The four small
changes together reach it on text, miss narrowly on wide and miss on fact.
