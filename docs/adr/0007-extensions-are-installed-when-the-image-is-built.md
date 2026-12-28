# Extensions are installed when the image is built

*Retired from the SQL Server target cutover, decided with the owner on 21 December 2026, with nothing in its place. Once Oracle is read through go-ora and SQL Server is read and written through go-mssqldb (ADRs 0014 and 0015), scoot loads no extension, so there is nothing to install. At the Oracle read cutover `oracle_scanner` leaves the lock and everything else below still holds for `mssql`. At the target cutover the installer, `extensions.lock`, the hash check, the release archive of the extension directory, the image's extension stages and `SCOOT_EXTENSION_DIR` are all deleted. They are not kept for later use: with no extension to exercise them they would stop working unnoticed.*

*Added 23 December 2026: two measurements still install an extension, at test time and on purpose. The Oracle read floor installs `oracle_scanner` and the SQL Server write floor `mssql`, each through `testdb.Yardstick` into a DuckDB of the test's own, as the yardstick a newer go-ora or go-mssqldb is measured against (`docs/maintainers/benchmarks.md`). They stay until an extension can no longer be installed for scoot's DuckDB. That is not the machinery above, which stays deleted: nothing is locked or checked by hash, and nothing in the product or the pull-request suite loads an extension.*

*One rule stays. The DuckDB scoot embeds never installs or loads an extension: auto-install and auto-load stay off, and a test holds them off. This stops a DuckDB function from fetching an extension at run time.*

*The text below is kept as the record of how DuckDB treats a community-signed extension. A later round that wants an extension, DuckDB's own or a community one, starts from this finding and decides afresh; file sources are the first that might. Archives attached to releases already published stay where they are. What becomes of the `extension_loads` check, the `extension_unavailable` error and the `extensions` field of `--version` is decided separately (#191).*

*Added 27 December 2026: file sources want no extension. Go fetches a remote data file and DuckDB's built-in readers read the copy (ADR 0020), so the rule above stands. Since 28 December 2026 that is the Parquet reader alone: scoot reads a CSV file itself (ADR 0025 as amended).*

The image build runs a small program embedding the same DuckDB as the engine, which runs `INSTALL … FROM community` for each extension into a directory. Every installed file is then checked against a SHA-256 committed in `extensions.lock`, and the directory is copied into the image. At run time the engine loads extensions by name from that directory with auto-install and auto-load off, so it never fetches anything. After each release the installed directory is kept as an archive attached to the release, and a rebuild of that version restores from it, still checking the hashes.

It is done this way because DuckDB accepts a community-signed extension only when it is loaded by name from a directory that `INSTALL` itself wrote. Files downloaded directly, although byte-identical, are refused with a signature error, as are loading by path and installing from a local copy of the repository. The alternatives were to turn signature checking off, which would allow a private mirror and a plain download, or to install at start-up, which would make every run depend on the community repository being reachable and on what it serves that day. Signature checking stays on.

## Consequences

- The image build needs the community repository reachable. The running image does not.
- The repository serves one build of an extension per DuckDB version, with no extension version in the URL. A republished extension fails the hash check, which makes the change deliberate, but the old file is then gone; the release archive is the only way to rebuild an old version.
- The install must be done by exactly the DuckDB version the engine embeds, so the DuckDB version and the extension lock always change together.
- A private mirror of the extensions is not possible without turning signature checking off.
