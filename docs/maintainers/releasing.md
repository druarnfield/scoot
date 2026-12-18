# Releasing scoot

For release maintainers. The decisions behind this are in the step 1 spec, section 16 (`docs/specs/step-1-engine-cli.md`), and ADR 0007, "Extensions are installed when the image is built".

## What is pinned where

| Piece | Pinned by |
|---|---|
| DuckDB | The `github.com/duckdb/duckdb-go/v2` line in `go.mod`, and nowhere else. The driver's minor version is the DuckDB version: `v2.20001.0` is DuckDB 2.0.1 |
| The extensions | `internal/engine/extensions.lock`: name, version, SHA-256 of the installed file |
| The Go toolchain image and the runtime base | The two `FROM` lines in `Dockerfile`, by digest |

A test (`internal/pins_test.go`) fails if anything a build reads names the DuckDB version a second time.

## Cutting a release

1. Pick the version. It is semver. A base image, Go patch or module update is a patch release; a new DuckDB version or a changed extension is a minor release.
2. Run the hand-run dev-server suite (spec, "Testing Decisions"). CI does not run it.
3. Tag the commit on `main` and push the tag:

   ```sh
   git tag v1.2.3
   git push origin v1.2.3
   ```

4. The `Release` workflow (`.github/workflows/release.yml`) then:
   - runs the checks, the tests and the image tests;
   - builds the image stamped with `1.2.3` and pushes `ghcr.io/druarnfield/scoot:1.2.3`. That is the only tag. There is no `latest`;
   - creates the GitHub release `v1.2.3` and attaches `scoot-extensions-1.2.3.tar.gz`, the extension directory taken out of the image.

**A tag is never pushed twice.** If `ghcr.io/druarnfield/scoot:1.2.3` exists, the workflow builds and pushes nothing. So a version tag is never moved or reused: a fix is a new version. If the workflow failed after the push (for example while attaching the archive), run it again: it skips the push, takes the archive from the published image and attaches it. An archive already attached is never replaced.

A server that cannot reach GHCR takes the image by `docker save` on a machine that can and `docker load` on the server.

## Rebuilding a released version

The community repository keeps one file per extension and DuckDB version. If an extension is republished, the file a release was built with can no longer be downloaded, and DuckDB will not load a plain copy of it: it needs the directory its own `INSTALL` wrote. The archive on the GitHub release is that directory.

```sh
git checkout v1.2.3
gh release download v1.2.3 --pattern 'scoot-extensions-*.tar.gz'
make image EXTENSION_ARCHIVE=scoot-extensions-1.2.3.tar.gz
```

The build unpacks the archive in a stage with no network and still checks every file against the lock; a file that is not the one the lock names fails the build. `scripts/extension-archive.sh <image> <file>` writes the same archive from any built image.

The `Release` workflow does the same on its own when the tag's release already carries an archive.

## Moving to a new DuckDB version

Extensions load only into the exact DuckDB they were built for, so the driver and the lock move together, by hand. Dependabot is told to ignore the driver.

1. **Confirm both extensions are published for the new version.** `mssql` and `oracle_scanner` must both be in the community repository for it. If either is not, wait.
2. **Bump the driver.** The driver version encodes the DuckDB version (DuckDB 2.1.0 is `v2.20100.x`):

   ```sh
   go get github.com/duckdb/duckdb-go/v2@v2.20100.0
   go mod tidy
   ```

   Change nothing else: no other file names the DuckDB version.
3. **Regenerate the lock.** Install into an empty directory with the new DuckDB:

   ```sh
   go run ./internal/tools/extensions install "$(mktemp -d)"
   ```

   It fails, naming each installed file's SHA-256 beside the one the lock expects. Put the new hashes in `internal/engine/extensions.lock`, and the extension versions published for the new DuckDB. Run it again until it passes. Then run `make test` with an empty `.cache/extensions`: start-up compares the version each extension reports with the lock and names any that differ.
4. **Review the lock diff.** Every changed line should be one you expected: check the extension versions against the extensions' own release notes.
5. **Run the full suite**, including the type round trip, and then the hand-run dev-server suite. An extension upgrade can change type mapping without failing to load.
6. **Release as a minor version.**

## An extension republished under the same version

The community repository's URL carries no extension version, so a republish for the same DuckDB version replaces the file in place. It shows up as a failed hash check when the image is built (pull requests build the image, so the next one fails):

```
extension mssql: …/mssql.duckdb_extension has SHA-256 <found>, the lock expects <locked>
```

Nothing already released is affected: published images hold the old file, and their archives rebuild them.

The steps are the same as for a new DuckDB version, without the driver bump: regenerate the lock (step 3), review the diff (the version may or may not have changed; the hash has), run the full suite and the dev-server suite, and release as a minor version. Do not copy the new hash into the lock without the suite: a republished file is new code.

## Dependabot

`.github/dependabot.yml` watches the Go modules, the Dockerfile's two images (the Go toolchain image and the runtime base) and the workflow actions. It ignores the DuckDB driver and the modules that come with it. Merging one of its pull requests is followed by a patch release when the change should reach users.
