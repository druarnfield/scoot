# Microsoft's .NET driver beside scoot's reader, and on the wire (#573)

A throwaway branch: never merged, no pull request. The answer is the comment on the ticket.

- `method.md`: the session's method calls, written first. `second-opinion.md`: a fresh agent's, written without seeing them.
- `_adomd/adomdread`: the C# program that reads through `AdomdDataReader`, built for .NET Framework 4.8 and .NET 8 from one source. `read` times one statement, `values` writes every cell's .NET type and value, `wire` plays one scenario for the relay.
- `_adomd/relay`: the relay between a client and the server. It counts the bytes each way and, asked to, keeps them.
- `_adomd/measure.ps1`: the six arms, a process a read. `_adomd/witness.ps1`: the values. `_adomd/wire.ps1`: the protection levels and the scenarios on the wire.
- `_readers/scootread`: scoot's side (from #550), with the binary reader of #572 as two more arms. `internal/xmla/ask.go`: what lets it ask.
- `internal/xmla/adomd_witness_test.go`: scoot's two readings of #572's type statements, in the form the C# program writes the driver's.
- `internal/xmla/wire_dump_test.go`: the relay's dumps read offline, a report a scenario.
- `_adomd/summary`, `_adomd/witness`: the tables of a run, and the values side by side.
- `.github/workflows/ssas-adomd.yml`: the run. It starts on a push to this branch that changes that file.
- `runs/<run id>/`: each run's reports, kept here because a run's artifacts expire. The raw results, the cell dumps and the relay's dumps are in the artifacts only.

To read a run's dumps again: `gh run download <run> -p 'wire-*' -D <dir>`, then `WIRE_DIR=<dir>/wire-tabular WIRE_OUT=<out> go test -count=1 -run '^TestWireDumps$' ./internal/xmla`. The values: `go run ./_adomd/witness <dir>/values-tabular`. The timings: `go run ./_adomd/summary <dir>/timings-tabular/results.jsonl <dir>/timings-tabular/machine.json`.

Nothing of Microsoft's was decompiled or disassembled: the driver was run, timed, and watched through the relay.
