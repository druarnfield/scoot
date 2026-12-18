# Extensions are installed when the image is built

The image build runs a small program embedding the same DuckDB as the engine, which runs `INSTALL … FROM community` for each extension into a directory. Every installed file is then checked against a SHA-256 committed in `extensions.lock`, and the directory is copied into the image. At run time the engine loads extensions by name from that directory with auto-install and auto-load off, so it never fetches anything. After each release the installed directory is kept as an archive attached to the release, and a rebuild of that version restores from it, still checking the hashes.

It is done this way because DuckDB accepts a community-signed extension only when it is loaded by name from a directory that `INSTALL` itself wrote. Files downloaded directly, although byte-identical, are refused with a signature error, as are loading by path and installing from a local copy of the repository. The alternatives were to turn signature checking off, which would allow a private mirror and a plain download, or to install at start-up, which would make every run depend on the community repository being reachable and on what it serves that day. Signature checking stays on.

## Consequences

- The image build needs the community repository reachable. The running image does not.
- The repository serves one build of an extension per DuckDB version, with no extension version in the URL. A republished extension fails the hash check, which makes the change deliberate, but the old file is then gone; the release archive is the only way to rebuild an old version.
- The install must be done by exactly the DuckDB version the engine embeds, so the DuckDB version and the extension lock always change together.
- A private mirror of the extensions is not possible without turning signature checking off.
