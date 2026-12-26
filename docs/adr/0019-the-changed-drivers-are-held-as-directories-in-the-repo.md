# The changed drivers are held as directories in the repo

Scoot carries changes to both Go drivers: seven to `sijms/go-ora` v3 (ADR 0015's amendment and the round trip of #192) and one added file to `microsoft/go-mssqldb` (ADR 0014). Each changed driver is held as a directory in scoot's own repo, `third_party/go-ora/` and `third_party/go-mssqldb/`, keeping upstream's `go.mod` and module path, and `go.mod` names it with a `replace` to that directory. This is what ADRs 0014 and 0015 call the fork. There is no fork repository, public or private, and nothing is offered upstream for now.

The usual way to carry a changed Go dependency is a fork repository that `go.mod` points to, where git keeps the changes as commits on upstream's and a newer version is a rebase. It was turned down because it means a second repository now. A public one is a published fork, which the owner has not chosen to make for either driver; a private one needs a token in every CI job, the image build and the Windows runner. Either way a change to a driver would span two repositories, and a deleted branch there could break scoot's build. Go's `vendor/` directory was turned down as well: it would hold every module, DuckDB's prebuilt libraries included, and `go mod vendor` overwrites edits made by hand.

With a directory, one clone builds scoot, a change to a driver is reviewed in a scoot pull request, and the build depends on nothing the owner must keep alive elsewhere. What git would have kept, scoot keeps itself:

- A directory is upstream's module complete, tests and README included and nothing trimmed, with scoot's changes applied.
- Each change is also a numbered patch file beside the directory, one change a file.
- A manifest names the upstream version and its `h1:` hash: for go-ora the master commit `827975e` (`v3.0.2-0.20261219212846-827975e1f242` at the Go proxy), for go-mssqldb a release tag.
- A required CI check rebuilds each directory from the proxy's module and the patches and fails on any difference. This is the test ADR 0014 asks for.

This is cheap to leave. The patch files apply to a real fork as commits, and moving to one is a changed `replace` line and a deleted directory; only the weight already in the history stays. If the owner later offers changes upstream a public fork will exist anyway, and moving to it then is the expected way out.

## Consequences

- The repo gains about 17 MB and 450 files of other people's code: go-ora is 12 MB, of which 11.3 MB is one file of character-set tables, and go-mssqldb v1.12.0 is 5.4 MB. A newer version adds every file it changes to the history for good.
- A directory `replace` has no version, so a tool that matches advisories by module version may not match one for either driver. This was not tested. The manifest's version is what must be watched against upstream's advisories.
- `go install` of scoot at a version no longer works. A release is the image and the binaries (ADR 0013).
- Each directory is a module of its own, so scoot's format and vet checks pass over it. Both are marked `-text` in `.gitattributes`, so a Windows checkout leaves them byte for byte as upstream's.
- The Windows build needs nothing more. The go-ora copy is pure Go, requires no other module, and compiled for windows-amd64 with cgo off (the prototype's copy, compiled once).
- **The go-ora directory arrives whole,** with every patch and the check, in the first change that imports go-ora (the Oracle fixtures), so scoot is never built against go-ora as upstream has it. `internal/oracle` is its only importer, as `internal/mssql` is go-mssqldb's.
- **The go-mssqldb directory arrives at the SQL Server target cutover,** with the encoder. Until then scoot builds against the driver as released.
- **The go-mssqldb addition is one new file** of about 125 lines and edits no file of upstream's, so its patch cannot fail to apply to a newer tag. ADR 0014's amendment left a shorter form with a three-line edit open; it is turned down.
- **What go-ora carries is closed** at seven changes (eight since the amendment below): an error built only when returned, one coder a result column, one byte read without a slice, the raw sink, a description of each result column, long values and the zoned timestamp handed over raw, and `DrainRawContext`. It does not gain a `TIMESTAMP` column's digits or a way to tell an empty LOB from a NULL one; ADR 0016's hidden columns do that. Any later change to either directory is a decision of its own and a patch file of its own.
- **A newer upstream version is taken for a named reason only:** a fix scoot needs, a security advisory, or a Go or DuckDB upgrade that forces it. Automated dependency updates leave both drivers alone. Whoever takes one changes the manifest, applies the patches again and mends any that no longer apply. Before it merges it passes the rebuild check, the integration suite, for go-ora the round trip of every mapped Oracle type through scoot's decoders (kept as a test, on XE 21 and the code-page Oracle), and the read floor or the write floor measured on a runner. The owner then runs the Oracle round trip against a 19c by hand.
- **Nothing is offered upstream for now,** for go-ora as for go-mssqldb. Three of go-ora's changes are plain fixes its maintainer could take as they stand; the raw sink is a new public interface. The owner will consider offering them once scoot has run on the copies in production for a while.
- **Licences.** go-ora is MIT and go-mssqldb BSD-3-Clause, and each directory keeps upstream's licence file. Each binary archive and the image carry a file of the licence texts of every module linked in, generated when the release is built. No release carries one today. Scoot's repo has no licence of its own, which is not decided here; the amendment of 23 December 2026 below decides it.
- Not run: the rebuild check, the patches applied to a newer upstream version, and an advisory tool against a directory `replace`.

## Amendment: an eighth change to go-ora, and the check as built

*Added 22 December 2026, decided with the owner (#202, the Go drivers spec #209, section 6; built by #214).*

- **go-ora carries eight changes.** The eighth: a refused native encryption or integrity level returns the server's ORA-12660, where the driver reported ORA-00001. Without it a refused level cannot be told from any other failure by its code (ADR 0018's amendment). The list is closed at these eight; the rest of the consequence above stands.
- **The layout.** For each driver, `third_party/<name>/` is the module, `third_party/<name>.patches/` holds the changes as `0001-<what>.patch` onwards, one change a file, and `third_party/<name>.manifest` names the module, its version and its `h1:` hash. The check (`internal/tools/thirdparty`, `make third-party`, the pull request job **Changed drivers**) finds every directory of `third_party/` and fails on one that has no manifest or patches, so go-mssqldb's directory joins it by adding the three.
- **Run.** The rebuild check passes from the proxy's module and the eight patches, from an empty module cache. The directory builds for windows-amd64 with cgo off.
- **The advisory tool, run.** `govulncheck` v1.11.0, on a module importing go-ora through a directory `replace`, lists the module by its directory path with no version and not by its module path, so it cannot match an advisory for go-ora. The Go vulnerability database had no entry for go-ora on 22 December 2026. The manifest's version is watched by hand, as the consequence above says.

## Amendment: go-mssqldb carries two changes, and one edits a file of upstream's

*Added 22 December 2026, decided with the owner after the prototype on #231 (the Go drivers spec #209, section 6; built by #222).*

- **A raw row sink is added.** Each value's wire bytes are handed to the caller, and no Go value or row is made. The prototype read the three benchmark tables through it in 1.03 to 1.19 times `mssql_scan`'s time, where the driver as released took 1.68 to 3.02. It is one new file and 22 lines in `token.go`. The prototype's four other changes are not carried: with the sink in they added nothing.
- **So the consequence above that go-mssqldb's addition edits no file of upstream's holds for the bulk copy only.** The sink's patch can fail to apply to a newer tag, at the token reader, and is then mended by hand as go-ora's are. The two changes are patches 0001 (the sink) and 0002 (the bulk copy, one new file), and the list is closed at these two.
- **The directory arrives before the SQL Server read cutover,** not at the target cutover: the read goes through the sink. Until those cutovers only the tests use the driver.
- **Cancel.** Once the read's context is done the sink is handed nothing more. The rest of the response is read and dropped, so the driver's own cancellation with the server completes, and the read ends in an error even when the response had already arrived whole. A sink's own error closes the connection, because the rest of the rows is still on it. An error a sink returns once the context given to `WithRawRows` is done is the cancellation and not the sink's own, and the connection is kept; the driver reads under a context derived from that one, which hears of a cancellation a moment later, so both are asked.
- **Run.** The rebuild check passes from the proxy's module and the two patches, and the directory builds for windows-amd64 with cgo off.

## Amendment: go-mssqldb carries a third change, a fix of upstream's own code

*Added 23 December 2026, with the first pipeline run under `encrypt: strict` (#227). The list was closed at two; the owner accepted this third change on 23 December 2026, before the branch merged.*

- **TDS 8 is a version at least as new as TDS 7.4.** A server reports TDS 8 as `0x08000000`, a number below every TDS 7 version's, and the driver compared versions as numbers. On a TDS 8 session it framed a bulk copy as before TDS 7.2, a user type of two bytes and a row count of four, and SQL Server refused the load with error 4816; it also sent a `time.Time` parameter as `datetime`. Patch 0003 puts the four comparisons through one function that knows TDS 8. It edits `tds.go`, `bulkcopy.go` and `mssql.go`.
- **It is not scoot's own change.** It is upstream's issue 520, and the patch is its pull request 521 without that pull request's tests. Both were open on 23 December 2026. A newer upstream version that has the fix is a named reason to take it, and the patch is then dropped.
- **Without it `encrypt: strict` (ADR 0017) cannot load.** Every load is a bulk copy.
- **Run.** The rebuild check passes from the proxy's module and the three patches. `internal/mssql/tds8_test.go` holds what a TDS 8 session is sent against a server of its own, and the Windows job runs a pipeline under `encrypt: strict` against SQL Server 2022.

## Amendment: go-mssqldb carries a fourth change, a second fix of upstream's own code

*Added 23 December 2026, from the data race of #242. The list was closed at three. The ticket's brief allowed a numbered patch where scoot's own code could not mend the fault; the owner accepted this fourth change by name on 23 December 2026. Upstream has the same fault and the same fix open as its pull request 497.*

- **A closed connection's buffer is reused only once its reader has ended.** The driver keeps the buffers of closed connections in a pool (`bufpool`, 64 KiB each, half for reading and half for writing) and a new connection takes one from it. `Conn.Close` returned the buffer without regard for the connection's response reader, a goroutine that reads the buffer. A statement that returns early leaves that reader running: one whose context is done returns as soon as its attention cannot be sent, which is always so once scoot has closed the socket under it, as a cancelled load does. Patch 0004 has `Close` close the socket first and return the buffer only when the reader has ended. A buffer whose reader has not ended is left to the garbage collector. It edits `mssql.go`.
- **Scoot's own code could not mend it.** `database/sql` calls `Close`, and nothing the driver exports says whether the reader has ended, so scoot cannot wait for it. Waiting inside `Close` was turned down: a reader with more than five tokens to hand over and nobody to take them never ends.
- **What it could do to a run.** Measured on the load of #224: of about 1,000 connections closed by loads cancelled as their copies started, the reader was still running at `Close` for 130, and for 115 of those still just after the socket was closed. No run's rows or state could be harmed by it. The old reader writes to the buffer only inside a read of its socket, which scoot has closed by then, and the new connection reads into the buffer only after the server has answered its first packet. What can happen is the reverse: the old reader parses bytes the new connection received. It belongs to a connection that is closed, nobody takes its tokens, and a panic in it is recovered there.
- **Run.** The rebuild check passes from the proxy's module and the four patches. `TestAConnectionMadeAfterACancelledLoadSharesNoBufferWithIt` (`internal/mssql`) failed under the race detector 3 times of 3 without the patch, with the two reports of Actions run 51200113768, and passed 5 times of 5 with it.

## Amendment: go-mssqldb carries a fifth change, a third fix of upstream's own code

*Added 26 December 2026, from two failures of the test suite (#312, #314). The list was closed at four. The pull request that brings this change puts it to the owner by name; merging it is the acceptance.*

- **A bulk copy reads the query for its table's columns to its end.** Before a copy the driver asks for the table's columns, and `getMetadata` closed that query's rows as soon as it had them. `Rows.Close` cancels first, so when the last token of the reply had not been read yet, the driver sent the server a cancel nobody had asked for, and waited up to five seconds for the server to confirm it. Without the confirmation the copy fails, and the load says that the connection to the SQL Server was lost. Patch 0005 reads the reply to its end, which has no rows, and then closes. It edits `bulkcopy.go`.
- **Measured** on SQL Server 2019 before the change: 110 of 12,800 copies sent the cancel, and the server confirmed each within 17 ms. So a load was at risk only when the server, or the machine scoot runs on, stood still for seconds at that moment.
- **What it explains.** #314 for certain: the tests' TDS 8 server confirms no cancel, and 34 of 1,200 copies to it failed. #312 only perhaps: a confirmation made to come too late gives its message word for word, but what happened in that run was not recorded.
- **Scoot's own code could not mend it:** the query is inside `StartEncoded`, and its columns are the driver's own.
- **Run.** The rebuild check passes from the proxy's module and the five patches. `TestABulkCopyCancelsNothingToLearnItsColumns` (`internal/mssql`) failed 5 times of 5 without the patch and passed 200 of 200 with it, under the race detector.

## Amendment: scoot's own code is Apache 2.0, and the copies stay under upstream's licences

*Added 23 December 2026, decided by the owner that day (#235).*

- **Scoot's own code is licensed under the Apache License 2.0.** `LICENSE` at the root is the licence's text unmodified, and `NOTICE` holds the copyright line, Copyright 2026 Dru Arnfield, and the SSAS client port's attribution. This settles what the consequence above left undecided, that scoot's repo has no licence of its own.
- **The copies keep their own licences.** `third_party/go-ora` is MIT and `third_party/go-mssqldb` BSD-3-Clause, each with upstream's licence file, and the root licence does not cover them. Scoot's patches to each are contributed under that upstream's licence.
- **What a release carries.** Each archive holds `LICENSE` and `NOTICE` at its top, the port's licence and attribution under `internal/xmla/`, and the generated licence texts; the image holds `LICENSE`, `NOTICE` and the licence texts in `/opt/scoot/`. The generated texts leave out scoot's own `LICENSE` and `NOTICE`, which are carried beside them.
