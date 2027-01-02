# Fixtures

- `*.xml`: recorded from SSAS 2022 with the Adventure Works sample databases, through the client's trace hook. `../fixtures_test.go` lists the statement behind each, and records them again; for the benchmark workloads' `workload-*.xml` it is `../xmlatest/workload.go`, and `TestLiveAWorkloadsStatementIsAnsweredInItsForm` records them. Never edit one.
- `by-hand/*.xml`: written by hand, for a reply the client cannot get from a server. `cellset.xml` is what SSAS sends for a statement that does not ask for `Format=Tabular`, which the client always does.
- `binary/`: replies SSAS 2022 sent in binary XML, `<name>.binxml`, each beside its reply in text to the same statement, `<name>.xml`. `../binxml/real_replies_test.go` lists the statement behind each. They are from one run, whose artifacts are not kept, and no test records them again. Never edit one.
- `blocks/*.block`: compression data blocks recorded from SSAS 2022, each its two sizes and its data as they stood in a reply. `../blocks_test.go` says what each is, lists the statement behind it, and records them again. Never edit one.
- `documents/`: cases made from Microsoft's documents and, for the binary XML decoder, the decoder's interface (`../binxml/binxml.go`), by a program that is not scoot's. `documents/README.md` says what a case is. Nobody here writes, edits or regenerates one.

Nothing here holds anyone's real data, and no file holds a login token, a session id or an account.
