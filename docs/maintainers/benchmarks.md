# Benchmarking the SSAS source

The XMLA client and the extract it feeds carry benchmarks (the SSAS source spec, issue #123, section 15). They are a tool for seeing whether a change made the client faster or slower. They promise no speed: the fake server seals every frame in the same process, so a figure means something only beside another from the same machine in the same sitting. No baseline is stored, and CI compiles the benchmarks and never runs them.

| Command | Does |
|---|---|
| `make bench-ssas` | Runs each benchmark once |
| `make bench-ssas-compare` | Runs `main` and the working tree by turns, six times each, and prints the `benchstat` table |
| `make bench-ssas-profile` | Runs each once, writes a CPU and a heap profile of each package to `.cache/bench`, and prints the CPU profile's top |

| Variable | Default | |
|---|---|---|
| `BENCH` | `.` | A `go test -bench` pattern: `BENCH=Client/wide` |
| `BENCH_ROWS` | 1,000,000; 100,000 to compare | Rows of each reply to the client alone |
| `BENCH_EXTRACT_ROWS` | 10,000,000; 200,000 to compare | Rows of the reply to the whole extract |
| `BENCH_BASE` | `main` | The commit to compare with. It must have the benchmarks |
| `BENCH_COUNT` | 6 | Turns of each side of a comparison. `benchstat` needs six for a 95% interval |

At the default sizes `make bench-ssas` reads tens of GB and takes many minutes. Close what else is running first.

## What is measured

- `BenchmarkClient` (`internal/xmla`) is the client alone: `Query` to the last row, values dropped, for each workload.
- `BenchmarkExtract` (`internal/ssas`) is the client, the table function and a DuckDB table, for the wide mixed workload. It also reports `peak-RSS-MiB`, the most memory the process has held as the OS counts it, which takes in DuckDB's.

Each reports `rows/s`, `MB/s` of reply, `allocs/row` and `heap-B/row`.

The workloads are in `internal/xmla/xmlatest/workload.go`: narrow typed, wide mixed, long strings and untyped MDX. Their rows come from a seed, and a block of 256 different rows is repeated to any length. A test holds each to the form of a recorded reply of Adventure Works. To record the replies again, set the live suite's variables to a server with Adventure Works in both modes, and:

```sh
SCOOT_TEST_SSAS_RECORD=$PWD/internal/xmla/testdata go test ./internal/xmla/ -run TestLiveAWorkloadsStatement
```

Leave the fake's functions out when you read a profile: `go tool pprof -ignore '/xmlatest\.'`. The Go runtime's and the socket's share is still both sides'.

## What a test holds

`internal/xmla/alloc_test.go`, in `make test`:

- Reading a row of each workload allocates no more than its ceiling. Counts are the same on any machine. Raising a ceiling is a deliberate edit: say why in the commit. The test also fails when a ceiling could be lower, so that what a change wins is kept.
- The client's Go heap holds no more at the end of a long result than near its start.
