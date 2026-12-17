# Spike S4 (trimmed): a Go binary embedding DuckDB with `mssql` and `oracle_scanner` in one image

**Question.** Does a Go binary embedding the pinned DuckDB load `mssql` and
`oracle_scanner` from a local directory inside one Docker image, with no
network install at runtime?

Trimmed from README spike S4: no xmla fork, no two-connection check.

Run on 2026-12-17 on linux_amd64 (16 cores), against the dev SQL Server 2019
and the dev Oracle 26ai Free. The host was busy with other spikes throughout
(load average 12 to 19), so every timing here is pessimistic.

## Recipe

| Piece | Choice |
|---|---|
| DuckDB | v2.0.1 |
| Go driver | `github.com/duckdb/duckdb-go/v2` v2.20001.0 (cgo; links the static `libduckdb` it ships as `go.duckdb.org/libduckdb/linux-amd64` v0.20001.0, so there is no separate DuckDB download) |
| Go | 1.27.5, `CGO_ENABLED=1` |
| Build image | `golang:1.27.5-bookworm` |
| Runtime image | `gcr.io/distroless/cc-debian12:nonroot` |
| `mssql` | v0.3.0, community repository build for v2.0.1 / linux_amd64 |
| `oracle_scanner` | 0.9.0, community repository build for v2.0.1 / linux_amd64 |
| How extensions are fetched | At build time, by a small Go program (`installer/`) that embeds the same DuckDB and runs `INSTALL <name> FROM community` into an extension directory; the files are then checked against `extensions.sha256` and the directory is copied into the runtime image |
| How extensions are loaded | `SET extension_directory = '/opt/scoot/extensions'`, then `LOAD mssql` and `LOAD oracle_scanner` by name, with `autoinstall_known_extensions` and `autoload_known_extensions` off |

The driver's version number encodes the DuckDB version (v2.**20001**.0 is
DuckDB 2.0.1), so `go.mod` is what pins DuckDB. Three pins must move together:
`go.mod`, `DUCKDB_VERSION` in the `Dockerfile` (the extension directory path),
and `extensions.sha256`.

## What happened

### Loading with no network

`./run.sh load` runs the image with `--network none`:

```
duckdb v2.0.1 on linux_amd64, load mode "name" from /opt/scoot/extensions
  loaded mssql           v0.3.0   install_mode=REPOSITORY installed_from="community" path=/opt/scoot/extensions/v2.0.1/linux_amd64/mssql.duckdb_extension
  loaded oracle_scanner  0.9.0    install_mode=REPOSITORY installed_from="community" path=/opt/scoot/extensions/v2.0.1/linux_amd64/oracle_scanner.duckdb_extension
extensions loaded in 257ms
```

Loading both took between 160 and 570 ms across runs.

### Downloading the extension files is not enough

The first attempt fetched the two `.duckdb_extension.gz` files straight from
`community-extensions.duckdb.org` with a checksum and unpacked them into the
image. DuckDB refused both:

```
IO Error: Extension ".../mssql.duckdb_extension" could not be loaded because its
signature is either missing or invalid and unsigned extensions are disabled by
configuration (allow_unsigned_extensions)
```

The files were byte-identical to the ones `INSTALL mssql FROM community`
writes (same SHA-256). The difference is the `<name>.duckdb_extension.info`
file that `INSTALL` writes beside each one, recording the community
repository as the origin. What was tried, all with the network off:

| Attempt | Result |
|---|---|
| Bare file, `LOAD '/full/path/mssql.duckdb_extension'` | Refused (signature) |
| Bare file in an extension directory, `LOAD mssql` | Refused (signature) |
| Same, with `allow_extensions_metadata_mismatch = true` | Refused (signature) |
| `INSTALL '/full/path/mssql.duckdb_extension'` | Refused (signature) |
| `INSTALL mssql FROM '/dir'` (a local directory as repository) | Refused (signature) |
| File plus `.info` from a real install, `LOAD '/full/path/…'` | Refused (signature) |
| File plus `.info` from a real install, in an extension directory, `LOAD mssql` | **Loads** |

So in DuckDB v2.0.1 a community-signed extension loads only by name, from an
extension directory, where `INSTALL … FROM community` put it. This was found
by experiment; the DuckDB source was not read to confirm why. `allow_unsigned_extensions`
was not tried, because the point is to keep signature checking on.

Consequences:

- The image build needs network access to `community-extensions.duckdb.org`.
  The runtime does not.
- The install has to be done by a DuckDB of the exact pinned version. The
  spike uses a 40-line Go program built from the same `go.mod`, so it cannot
  drift from the runtime binary.
- A private mirror of the community repository cannot be used without turning
  signature checking off.

### Oracle to SQL Server from Go

`./run.sh transfer` creates a one-row table in the `scoot_spike` schema on
Oracle, creates a typed table (`int NOT NULL PRIMARY KEY`, `nvarchar(50)`,
`decimal(12,2)`, `datetime2(0)`) in the `scoot_spike` schema on SQL Server,
stages the Oracle row in DuckDB, inserts it into SQL Server, reads it back and
compares:

```
staged in duckdb (typeof):
  42 (int64) | hello from oracle ✓ (string) | 1234.56 (duckdb.Decimal) | 2026-12-17 10:11:12 +0000 UTC (time.Time) | BIGINT | VARCHAR | DECIMAL(12,2) | TIMESTAMP
read back from sql server:
  42 (int32) | hello from oracle ✓ (string) | 1234.56 (duckdb.Decimal) | 2026-12-17 10:11:12 +0000 UTC (time.Time)
OK: the row in SQL Server equals the row read from Oracle
```

The row was also checked in SQL Server with `sqlcmd`. Everything, fixtures
included, went through the two extensions from `database/sql`; the image holds
no other database client. It ran as the distroless non-root user.

Two things about `oracle_scanner` learned on the way:

- `oracle_execute` accepts only `INSERT`, `UPDATE`, `DELETE` and `MERGE`, and
  rejects a trailing `;`. DDL went through `oracle_plsql` with
  `EXECUTE IMMEDIATE`.
- `NUMBER(10)` arrived as `BIGINT`, `NUMBER(12,2)` as `DECIMAL(12,2)`, `DATE`
  as `TIMESTAMP`.

Statement timings for the one-row run were noisy: the stage-and-insert step
took 0.4 s, 0.6 s, 1.3 s and once 7.5 s. Not investigated; the host was loaded
and one row measures connection overhead, not throughput.

### Size and build time

| Measure | Value |
|---|---|
| Image, `distroless/cc-debian12:nonroot` base | **228 MB** |
| of which the two extensions (uncompressed) | 124 MB |
| of which the Go binary (stripped) | 80 MB |
| of which the base image | about 24 MB |
| Image, `debian:bookworm-slim` base | 279 MB |
| Build, cold (fresh builder, nothing cached, base images pulled) | **5 min 12 s** |
| Build, cached, after editing `main.go` | **32 s** (20 s compile and link, the rest exporting the image) |
| Build, cached, nothing changed | 8 s |

About half of the cold build is pulling and unpacking the 845 MB Go image.
Compiling against the static DuckDB library took 79 s cold. Editing the
program does not fetch the extensions again: that stage depends only on
`go.mod`, `installer/` and `extensions.sha256`.

### Base image

Both extensions and the Go binary link dynamically against glibc, `libstdc++`
and `libgcc_s` and nothing else (the extensions need glibc 2.25 or later).
`oracle_scanner` needs no Oracle client. `distroless/cc` has exactly those
libraries plus CA certificates, and no shell. The community repository
publishes no musl build of either extension for v2.0.1, so Alpine is out.

## Caveats

- **Extensions must be installed, not downloaded** (above). The build needs
  the community repository to be reachable.
- **The repository URL carries no extension version.** It serves whatever
  build is current for DuckDB v2.0.1. `extensions.sha256` turns a republished
  extension into a failed build rather than a silent change, but the old file
  can then no longer be fetched. Keeping released images (or a copy of the
  installed extension directory, `.info` files included) is the only way to
  rebuild an old version.
- **glibc and cgo only.** No static binary, no Alpine, no cross-compiling
  without a C toolchain.
- **linux_amd64 only was tested.** linux_arm64 builds of both extensions are
  published; not tried.
- **Not tested:** the xmla fork and unsigned loading, two connections to one
  instance, TLS certificate verification to SQL Server (the dev server has a
  self-signed certificate, so the run used `TrustServerCertificate=yes`), any
  Oracle older than 26ai, throughput.

## Files

- `main.go`: the spike binary (`load`, `transfer`, and `sql` for poking at a bare instance).
- `installer/main.go`: the build-time extension installer.
- `extensions.sha256`: SHA-256 of the two installed extension files.
- `Dockerfile`: the recipe.
- `run.sh`: runs the image; connection details come from the caller's environment.

## Running it

```sh
docker build -t scoot-spike-s4 .
./run.sh load

# a scoot_spike schema must exist on both servers
export ORA_DSN='<host>:<port>/<service>' ORA_USER='<user>' ORA_PASSWORD='<password>'
export MSSQL_CONN='Server=<host>,<port>;Database=<db>;User Id=<user>;Password=<password>;TrustServerCertificate=yes'
export SPIKE_NETWORKS='<docker networks that can reach both servers>'
./run.sh transfer        # SPIKE_TIMINGS=1 prints per-statement timings
```

## Verdict

**Works with caveats.** A Go binary embedding DuckDB v2.0.1 loads `mssql`
v0.3.0 and `oracle_scanner` 0.9.0 from a directory baked into a 228 MB image
with no network, and moves a row from Oracle to SQL Server. The caveat that
shapes the build: the extensions have to be put in the image by a build-time
`INSTALL … FROM community` run by the same DuckDB version, and loaded by name
from that extension directory. A plain download of the same files is refused.
