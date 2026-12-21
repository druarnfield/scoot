# Can `oracle_scanner` be compiled into scoot's binary?

Research for issue #183 (map #152), 21 December 2026. Nothing was built. Each claim is tagged:

- **[source]** read in code or data at a pinned version, cited by file or URL;
- **[tested]** a check I ran on this machine, with what it was;
- **[inference]** my reasoning from the above, not shown by any source or test.

Versions read: scoot `origin/main` at `3525cf3`; `duckdb-go/v2` v2.20001.0 and `duckdb-go-bindings` v0.20001.0 (module cache); DuckDB v2.0.1 at commit `8d78114e90a53823803660bf821f6073ac87da8c`; `oracle_scanner` 0.9.0 at commit `57de4095cca6840038bb89ca436f1aeba7b4a0df` of `krokozyab/quack-oracle`, the commit the community descriptor pins; `duckdb/extension-ci-tools` at `v2.0-cyanoptera`.

## Short answer

The ticket assumed `oracle_scanner` needs an Oracle client. **It does not.** It implements Oracle's network protocol itself in C++ and links only OpenSSL, statically. So the Oracle client question, and Oracle's licence, do not arise.

| | Answer | How well supported |
|---|---|---|
| **Linux amd64** | **(a) a single binary needing nothing else**, by the route DuckDB and the Go binding document | Every step is documented or read in source. No link was attempted. |
| **Windows amd64 (MinGW)** | **(a) in design, unproven in practice.** Nothing in the design needs a client or a DLL, but the extension's author stopped building for MinGW in August 2026 and nobody has compiled it with that toolchain since | The toolchain route exists in DuckDB's extension CI. Whether today's source compiles under MinGW GCC is unknown until tried. |
| (b) a client installed or shipped beside it | Not the case on either platform | Source, the author's own check script, and my inspection of the published file |
| (c) not workable | Not shown on either platform | |

Two things an owner should weigh before choosing it, both in section 6:

1. **The extension does not support Oracle native network encryption.** go-ora v3 at the pinned commit does. If the production 19c requires it, the extension cannot connect, compiled in or not. That is true of scoot today as well.
2. **Upkeep moves to scoot.** The extension is four months old, has one author, and is built against DuckDB's unstable internal C++ interface. Scoot would compile it, and OpenSSL, in its own release build on two platforms.

## 1. What `oracle_scanner` needs at run time

- **[source]** The community descriptor describes it as "Read and write Oracle Database with no Oracle client", and says "It speaks Oracle's own network protocol (TNS/TTC) in C++, so there is no Oracle Instant Client, OCI, ODPI-C, ODBC, JDBC, Python runtime or helper process" (`extensions/oracle_scanner/description.yml` in `duckdb/community-extensions`, <https://github.com/duckdb/community-extensions/blob/main/extensions/oracle_scanner/description.yml>).
- **[source]** Its only dependency outside DuckDB is OpenSSL: `vcpkg.json` lists `openssl` alone; `CMakeLists.txt` line 9 is `find_package(OpenSSL REQUIRED)` and lines 130 to 131 link `OpenSSL::SSL OpenSSL::Crypto duckdb_miniz`. The source list (lines 42 to 109) is the protocol itself: `tns_*.cpp`, `ttc_*.cpp`, `openssl_stream.cpp`, `auth_crypto.cpp`. OpenSSL is used for TLS and for the digests and ciphers of the password logon (`PROVENANCE.md`, table "What is reused").
- **[source]** `PROVENANCE.md`: "No Oracle client software is used or distributed." `scripts/check_no_oracle_client.sh` fails a build whose output names `libclntsh`, `libociei`, `libodbc` and the like, or imports an `OCI*` symbol.
- **[tested]** The file scoot loads today, found at `.cache/extensions/v2.0.1/linux_amd64/oracle_scanner.duckdb_extension` in another worktree on this machine, has SHA-256 `6317b0d4…2a8247`, the value in `internal/engine/extensions.lock`. `ldd` and `readelf -d` on it list `libdl`, `libpthread`, `libstdc++`, `libm`, `libgcc_s`, `libc` and the loader, and nothing else. `nm -D --undefined-only` shows no `SSL_`, `EVP_` or `OCI` symbol. So the published Linux build already carries OpenSSL inside it and needs no Oracle library.
- **[inference]** Oracle's Instant Client licence and the question of a static OCI library are therefore beside the point. I did not read Oracle's terms, because nothing of Oracle's would be linked or shipped. What would be shipped is the extension (Apache-2.0, with a `NOTICE` file) and OpenSSL (Apache-2.0), both of which need a line in scoot's attribution file.

## 2. Linking it into scoot

### What DuckDB 2 and the binding offer

- **[source]** DuckDB 2 has a public C entry point for exactly this: `duckdb_register_static_extension(describe)` "registers what it describes for every database opened afterwards", and "every statically linkable extension provides `duckdb_extension_<name>_describe`" (`duckdb_static_extension.h`, shipped in `go.duckdb.org/libduckdb/linux-amd64@v0.20001.0`).
- **[source]** An extension built with `build_static_extension` gets that describe function generated into its archive (`extension/extension_build_tools.cmake`, `duckdb_add_extension_describe` and `build_static_extension`, lines 461 to 526 at `8d78114`). `oracle_scanner` calls `build_static_extension` (`CMakeLists.txt` line 111), so its build produces `liboracle_scanner_extension.a` with `duckdb_extension_oracle_scanner_describe` and a C++ entry point. Its own `extension_config.cmake` already asks for the static link "for local development" (`duckdb_extension_statically_link(oracle_scanner)`, behind `ORACLE_SCANNER_STATIC_LINK`, default on), and its test programs link `duckdb_static` plus the extension archive (`CMakeLists.txt` lines 208 to 226). A static build is a path the author exercises.
- **[source]** Scoot's present build already works this way for the seven bundled extensions: the platform module links `-lduckdb_httplib -lduckdb_loadable_extensions -l…_extension … -lduckdb_static` (`prebuilt.go`), its `static_extension_loader.c` registers each describe function, and the binding calls `duckdb_register_static_extensions()` in `init` (`cgo.go` in the bindings).
- **[source]** The binding documents a caller-supplied static build: the tag `duckdb_use_static_lib` drops the prebuilt platform module (`prebuilt_linux_amd64.go` is `//go:build !duckdb_use_lib && !duckdb_use_static_lib && …`), the libraries come through `CGO_LDFLAGS`, and "your build must link" a loader defining `duckdb_register_static_extensions()`. The README gives the loader recipe ("Keep the describe functions for the archives you link") and the link lines for Linux and for Windows amd64, with `libduckdb_static.a` last (bindings `README.md`, "Alternative: Custom Static Libraries", lines 252 to 302). DuckDB's `scripts/generate_static_extension_loader.py` writes such a loader for any list of names.
- **[source]** The other tag, `duckdb_use_lib`, links a shared `libduckdb` that must sit beside the executable or on the library path (same README). That is not a single binary, so it is not the route.
- **[source]** A registered extension is loaded from the registry, not from a file: `ExtensionHelper::LoadExtension` looks the name up in the database's linked extensions and calls its entry point (`src/main/extension/extension_helper.cpp` lines 41 to 61). **[inference]** So no file is read, no `INSTALL` is run, and the signature check that ADR 0007 turns on does not apply, since there is no file to sign. Whether a registered extension is loaded when a database opens or on the first `LOAD oracle_scanner` I did not trace; scoot's `LOAD` by name would work either way.

### The build scoot would run

**[inference]**, assembled from the sources above; not run.

1. Check out `krokozyab/quack-oracle` at a pinned commit with its `duckdb` submodule at the commit of scoot's DuckDB (`8d78114` for v2.0.1), and build with CMake against a static OpenSSL (vcpkg, as the extension's CI does, or a distribution's `libssl.a` and `libcrypto.a`). DuckDB 2 requires C++17 for its own sources (`CMakeLists.txt` lines 60 to 74), so the extension's old C++11/17 clash, described in its `Makefile`, is not a concern at this version.
2. Take `liboracle_scanner_extension.a`, `libssl.a` and `libcrypto.a`. Take the DuckDB archives either from that same build, or from the prebuilt platform module already in the module cache.
3. Write a loader that registers the bundled describe functions plus `duckdb_extension_oracle_scanner_describe`.
4. `go build -tags=duckdb_use_static_lib` with `CGO_LDFLAGS` naming the loader, the extension archives, OpenSSL, and `libduckdb_static.a` last.

Two points are less sure than the rest:

- **Whose DuckDB archives.** Using the prebuilt archives and compiling only the extension keeps scoot on DuckDB's own release build and makes the extra build small (DuckDB has a `BUILD_EXTENSIONS_ONLY` option, `CMakeLists.txt` line 598). But the extension is C++ against DuckDB's internal interface, so its objects must agree with archives built by another compiler with other flags. The loadable extension already lives with that on Linux; a static link of the two has not been shown. Building DuckDB and the extension in one tree removes the doubt and costs a full DuckDB compile per platform, with scoot's DuckDB no longer the bytes DuckDB released. **[inference]**
- **Link order.** Go's linker does not group the libraries of different packages on Linux (`cmd/link/internal/ld/lib.go` uses `--start-group` only for two MinGW system libraries, line 2015), so the extension archive cannot simply be added from a cgo file of scoot's beside the default prebuilt build: it must come before `libduckdb_static.a`. `duckdb_use_static_lib` exists to put the whole order in the builder's hands. **[inference]**

### What it does to the engine pin

- **[source]** Today the coupling is checked twice at run time: DuckDB refuses a loadable extension built for another version, and scoot compares the installed file's hash with `extensions.lock`.
- **[source]** For a static extension DuckDB "records [the version it was built against] and reports it; it does not refuse a mismatch on it yet" (`duckdb_static_extension.h`, comment on `api_version`).
- **[inference]** So the exact match becomes a build-time fact scoot must keep itself: the DuckDB source the extension is compiled against must be the commit the linked archives were built from. The prebuilt module records that commit in `provenance.json` (`"source": "8d78114…"`), so a test can compare the two. `extensions.lock` would be replaced by a pinned extension commit and an OpenSSL version. "DuckDB is pinned by the driver line in `go.mod` and nowhere else" stops being true: the DuckDB source checkout is a second place, and `TestDuckDBIsPinnedOnlyByTheDriverLine` would need to become a test that the two agree.
- **[inference]** A DuckDB upgrade then needs an extension commit that compiles against the new DuckDB, where today it needs the community repository to have published a build. Both wait on the same author's port.

## 3. Windows

- **[source]** Scoot's Windows binary is a MinGW build: `PRAGMA platform` reports `windows_amd64_mingw` (issue #163's resolution), and the prebuilt archives are DuckDB's `duckdb-static-libs-windows-mingw.tar.gz`, built with Rtools42 (`.github/workflows/Windows.yml` lines 395 to 456 at `8d78114`).
- **[source]** The community repository serves no `oracle_scanner` for that platform: the descriptor's `excluded_platforms` includes `windows_amd64_mingw`. So on Windows the choice is compile it in, or not have it; there is nothing to install.
- **[source]** Why it is excluded. The author's commit `d5d2381` (21 August 2026), "Satisfy mingw's stricter GCC, then stop building for mingw", fixed the one error MinGW's GCC raised (an initializer-list construction of `std::optional`) and then dropped the target: "windows_amd64 — the MSVC build, the one a Windows user actually installs — passes, and mingw is a second toolchain whose only failures here have been its own strictness". `docs/RELEASING.md` lines 114 to 117 say the same. No protocol or socket reason is given.
- **[source]** The code has a Windows path throughout, keyed on `_WIN32`, which MinGW also defines: Winsock headers and `select()` in `src/openssl_stream.cpp` (lines 32 to 34, 332 onward), `InetPtonA` in `src/connect_descriptor.cpp`, `GetModuleFileNameA` and `GetComputerNameA` in `src/client_identity.cpp`. The MSVC build passes in the author's release matrix.
- **[source]** The toolchain route exists and is used by others: DuckDB's extension CI builds `windows_amd64_mingw` with Rtools42 and the vcpkg triplet `x64-mingw-static` (`config/distribution_matrix.json` and `_extension_distribution.yml` lines 631 to 637 at `v2.0-cyanoptera`). The `mssql` community extension, which also links OpenSSL through vcpkg, does not exclude that platform (its descriptor). So a static OpenSSL for MinGW is routine there. (This also corrects an inference in the earlier Windows research, that `mssql` might not exist for MinGW; I read the descriptor only and did not check that a file is served.)
- **[inference]** So nothing known stands in the way, and nothing shows it works. Four months and most of the extension's 339 commits have passed since a MinGW compiler last saw the source; the author's Windows checks since then are for MSVC. The likely failures are compile errors of the kind already met once, which scoot would have to patch or send upstream. Scoot's build would also be the only MinGW build of this extension anywhere, so a fault particular to it would be scoot's to find.
- **[inference]** A static OpenSSL adds imports of Windows system DLLs (such as `crypt32`, `advapi32`, `bcrypt`), which every Windows has, and no DLL to ship. Unconfirmed; `objdump -p` on the first build would show it. For TLS connections, which certificate store a statically linked OpenSSL consults on Windows is a separate question I did not look into; scoot's plain TCP connections do not use it.

## 4. What it retires and what it keeps

With `oracle_scanner` compiled in and `mssql` replaced by go-mssqldb:

| | Outcome | Basis |
|---|---|---|
| **ADR 0007, install at image build** | Gone in its present form. No `INSTALL`, no extension directory, no hash lock, no release archive, no community repository at build time, no `SCOOT_EXTENSION_DIR`. The items listed in the earlier research (`what-exists-only-for-the-extensions.md`, section 1) go as they would on the go-ora path. What replaces it is a source build of the extension in the release pipeline, which wants an ADR of its own | **[inference]** from section 2 |
| `doctor`'s `extension_loads` check, `extension_unavailable`, the `extensions` field of `--version` | Could stay with meaning: the compiled-in extension still has a name and a version to report. On the go-ora path they are removed, which is a breaking change to the JSON contract | **[inference]** |
| **ADR 0009, the preemption restart** | **Not needed for `oracle_scanner`.** The ADR's own measurement was 0 failures in 10 `oracle_query` reads under a signal every 50 ms, and the source retries: the wait loop in `src/openssl_stream.cpp` returns only `if (ready >= 0 \|\| errno != EINTR)` (line 356), with the comment "A signal that cuts the wait short is not a timeout: the wait resumes". It goes when `mssql` goes, as on the go-ora path. On Windows it is already left out | **[source]** ADR 0009; the extension source |
| **ADR 0003, the relabel of Oracle dates** | Stays as it is. The leap-day guard and hidden text column chosen for go-ora are not needed | **[source]** ADR 0003 |
| **ADR 0008, read expressions** | The Oracle ones stay as they are: `SYS_EXTRACT_UTC`, `XMLSERIALIZE`, `TO_CHAR` for `TIMESTAMP(7–9)`, and the unconstrained-number setting. One stream per extract stays | **[source]** ADR 0008 |
| **ADR 0012, the common source interface** | Unaffected. An Oracle source that fills the extract table through `oracle_query` fits it; no rows cross into Go | **[source]** ADR 0012 |
| The left-running statement machinery (`duck.Await`, `LeftRunning`) on the Oracle side | Stays, where go-ora would let it go | **[source]** earlier research, item 2.15 |
| **No `CLOB` on the code-page Oracle** | Stays unless upstream fixes it. Found by issue #162 on 0.9.0. The extension's `docs/CAPABILITIES.md` claims any database character set works and that "Character LOB content arrives as AL16UTF16 whatever the database character set" (line 426), which is at odds with what scoot measured. The extension's repository has no open issue, so it looks unreported, and I did not find it in the part of 0.9.1's notes I read. Whether 0.9.1 behaves the same was not tested | **[source]** issue #162; the extension's docs |
| Speed | Kept: the reads go-ora took 2.8 to 4.7 times as long over | **[source]** issue #161 |
| Test fixtures | The Oracle fixtures keep using `oracle_execute`; no go-ora dependency is added | **[inference]** |

## 5. Upkeep

- **[source]** One author. The repository was created on 21 August 2026; 339 commits, 334 of them by the maintainer; 15 stars, 4 forks, no open issues (GitHub API, 21 December 2026). Fifteen tagged releases in four months, the latest 0.9.1 on 19 December, described as "a correctness release: it fixes the findings of a full review of 0.9.0" with several wrong-result fixes on the write and catalog paths (I read the first half of its notes, not all of them). Commit messages carry an AI assistant's co-author trailer (for example `d5d2381`).
- **[source]** How it tracks DuckDB: built against DuckDB's internal C++ interface, which "is not guaranteed to be stable" (`docs/UPDATING.md`). Each release targets one DuckDB version; 0.4.0 was the last for 1.5.6 and everything since is 2.0 only (`docs/CAPABILITIES.md` lines 24 to 27). A weekly job compiles against DuckDB's main branch and counts the errors; before the 2.0 port that count was "52 distinct errors in 6 adapter files" (`.github/workflows/DuckDBNext.yml`).
- **[source]** How it is tested: against live 19c and 23ai databases the maintainer holds, "triggered by hand" with "credentials that exist nowhere but the maintainer's own environment" (`docs/RELEASING.md`); the community repository's own check only shows that the extension loads.
- **[inference]** What scoot takes on by building it from source:
  - a C++ build (CMake, a C++17 compiler, a DuckDB source checkout, a static OpenSSL) in the release pipeline for two platforms, and the build time or a cache for it;
  - OpenSSL as a dependency scoot ships, so its security fixes become scoot releases;
  - the only MinGW build of the extension, and any patches that needs;
  - keeping the extension commit, the DuckDB commit and the Go module in step by its own test.
- **[inference]** What scoot gains: a pin by commit that cannot be republished from under it, which ADR 0007 lists as a weakness of the community repository; and the freedom to carry a patch.
- **[inference]** What does not change: scoot depends on one person's four-month-old implementation of Oracle's protocol, as it does today. go-ora is also one maintainer's work, pinned at an unreleased commit, but it is older and more widely used.

## 6. What the owner should know before choosing

- **Native network encryption.** **[source]** The extension lists "Native Network Encryption (ANO)" under "Not supported", at 0.9.0 and at 0.9.1 (`docs/CAPABILITIES.md` line 181). **[source]** Issue #177 chose go-ora v3 at its pinned commit partly because it was the only build that connected under every encryption setting tried, and recorded that whether the production 19c uses native encryption is not known. **[inference]** If production requires it, the extension cannot connect and this path is closed, whatever the build. If production does not, the extension has the better field record on 19c: its author tests against a 19.3, where go-ora at the pin has not been run on any 19c. The probe that issue #177 left ready reports whether native encryption is on; running it would settle this for both paths.
- **Two builds would turn "documented" into "shown".** Neither was run, because this ticket's rules forbid building DuckDB or starting CI:
  1. *Linux.* In a container, build the extension at the pinned commit against DuckDB `8d78114` with a static OpenSSL; link scoot with `-tags=duckdb_use_static_lib`, once with the prebuilt DuckDB archives and once with the archives of the same build. It would prove: that it links each way; that `LOAD oracle_scanner` works with an empty extension directory; that `ldd` shows no new library; that an `oracle_query` read against the compose Oracle returns the same table at the same rate as the loaded extension; the binary's size and the build time.
  2. *Windows.* The same on a Windows runner with MinGW UCRT GCC and vcpkg's `x64-mingw-static` OpenSSL. It would prove: whether the source compiles under MinGW today and what patches it needs; that it links against the Rtools42 archives; what `objdump -p` imports; and, from a machine that can reach an Oracle, that it connects and reads.

## 7. Recommendation (mine)

The path is real, and better than the ticket feared: there is no Oracle client to install, ship or license. On Linux I expect it to work. On Windows I expect it to work after some compile fixes, with less confidence.

I would not choose it on this research alone. I would first learn whether the production 19c uses native network encryption, since a yes ends this path at no cost. If the answer is no and the speed is worth it, run the two builds as a prototype ticket, Windows first because it is the doubtful one. The go-ora tickets need not stop meanwhile, but work on them is at risk until the choice is made.

What the choice trades: the extension keeps today's speed, today's read rules and today's limits, and replaces "install an extension" with "compile one, and OpenSSL, on two platforms"; go-ora is slower, needs its guards, and leaves scoot with no C++ but DuckDB's own. The map's destination of "no extension" would become "no extension installed or downloaded".

## Sources

- scoot at `3525cf3`: `go.mod`, `Dockerfile`, `internal/engine/extensions.lock`, `docs/adr/0003`, `0007` (extensions), `0008`, `0009`, `0012`; issues #161, #162, #163, #177; `docs/research/native-windows-duckdb-build.md` and `docs/research/what-exists-only-for-the-extensions.md` on their research branches.
- `duckdb/community-extensions`, `main`: `extensions/oracle_scanner/description.yml`, `extensions/mssql/description.yml`.
- `krokozyab/quack-oracle` at `57de409` (v0.9.0): `CMakeLists.txt`, `vcpkg.json`, `extension_config.cmake`, `Makefile`, `PROVENANCE.md`, `docs/CAPABILITIES.md`, `docs/RELEASING.md`, `docs/UPDATING.md`, `scripts/check_no_oracle_client.sh`, `src/openssl_stream.cpp`, `src/client_identity.cpp`, `src/connect_descriptor.cpp`, `.github/workflows/MainDistributionPipeline.yml`, `.github/workflows/DuckDBNext.yml`; commit `d5d2381`; `docs/RELEASE_NOTES_0.9.1.md` and `docs/CAPABILITIES.md` at `b80913d` (v0.9.1).
- `duckdb/duckdb` at `8d78114` (v2.0.1): `CMakeLists.txt`, `extension/extension_build_tools.cmake`, `extension/extension_config.cmake`, `scripts/generate_static_extension_loader.py`, `src/main/extension/linked_extension_registry.cpp`, `src/main/extension/extension_helper.cpp`, `.github/workflows/Main.yml`, `.github/workflows/Windows.yml`.
- `duckdb/extension-ci-tools` at `v2.0-cyanoptera`: `.github/workflows/_extension_distribution.yml`, `config/distribution_matrix.json`.
- Module cache: `github.com/duckdb/duckdb-go-bindings@v0.20001.0` (`README.md`, `cgo.go`, `cgo_dynamic.go`, `prebuilt_*.go`, `duckdb-release.json`); `go.duckdb.org/libduckdb/linux-amd64@v0.20001.0` and `windows-amd64@v0.20001.0` (`prebuilt.go`, `provenance.json`, `static_extension_loader.c`, `duckdb_static_extension.h`).
- Go 1.27.5: `src/cmd/link/internal/ld/lib.go`.
