# Running the tests

There are three kinds of test (the step 1 spec, Testing Decisions), and one command for each way of running them.

| Command | Runs | Needs |
|---|---|---|
| `make test` | Every Go test. A test that needs a database skips itself | Nothing |
| `make test-integration` | Every Go test against the test databases, then the crash-safety tests. A database that is missing or unreachable is a failure | Docker |
| `make test-crash` | Only the crash-safety tests | Docker |
| `make test-race` | Every Go test against the test databases, under Go's race detector | Docker |
| `make test-one RUN='<pattern>' PKG=./internal/<package>` | The tests of one package whose names match the pattern, against the test databases | Docker |
| `make bench-ssas` | The SSAS benchmarks, which no test run includes: [Benchmarks](benchmarks.md) | Nothing |
| `make test-cutover BEFORE=<image> AFTER=<image>` | The same pipelines through two images, and the targets compared ([below](#the-cutover-parity-harness)) | Docker |
| `make test-image` | The built image's commands as a subprocess, `run` included, against the test databases | Docker |
| `make test-ssas`, `make test-ssas-large`, `make test-ssas-dropped`, `make test-ssas-parity` | The live SSAS suite, the cases only the SSAS test VM can run and the parity harness ([below](#the-ssas-test-vms-targets)) | The VM, from the dev machine; Docker for the last two |

Pull request CI (`.github/workflows/pull-request.yml`) runs `make check`, `make test-integration` and `make test-image` in one job, `Tests and image build`, and `make test-race` in a second beside it, `Race detector`. Another, `Cutover parity`, compares the image with the one before it, for a change that touches `_cutover/` ([below](#the-cutover-parity-harness)). Another, `Windows build and tests`, builds `scoot.exe` on Windows, runs the Go tests that need no database there and then a whole pipeline through it ([below](#the-windows-job)). Three more are for SSAS: `SSAS paths` works out whether the change touches the SSAS code, `SSAS live` runs the live suite on a Windows runner when it does, and `SSAS` reports the result under one name ([below](#the-ssas-check-on-a-pull-request)).

## The Windows job

`Windows build and tests` runs on `windows-2025` on every pull request and every push to a ticket or integration branch. With `CGO_ENABLED=1` and the MinGW-w64 GCC already on the runner image, it builds `scoot.exe`, runs `go vet` (with and without the stage points) and `go test ./...` with no database, and prints the GCC version. Then it installs a SQL Server 2022 engine on the runner and runs the built `scoot.exe` against it.

- **The GCC is not pinned.** It is the runner image's (15.2 when measured). GCC 16 does not link the prebuilt DuckDB of the driver, so a runner image that moves to it shows as a failed build on a pull request.
- **What stays on Linux:** the bash-driven tests (they skip themselves on Windows), the image tests, the lint, the race detector and every other database test. `go test ./...` runs before the engine is installed, with no `SCOOT_TEST_*` variable set, so every test that needs a database skips itself.
- **The engine** is installed by `scripts/windows-runner/setup.ps1`, as the SSAS job installs Analysis Services: SQL Server 2022 Developer, with TCP on and a certificate for `localhost` signed by a private CA the script makes. The install took 173 seconds and the whole set-up 175 (December 2026, Actions run 51144239382). It was to leave the pull request for the release workflow and a weekly run if it cost more than about ten minutes; it does not.
- **The pipeline** is `cmd/scoot/exe_windows_test.go`: every test named `TestExe…`, and one of the driver alone. They run the program that `SCOOT_EXE` names, and skip themselves without it. With it set, a missing server or CA fails them.
  - `doctor`, `plan` and two runs of an append pipeline from SQL Server to SQL Server, with the default temp directory.
  - Ctrl+C during a load: a clean stop within the bound, exit code 130, and a next run that is whole. Ctrl+C goes to every process of a console, so the test gives the run a console of its own.
  - A process ended as Task Manager ends one: a dead run, which the next run sweeps.
  - A refused connection's message.
  - A private CA in the Windows certificate store, and through `SSL_CERT_FILE` and `SSL_CERT_DIR`, which Go reads on Windows from 1.27 on.
  - The driver scoot carries, connecting under `strict` encryption (TDS 8).
- **What this proves.** Windows is proven by one SQL Server pipeline. Oracle, SQL Server 2019 and 2017, crash safety and the race detector are tested on Linux only.
- **Line endings.** `.gitattributes` checks every text file out with LF, so the tests that compare committed text (golden files, the JSON schemas) pass on Windows.
- **Asynchronous preemption** is not turned off on Windows: the restart of ADR 0009 is built off Windows only. `TestTheRowReaderCanBeStoppedWithAsyncPreemptionOff` starts its test binary again with `GODEBUG=asyncpreemptoff=1` there, and runs the same cases.
- **Owed by the owner, once:** add `Windows build and tests` to the required status checks of `main`. Until it is done a broken Windows build does not block a merge.

## The race detector

`make test-race` is `go test -race` over every package, against the test databases. The detector watches scoot's Go code and the DuckDB driver's; it does not see inside DuckDB, which is C++. A report is a failure: the test that was running fails with "race detected during execution of test", and the report above it names both goroutines.

It is several times slower than the plain run, so each package has `RACE_TIMEOUT` (30 minutes) in place of `go test`'s ten: `make test-race RACE_TIMEOUT=60m` on a slow machine.

## One test

In a fresh worktree, one command starts the test databases if they are not up, and runs a named test with every variable set:

```sh
make test-one RUN='^TestClusteredIndexReadsTheLiveIndex$' PKG=./internal/mssql
```

`RUN` is a `go test -run` pattern and `PKG` one package. The test binary makes and drops its own database, as every binary does (below), so this is safe beside a full run. A crash-safety test needs the stage points' build: run those with `make test-crash`.

## Format, vet and lint

`make check` runs `gofmt`, `go vet` and the lint, each over the code as released and as built with the stage points. The lint is golangci-lint at the version the Makefile pins: `make check` downloads that release once into `.cache/bin`, checks it against the hash beside the version, and runs it with `.golangci.yml`. CI does the same, so every machine lints with the same linter and the same checks.

`.golangci.yml` says why each exclusion is there. Fix a finding before you exclude it. The complexity limit sits one above the worst function that is not excluded by name, so a function that grows past it fails the check.

## The test databases

`compose.yaml` is the one compose file, used locally and in CI. `make databases` starts it and waits until each service answers; `make databases-down` stops them and deletes their data.

| Service | Is | Published on |
|---|---|---|
| `mssql2019` | SQL Server 2019: the target, and a source | `127.0.0.1:11433` |
| `mssql2017` | SQL Server 2017: a source only | `127.0.0.1:11434` |
| `oracle` | Oracle XE 21c: a source only | `127.0.0.1:11521`, and TCPS on `11523` |

An init script gives the `oracle` service's listener its TCPS address on the container's first start (`internal/testdb/testdata/oracle-tcps/listener.sh`), and the service is healthy only once that address serves the database. The certificate names `localhost`. The server's wallet, the CA file and the client wallets are throwaway fixtures beside the script, good until 2046; `make.sh` there makes them again. A container started before the TCPS address was added has none: `make databases` makes it anew.

A fourth service, `oracle-codepage`, is opt-in: an Oracle Free 26ai whose pluggable database `FREEPDB1` has the character set `WE8MSWIN1252`, on `127.0.0.1:11522`. `make databases` does not start it and CI does not run it. `make database-codepage` starts it, `make database-codepage-stop` stops it, and `make test-one-codepage` is `make test-one` with the Oracle tests reading it. Read `docs/agents/oracle-codepage.md` first.

The ports are away from 1433 and 1521 so your own servers can keep those. Change one with `SCOOT_TEST_MSSQL_PORT`, `SCOOT_TEST_MSSQL2017_PORT`, `SCOOT_TEST_ORACLE_PORT` or `SCOOT_TEST_ORACLE_TCPS_PORT`. The containers' password is a throwaway in the Makefile and the compose file; it guards nothing, because the containers hold only what the tests create.

## How a test finds a database

Through environment variables, read by `internal/testdb`. `make test-integration` sets them for the compose file's containers. Set them yourself to run the same tests against other servers.

| Variable | Default | |
|---|---|---|
| `SCOOT_TEST_MSSQL_PASSWORD` | | Unset means there is no SQL Server 2019, and the tests that need it skip |
| `SCOOT_TEST_MSSQL_HOST`, `_PORT`, `_USER` | `127.0.0.1`, `11433`, `sa` | |
| `SCOOT_TEST_MSSQL2017_PASSWORD`, `_HOST`, `_PORT`, `_USER` | as above, port `11434` | |
| `SCOOT_TEST_ORACLE_PASSWORD`, `_HOST`, `_PORT`, `_SERVICE`, `_USER` | port `11521`, service `XEPDB1`, user `system` | |
| `SCOOT_TEST_ORACLE_TCPS_PORT` | | The same Oracle's TCPS port on `localhost`. Unset means it has none, and the TCPS tests skip. `make test-one-codepage` leaves it unset |
| `SCOOT_TEST_REQUIRE_DATABASES` | | `1` makes all three databases required: a missing one fails the run instead of skipping tests |

Never put a real server's password in a file in the repository. Export it from wherever you keep it.

## Each test binary has a database of its own

Go compiles each package's tests into one test binary. On SQL Server 2019 and 2017 each binary works in a database only it has, named `scoot_testrun_` and ten random hexadecimal digits (`testdb.Database()`), so its `_scoot` state schema is its own too. Two packages, two worktrees or two branches with different state schemas can run against the same servers at once and never see each other.

- The harness creates the database the first time a test of the binary asks for a fixture, on each server the binary uses, and drops it when the binary exits: after the tests pass or fail, and on `SIGINT` or `SIGTERM` (Ctrl-C). Any database a test made beside it (`testdb.NewDatabase`, or a name that starts with `testdb.Database()`) goes with it.
- A binary that dies without the chance to clean up (a panic, a test timeout, `SIGKILL`) leaves its databases. Every binary's start-up sweeps them: it drops each database whose name starts with `scoot_testrun_` and that is more than three hours old.
- The prefix `scoot_testrun_` belongs to the harness on any server the variables point at. Never give a database you want to keep a name that starts with it.
- Tests of one binary still run in parallel and share its database, each with its own project name and schema (below).

Oracle is a source only: scoot keeps no state there, so there is nothing whose shape one checkout can change under another. Every binary shares the schema `SCOOT_TEST`, which the harness creates once and keeps, and each test's objects there have a prefix of their own. The first Oracle fixture of a binary sweeps what killed runs left: tables, views and types in `SCOOT_TEST` named `T_…` and users named `T_`, ten hexadecimal digits and `_…`, that are more than three hours old.

## Writing an integration test

- Give the package a test main: `func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }`, in a file whose first line is `//go:debug x509negativeserial=1`. SQL Server 2017 makes itself a certificate with a random serial number when it starts, and Go refuses one that is negative even where the certificate is trusted unread; without the line `testdb.Main` fails and says so. Scoot itself is built to take such a certificate too, by the `godebug` line of `go.mod`, from the SQL Server read cutover on (whether it keeps that is the owner's to say); the line in the test main holds for the tests whatever becomes of that one. Before any test runs it checks that every database the variables name is reachable, waiting while one is still starting, and when the tests are done it drops the binary's database. A fixture fails in a package without it.
- Start each test with `f := testdb.New(t)`. The fixture has a project name and a schema no other test has, in the binary's database, so the test has its own state rows and its own tables, and can run in parallel with every other test. Everything in the schema, and the project's state rows, are dropped when the test ends. The schema itself stays, empty, until the binary's database is dropped; no test drops a schema.
- `f.ProjectFile()` and `f.SourceFile()` are project files for that fixture; `f.Env()` is the variables they refer to. Drive the engine in-process with them, as `internal/engine/local/run_test.go` does.
- A test that reads Oracle also starts with `o := testdb.NewOracle(t)`. Its tables live in the `SCOOT_TEST` schema, which the harness creates, under names no other test has: `o.CreateTable(name, columns)` makes one and drops it when the test ends, `o.Exec` runs an `INSERT`, `o.Admin` anything else (name what it made to `o.Dropping`). `o.Query` gives a query's rows. These statements go through go-ora, on the harness's own connection, whatever scoot itself reads Oracle with: what checks a load is not what made it. Each is committed when it returns, and every session is at `+00:00`, so a timestamp written with no time zone means the same on every machine. No fixture or check uses `oracle_scanner`; a test of the access package opens scoot's own connection (`connected` in `internal/oracle/oracle_test.go`). `o.SourceFile()` and `o.Env()` are the source file and its variables. `o.Version()` is the server's major version: skip a cell whose type the server lacks (`BOOLEAN` and `VECTOR` need 23ai; the compose file's Oracle is XE 21c).
- SQL Server 2017 is a source only. `old := f.SQLServer2017()` gives the test a schema of the same name there, in a database of the same name as the binary's, with its own `Exec`, `Query` and `SourceFile`; the test is skipped when no SQL Server 2017 is named. The type cell matrix in `internal/engine/local/types_test.go` runs against both servers this way.
- Write fixture rows out row by row. Generate rows only for a volume test or the 100,000-row slice boundary.
- A test that needs the state schema missing, or at a version of its choosing, cannot share its binary's database with the binary's other tests: `testdb.NewDatabase(t)` gives it a database of its own. A test that makes a database itself (one with another collation, say) starts its name with `testdb.Database()` and drops it when it ends.
- Fixture and checking statements on SQL Server go through [go-mssqldb](https://github.com/microsoft/go-mssqldb) (scoot's copy, [The changed drivers](releasing.md#the-changed-drivers)) and its ordinary rows, and never through what the engine under test uses: `f.Exec`, `f.Query`, and `f.Begin` for a session of its own that holds a transaction or one of scoot's locks. A database of the test's own (`testdb.NewDatabase`) has the same three. `Server()` on either is scoot's own connection: only for calling scoot's code that takes one, never for a fixture or a check. `f.Conn` is a driver connection of the test's own, for a test of the changes scoot makes to go-mssqldb.
- In the product `internal/mssql` is the only importer of go-mssqldb. Beside it only `internal/testdb` imports it, and a package's tests may (`internal/imports_test.go`).

## The cutover parity harness

While scoot moves from the DuckDB extensions to Go drivers ([#209](https://github.com/druarnfield/scoot/issues/209)), `_cutover/` checks that what must not change does not. It runs the same pipelines through two images, the one before a change and the one after it, into two target schemas, and compares the targets on SQL Server. It lies beside the SSAS fork's `_parity/`, and `./...` passes both by. It is deleted in the change after the SQL Server target cutover, and this section with it. How to run it is in [`_cutover/README.md`](../../_cutover/README.md).

- **The bars, for each pipeline.** (a) Both sides end with the same outcome, and on failure the same failure code. (b) The two target definitions are identical column for column (type, length, precision, scale, nullability, collation), with keys and indexes. (c) Every row is in both targets equally often. `plan` must say the same on both sides as well.
- **The fixed set.** Every carried type of SQL Server 2019, SQL Server 2017 and Oracle; early dates; LOBs; non-ASCII `varchar` in a Latin1 collation; a `query` for each source kind, and a `table` and a `query` on the same objects; full, append and group replace, each run twice; and pipelines that are refused today (a leap day, a date out of range, an over-length value and others), so that a refusal which became a load fails. A smaller part loads into SQL Server 2017.
- **Allowed differences** are those of #209's section 1, each a named exception on one pipeline that says exactly what each side must do. None is a tolerance, and none is in force before its own cutover.
- **No cutover edits an expected target definition or a loaded value,** in the harness or in the test suite. The one exception is `sql_error_number`, which the SQL Server target cutover fills where it is null today.
- **Where it runs.** The pull request job `Cutover parity` runs it against the databases of `compose.yaml` for a change that touches `_cutover/`, which each change that has to pass it does by writing its name there. Any other change passes the job at once. Before a cutover merges it is also run by hand against the dev servers and the code-page Oracle, and only pass or fail is recorded.
- **How it is trusted.** It passed on a commit compared with itself, and failed on builds altered on purpose: one that loaded a single wrong value, one that gave a single wrong column type, and one that loaded what is refused today. Its own tests hold each bar and each exception to the same (`make test-one RUN='^Test' PKG=./_cutover`).

## Crash safety and the stage points

The crash-safety tests (`internal/engine/local/crash_test.go`, every test named `TestCrash…`) make a pipeline run die at a **stage point** and check what it left against "What a dead run leaves" in the step 1 spec, section 11.

The four stage points are `after_staging`, `after_load`, `before_commit` (inside the control transaction) and `after_commit`. They exist only in a build made with the Go build tag `scoot_stagepoints`. Without the tag `engine.Options.StagePoints` is an empty struct and reaching a point does nothing, and neither the image nor any release is built with it. So `go test ./...` does not compile these tests; `make test-crash` and `make test-integration` run them with the tag, and `make check` vets the code both ways.

At each point, for full, append and group replace, a test:

- returns an error from the point (in-process, through `engine.Options.StagePoints.Reached`);
- kills the control connection from the server (`KILL` of the session id the point reports);
- sends `SIGKILL` or `SIGTERM` to a real `scoot run`. The test builds `cmd/scoot` with the tag; that binary stands still at the point named by `SCOOT_STAGE_POINT` and writes its run id to the file named by `SCOOT_STAGE_POINT_REACHED`, so the signal finds it exactly there.

Each then runs again under the same run key and checks the sweep, the state rows, the load table and that no row was loaded twice. An error returned at `after_commit` stands for a `COMMIT` that landed and still answered with an error: scoot reads the pipeline run's row again and believes it.

## Asynchronous preemption is off

Every process that links `internal/duck` (scoot, and the test binary of any package that imports it) starts itself again at once with `asyncpreemptoff=1` added to `GODEBUG`, unless `GODEBUG` already sets `asyncpreemptoff`. The restart was made for the `mssql` extension, which failed a read at random when Go's preemption signal interrupted it on a socket (ADR 0009). Scoot loads no extension now; the restart stays, and the suite runs with preemption off, until a change of its own retires it. Nothing needs setting for `make` or for `go test` run directly. A debugger that does not follow the restart needs `GODEBUG=asyncpreemptoff=1` set before it is attached.

## The live SSAS suite

The XMLA client is tested against a fake SSAS server (`internal/xmla/xmlatest`) in every `make test`. The live suite is the part of `internal/xmla` that also meets a real one:

| Tests | Run against |
|---|---|
| `TestShared…` | The fake, and each real server there is. The fake answers with replies recorded from each server mode, so one that has drifted from SSAS fails on the real side |
| `TestLive…` | Real servers only |

CI runs both on a `windows-2022` runner, one job per server mode, when a change touches the SSAS code and weekly on `main` (`.github/workflows/ssas.yml`, `scripts/ssas-runner/`). Everywhere else they find a server through variables, and a server mode with no variables is skipped:

| Variable | |
|---|---|
| `SCOOT_TEST_SSAS_HOST`, `_USER`, `_PASSWORD` | The server and the account, `DOMAIN\user`, for both server modes |
| `SCOOT_TEST_SSAS_TABULAR_DATABASE`, `SCOOT_TEST_SSAS_MULTIDIMENSIONAL_DATABASE` | The database. Set, it says there is a server of that mode |
| `SCOOT_TEST_SSAS_<MODE>_PORT` or `_INSTANCE` | Exactly one. The instance lookup is tested only where an instance is named |
| `SCOOT_TEST_SSAS_<MODE>_NOROLE_DATABASE` | A database the account has no role on. Without it that case is skipped |
| `SCOOT_TEST_SSAS_ADMIN_USER`, `_ADMIN_PASSWORD` | An SSAS administrator of the Tabular server, for the lock conflict alone. Without it that case is skipped |
| `SCOOT_TEST_SSAS_ADOMD` | The path of `adomd.ps1` as `setup.ps1` placed it, beside ADOMD.NET, readable by the SSAS account. It enables the comparison with ADOMD.NET |
| `SCOOT_TEST_SSAS_VM` | Set by `scripts/ssas-vm.sh` alone: the servers are the test VM's, and the `TestVM…` cases run. With it set, a missing server fails them |
| `SCOOT_TEST_SSAS_REQUIRE` | `tabular` or `multidimensional`: a missing server of that mode, or a missing administrator for the lock conflict, is a failure and not a skip |

With them set:

```sh
go test -count=1 -v -run '^Test(Shared|Live)' ./internal/xmla
```

- The Multidimensional database is Adventure Works. The Tabular one is Adventure Works or the runner's own small model; a case that reads a table knows both.
- The lock conflict case takes about two minutes: the server waits 30 seconds before it cancels a reader that a refresh is waiting for.
- A run sends one wrong password to each server. Do not run the suite in a loop, or the account is locked.
- The test VM is the one real server the dev machine can reach. `make test-ssas` runs the suite there.

- The lock conflict case sends the statement again by hand, on the same connection. The engine's own retry of a lock conflict, on a new connection, has run only against the fake (`TestAFailureARetryCanCureIsRetried` and the engine's retry tests): it has not been shown against a real processing commit.

### The SSAS check on a pull request

`SSAS` is the one job to require for SSAS. `SSAS live` cannot be required: when the change does not touch the SSAS code it is skipped, GitHub never reports its jobs, and a required check that is not reported stays pending. `SSAS` has the same name either way. It fails when the live suite ran and failed or the paths could not be worked out, and is skipped by its own condition otherwise, which GitHub reports as passed.

- **Owed by the owner, once:** add `SSAS` to the required status checks of `main` (the repository's Settings, Branches, the rule for `main`, "Require status checks to pass"). No workflow can do this. Until it is done a failing live suite does not block a merge.
- **Not yet seen:** that a pull request which leaves the SSAS code alone shows `SSAS` as passed and can be merged with the check required. Look at the first such pull request after the check is required; if `SSAS` shows as pending there, the job's condition is wrong and the requirement must come off until it is fixed.
- `scripts/ssas-runner/touched.sh` decides whether a change touches the SSAS code, and it runs from the pull request's own checkout. A pull request that edits it can therefore make it answer `false` and skip the live suite. The edit shows in the diff, and a change to that script is itself an SSAS path: review one with that in mind.

### The SSAS test VM's targets

Read `docs/agents/ssas-vm.md` first. These run from the dev machine, by hand, and never in CI: `TestVM…` cases skip without `SCOOT_TEST_SSAS_VM`, and the SSAS job's pattern does not name them.

| Target | What it runs | Took, December 2026 |
|---|---|---|
| `make test-ssas` | The live suite, and the client's VM cases: the instance lookup and the NTLM login from another machine, and how long a slow MDX statement takes to reach its schema block | 2 minutes 20 seconds |
| `make test-ssas-large` | A cross join over Adventure Works of 2,415,920 rows, over 3 GB on the wire, read into DuckDB: its row count, and a live Go heap that stays flat | 12 minutes |
| `make test-ssas-dropped` | A chunked run into the test SQL Server whose socket is cut after 1 MB, and which recovers | Half a minute |
| `make test-ssas-parity` | The parity harness (`_parity/README.md`): each query of the fixed set through the fork and through scoot, compared. `PARITY=-timed` runs the timed query in place of the set. It is the one target that gives its command the file's own `SSAS_*` variables (`ssas-vm.sh --file-variables`), which the harness reads | Not timed through the target |

- Each goes through `scripts/ssas-vm.sh`, which maps `~/ssas/connection.env` to the variables above and replaces the VM's address, account and password in whatever is printed. Do not run the cases without it and keep the output.
- What the script takes out: the password; the account as `DOMAIN\user`, however an error quotes it or cases it, and the user's name alone when it has five characters or more; the host as the file writes it, and every address it resolves to when the file gives a name. A database's or an instance's name is not taken out. A `connection.env` the shell cannot read as `NAME='value'` lines is refused with nothing of it shown.
- The large result starts under the default time limit of 30 minutes. One that does not finish is read again from the start under twice the limit, and the log says `THE TIME LIMIT WAS RAISED`.
- The large result and the cut socket also run small against the fake in `make test` (`TestAResultIsReadWithAFlatHeap`, `TestARunRecoversWhenItsSocketIsCut`).
- Do not run `make test-ssas` beside `make test-ssas-large`: the lock conflict case refreshes the model the large result is read from, and the server may cancel the reader.

### The recorded fixtures

`internal/xmla/testdata/*.xml` are whole replies that SSAS sent, and `internal/xmla/fixtures_test.go` lists the statement behind each, apart from the benchmark workloads' `workload-*.xml`, whose statements are in `internal/xmla/xmlatest/workload.go`. They are recorded through the client's trace hook and never edited. `TestLiveTheFixturesAreWhatAServerSends` sends the listed statements again and compares byte for byte, so a changed server shows there first. The workloads' fixtures are not compared byte for byte: `TestLiveAWorkloadsStatementIsAnsweredInItsForm` holds a server's reply to the form the generator writes.

To add one, add its statement to the list and record, with both servers' variables set to Adventure Works:

```sh
go test -count=1 -run '^TestLiveTheFixturesAreWhatAServerSends$' ./internal/xmla -update
```

The workloads' fixtures are recorded the same way, by `-run '^TestLiveAWorkloadsStatementIsAnsweredInItsForm$'`. There is one recorder for both. It writes nothing from any other Tabular database, and refuses a reply that holds a login token, a session id, the host or the account. Record from the sample databases only, never from a server that holds real data. A reply no server can be made to send is written by hand, in `testdata/by-hand/` or with the builders of `xmlatest`.

## Golden files

What `plan` prints, its JSON document and the DDL scoot generates are compared with files under `testdata/`:

| Files | Written by |
|---|---|
| `internal/plan/testdata/*.json` | The planning module, from a fake catalog in its tests |
| `internal/cli/testdata/plan_*.txt` | The CLI, rendering those same JSON documents |
| `internal/definition/testdata/*.sql` | The DDL of a first run |

After a change that is meant to alter one, rewrite them and review the diff as you would code:

```sh
go test ./internal/plan/ ./internal/definition/ -update && go test ./internal/cli/ -update
```

The JSON documents are a contract: a field or code may be added, none renamed or removed. The text is not.
