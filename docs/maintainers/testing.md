# Running the tests

There are three kinds of test (the step 1 spec, Testing Decisions), and one command for each way of running them.

| Command | Runs | Needs |
|---|---|---|
| `make test` | Every Go test. A test that needs a database skips itself | Nothing |
| `make test-integration` | Every Go test against the test databases, then the crash-safety tests. A database that is missing or unreachable is a failure | Docker |
| `make test-crash` | Only the crash-safety tests | Docker |
| `make test-race` | Every Go test against the test databases, under Go's race detector | Docker |
| `make lint-workflows`, `make lint-shell` | `actionlint` over `.github/workflows/` and `shellcheck` over every tracked `*.sh`: the two lints of `make check`, alone | Nothing |
| `make test-lint` | That those two lints fail on a workflow with an undefined step output and on a script with an unquoted variable in a test | Nothing |
| `make test-documents-only` | That `scripts/documents-only.sh` says of a change whether it is to documents alone, which is what lets pull request CI skip its heavy jobs | Nothing |
| `make test-set-version` | That `scripts/set-version.sh` sets a release's version in each form a page holds it, leaves history as it is, and writes nothing when a page holds the old version in a form it does not know; and that the repository's own pages, in a copy, hold it in no such form | Nothing |
| `make test-one RUN='<pattern>' PKG=./internal/<package>` | The tests of one package whose names match the pattern, against the test databases | Docker |
| `make test-xmla-documents` | That the committed cases of Microsoft's documents are what their program makes ([below](#compression-the-recorded-blocks-and-the-documents-cases)), and the program's own tests, after the script's own test | Nothing |
| `make bench-ssas` | The SSAS benchmarks, which no test run includes: [Benchmarks](benchmarks.md) | Nothing |
| `make measure-run-record` | What the run record's queries and its migration take on a large run record, which no test run includes: [The run record's indexes](run-record-indexes.md) | Docker |
| `make measure-merge` | What a merge takes on a large target beside `full`, and what an index at the source is worth, which no test run includes: [Merge on a large target](merge-on-a-large-target.md) | Docker, and for the published figures a SQL Server of 16 GB |
| `make measure-sweep` | What each part of a sweep takes as the table grows, up to a million rows, which no test run includes: [A sweep as the table grows](merge-on-a-large-target.md#a-sweep-as-the-table-grows) | The same |
| `make measure-sweep-large` | A sweep of ten million rows, which takes hours and which no test run includes: [Measuring a sweep](merge-on-a-large-target.md#measuring-a-sweep) | The same |
| `make measure-sweep-dev-servers` | A sweep whose source is on another server than its target, against the [dev servers on Azure](../agents/dev-servers.md), which no test run includes. `make measure-sweep-far` tries the same on the test databases: [A sweep across servers](merge-on-a-large-target.md#measuring-a-sweep-across-servers) | The dev servers running; Docker for the second |
| `make measure-oracle-fetch-dev-servers` | What a read takes as Oracle sends more rows at a time, against the Oracle dev server on Azure, which no test run includes. `make measure-oracle-fetch` does the same with the Oracle of the test databases: [How many rows Oracle sends at a time](oracle-rows-a-fetch.md) | The `oracle` dev server running; Docker for the second |
| `make proof-workbooks WORKBOOKS=<folder>` | The proof of the Excel format reader that no test run includes (ADR 0027): the 50 public workbooks of `internal/workbook/proof/files.tsv`, fetched against their checksums into a folder outside the repo and never committed, read by the tokenizer and through `encoding/xml`, and compared cell by cell with a parser in Python that shares no code with any Go reader. Nine of them are encrypted: each is decrypted with the password listed for it and must give the SHA-256 listed as `decrypts_to`, which is the hash of what msoffcrypto-tool decrypts it to; their cells are not compared, since the parser cannot decrypt. It fails on any difference, and when nothing was compared. About three minutes | The network and `python3` |
| `make test-image` | The built image's commands as a subprocess, `run` included, against the test databases; the Linux binary a release publishes, taken from the image, started on CentOS Stream 9 and Ubuntu 22.04; and the publishing scripts against a throwaway registry | Docker |
| `make test-upgrade VERSION=<version>` | An image that is there, upgrading what the last published release loaded; the release workflow runs it: [The upgrade test](releasing.md#the-upgrade-test) | Docker, and `gh` logged in |
| `make test-ssas`, `make test-ssas-large`, `make test-ssas-dropped`, `make test-ssas-parity` | The live SSAS suite, the cases only the SSAS test VM can run and the parity harness ([below](#the-ssas-test-vms-targets)) | The VM, from the dev machine; Docker for the last two |

Pull request CI (`.github/workflows/pull-request.yml`) runs `make check` and `make test`, the Go tests with no database, in one job, `Checks`; `make test-integration` and `make test-image` in a second, `Tests and image build`; `make test-race` in a third beside it, `Race detector`; and `make third-party`, the rebuild check of the changed drivers, in a fourth, `Changed drivers` ([The changed drivers](releasing.md#the-changed-drivers)). Another, `Windows build and tests`, builds `scoot.exe` on Windows, runs the Go tests that need no database there and then a whole pipeline through it ([below](#the-windows-job)). `What changed` says whether those four after `Checks` run at all ([below](#a-change-to-documents-alone)). Three more are for SSAS: `SSAS paths` works out whether the change touches the SSAS code, `SSAS live` runs the live suite on a Windows runner when it does, and `SSAS` reports the result under one name ([below](#the-ssas-check-on-a-pull-request)).

The required status checks of `main`, without which a pull request does not merge, are six: `Checks`, `Tests and image build`, `Race detector`, `Changed drivers`, `Windows build and tests` and `SSAS`. The list is in the repository's settings (Branches, the rule for `main`), not in a workflow: a job that is renamed must be renamed there too, or every pull request waits for the old name.

### A change to documents alone

A document that no database test reads can change nothing the databases, the image or Windows would show, so a change to documents alone runs `Checks` and skips the four heavy jobs: `Tests and image build`, `Race detector`, `Changed drivers` and `Windows build and tests`. `Checks` runs on every change: the format, vet and lints of `make check`, the tests of the scripts, and `make test`, among whose tests are the glossary test and the checks of the documents in `./internal`. A document that breaks one of those fails its pull request as before.

- **What counts as a document** is the list in `scripts/documents-only.sh`: `docs/**` but for the pages a database test reads, `GLOSSARY.md`, `README.md`, `CLAUDE.md` and `CODING_STANDARDS.md`. It is a list of what may skip: a path that is not on it starts the full run, so a mistake runs too much and never too little. A file under a `testdata/` is never a document, and neither is a file a build, a script or a release reads, such as `NOTICE` or `internal/xmla/ATTRIBUTION.md`. `make test-documents-only` tests the script.
- **A page a database test reads is not on the list,** so a change to it starts the full run. There are two: `docs/tutorials/`, whose page and project the tutorial's run test runs against SQL Server (`internal/engine/local/tutorial_test.go`), and `docs/how-to/repair-a-collation-changed-by-hand.md`, whose statements `internal/engine/local/collation_changed_test.go` runs. A database test that begins to read another page takes that page off the list in the same change.
- **What is compared** is everything since the branch left its base: the pull request's base branch, or `main` for a push to `ticket/**`, which has none. A ticket cut from an integration branch that holds code therefore gets the full run whatever the ticket itself touched.
- **A push to an integration branch (`feat/**`) always gets the full run:** that is where a merge is verified.
- **A skipped job counts as passed** for a required check, which is why the jobs are skipped by a condition of their own and not by a path filter on the workflow: a workflow that never starts leaves its required checks waiting. Each heavy job also runs when `What changed` itself failed.
- **The run of a change to documents alone still ends as `success`,** under the same workflow name: `scripts/agents/ci.sh`, `land.sh` and `integration.sh`, which read runs by workflow name and status, read it as they read a full run. `gh run view <id>` shows which jobs were skipped.

When `Tests and image build` or `Race detector` fails, the run keeps the logs of its databases as an artifact, `databases-logs-tests` or `databases-logs-race`: SQL Server's own log, whether a container ran out of memory or was restarted, and the machine's memory. Each SQL Server also gives its deadlocks, in `<container>-deadlocks.xml`: error 1205 names only the statement that lost, and the report names both sides and what each held. Read them before you call a lost connection or a refused login the test's fault: `gh run download <id> --pattern 'databases-logs-*'`.

## The Windows job

`Windows build and tests` runs on `windows-2025` on every pull request and every push to a ticket or integration branch, but for [a change to documents alone](#a-change-to-documents-alone). Its steps are `.github/actions/windows`, which the release workflow runs too, with the version stamped in, so the `scoot.exe` a release publishes is built and tested as a pull request's is. With the Go version the `Dockerfile` names, `CGO_ENABLED=1` and the MinGW-w64 GCC already on the runner image, it builds `scoot.exe` (`scripts/build-windows.sh`), runs `go vet` (with and without the stage points) and `go test ./...` with no database, and prints the GCC version. Then it installs a SQL Server 2022 engine on the runner and runs the built `scoot.exe` against it.

- **The GCC is not pinned.** It is the runner image's (15.2 when measured). GCC 16 does not link the prebuilt DuckDB of the driver, so a runner image that moves to it shows as a failed build on a pull request.
- **What stays on Linux:** the bash-driven tests (they skip themselves on Windows), the image tests, the lint, the race detector and every other database test. `go test ./...` runs before the engine is installed, with no `SCOOT_TEST_*` variable set, so every test that needs a database skips itself.
- **The engine** is installed by `scripts/windows-runner/setup.ps1`, as the SSAS job installs Analysis Services: SQL Server 2022 Developer, with TCP on and a certificate for `localhost` signed by a private CA the script makes. Setup installs it with a security update (KB5136059, build 16.0.1230.4), which the script downloads from the Microsoft Update Catalog, taking a download cut short up where it stopped, and checks against its SHA-256: the ISO's build, 16.0.1000.6, refuses every procedure call of a TDS 8 session, so no run under `encrypt: strict` gets past the state schema's lock there (Microsoft's known issue "RPC calls fail with `Encrypt=Strict`", fixed from 16.0.1050.5). The script fails if the engine is older than that. It also gives the account the job runs as a login on the server, with the rights of `sa`, where setup gave it none (on the runs so far setup had given it one, so that branch has never run), and logs in as it once: the test of Windows authentication (`cmd/scoot/exe_authentication_windows_test.go`) runs `scoot.exe` with no password at all. Last it adds two local accounts with one password: `scootloader`, with a login and the rights of `sa`, and `scootstranger`, with no login. The install took 276 seconds and the whole set-up 280 (December 2026, Actions run 51156646103); without the update it took 173 and 175 (run 51144239382). It was to leave the pull request for the release workflow and a weekly run if it cost more than about ten minutes; it does not.
- **The pipeline** is `cmd/scoot/exe_windows_test.go`: every test named `TestExe…`, and one of the driver alone. But for one more of the driver alone, below, they run the program that `SCOOT_EXE` names, and skip themselves without it. With it set, a missing server or CA fails them.
  - The version it was stamped with, and DuckDB's default memory limit as about 78% of the installed memory.
  - `doctor`, `plan` and two runs of an append pipeline from SQL Server to SQL Server, with the default temp directory.
  - Ctrl+C during a load: a clean stop within the bound, exit code 130, and a next run that is whole. Ctrl+C goes to every process of a console, so the test gives the run a console of its own.
  - A process ended as Task Manager ends one: a dead run, which the next run marks interrupted.
  - A refused connection's message.
  - A private CA in the Windows certificate store, and through `SSL_CERT_FILE` and `SSL_CERT_DIR`, which Go reads on Windows from 1.27 on.
  - A pipeline under `encrypt: strict` (TDS 8) with `certificate`, on the environment and the source, with every connection of the run TDS 8 on the server's side; and the driver scoot carries, connecting so on its own.
- **A Windows account given as `user` and `password`** is `cmd/scoot/exe_windows_user_windows_test.go`: a pipeline whose environment logs in as `scootloader`, one whose source does, and what a wrong password and `scootstranger` are told. `scoot.exe` logs in through Windows. The Linux binary uses NTLM code of the driver's own, which the driver carries on Windows too, so one test has the driver log in with that code, without `scoot.exe`. It gives the driver the host's name, as scoot does: with none the server refuses the login (18452, and `The token supplied to the function is invalid` in its own log). No container takes such a login (error 18452).
- **`scoot init`** is `cmd/scoot/exe_init_windows_test.go`: a starter project through the program, with and without `--windows-auth`, which it then validates, and one with `--windows-auth` that `doctor` connects to the runner's own server.
- **The pipelines over data files** are `cmd/scoot/exe_files_windows_test.go`, by the same rule: an append of a folder of CSV files, run three times; a workbook; subfolders and paths with a space; and two runs at once, of which one fails with `target_lock_held`.
- **What this proves.** Windows is proven by one pipeline from SQL Server, and by `append` over CSV files and a workbook on the runner's own disk. Not run there through `scoot.exe`: a Parquet file, another strategy over data files, an encrypted workbook, a remote source and a network share. Oracle, SQL Server 2019 and 2017, crash safety and the race detector are tested on Linux only.
- **Line endings.** `.gitattributes` checks every text file out with LF, so the tests that compare committed text (golden files, the JSON schemas) pass on Windows.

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

Beside it `make check` runs `actionlint` over `.github/workflows/` and `shellcheck` over every shell script the repository tracks (`scripts/`, `scripts/agents/`, the fixtures' scripts, the rest), each at a version and archive hash the Makefile pins and fetched into `.cache/bin` as golangci-lint is. `actionlint` runs `shellcheck` over each workflow's `run:` steps as well. It does not read a composite action's `action.yml` (it takes the file for a workflow), so `.github/actions/` is not linted. The `Format, vet and lint` step of the `Pull request` workflow, in its job `Checks`, runs `make check`, so it runs both, and then `make test-lint`. Fix a finding before you silence it: a `# shellcheck disable=SCnnnn` carries its reason on the same line or the one above.

`.golangci.yml` says why each exclusion is there. Fix a finding before you exclude it. The complexity limit sits one above the worst function that is not excluded by name, so a function that grows past it fails the check.

## The test databases

`compose.yaml` is the one compose file, used locally and in CI. `make databases` starts it and waits until each service answers; `make databases-down` stops them and deletes their data.

A health check is what `make databases` waits for, and each poll of one is a `docker exec`. So each polls every 2 to 5 seconds while its service starts (`start_interval`, for as long as `start_period` at most), and every 30 seconds once it is healthy: a set that is up for days costs the Docker daemon next to nothing. `start_interval` needs Docker Engine 25 or later. A new service does the same, or `make test-databases` fails. The two SQL Servers run under an init (`init: true`), which reaps a health check's `sqlcmd` that timed out.

The fixtures the services mount are not read from the tree: `make databases` first copies them from `internal/testdb/testdata/` into one directory outside every worktree, `SCOOT_TEST_FIXTURES` (by default `~/.cache/scoot-test`), and `compose.yaml` mounts them from there. A path inside the tree differs from worktree to worktree, and compose would recreate the shared containers each time another tree started them; from one directory, every tree at the same commit gives each service the same definition. A file is rewritten only when it differs, and in place, since a running container holds the file it mounts. `make test-databases` checks all of this without starting a container. Started by hand, `docker compose up` needs `make databases-fixtures` first.

| Service | Is | Published on |
|---|---|---|
| `mssql2019` | SQL Server 2019: the target, and a source | `127.0.0.1:11433` |
| `mssql2017` | SQL Server 2017: a source only | `127.0.0.1:11434` |
| `oracle` | Oracle XE 21c: a source only | `127.0.0.1:11521`, and TCPS on `11524` |
| `sftp` | OpenSSH's SFTP server (`atmoz/sftp`, by digest): a file source | `127.0.0.1:11222` |
| `ftp-explicit`, `ftp-implicit`, `ftp-plain` | vsftpd (`delfer/alpine-ftp-server`, by digest) under explicit TLS, implicit TLS and none: a file source | `127.0.0.1:11021`, `11990` and `11121`, and the passive ports `11300` to `11329` |
| `s3`, `s3-tls` | An S3-compatible store (`versity/versitygw`, by digest), over HTTP and over HTTPS: a file source | `127.0.0.1:11370` and `11371` |

`mssql2017` presents a certificate that names `localhost`, `127.0.0.1` and `::1`, signed by a CA made for the tests; `mssql2019` keeps the nameless one SQL Server makes for itself at each start, which the tests of the certificate advice lean on. The certificate, its key, the CA files and the `mssql.conf` that names them are throwaway fixtures in `internal/testdb/testdata/mssql-tls/`, good until 2046; `make.sh` there makes them again.

An init script gives the `oracle` service's listener its TCPS address on the container's first start (`internal/testdb/testdata/oracle-tcps/listener.sh`), and the service is healthy only once that address serves the database. The certificate names `localhost`. The server's wallet, the CA file and the client wallets are throwaway fixtures beside the script, good until 2046; `make.sh` there makes them again. A container started before the TCPS address was added has none: `make databases` makes it anew.

The `sftp` service has one user, `drop`, who logs in with the containers' password or with one of three keys, and may write under `/upload` only. Its two host keys, the users' public keys, the clients' private keys and the drop-in that turns OpenSSH's per-source penalties off are throwaway fixtures in `internal/testdb/testdata/sftp/`; `make.sh` there makes them again. Without the drop-in, the tests' many refused logins from one address would have the server refuse that address for a while. Each test makes a folder of its own under `/upload` and removes it, through `internal/sftpsource/sftptest`. A container started before a host key was made again holds the old one: `make databases RECREATE=1` makes it anew.

The three `ftp` services have one user, `drop`, with the containers' password, and present the certificate of `mssql2017`. They are seeded by a mount: each has `ftp/files/` of the fixtures directory (`SCOOT_TEST_FIXTURES`, by default `~/.cache/scoot-test`) as `files/` of its user's own folder, read-only, and `internal/ftpsource/ftptest` writes each test's files there, in a folder of the test's own that it removes. An FTP server tells its client which port to open for data, so the passive ports are published under the numbers they have inside, and each `DATABASE_SET` has a range of its own: `SCOOT_TEST_FTP_PASSIVE` is its first three digits, `113` for set 1 and `123` for set 2. vsftpd refuses a data connection that does not resume the TLS session of the control connection, and has no `MLSD`.

`MLSD` is tested twice. On every run, against a server in the tests' own process, `ftptest.Fake`, which also gives the answers no container can be made to give: a listing line of no known form, a cut data connection, a greeting that is a refusal. And by hand, against another make of server, pure-ftpd, which is the opt-in service `ftp-mlsd` on `127.0.0.1:11221` (passive ports `11330` to `11339`); `make databases` does not start it and CI does not run it:

```sh
make databases-fixtures
docker compose --profile ftp-mlsd up --detach --wait ftp-mlsd
SCOOT_TEST_FTP_MLSD_PORT=11221 go test -count=1 -run MLSD ./internal/ftpsource
docker compose --profile ftp-mlsd rm --stop --force ftp-mlsd
```

The `s3` and `s3-tls` services are two stores, one over HTTP and one over HTTPS, each the Versity gateway over a folder inside its container. Each has one access key, `scoot-test-key`, whose secret is the containers' password, and signs for one region, `scoot-test-1`, which is made up: a request signed for another is refused, so a test that drops the region fails. `s3-tls` presents the certificate of `mssql2017` and mounts no fixture of its own. Each test puts its objects under a prefix of its own in the bucket `scoot-test` and removes them, through `internal/s3source/s3test`, which has a client of its own so that what the driver reads was not put there by the driver. No test sends a request to S3 itself, and none may: every bucket, region and key in the tests is made up.

A server in a container cannot be made to go silent, so the tests that need that put `testdb.Relay` (`internal/testdb/relay.go`) in front of it. It is the one relay of the tests, whatever the server. It passes every byte on until it is told to go silent, at once or after so many bytes, to cut a connection, to be slow, or to change what the server says, and it knows which connections scoot has closed. Do not write another: give this one what it lacks.

`internal/extract/silent_test.go` puts every source kind that is read over a connection through the same faults by way of it: a server silent at the login, as a source query is opened, before the first row, while rows arrive, and with nothing asked of it, and a cancel while the server is at work. Each time a cancelled call returns within 5 seconds, the connection is closed, and no table and no fetched copy is left. One fault has no cancel: a server silent at the login, with a connect that is tried once. It ends within 5 seconds of the kind's limit of 30 seconds, as a source that could not be reached. That fault runs beside the kind's others, so the test is at most about 30 seconds longer for it and not 30 seconds for each kind. An SSAS connection may take 5 seconds more to close: scoot ends the session, as the protocol asks, and waits that long for a server that does not answer. **A new source kind goes in that table,** once for each sort of connection it has (plain, over TLS), or in the list beside it with why it has no connection; a kind in neither fails the test. A kind that has no container, or whose container is not running, is skipped, all but SSAS, whose server is a fake in the test's process.

What goes wrong in a fetch is not tested against the `sftp` container, which cannot stop at an exact byte. `internal/filesource/fakesource` is a file source in the test's own process: a `Server` holds files in memory, each `Connect` is a driver that passes the shared suite of the kinds (`internal/filesource/drivertest`), and `Fail` has a fetch be cut, stall, end short or end in an end-of-file error after so many bytes, with a hook that can change the files meanwhile. `internal/extract/fetch_faults_test.go` holds every rule of a fetch against it (the attempts, the silent minute, the count of the bytes, the second listing, the cancel, the free space), through `extract.OverDriver`, which only tests can call. They need DuckDB and no database, so the Windows job runs them. `internal/fetched` has the tests of the folder's lock, one of which kills a process that holds a folder; they run on Windows too.

Another service, `oracle-codepage`, is opt-in: an Oracle Free 26ai whose pluggable database `FREEPDB1` has the character set `WE8MSWIN1252`, on `127.0.0.1:11522`. `make databases` does not start it and CI does not run it. `make database-codepage` starts it, `make database-codepage-stop` stops it and keeps its container and data, `make database-codepage-down` removes both, and `make test-one-codepage` is `make test-one` with the Oracle tests reading it. Read `docs/agents/oracle-codepage.md` first.

The ports are away from 1433 and 1521 so your own servers can keep those. Change one with `SCOOT_TEST_MSSQL_PORT`, `SCOOT_TEST_MSSQL2017_PORT`, `SCOOT_TEST_ORACLE_PORT`, `SCOOT_TEST_ORACLE_TCPS_PORT`, `SCOOT_TEST_SFTP_PORT`, `SCOOT_TEST_FTP_PORT`, `SCOOT_TEST_FTP_IMPLICIT_PORT` or `SCOOT_TEST_FTP_PLAIN_PORT`, and the store's two with `SCOOT_TEST_S3_PORT` and `SCOOT_TEST_S3_TLS_PORT`. The containers' password is a throwaway in the Makefile and the compose file; it guards nothing, because the containers hold only what the tests create.

## How a test finds a database

Through environment variables, read by `internal/testdb`. `make test-integration` sets them for the compose file's containers. Set them yourself to run the same tests against other servers.

| Variable | Default | |
|---|---|---|
| `SCOOT_TEST_MSSQL_PASSWORD` | | Unset means there is no SQL Server 2019, and the tests that need it skip |
| `SCOOT_TEST_MSSQL_HOST`, `_PORT`, `_USER` | `127.0.0.1`, `11433`, `sa` | |
| `SCOOT_TEST_MSSQL2017_PASSWORD`, `_HOST`, `_PORT`, `_USER` | as above, port `11434` | |
| `SCOOT_TEST_ORACLE_PASSWORD`, `_HOST`, `_PORT`, `_SERVICE`, `_USER` | port `11521`, service `XEPDB1`, user `system` | |
| `SCOOT_TEST_ORACLE_TCPS_PORT` | | The same Oracle's TCPS port on `localhost`. Unset means it has none, and the TCPS tests skip. `make test-one-codepage` leaves it unset |
| `SCOOT_TEST_SFTP_PORT`, `_HOST`, `_PASSWORD` | host `127.0.0.1` | The SFTP server's port. Unset means there is none, and the SFTP tests skip, whatever `SCOOT_TEST_REQUIRE_DATABASES` says: the dev servers and the Windows runner have none. `make` sets it for every run against the compose file's containers |
| `SCOOT_TEST_FTP_PORT`, `SCOOT_TEST_FTP_IMPLICIT_PORT`, `SCOOT_TEST_FTP_PLAIN_PORT`, `SCOOT_TEST_FTP_HOST`, `SCOOT_TEST_FTP_PASSWORD` | host `127.0.0.1` | The FTP servers' ports. An unset one skips the tests of that server, as for SFTP. The tests write into `ftp/files/` of `SCOOT_TEST_FIXTURES`, which the servers must mount |
| `SCOOT_TEST_FTP_MLSD_PORT` | | The port of the opt-in FTP server that has `MLSD`. No target sets it |
| `SCOOT_TEST_S3_PORT`, `SCOOT_TEST_S3_TLS_PORT`, `SCOOT_TEST_S3_HOST`, `SCOOT_TEST_S3_SECRET` | host `127.0.0.1` | The S3-compatible store's ports, over HTTP and over HTTPS. Unless both are set there is none, and the s3 tests skip, as the SFTP tests do. `make` sets them for every run against the compose file's containers |
| `SCOOT_TEST_REQUIRE_DATABASES` | | `1` makes all three databases required: a missing one fails the run instead of skipping tests |

### A second set of databases

`make databases` starts one set of containers for the whole machine, and every worktree uses it. Add `DATABASE_SET=2` (up to 9) to any target that starts databases to use another set beside it, with containers, data and ports of its own: `make test-one DATABASE_SET=2 RUN=… PKG=…`. Give it on every call, and remove the set with `make databases-down DATABASE_SET=2` when you are done.

`make databases` stops when it would recreate a container that is already there, which it would for a changed port, memory or password or an edit of `compose.yaml`: that takes the databases away from whoever is using them. When nobody is, `make databases RECREATE=1` goes ahead.

Never put a real server's password in a file in the repository. Export it from wherever you keep it.

## Each test binary has a database of its own

Go compiles each package's tests into one test binary. On SQL Server 2019 and 2017 each binary works in a database only it has, named `scoot_testrun_` and ten random letters (`testdb.Database()`), so its `_scoot` state schema is its own too. Two packages, two worktrees or two branches with different state schemas can run against the same servers at once and never see each other.

- The harness creates the database the first time a test of the binary asks for a fixture, on each server the binary uses, and drops it when the binary exits: after the tests pass or fail, and on `SIGINT` or `SIGTERM` (Ctrl-C). Any database a test made beside it (`testdb.NewDatabase`, or a name that starts with `testdb.Database()`) goes with it.
- SQL Server makes one database at a time, and refuses a `CREATE DATABASE` that has waited about 20 seconds for the others with error 1807. The harness then asks again, five times in all, for the binary's own database, for `testdb.NewDatabase` and for `f.CollatedDatabase`. A test that runs `CREATE DATABASE` itself has no such retry.
- A binary that dies without the chance to clean up (a panic, a test timeout, `SIGKILL`) leaves its databases. Every binary's start-up sweeps them: it drops each database whose name starts with `scoot_testrun_` and that is more than three hours old.
- The prefix `scoot_testrun_` belongs to the harness on any server the variables point at. Never give a database you want to keep a name that starts with it.
- Tests of one binary still run in parallel and share its database, each with its own project name and schema (below).

Oracle is a source only: scoot keeps no state there, so there is nothing whose shape one checkout can change under another. Every binary shares the schema `SCOOT_TEST`, which the harness creates once and keeps, and each test's objects there have a prefix of their own. The first Oracle fixture of a binary sweeps what killed runs left: tables, views and types in `SCOOT_TEST` named `T_…` and users named `T_`, ten letters and `_…`, that are more than three hours old.

## Each test binary has a temporary directory of its own

`testdb.Main` also gives the binary a directory `scoot-testrun-…` in the system's temporary directory and points `TMPDIR` (`TMP` and `TEMP` on Windows) at it, so every `t.TempDir()`, and what a process the tests start writes there, is inside it. Go removes a test's folder when the test ends, whether it passed or failed, but not when a signal or a timeout stops it, and a crash-safety test builds scoot in one: 124 MB each time.

- The directory goes when the binary exits: after the tests pass or fail, and on `SIGINT` or `SIGTERM`.
- A binary that dies without the chance to clean up (a test timeout, `SIGKILL`) leaves it. Every binary's start-up removes each one that is more than three hours old, as it does the databases.
- A `go-build…` directory beside it is the `go` command's own. `go` removes it after a pass, a failure, a timeout and Ctrl-C, and leaves it when `go` itself ends by `SIGTERM` or `SIGKILL`. Nothing in the repository removes those: one may be another program's that is running. Remove them by hand when no `go` command runs.
- A package whose test main is not `testdb.Main` has none of this.

## Writing an integration test

- Give the package a test main: `func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }`, in a file whose first line is `//go:debug x509negativeserial=1`. A SQL Server 2017 that is given no certificate, unlike the compose one, makes itself one with a random serial number when it starts, and Go refuses one that is negative even where the certificate is trusted unread; without the line `testdb.Main` fails and says so. Scoot itself is built to take such a certificate too, by the `godebug` line of `go.mod`, from the SQL Server read cutover on (whether it keeps that is the owner's to say); the line in the test main holds for the tests whatever becomes of that one. Before any test runs it checks that every database the variables name is reachable, waiting while one is still starting, and when the tests are done it drops the binary's database. A fixture fails in a package without it.
- Start each test with `f := testdb.New(t)`. The fixture has a project name and a schema no other test has, in the binary's database, so the test has its own state rows and its own tables, and can run in parallel with every other test. Everything in the schema, and the project's state rows, are dropped when the test ends. The schema itself stays, empty, until the binary's database is dropped; no test drops a schema.
- `f.ProjectFile()` and `f.SourceFile()` are project files for that fixture; `f.Env()` is the variables they refer to. Drive the engine in-process with them, as `internal/engine/local/run_test.go` does.
- A test that reads Oracle also starts with `o := testdb.NewOracle(t)`. Its tables live in the `SCOOT_TEST` schema, which the harness creates, under names no other test has: `o.CreateTable(name, columns)` makes one and drops it when the test ends, `o.Exec` runs an `INSERT`, `o.Admin` anything else (name what it made to `o.Dropping`). `o.Query` gives a query's rows. These statements go through go-ora, on the harness's own connection, whatever scoot itself reads Oracle with: what checks a load is not what made it. Each is committed when it returns, and every session is at `+00:00`, so a timestamp written with no time zone means the same on every machine. No fixture or check uses `oracle_scanner`: only the Oracle read floor installs it, at test time and on purpose, as the yardstick a newer go-ora is measured against, as the SQL Server write floor installs `mssql` ([Benchmarks](benchmarks.md)); nothing in the product or the pull-request suite loads an extension. A test of the access package opens scoot's own connection (`connected` in `internal/oracle/oracle_test.go`). `o.SourceFile()` and `o.Env()` are the source file and its variables. `o.Version()` is the server's major version: skip a cell whose type the server lacks (`BOOLEAN` and `VECTOR` need 23ai; the compose file's Oracle is XE 21c).
- Never make a test SQL Server refuse a TLS version (`tls_min: 1.3` to SQL Server 2019). On Linux it may then end an encrypted session of any other test, in any package, up to half a minute later, and that test fails with a lost connection or `EOF`. One test did, and cost #282 and probably #312. Use a stand-in, as `forcesEncryption` in `internal/mssql` is.
- SQL Server 2017 is a source only. `old := f.SQLServer2017()` gives the test a schema of the same name there, in a database of the same name as the binary's, with its own `Exec`, `Query` and `SourceFile`; the test is skipped when no SQL Server 2017 is named. The type cell matrix in `internal/engine/local/types_test.go` runs against both servers this way.
- Write fixture rows out row by row. Generate rows only for a volume test or the 100,000-row slice boundary. Two groups of tests are the exception. Those of the run record's indexes (`grownRunRecord` in `internal/state/indexes_test.go`) generate 4,000 runs, because on a small table SQL Server need not choose the index under test. Those of pruning (`manyOld` in `internal/engine/local/retention_test.go`) generate more old runs than one transaction deletes or one query finds.
- A test that needs the state schema missing, or at a version of its choosing, cannot share its binary's database with the binary's other tests: `testdb.NewDatabase(t)` gives it a database of its own. A test that needs only a database of another collation has one from the fixture: `f.CollatedDatabase(collation)` makes it, and drops it when the test ends. A test that makes a database itself starts its name with `testdb.Database()` and drops it when it ends.
- A test of what an engine does with the records of an older one starts with `r := testdb.RestoreRecords(t, "0.1.0")`, or ranges over `testdb.SavedReleases()`: a database of its own that holds what that release really left, at that release's schema version, with `r.ProjectDir`, a copy of its project, `r.FilesDir`, the root of its `local` source where it has one, and `r.Env()`, the variables the project refers to. How the records are made: [Saving a release's records](releasing.md#saving-a-releases-records).
- Fixture and checking statements on SQL Server go through [go-mssqldb](https://github.com/microsoft/go-mssqldb) (scoot's copy, [The changed drivers](releasing.md#the-changed-drivers)) and its ordinary rows, and never through what the engine under test uses: `f.Exec`, `f.Query`, and `f.Begin` for a session of its own that holds a transaction or one of scoot's locks. A database of the test's own (`testdb.NewDatabase`) has the same three. `Server()` on either is scoot's own connection: only for calling scoot's code that takes one, never for a fixture or a check. `f.Conn` is a driver connection of the test's own, for a test of the changes scoot makes to go-mssqldb.
- In the product `internal/mssql` is the only importer of go-mssqldb. Beside it only `internal/testdb` imports it. A test imports a driver (go-mssqldb, go-ora or DuckDB's) only where its package may, or where the short list `testDrivers` in `internal/imports_test.go` names the file and says why: today the Windows job's test of go-mssqldb alone (`cmd/scoot/exe_windows_test.go`) and the encoder's test through the changed bulk copy (`internal/mssql/encoder/cells_test.go`). Every file is read whatever its build constraints, so a new test that imports a driver elsewhere fails the rule.

## Crash safety and the stage points

The crash-safety tests (`internal/engine/local/crash_test.go`, every test named `TestCrash…`) make a pipeline run die at a **stage point** and check what it left against "What a dead run leaves" in the step 1 spec, section 11.

The four stage points are `after_staging`, `after_load`, `before_commit` (inside the control transaction) and `after_commit`. They exist only in a build made with the Go build tag `scoot_stagepoints`. Without the tag `engine.Options.StagePoints` is an empty struct and reaching a point does nothing, and neither the image nor any release is built with it. A fifth, `files_fetched`, is reached only by a pipeline run that fetches data files, once its file set is fetched and before a row is read. It is not in `StagePointList`, and has a test of its own beside the file runs killed at the four. So `go test ./...` does not compile these tests; `make test-crash` and `make test-integration` run them with the tag, and `make check` vets the code both ways.

At each point, for full, append, group replace and merge, a test:

- returns an error from the point (in-process, through `engine.Options.StagePoints.Reached`);
- kills the control connection from the server (`KILL` of the session id the point reports);
- sends `SIGKILL` or `SIGTERM` to a real `scoot run`. The test builds `cmd/scoot` with the tag; that binary stands still at the point named by `SCOOT_STAGE_POINT` and writes its run id to the file named by `SCOOT_STAGE_POINT_REACHED`, so the signal finds it exactly there.

Each then runs again under the same run key and checks what it marked interrupted, the state rows, the load table, that no row was loaded twice, and that the target and a merge's watermark are both old or both new. An error returned at `after_commit` stands for a `COMMIT` that landed and still answered with an error: scoot reads the pipeline run's row again and believes it.

The signal tests allow for two things a busy server does: a stopped process that says it could not record a row in time, in at most 2 of the 20 `SIGTERM` subtests, and a second later run to mark what the first passed over, in at most 3 of the subtests that leave rows to mark. How often each was used is on the summary page of the Actions job `Tests and image build`, pass or fail. The log of a passing run does not have it.

## The preemption signal

Go stops a goroutine that has run too long by sending its thread `SIGURG`. Scoot once ran with that turned off, because the `mssql` extension lost connections to the signal (ADR 0009). It runs with it on now, and so does the suite. `TestEveryPathToADatabaseTakesThePreemptionSignal` (`internal/testdb`, Linux only) is the probe that allowed the change: it sends `SIGURG` to every thread of the process every 50 ms while an Oracle read, a SQL Server read, the control transaction and a bulk load each run 10 times, and every run must pass. If a new driver or a C library that waits on a socket fails it, read ADR 0009 before anything else.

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
| `SCOOT_TEST_SSAS_ADMIN_USER`, `_ADMIN_PASSWORD` | An SSAS administrator. The live suite uses it for the lock conflict on Tabular alone, which is skipped without it. The SSAS read floor's job makes its databases with it, in both modes |
| `SCOOT_TEST_SSAS_ADOMD` | The path of `adomd.ps1` as `setup.ps1` placed it, beside ADOMD.NET, readable by the SSAS account. It enables the comparison with ADOMD.NET |
| `SCOOT_TEST_SSAS_VM` | Set by `scripts/ssas-vm.sh` alone: the servers are the test VM's, and the `TestVM…` cases run. With it set, a missing server fails them |
| `SCOOT_TEST_SSAS_WSL_HOST` or `SCOOT_TEST_SSAS_WSL_FAILED` | Set by `scripts/ssas-runner/wsl.ps1`, and read by the SSAS read floor for its line from Linux: the address at which Linux under WSL 2 reaches the server, or why there is none. `floor.sh` puts the second in place of the first when it cannot copy the Linux binaries. The live suite reads neither |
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

### The live suite against SSAS 2019

The weekly run and a pull request's are against SSAS 2022. To run the suite against SSAS 2019, start the workflow by hand with the release:

```sh
gh workflow run ssas.yml --ref <branch> -f release=2019
```

With no `release` it is the run against 2022. The branch must be pushed, and hold the input in its own copy of the workflow. It is two jobs, one for each server mode, of about 5 minutes each. `TestLiveTheFixturesAreWhatAServerSends` logs the version the server gives.

- It is the 2019 of the installer, build 15.0.32.50, without a cumulative update: no later build of 2019 is tried.
- The runner's Tabular model is at compatibility level 1600, which 2019 refuses, so there it is made at 1500.
- The fixtures are recorded from 2022, and another release may declare other namespaces in a reply. So on a server that is not 2022, `TestLiveTheFixturesAreWhatAServerSends` takes the namespace declarations that nothing uses out of both sides before it compares them. Any other difference fails it there too (`TestAnyOtherDifferenceFailsOnAnotherReleaseToo`), and on 2022 it compares byte for byte.

### The differential test

`TestLiveTheTwoReadersHandOnTheSameValues` (`internal/xmla/differential_test.go`) is the gate of the SSAS reader spec: it reads every statement of a type coverage from a real server through the client, once with `QueryAs(…, xmla.Text)` and once with `xmla.Binary`, a connection a read, and compares the columns, the rows and each cell by type and value, a double by its bits and any NaN the same as any other. It is part of the live suite by its name, so it runs wherever the suite does, against each server the variables name, and needs nothing more than the suite does: no key, no administrator and no database beyond the mode's own.

- **The coverage** is `differential_statements_test.go`: the statements of #572 and #578, most of them a row of constants, the rest over Adventure Works (Multidimensional) or the runner's model (Tabular; on another Tabular database the statements over the table `t` fail). Each statement says what it must come to: both read; both fail alike, which is how a statement the server refuses is held; both fail alike after rows; the text read fails on a string XML cannot carry and the binary read gives it; or it waits for stage 5.
- **A statement that waits for stage 5** (#598) is read all the same. The test skips it, naming #598, only once the binary reader has refused it by name; a skip whose statement reads is stale and fails the test. Stage 5 removes each one by changing its outcome to both read.
- **A column whose figure moves** is named by its statement (`moves`): the two figures of `DBSCHEMA_CATALOGS`, which the server keeps about the database's use. Its cells are held to their type, a column declared `xsd:float` to a 4-byte real widened, and not to one value; `-v` logs what each read gave. A named column the reply does not have fails the statement.
- **A reply to the binary ask that comes as text fails the statement:** the test would otherwise compare the text reader with itself.
- **It must be able to fail.** `TestLiveTheComparisonFailsWithTheRulingsSwitchedOff` reads the same coverage with the rulings on negative zero, NaN and a 4-byte real switched off in both readers, and fails unless the comparison reports a difference in each statement that holds a negative zero or a 4-byte real, and in no other. The switch is the package's variable `rulingsOff` (`rulings_off.go`), which only `SwitchTheRulingsOff` in a test file sets; `TestNothingButATestSwitchesTheRulingsOff` holds that no file of a build does more than declare it and read it.
- With `-v` each statement logs what its two reads came to, and the mode's subtest logs the cells compared by declared type and kind. The test fails when no cell was compared, or when a type of the coverage was never met.
- The two tests take about five seconds a server mode on the runner.

### The differential test from Linux

Production is the Linux binary, and the live suite reads from Windows. So `.github/workflows/ssas.yml` has a second job for each server mode, `The differential test from Linux`, which runs where the live suite runs: on a change that touches the SSAS code, weekly, and by hand, against the release given. It installs a server of its own, sets up WSL 2 with `scripts/ssas-runner/wsl.ps1`, and runs `scripts/ssas-runner/differential-linux.sh`, which runs three tests by name, first from Windows with `go test` and then from Linux:

- `TestLiveTheTwoReadersHandOnTheSameValues` and `TestLiveTheComparisonFailsWithTheRulingsSwitchedOff`, the differential test and its check that it can fail, above;
- `TestLiveALargeResultIsTheSameReadAsTextAndAsBinaryXML` (`internal/xmla/large_live_test.go`): a DAX statement that makes 1,000,000 rows of six columns on the server (an integer, a string, a double, a currency, a date and time, and an integer that is blank in every tenth row), read as text and as binary XML in step, a connection each, every cell compared as the differential test compares one, and the first column held to the row's number. It is part of the live suite too, by its name.

The Linux side is the tests of `internal/xmla` built on a Linux runner without cgo (`go test -c`, the job `The tests, built for Linux`), copied into the distribution and started with `wsl --distribution scoot --exec`. Windows hands it the variables `WSLENV` names: the reader's account, the mode's database and its port or instance, and as `SCOOT_TEST_SSAS_HOST` the address in `SCOOT_TEST_SSAS_WSL_HOST`, at which Linux reaches the server; not `localhost`, and no administrator. On Multidimensional the server is named as an instance, so from Linux the port is found through the SQL Server Browser, as from Windows.

The job fails, and its summary says which:

- **WSL 2 did not come up,** or Linux did not reach the server. The summary says that the differential test was not run from Linux, and why, in `wsl.ps1`'s words: a refused `wsl --update` is one such. Run the job again; it has failed scoot nothing.
- **A test failed, or did not run against the mode's server, on either side.** A test that was skipped, or a pattern that met no test, is not a pass. The summary quotes each failed statement with what it said.
- **The two sides do not say the same.** With `-v` each statement logs what its two reads came to and each mode the cells compared by type. The script compares the two line by line, with what may rightly differ between two passes over one server taken out, and nothing else: how long each test took; the lines that are `go`'s own and not the tests', such as a module's download; and the figure logged for a column the differential test names as one that may move (`POPULARITY` and `WEIGHTEDPOPULARITY` of `catalogs-declared-float`, which the server keeps about the database's use and every connection raises). The column's name and the rest of its line stay. Any other line Windows says and Linux does not is a difference between what the two read: a value, a number of rows or cells, a verdict or a statement's name. It is a finding, not a flake.

What each side said is kept as the artifact `differential-from-linux-<mode>-<release>`, for 14 days.

### Compression: the recorded blocks and the documents' cases

Every reply is asked for compressed, so the fake compresses too, as SSAS 2022 was seen to (`internal/xmla/xmlatest/compress.go`): `NoCompression` makes it a server with compression switched off, and `BlockBytes` makes its blocks small. Three things hold the decompressor beyond its own tests:

- **The recorded blocks,** `internal/xmla/testdata/blocks/`: a stored block, and a compressed block for each number of bits its last flag word leaves unused, `flags-left-00` being the one whose flag word is used up and is followed by four bytes of ones. `TestLiveTheCompressedBlocksAreRecorded` holds them to what the Tabular server sends, byte for byte, and records them again under `-update`, as the other fixtures are recorded. The statements behind them read nothing of a database.
- **A second decoder,** `klauspost/compress/xpress`, a test's dependency only. Every compressed block among the recorded ones, of that live test's replies in both server modes, and of what the fuzz target makes must read to the same bytes through both. The long reply of the live test has 150,000 rows on Tabular and 44,734 on Multidimensional. The second decoder knows no stored block: one is held to its own bytes.
- **The documents' cases,** `internal/xmla/testdata/documents/`: made from Microsoft's documents and, for the binary XML decoder, the decoder's interface, by a program in a module of its own, `harness/ssas-documents/`, whose author is kept from scoot's code. Nobody else writes, edits or regenerates a case. `TestTheDecompressorReadsTheDocumentsCases` runs them, and fails when the folder is there and no case ran. `make test-xmla-documents` runs the module's own tests, which `make test` does not reach, then runs the program again and compares what it writes with the committed cases, file for file; the `Checks` job runs it. A case the documents and scoot disagree on is ruled on and recorded: [Where SSAS departs from its documents](where-ssas-departs-from-its-documents.md).

The binary XML decoder has cases by the same author, in the folder `binxml/` there: each is a document and, as JSON, the tree expected for it or a refusal. They are made from the documents and, where a document leaves a parser a choice, from what the decoder's interface says it does. `TestTheDecoderReadsTheDocumentsCases` in `internal/xmla/binxml` runs them, and fails when no case ran or the folder is not there. With `SCOOT_BINXML_GOT=<folder>`, the full path of a folder that exists, it writes there what the decoder returned for each case that failed, to hand to the case's author.

Beside Microsoft's documents, that author is handed two files as they stand: the page beside the cases, `internal/xmla/testdata/documents/README.md`, and the decoder's interface and tree, `internal/xmla/binxml/binxml.go`. They are to hold nothing else of scoot's: `TestWhatIsHandedOverHoldsNothingElseOfScoots` fails on words that would show it, such as scoot's name, a ticket's number or a server. A change to either goes to the decoder's builder and to that author together.

The fake can also write a reply as binary XML (`internal/xmla/xmlatest/binary.go`): `xmlatest.Binary` takes the text reply a test wrote and writes it again as SSAS 2022 was seen to write one in binary. It is held to real SSAS byte for byte: from the text twins of the 14 real replies of `internal/xmla/testdata/binary/` it writes the server's bytes, but for the sign of a negative zero, which the text prints as `0` (`TestABinaryReplyIsTheServersByteForByte`). For three replies whose binary twin is not in the repository it writes as many bytes as the server did (`TestABinaryReplyHasTheLengthTheServerSent`). What no real reply shows, such as the bits of a 4-byte NaN, is not known to be the server's. The bytes are also held to [MS-BINXML], by examples written by hand (`TestADocumentIsWrittenInTheGrammarsTokens`, `TestAValueIsWrittenInItsTypesBytes`). `BinaryOptions` makes what the server was not seen to send: a cell of another type (`SendAs`), and a column's name declared late (`DeclareAfter`). `SendAs` also makes one pair the server was seen to send, in one column of its own rowsets: `xsd:unsignedLong` as `SQL-BIGINT`. `internal/xmla/binxml/fake_server_test.go` reads back the recorded replies, those the fake writes of itself, a generated one of each workload and some made for the test, and holds each to the tree its text gives, but for what SSAS changes in binary, such as a column's name. The decoder reads the 14 real replies too, each held to the tree of its text twin (`TestARealReplyIsReadAsItsTextTwin`). The fake does not yet answer a client in binary XML.

To fuzz the decompressor: `go test -run '^$' -fuzz '^FuzzDecompress$' -fuzztime 1m -fuzzminimizetime 20x ./internal/xmla`. To fuzz the binary XML decoder: `go test -run '^$' -fuzz '^FuzzDecode$' -fuzztime 1m ./internal/xmla/binxml`. It holds any bytes at all to the decoder's interface: a tree the cases' form can write, or a refusal that names a byte of the document or its end, and never a panic.

### The SSAS check on a pull request

`SSAS` is the one job to require for SSAS. `SSAS live` cannot be required: when the change does not touch the SSAS code it is skipped, GitHub never reports its jobs, and a required check that is not reported stays pending. `SSAS` has the same name either way. It fails when the live suite ran and failed or the paths could not be worked out, and is skipped by its own condition otherwise, which GitHub reports as passed.

- **Not yet seen:** that a pull request which leaves the SSAS code alone shows `SSAS` as passed and can be merged with the check required. Look at the first such pull request after the check is required; if `SSAS` shows as pending there, the job's condition is wrong and the requirement must come off until it is fixed.
- `scripts/ssas-runner/touched.sh` decides whether a change touches the SSAS code, and it runs from the pull request's own checkout. A pull request that edits it can therefore make it answer `false` and skip the live suite. The edit shows in the diff, and a change to that script is itself an SSAS path: review one with that in mind.

### The SSAS test VM's targets

Read `docs/agents/ssas-vm.md` first. These run from the dev machine, by hand, and never in CI: `TestVM…` cases skip without `SCOOT_TEST_SSAS_VM`, and the SSAS job's pattern does not name them. A test refuses a workflow that runs a make target whose recipe holds `$(SSAS_VM)`, which it reads from the `Makefile`, or that names the VM's script, variable or cases.

| Target | What it runs | Took, December 2026 |
|---|---|---|
| `make test-ssas` | The live suite, and the client's VM cases: the instance lookup and the NTLM login from another machine, and how long a slow MDX statement takes to reach its schema block | 2 minutes 20 seconds |
| `make test-ssas-large` | A cross join over Adventure Works of 2,415,920 rows, over 3 GB as text and far less on the wire, since every reply is compressed, read into DuckDB: its row count, and a live Go heap that stays flat | 12 minutes, before replies were compressed; 83 and 69 seconds on 2 January 2027 |
| `make test-ssas-dropped` | Whole runs into the test SQL Server: a chunked one whose socket is cut after 64 KiB of compressed replies, among the rows, and which recovers; and merges from both servers, chunked and not, that load part of the rows, then all of them, then all again; and MDX statements with no row, in chunks and whole, from both servers | 4 minutes; 152 and 179 seconds on 2 January 2027 |
| `make test-ssas-parity` | The parity harness (`_parity/README.md`): each query of the fixed set through the fork and through scoot, compared. `PARITY=-timed` runs the timed query in place of the set. It is the one target that gives its command the file's own `SSAS_*` variables (`ssas-vm.sh --file-variables`), which the harness reads | Not timed through the target |

- Each goes through `scripts/ssas-vm.sh`, which maps `~/ssas/connection.env` to the variables above and replaces the VM's address, account and password in whatever is printed. Do not run the cases without it and keep the output.
- What the script takes out: the password; the account as `DOMAIN\user`, however an error quotes it or cases it, and the user's name alone when it has five characters or more; the host as the file writes it, and every address it resolves to when the file gives a name. A database's or an instance's name is not taken out. A `connection.env` the shell cannot read as `NAME='value'` lines is refused with nothing of it shown.
- The large result starts under the default time limit of 30 minutes. One that does not finish is read again from the start under twice the limit, and the log says `THE TIME LIMIT WAS RAISED`.
- The large result and the cut socket also run small against the fake in `make test` (`TestAResultIsReadWithAFlatHeap`, `TestARunRecoversWhenItsSocketIsCut`).
- Do not run `make test-ssas` beside `make test-ssas-large`: the lock conflict case refreshes the model the large result is read from, and the server may cancel the reader.

### The recorded fixtures

`internal/xmla/testdata/*.xml` are whole replies that SSAS sent, and `internal/xmla/fixtures_test.go` lists the statement behind each, apart from the benchmark workloads' `workload-*.xml`, whose statements are in `internal/xmla/xmlatest/workload.go`. They are recorded through the client's trace hook and never edited. `TestLiveTheFixturesAreWhatAServerSends` sends the listed statements again and compares byte for byte, so a changed server shows there first; on a release other than 2022 it compares [a little less](#the-live-suite-against-ssas-2019). The workloads' fixtures are not compared byte for byte: `TestLiveAWorkloadsStatementIsAnsweredInItsForm` holds a server's reply to the form the generator writes.

To add one, add its statement to the list and record, with both servers' variables set to Adventure Works:

```sh
go test -count=1 -run '^TestLiveTheFixturesAreWhatAServerSends$' ./internal/xmla -update
```

The workloads' fixtures are recorded the same way, by `-run '^TestLiveAWorkloadsStatementIsAnsweredInItsForm$'`. There is one recorder for both. It writes nothing from any other Tabular database, and refuses a reply that holds a login token, a session id, the host or the account. Record from SSAS 2022, and from the sample databases only, never from a server that holds real data. A reply no server can be made to send is written by hand, in `testdata/by-hand/` or with the builders of `xmlatest`.

`internal/xmla/testdata/binary/` holds replies that SSAS sent in binary XML, each beside its reply in text to the same statement. `internal/xmla/binxml/real_replies_test.go` lists the statement behind each. They are from one run, whose artifacts are not kept, and no test records them again.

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
