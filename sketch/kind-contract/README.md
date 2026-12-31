# The source kind contract, sketched in Go

A throwaway sketch for #527, a ticket of the map #520. It is never merged. It was written against `main` at `315892c`.

**What it is.** The contract as Go declarations, for SSAS, Oracle and `s3`, with what each kind's package would hold and the two lines that register a kind. No function body reads a source: most are `panic("sketch")`.

**What was run.** `go build ./sketch/...` passes. That proves three things and no more:

- the import directions hold, with no cycle: `sourcekind` below the descriptions, the pure list above them, and `project`, `plan` and `cli` above the list;
- nothing on the pure side imports DuckDB (`go list -deps` of `kinds`, `project`, `plan`, `cli`, `sourcekind` and `filekind` names no DuckDB package);
- today's `*oracle.Database` meets the exported `connected.Catalogued` unchanged, and today's `s3source` driver meets `filesource.Driver` as the shared file source takes it.

Nothing else was run. No test was written, and the wording marked "byte for byte" was copied by eye.

## Where to read

| File | Shows |
|---|---|
| `internal/sourcekind/sourcekind.go` | The description interface, whole: eight methods |
| `internal/sourcekind/declared.go` | What a kind's rules are written in, moved from `project` |
| `internal/sourcekind/connected/` | The connected contract, exported, and what Oracle and SQL Server share |
| `internal/filekind/`, `filekind/fileconn/` | What the four file kinds share, before and after connecting |
| `internal/kinds/s3/s3.go` | The whole of what a file kind writes |
| `internal/kinds/oracle/oracle.go` | The kind `plan` asks most of |
| `internal/kinds/ssas/ssas.go` | The kind least like the others, and the two places it does not fit |
| `internal/kinds/kinds.go`, `internal/extract/kinds.go` | The two lists: one line each for a new kind |
| `internal/project/`, `internal/plan/`, `internal/cli/` | Each switch over kind, as it reads the description |

## The names proposed

| Left to this ticket by | What | Name in the sketch |
|---|---|---|
| #523 | The pure contract package | `internal/sourcekind` |
| #523 | The connected contract's package | `internal/sourcekind/connected` |
| #523 | The pure list | `internal/kinds` (`kinds.All`, `kinds.Named`) |
| #523 | The list of connections | a file of `extract`, `extract/kinds.go`: no package of its own |
| #523 | A kind's connection subpackage | `<kind>conn`: `oracleconn`, `ssasconn`, `s3conn` |
| #525 | The shared pure package of the file kinds | `internal/filekind` (`filekind.Kind`, `filekind.Of`) |
| #525 | Its connected subpackage | `internal/filekind/fileconn` |
| #524 | The watermark's method and answers | `Watermark()`: `NoWatermark`, `StartAtSource`, `RowAge` |
| #524 | The method for the file facts | `Reads()`, whose answer `DataFiles{InPlace, ListedWhole}` holds them (see question 2) |
| #524 | Whether opening proves the read | `OpeningProvesRead() bool` |
| #524 | The one interface on the opened query | `connected.Startable` |
| #524 | The mark of an SSAS connect error | `connected.InSentences(err)`, `connected.IsInSentences(err)`; the plan's input gains `Source.UnreachableInSentences` |

## Does the contract hold?

For Oracle and `s3`, yes, with nothing forced. For SSAS it holds at the connection and at four of its five differences, and does not hold at one: the rules of an SSAS pipeline (finding 1).

### The five concerns the owner raised

1. **How wide the description is.** Eight required methods on `Description` and three on `Declaration`. A file kind writes four of the eight, because `filekind.Kind` gives the other four. `s3.go` is the whole of it: beyond its keys and their rules it is two words of wording and two booleans. So yes: the four file kinds differ by their declaration and those four values, and by nothing else.
2. **What is left in `extract`.** About 450 of 2,892 lines: `Connection` and `SourceQuery` (the order of a read, the type assertions, their error sentences), `Connect` and `Check`, the list, and aliases of the types that moved to the contract. It becomes a thin front over the contract. `internal/extract/kinds.go` has the split.
3. **"Read in place" on both sides.** It need be stated once. The description states it; the shared file source reads it there and only then asserts the driver to `filesource.InPlace`. The driver's interface says how, and no longer whether. The line of #528 that held the two together is not needed (`fileconn.Reached`).
4. **What Oracle and SQL Server share.** Once connected: `connected.CataloguedSource`, as today. Before: the arithmetic of a start, a cut and an overlap, which stays in `source` and gains seven exported functions, since each kind's half now calls it from another package. The generated SELECT is not shared: each kind has its own.
5. **The count of packages.** 19 new: 2 for the contract, 2 for the file kinds, the list, 7 descriptions and 7 connections. 6 go, being six of the seven connections (`oracle`, `sqlserver`, `ssas`, `sftpsource`, `ftpsource`, `s3source`). 13 more than today.

### Findings: where the decisions so far do not fit the code

1. **A kind's description cannot check a pipeline file.** #523 (point 2) and #524 (point 5) put "what a pipeline may declare", with the chunk rules, in the description. Those rules read `project.PipelineFile`, and a description cannot import `project`. The sketch has the description answer what a pipeline gives it (`Reads()`), and leaves the rules of each answer in `project`: `project/ssas.go` and `guard.go` stay, named for a statement pipeline. The other way moves the pipeline file's types below `sourcekind`.
2. **`pipelinerun` calls two SSAS functions that #523 moves into the kind** (`NameSSASColumns`, `ServerSSASName`, in `takeColumns`), and it may name no kind. Either they stay in `definition`, or the naming moves behind `connected.ColumnsLacking`.
3. **Oracle's dates cannot leave `definition`.** `OracleDate` is a field of every column, and `Definition.OracleDates()` is asked with no kind in hand. They stay, named for Oracle, in a shared package.
4. **Part of SQL Server is the target's, not the kind's.** `ParseSQLServerObject` is used for the target (`mssql/metadata.go:28`, `pipelinerun/inspect.go:288`), and `SQLServerWatermark` gives the family of the type a file's column lands as (`plan/watermark.go:105`). Those stay in `source`. Not sketched: `sqlserver` is not one of the three.
5. **`sourcekind` takes in rules of the target.** An environment shares its connection rules, the encryption keys of ADR 0017 and `TLSVersions` with the SQL Server and ftp sources. A kind cannot import `project`, so they move down with `Value`.
6. **Three kinds share a name with their library.** `s3`, `sftp` and `ftp` are the natural names of the description packages, and of the SDK packages their connections import. One is renamed at the import.
7. **Not found as a question of kind: code pages.** The ticket lists them under Oracle. The only check by kind is SQL Server's (a query's code-page strings), which goes inside its `Derive`.

## Questions for the owner

1. **Finding 1.** Do the rules of a statement pipeline stay in `project`, with the description only answering `Statements`? Or do the pipeline file's types move down so that `ssas` holds its own rules?
2. **`Reads()` holds the file facts.** #524 (point 9) decided one method for the file facts that returns "not a file source" or a small value. The sketch makes that method say a little more: "not a file source" is two answers, `Statements` and `TablesAndQueries`, because `project` needs to tell those apart too. Is that the method, or should the file facts be a method of their own beside it?
3. **Finding 2.** Do the two SSAS naming functions stay in `definition`, or does the naming move behind `ColumnsLacking`?
4. **`EnvVars` by reflection.** The sketch has `project` collect the variables from every `Value` field, in place of a list by hand. If not, it is a fourth method of `Declaration`.
5. **The names**, above. The two most open: `<kind>conn` against one name such as `conn` in every kind, and `connected.CataloguedSource` sitting in the contract package against a package of its own.
