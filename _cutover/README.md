# The cutover parity harness

Runs the same pipelines through two scoot images, into two target schemas, and compares the targets on SQL Server. It is how each cutover to a Go driver ([#209](https://github.com/druarnfield/scoot/issues/209)) shows that what must not change did not.

It takes two image references and knows nothing of extensions or drivers. The directory's name begins with `_` so that `./...` passes it by: `make check` and the test runs do not see it. **After the SQL Server target cutover this directory is deleted** with its make targets, its job in `pull-request.yml` and its section in `docs/maintainers/testing.md` (change 8); nothing else uses it.

## Run it

```sh
_cutover/build.sh "$(_cutover/base.sh)" scoot-cutover:before   # the commit HEAD left main or its integration branch at
_cutover/build.sh HEAD scoot-cutover:after                     # commits, never the working tree
make test-cutover BEFORE=scoot-cutover:before AFTER=scoot-cutover:after

make test-cutover BEFORE=… AFTER=… CUTOVER_TESTS='^TestParity$/^oracle$'   # one group of the set
make test-cutover-codepage BEFORE=… AFTER=…                    # the Oracle group on the code-page Oracle; read docs/agents/oracle-codepage.md first
make test-one RUN='^Test' PKG=./_cutover                       # the harness's own tests, with no image
```

**On a pull request** the job `Cutover parity` does the same, against the databases of `compose.yaml`. It runs on a change that touches `_cutover/`, and any other change passes at once. Every change that must pass it therefore says so in `exceptions.go`: it writes its name in `change`, and sets the state of each exception.

**Against other servers**, by hand before a cutover merges: set the `SCOOT_TEST_*` variables of `docs/maintainers/testing.md` yourself and run it without `make`, which would set them to the compose databases. Unset passwords leave a server's groups out. Record the output of `verdict.sh` and nothing else: it prints pass, fail or skip for each pipeline, and no value, count or message.

```sh
cd _cutover && CUTOVER_BEFORE=… CUTOVER_AFTER=… ./verdict.sh go test -count=1 -v -timeout 40m -run '^TestParity$' .
```

The harness makes its own source tables and drops them, as every database test does; the servers' own data is not read. The login needs to create databases on SQL Server and the `SCOOT_TEST` schema on Oracle.

## What passes

For each pipeline of the set:

- **(a) The end.** Both sides end with the same outcome, and on failure the same failure code. The `sql_error_number` and, after a success, the change summary are the same too. A message may differ.
- **(b) The definition.** The two targets are the same column for column (order, name, type, length, precision, scale, nullability, collation), with the same indexes, keys and constraints; or neither side has a target.
- **(c) The rows.** Every row is in both targets equally often. A value is compared by the hash of its own bytes, on the server, so letter case, trailing spaces and the last bit of a float count.
- **The plan.** `plan` says the same of the pipeline on both sides: its outcome, block code, action, described columns and warning codes.
- **The set's own word.** The pipeline ends as the set says it does today. A broken fixture, on which both sides fail alike, is a failure and not a pass.

## Allowed differences

They are those of the spec's section 1 and no others, each a named exception in `exceptions.go` on the one pipeline that shows it. An exception is not a tolerance: it says how each side ends and what the new target holds, and anything else fails. Each has a state:

| State | Means |
|---|---|
| `pending` | Its cutover has not come. Both sides must show the old behaviour |
| `inForce` | This change is its cutover. Before must show the old behaviour and after the new one; no difference is a failure too |
| `landed` | Its cutover is behind both images. Both must show the new behaviour |

Two of the spec's differences were closed by `oracle_scanner` 0.9.1, after the spec was written: the Julian-only leap days in a local time zone column (plain refusals of the set now), and the early `TIMESTAMP WITH TIME ZONE` (`landed` from the start).

**No cutover edits an expected definition or value**, here or in the test suite, `sql_error_number` excepted. A cutover sets its own exceptions to `inForce`; the next change sets them to `landed`.

## The fixed set

| Group | Reads | Loads into |
|---|---|---|
| `sqlserver2019`, `sqlserver2017` | Every carried type at its ends, as a `table`, as a `query` and forty times over; the types with no length, to a megabyte; the high half of code page 1252 in a Latin1 collation; 150,000 rows; overrides; each strategy, run twice with the source changed between; and what is refused: an over-length value, dates out of range, money out of range, a character past the code page, a NULL, a failed conversion, refused types, a code-page string in a query, an empty extract, a missing table, a bad statement, an error in mid-read, an error in the load | SQL Server 2019 |
| `oracle` | The same for Oracle's types; `LONG` and `LONG RAW`; dates before 1582-10-15; time zones; and refused: a Julian-only leap day and a date before year 1 for each date type by itself, intervals, `XMLTYPE` in a query, a region name, a number past 28 integer digits. On a database that is not UTF-8, its code page | SQL Server 2019 |
| `ssas` | One DAX query from the fake server, a refusal and a fault | SQL Server 2019 |
| `target2017` | The types, the LOBs, the 150,000 rows, the strategies and the load error, from SQL Server 2019 | SQL Server 2017 |
