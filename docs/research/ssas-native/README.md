# The native provider beside the throwaway binary reader (#578)

A throwaway branch: never merged, no pull request. The answer is the comment on the ticket. It starts from `ssas-readers/573` and adds:

- `method.md`: the session's method calls, written first. `second-opinion.md`: a fresh agent's, written without seeing them.
- `_adomd/adomdread`: the C# program of #573, which now also drives Microsoft's native provider (MSOLAP): `-provider oledb` through `System.Data.OleDb`, `-provider ado` through ADO in typed blocks.
- `internal/xmla/ask.go`, `binrows.go`, `bintext.go`: the throwaway binary reader under scoot's own `Query` (so its rows can be landed), #551's rulings behind a switch, faults named as the text reader names them, a bound on a value, the printing of a cell as the server spells it, the types of the server's own rowsets, and binary login replies read as the text they stand for.
- `internal/xmla/native_test.go`: the live tests. `TestNativeWitness` (the statements and scoot's two readings, and the survey of `$SYSTEM` views), `TestNativeGate` (the gate's first cut), `TestNativeNeeds` (format per statement, opening as the provider does, faults, cancel, limits), `TestNativeSpelling`, `TestNativeSwitchedOff`.
- `internal/xmla/wire_values_test.go`: the bytes the provider was sent, read by scoot's decoder (`TestProviderReplies`), and binary replies read as text (`TestBinaryAsText`).
- `_native/scootland`: the extract stage over one statement, landing rows in DuckDB as a run does; it also writes an extract table's cells.
- `_native/witness.ps1`, `needs.ps1`, `measure.ps1`, `wire.ps1`, `switched.ps1`: the steps of the job. `_native/compare`, `_native/summary`: the values reading against reading, and the tables of the speed comparison.
- `.github/workflows/ssas-native.yml`: the run. It starts on a push to this branch that changes that file.
- `runs/<run id>/`: each run's reports, with login tokens and the runner's name left out. The raw results, cells and dumps are the runs' artifacts.

To read a run again: `gh run download <run> -D <dir>`, then

- the values: `WIRE_VALUES=<dir>/wire-tabular/values-msolap WIRE_VALUES_OUT=<dir>/wire-tabular/values-msolap/msolap-bytes-by-scoot.jsonl go test -count=1 -run '^TestProviderReplies$' ./internal/xmla`, then `go run ./_native/compare <dir>/values-tabular <dir>/wire-tabular/values-msolap`;
- the wire: `WIRE_DIR=<dir>/wire-tabular WIRE_OUT=<out> go test -count=1 -run '^TestWireDumps$' ./internal/xmla`;
- the speed comparison: `go run ./_native/summary <dir>/timings-tabular/results.jsonl <dir>/timings-tabular/machine.json`.

Nothing of Microsoft's was decompiled or disassembled: the provider was run, and watched through the relay.
