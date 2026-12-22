# The Linux binary is built on Enterprise Linux 9

A release is one image and two binaries, linux-amd64 and windows-amd64. The Linux binary is built once, in an Enterprise Linux 9 container pinned by digest, and that one file is both published and copied into the image. It is not built in the official `golang` image, as the image's binary was before.

It is done this way because a scoot binary is not self-contained. DuckDB is linked in, but the binary still loads glibc, `libstdc++` and `libgcc_s` from the machine it runs on, and it asks for the versions of the machine it was built on. The servers it must run on include CentOS Stream 9 and Ubuntu 22.04.

What was measured, on throwaway builds of `main` at `5f509fc` with Go 1.27.5, each started in a container of the release named. Started means the binary loaded and reached scoot's own `extension_unavailable` error, which is as far as any command gets with no extension directory. No pipeline was run.

| Built in | Needs | Ubuntu 22.04 | CentOS Stream 9 | The image's runtime base |
|---|---|---|---|---|
| `golang:1.27.5-bookworm` (GCC 12) | glibc 2.34, `GLIBCXX_3.4.30` | starts | fails: `GLIBCXX_3.4.30 not found` | starts |
| `almalinux:9` (GCC 11.5) | glibc 2.34, `GLIBCXX_3.4.29` | starts | starts | starts |

So the floor of the Linux binary is glibc 2.34 and the `libstdc++` of GCC 11. Enterprise Linux 8 (glibc 2.28) is below it whichever way the binary is built.

Alternatives turned down: building in the `golang` image and naming a higher floor leaves out Enterprise Linux 9. Linking the C++ runtime into the binary would lift the `libstdc++` requirement, but one try with `-static-libstdc++ -static-libgcc` still left `libstdc++.so.6` required, since the DuckDB binding names the library itself; it was not taken further. A separate build for the image would mean the image tests no longer cover the file that is published.

The Windows binary is built on a GitHub `windows-2025` runner with the MinGW-w64 GCC already on it (15.2 when this was written), which is the compiler the DuckDB binding's own CI uses. It needs only system DLLs. A cross-compile in a pinned Debian 13 container also links, and was turned down so that the Windows tests run on the toolchain that builds the published file.

## Consequences

- The Go toolchain is no longer pinned by the digest of a `golang` image. The builder's digest pins the C libraries, and the Go download is pinned by its version and hash. *(Corrected when it was built, #230: the AlmaLinux image has no compiler, so GCC is installed from the distribution's repositories, which move. The build fails unless it is GCC 11, the version Enterprise Linux 9 keeps to.)*
- The image's binary is compiled by GCC 11 from the first release built this way, not GCC 12.
- The floor is a promise the release must test: the published binary is started in a CentOS Stream 9 and an Ubuntu 22.04 container before anything is published.
- The Windows compiler is not pinned. The runner image can move it, and GCC 16 is known not to link the binding's prebuilt DuckDB. A move shows as a failed build on a pull request, not as a changed binary. The release records the GCC version it was built with.
- AlmaLinux 9 is the base that was tested. Another Enterprise Linux 9 base (Red Hat's UBI 9) should give the same floor and was not tried.
