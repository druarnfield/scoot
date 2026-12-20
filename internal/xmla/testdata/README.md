# Fixtures

- `*.xml`: recorded from SSAS 2022 with the Adventure Works sample databases, through the client's trace hook. `../fixtures_test.go` lists the statement behind each, and records them again; for the benchmark workloads' `workload-*.xml` it is `../xmlatest/workload.go`, and `TestLiveAWorkloadsStatementIsAnsweredInItsForm` records them. Never edit one.
- `by-hand/*.xml`: written by hand, for a reply the client cannot get from a server. `cellset.xml` is what SSAS sends for a statement that does not ask for `Format=Tabular`, which the client always does.

Nothing here holds anyone's real data, and no file holds a login token, a session id or an account.
