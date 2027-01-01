# Reading SSAS's binary XML from a capture (#572)

A throwaway branch: never merged, no pull request. The answer is the comment on the ticket.

- `method.md`: the session's method calls, written first. `second-opinion.md`: a fresh agent's, written without seeing them.
- `internal/xmla/binxml.go`: the token reader, from the grammar of [MS-BINXML] section 2. `internal/xmla/binrows.go`: the rowset reader over it.
- `internal/xmla/binxml_compare_test.go`: a binary reply against the text reply to the same statement, the whole document in step, and the rows as the two readers give them.
- `internal/xmla/binxml_capture_test.go`: the statements, the capture, and the live read in four content types. `internal/xmla/binxml_bench_test.go`: the two readers' rates, offline.
- `.github/workflows/ssas.yml`, `_binxml/`: the run. Start it with `gh workflow run ssas.yml --ref research/ssas-binxml`.
- `runs/<run id>/`: each run's reports, kept here because a run's artifacts expire. The unsealed bytes are in the artifacts only.

To compare a run's captures again: `gh run download <run> -p 'binxml-*' -D <dir>`, then `CAPTURES=<dir> go test -count=1 -v -run '^TestOfflineCompare' ./internal/xmla`. It reports three statements as differing, and the answer says why.
