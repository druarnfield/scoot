# Releasing scoot

For release maintainers. The decisions behind this are in the step 1 spec, section 16 (`docs/specs/step-1-engine-cli.md`), and in ADRs 0013, "The Linux binary is built on Enterprise Linux 9", 0014, "The load is written by scoot's own bulk encoder on a fork of go-mssqldb", 0015, "Rows read in Go reach DuckDB through one table function", and 0016, "A table pipeline is still read through a generated query". Scoot loads no DuckDB extension, so a release has none to install, pin or attach.

## What is pinned where

| Piece | Pinned by |
|---|---|
| DuckDB | The `github.com/duckdb/duckdb-go/v2` line in `go.mod`, and nowhere else. The driver's minor version is the DuckDB version: `v2.20001.0` is DuckDB 2.0.1 |
| The Go toolchain image and the runtime base | The two `FROM` lines in `Dockerfile`, by digest |
| go-ora | `third_party/go-ora/`: go-ora v3 at master commit `827975e` (`v3.0.2-0.20261219212846-827975e1f242` at the Go proxy) with scoot's eight changes, named in `go.mod` by a `replace`. `third_party/go-ora.manifest` names the version and its `h1:` hash. It moves by hand: [The changed drivers](#the-changed-drivers) |
| go-mssqldb | `third_party/go-mssqldb/`: go-mssqldb v1.12.0 with scoot's three changes, named in `go.mod` by a `replace`. `third_party/go-mssqldb.manifest` names the version and its `h1:` hash. It moves by hand: [The changed drivers](#the-changed-drivers) |

A test (`internal/pins_test.go`) fails if anything a build reads names the DuckDB version a second time.

## Licence texts

`make licences` writes `.cache/THIRD_PARTY_LICENCES.txt`: the licence and notice files of every module linked into scoot, of both changed drivers in `third_party/`, and of Go's standard library. It is generated and never committed. `LICENCES_GOOS=windows` writes the file for `scoot.exe`, and `LICENCES=<file>` names another path. It fails, naming the module, if a linked module has no `LICENSE` or `COPYING` file at its top.

The image build runs the same program and carries the file at `/opt/scoot/THIRD_PARTY_LICENCES.txt`. It reads module trees only: what DuckDB compiles into its static library is not listed beyond its own modules' files.

## Cutting a release

1. Pick the version. It is semver. A base image, Go patch or other module update is a patch release; a new DuckDB version or a moved go-ora or go-mssqldb is a minor release, after the full suite and the hand-run dev-server suite.
2. Run the hand-run dev-server suite (spec, "Testing Decisions"). CI does not run it.
3. Tag the commit on `main` and push the tag:

   ```sh
   git tag v1.2.3
   git push origin v1.2.3
   ```

4. The `Release` workflow (`.github/workflows/release.yml`) then:
   - runs the checks, the tests and the image tests;
   - builds the image stamped with `1.2.3` and pushes `ghcr.io/druarnfield/scoot:1.2.3`. That is the only tag. There is no `latest`;
   - creates the GitHub release `v1.2.3`.

**A tag is never pushed twice.** If `ghcr.io/druarnfield/scoot:1.2.3` exists, the workflow builds and pushes nothing. So a version tag is never moved or reused: a fix is a new version. If the workflow failed after the push (for example while creating the GitHub release), run it again: it skips the push and creates the release if there is none.

A server that cannot reach GHCR takes the image by `docker save` on a machine that can and `docker load` on the server.

## Rebuilding a released version

Check out the tag and build the image:

```sh
git checkout v1.2.3
make image VERSION=1.2.3
```

The two base images are pinned by digest and the Go modules by `go.sum`.

## Moving to a new DuckDB version

The driver moves by hand. Dependabot is told to ignore it.

1. **Bump the driver.** The driver version encodes the DuckDB version (DuckDB 2.1.0 is `v2.20100.x`):

   ```sh
   go get github.com/duckdb/duckdb-go/v2@v2.20100.0
   go mod tidy
   ```

   Change nothing else: no other file names the DuckDB version.
2. **Check that the streaming read is still there.** The load reads the extract table through `duckdb_execute_prepared_streaming`, a DuckDB C API call the binding marks deprecated (ADR 0014; `internal/mssql/load.go`).
3. **Run the full suite**, including the type round trip, and then the hand-run dev-server suite.
4. **Release as a minor version.**

## Dependabot

`.github/dependabot.yml` watches the Go modules, the Dockerfile's two images (the Go toolchain image and the runtime base) and the workflow actions. It ignores the DuckDB driver and the modules that come with it, and go-ora and go-mssqldb, which are held in `third_party/` and move by hand, for a named reason only ([The changed drivers](#the-changed-drivers)). Merging one of its pull requests is followed by a patch release when the change should reach users.

## The changed drivers

Scoot carries changes to go-ora and to go-mssqldb, and holds each changed driver as a directory in this repo rather than in a fork repository (ADR 0019). For each changed driver `third_party/` has three things:

| Path | What it is |
|---|---|
| `third_party/<name>/` | Upstream's module complete, tests and README included, with scoot's changes applied. It keeps upstream's `go.mod`, module path and licence file. `go.mod` names it by a `replace` |
| `third_party/<name>.patches/` | Each of scoot's changes as a numbered patch file, one change a file, as `git diff` writes it: `0001-<what>.patch`, `0002-…` |
| `third_party/<name>.manifest` | The upstream module, its version and the `h1:` hash the Go proxy gives its zip |

`make third-party` is the rebuild check. For every directory it downloads the manifest's module from the Go proxy, fails if the hash is not the manifest's, applies the patches in order, fails on any file that differs from the directory byte for byte, and then builds the directory for linux/amd64 and windows/amd64. The pull request workflow runs it as the job **Changed drivers**, with no module cache, and it is a required check. A change to a file under `third_party/` with no patch for it fails there.

`third_party/` is marked `-text` in `.gitattributes`, so no checkout converts a line ending. Each directory is a module of its own: `go vet`, the lint and `go test ./...` pass by it, and `make check` leaves it out of `gofmt`. Upstream's own tests are kept but not run; at the pinned commit some of go-ora's test packages do not build or pass as upstream has them. Only `internal/oracle` and the tests' fixtures (`internal/testdb`) may import go-ora, and only `internal/mssql` and the tests' fixtures may import go-mssqldb (`internal/imports_test.go`; a package's tests may import either).

### What go-ora carries

The list is closed at these eight; any other change is a decision of its own and a patch file of its own.

1. An error is built only when it is returned (`GetStringCoder`).
2. One coder a result column, where one was copied for every value.
3. One byte read from the input buffer without a slice.
4. A raw sink: each column's bytes as the server sent them, handed to the caller.
5. A description of each result column (type code, character set, size).
6. Long values and the zoned timestamp handed over raw.
7. `DrainRawContext`, so a done context ends the drain.
8. A refused native encryption or integrity level returns the server's ORA-12660, where the driver reported ORA-00001.

### What go-mssqldb carries

Three changes; any other is a decision of its own and a patch file of its own. A SQL Server source is read through the first and the load is written through the second. The third is a fix of upstream's own code.

1. A raw row sink (`WithRawRows`, in `scoot_rawrows.go`): each value's bytes as the server sent them, handed to the caller, with no Go value or row made. It ends promptly when the read's context is done. It adds 22 lines to `token.go`, the only file of upstream's that is edited. A `sql_variant` or an encrypted column is refused by name.
2. A bulk copy of rows already encoded (`StartEncoded` and `WriteEncoded`, in `scoot_encodedbulk.go`): the caller sets each column's wire type, size, precision and scale, is given the columns, and sends the rows it has encoded. It edits no file of upstream's.
3. TDS 8 is a version at least as new as TDS 7.4 (`tdsVersionAtLeast`, in `tds.go`, and the four comparisons that use it, in `bulkcopy.go` and `mssql.go`). A server reports TDS 8 as `0x08000000`, a number below every TDS 7 version's, and the driver compared versions as numbers. Under `encrypt: strict` it framed a bulk copy as before TDS 7.2, which SQL Server refuses with error 4816, and sent a `time.Time` parameter as `datetime`. It is upstream's issue 520 and its pull request 521, open in December 2026: drop the patch when a version that has the fix is taken.

`internal/mssql/rawrows_test.go` and `internal/mssql/encodedbulk_test.go` hold the first two against a real SQL Server. `internal/mssql/tds8_test.go` holds the third against a server of its own, which only records what a TDS 8 session is sent, and the Windows job's pipeline under `encrypt: strict` holds it against SQL Server 2022.

### Taking a newer upstream version

Only for a named reason: a fix scoot needs, a security advisory, or a Go or DuckDB upgrade that forces it. Dependabot leaves the drivers alone. The commands are written for go-ora; for go-mssqldb the module is `github.com/microsoft/go-mssqldb`, the name in `third_party/` is `go-mssqldb`, and the `require` line in `go.mod` moves with the manifest (`internal/pins_test.go` names the version too).

1. **Download the new version** and note its directory and hash:

   ```sh
   go mod download -json github.com/sijms/go-ora/v3@<version>
   ```

   Put `<version>` and the `Sum` it prints in `third_party/go-ora.manifest`.
2. **Replace the directory with upstream's and apply the patches in order:**

   ```sh
   rm -rf third_party/go-ora
   cp -r "<Dir from step 1>" third_party/go-ora && chmod -R u+w third_party/go-ora
   for p in third_party/go-ora.patches/*.patch; do git apply --directory=third_party/go-ora "$p" || break; done
   ```

3. **Mend any patch that no longer applies.** Make the change by hand on top of the patches before it, then write that patch again from the difference, under the same number and name: still one change a file.
4. **Run `make third-party`** until it passes. Add the directory with `git add -f`: upstream's own `.gitignore` inside it could leave a file out.
5. **Before it merges** it passes the integration suite. For go-mssqldb, also the SQL Server write floor measured on a runner; the read floor is held by the figure last recorded. For go-ora, also the round trip of every mapped Oracle type through scoot's decoders (kept as a test: on XE 21 in CI, and by hand on the code-page Oracle with `make test-one-codepage`), and the Oracle read floor measured on a runner. Once merged, the owner runs the Oracle round trip against a 19c by hand, recording the verdict only.
6. **Release as a minor version.**

Nothing is offered upstream for now. The patch files would apply to a real fork as commits; moving to one is a changed `replace` line and a deleted directory.

### Advisories

A directory `replace` has no version, so advisory tools cannot match the changed driver. `govulncheck` (v1.11.0, run on 22 December 2026 against a module that imports go-ora through this `replace`) lists it by its directory path with no version, not as `github.com/sijms/go-ora/v3`, and so would report no advisory for it whatever the database held; the Go vulnerability database had no entry for go-ora that day. go-mssqldb is held the same way, so the same is expected of it; that was not run. Watch both upstreams' advisories against the manifests' versions by hand.

