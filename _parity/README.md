# The parity harness

Runs each query of a set through our fork of the `xmla` extension and through scoot, into two DuckDB tables, and compares them. It is acceptance bar 1 of the SSAS source ([#123](https://github.com/druarnfield/scoot/issues/123)).

Nothing in scoot, its tests or its image uses it, and it is the only thing that loads the unsigned extension. The directory's name begins with `_` so that `./...` passes it by: `make check`, the tests and the import rules do not see it. **When the fork is retired, delete this directory**; nothing else changes.

## Run it

On a Linux machine with Docker, Go and the Kerberos libraries (`libgssapi-krb5-2`):

```sh
(cd _parity && ./fetch-fork.sh)               # once: the fork's build, into ~/.cache/scoot-parity/fork

make test-ssas-parity                         # the fixed set, against the test VM; read docs/agents/ssas-vm.md first
make test-ssas-parity PARITY=-timed           # the result of about 1 GB, three turns each
make test-ssas-parity PARITY='-timed -profile /tmp/parity.cpu'
go tool pprof -top /tmp/parity.cpu
```

The target runs `go run . -queries queries` here through `scripts/ssas-vm.sh --file-variables`, which gives the harness the variables of `~/ssas/connection.env` and takes the VM's address, account and password out of everything printed. Do not load that file into a shell and run the harness bare: what it prints then is not safe to keep.

**What the profile is good for.** Its total, the CPU time against the wall time, says whether the path waits on the processor or on the network. Its split by function is not to be trusted: it has given large shares to functions that are not on the path (the proxy configuration's `init`, `pprof`'s own line builder, a netlink call). The process holds DuckDB and the fork's extension, which are C++ reached through cgo, and their samples are probably credited to whatever Go symbol is nearest; that has not been confirmed. For a split by function, profile the benchmarks instead (`make bench-ssas-profile`), which run scoot's side alone.

It exits with 0 when every query passed, 1 when one did not, and 2 when nothing was compared. Under `go run` any failure is 1.

| Flag | |
|---|---|
| `-queries` | The directory of the query set |
| `-timed` | Run the timed queries in place of the others: three turns each, the fork and scoot going first by turns |
| `-profile FILE` | With `-timed` and one timed query: read it through scoot once more under a CPU profile, and print its rows, size and rate |
| `-verdict` | Print `pass` or `fail` for each query by its number, then for the set, and nothing else |
| `-fork` | The directory `fetch-fork.sh` filled, when it is not the default |

## Against a real server

Keep the queries outside this repository, and record only the output of `-verdict`: it holds no names, values, counts or messages. Without it a failure prints column names, server messages and a few of the rows that differ.

```text
~/parity/
  sales/                a database, under any name
    by-month.dax        one statement to a file, .dax or .mdx
    timed/big.mdx       a query for -timed
```

Run it there with `go run . -queries ~/parity -verdict`. The address is in the environment. `SSAS_HOST`, `SSAS_USER` (`DOMAIN\user`) and `SSAS_PASSWORD` serve every directory; each has its own `SSAS_<DIRECTORY>_PORT` and `SSAS_<DIRECTORY>_DATABASE`, here `SSAS_SALES_PORT` and `SSAS_SALES_DATABASE`. The fork has no instance lookup, so a named instance needs its port. Both log in with NTLM.

scoot reads a measure that declares no type as a float, and refuses one that is not a number. A comment in the query says otherwise, as a column override does in a pipeline, naming the column as the server does:

```text
-- read [Measures].[Size] as text
-- read [Measures].[Sold On] as date
-- read [Measures].[Sales] as decimal(19,4)
```

## What passes

- **Rows**: the fork's are cast to scoot's types; then each row is in both tables equally often.
- **Types**: the same, column by column, but for the two decided differences: scoot's `decimal(19,4)` for the fork's `decimal(38,10)`, and columns that declare no type. Any other fails. That includes a declared `xsd:int`, which the fork makes an `INTEGER` and scoot a `bigint`.
- **Time**, with `-timed`: the median of scoot's three is at most 1.25 times the fork's. Each runs from opening the connection to the last row in a DuckDB table.

## Tests

`go test -parallel 4 .` here runs both against scoot's fake server and the replies recorded from real servers. No CI job runs them, and without the fork's build they skip.
