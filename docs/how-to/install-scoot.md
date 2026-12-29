# Install scoot

For the operator who puts scoot on a server: the image, the binary, and a server that cannot reach the registry. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## The image

A **release** is one engine version with the DuckDB version it was built with, published as an image and two binaries from one commit. The **image** is a release as a container image. It is `linux/amd64`, has no shell, holds no project and no private CA, and its entrypoint is `scoot` with working directory `/project`. The tag is exactly the engine version; there is no `latest`, and a tag is never pushed twice. `scoot --version` (and the image's labels) give the engine version and the DuckDB version.

The project arrives as a bind mount at `/project`, or is baked into a derived image:

```sh
docker run --rm --env-file prod.env -v /srv/finance_dw:/project:ro ghcr.io/<owner>/scoot:0.3.0 run
```

The project's `engine` key must equal the engine's version exactly, patch included, for the image and for a binary. An engine of another version refuses the project, and the refusal says where that version's release is. Scoot does not fetch it, and nothing updates scoot but you.

### Loading the image without GHCR

A server that cannot reach GHCR takes the image as a file. On a machine that can:

```sh
docker pull ghcr.io/<owner>/scoot:0.3.0
docker save ghcr.io/<owner>/scoot:0.3.0 -o scoot-0.3.0.tar
```

Copy the file across, then on the server:

```sh
docker load -i scoot-0.3.0.tar
```

Scoot loads no DuckDB extension and never downloads anything at run time, so the server needs no access beyond its databases.

## The binary

A **binary** is a release as one program file. Each [GitHub release](https://github.com/druarnfield/scoot/releases) holds two, and the sums of both:

| File | For |
|---|---|
| `scoot-<version>-linux-amd64.tar.gz` | Linux on x86-64 |
| `scoot-<version>-windows-amd64.zip` | Windows on x86-64 |
| `SHA256SUMS` | The SHA-256 of each archive |

An archive holds the program (`scoot` or `scoot.exe`); `LICENSE` and `NOTICE`, scoot's own licence, the Apache License 2.0, and its notice; `internal/xmla/LICENSE` and `internal/xmla/ATTRIBUTION.md`, those of the SSAS client scoot carries, a derivative of the xmla extension; and `THIRD_PARTY_LICENCES.txt`, the licence texts of every module linked in. The image carries `LICENSE`, `NOTICE` and `THIRD_PARTY_LICENCES.txt` in `/opt/scoot/`. There is no installer: check the archive, unpack it and put the program where you want it.

On Linux:

```sh
sha256sum --check --ignore-missing SHA256SUMS
tar -xzf scoot-0.3.0-linux-amd64.tar.gz
./scoot-0.3.0-linux-amd64/scoot --version
```

In PowerShell on Windows, compare the hash with the archive's line in `SHA256SUMS` by eye:

```powershell
Get-FileHash scoot-0.3.0-windows-amd64.zip
Expand-Archive scoot-0.3.0-windows-amd64.zip -DestinationPath .
.\scoot-0.3.0-windows-amd64\scoot.exe --version
```

The commands are the image's. Run them in the project's directory or name it with `--project-dir`, with the project's variables set in the shell or by whatever starts scoot.

- **Linux needs glibc 2.34 or newer and the `libstdc++` of GCC 11 or newer.** Every release is started on CentOS Stream 9 and Ubuntu 22.04 before it is published. Enterprise Linux 8 is below the floor and cannot run it: use the image there.
- The program loads `libstdc++` and `libgcc_s` from the machine; a server installed without them needs the package (`libstdc++` on Enterprise Linux, `libstdc++6` on Ubuntu).
- The binary inside the image is this same file.
- **Windows needs nothing beside the program**: it loads system DLLs only.
- **Neither binary is signed.** Windows SmartScreen may warn about a `scoot.exe` that was downloaded, and antivirus software may flag or hold it. Check the archive against `SHA256SUMS`, then allow the file in the way your site does.
- Tested in part: [what is tested](../reference/what-is-tested.md#the-windows-binary).
