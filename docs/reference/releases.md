# A release: the image and the binaries

For the operator: what a release of scoot is published as, what each form needs of its machine, what an archive holds, and how the image and the binary are called.

| Form | Where | For |
|---|---|---|
| The image | `ghcr.io/druarnfield/scoot:<version>` | Docker on `linux/amd64` |
| `scoot-<version>-linux-amd64.tar.gz` | The [GitHub release](https://github.com/druarnfield/scoot/releases) | Linux on x86-64 |
| `scoot-<version>-windows-amd64.zip` | The GitHub release | Windows on x86-64 |
| `SHA256SUMS` | The GitHub release | The SHA-256 of each archive |

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

A **release** is one engine version, published as an image and two binaries from one commit. [Install scoot](../how-to/install-scoot.md) has the steps for each.

- The project's `engine` key must equal the engine's version exactly, patch included, for the image and for a binary.
- Scoot refuses a project written for another version, and nothing updates scoot but you.

## The image

- The **image** is a release as a container image, at `ghcr.io/druarnfield/scoot`.
- Its tag is exactly the engine version: there is no `latest`, and a tag is never pushed twice.
- The image is `linux/amd64`, has no shell, and holds no project and no private CA.
- The image's entrypoint is `scoot`, so the command line starts at the subcommand.
- The project arrives as a bind mount at `/project`, the image's working directory.
- Scoot loads no DuckDB extension and never downloads anything at run time, so the server needs no access beyond its databases.

## What the binary needs

A **binary** is a release as one program file. There is no installer.

- **Linux needs glibc 2.34 or newer and the `libstdc++` of GCC 11 or newer.** Every release is started on CentOS Stream 9 and Ubuntu 22.04 before it is published. Enterprise Linux 8 is below the floor and cannot run it: use the image there.
- The program loads `libstdc++` and `libgcc_s` from the machine; a server installed without them needs the package (`libstdc++` on Enterprise Linux, `libstdc++6` on Ubuntu).
- The binary inside the image is this same file.
- **Windows needs nothing beside the program**: it loads system DLLs only.
- **Neither binary is signed.** Windows SmartScreen may warn about a `scoot.exe` that was downloaded, and antivirus software may flag or hold it. Check the archive against `SHA256SUMS`, then allow the file in the way your site does.
- Tested in part: [what is tested](../reference/what-is-tested.md#the-windows-binary).

## What an archive holds

- The program, `scoot` or `scoot.exe`.
- `LICENSE` and `NOTICE`: scoot's own licence, the Apache License 2.0, and its notice.
- `internal/xmla/LICENSE` and `internal/xmla/ATTRIBUTION.md`: those of the SSAS client scoot carries, a derivative of the xmla extension.
- `THIRD_PARTY_LICENCES.txt`: the licence texts of every module linked in.

The image carries `LICENSE`, `NOTICE` and `THIRD_PARTY_LICENCES.txt` in `/opt/scoot/`.

## Calling the image and the binary

The commands of the binary are the image's: `scoot run` where the image takes `run`.

```sh
docker run --rm --env-file dev.env -v "$PWD":/project:ro ghcr.io/druarnfield/scoot:<version> plan
docker run --rm --env-file dev.env -v "$PWD":/project:ro ghcr.io/druarnfield/scoot:<version> run --select tag:nightly
```

The same two with the binary, from the project's directory. It takes the same env file, which gives it the variables the shell has not set ([The env file](variables.md#the-env-file)):

```sh
scoot plan --env-file dev.env
scoot run --env-file dev.env --select tag:nightly
```

Or set the variables in the shell:

```sh
export SCOOT_DEV_HOST=sql01   # and every other variable the project refers to
scoot plan
scoot run --select tag:nightly
```

In PowerShell on Windows:

```powershell
$env:SCOOT_DEV_HOST = "sql01"   # and every other variable the project refers to
.\scoot.exe plan
.\scoot.exe run --select tag:nightly
```

## The version and the help

`scoot --version` prints two lines, the engine's version and the version of the DuckDB it carries, and exits 0:

```text
scoot <version>
duckdb v<DuckDB's version>
```

- It takes no argument: anything after it is a usage error, with one `ERROR` line on stderr and exit 2.
- `scoot --help`, or `-h`, prints the usage of every command with its flags, and exits 0.
- A command takes neither: `scoot run --help` is a usage error, and exits 2.
