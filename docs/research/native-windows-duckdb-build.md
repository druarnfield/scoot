# What a native Windows build of the embedded DuckDB needs

Research for issue #157 (map #152). Nothing was built on Windows. Each claim is tagged:

- **[source]** read in code or data at a pinned version, cited by file;
- **[docs]** stated in documentation, an issue or a CI file, cited by URL or path;
- **[inference]** my own reasoning from the above, not shown by any source.

Versions: `github.com/duckdb/duckdb-go/v2` v2.20001.0 (DuckDB v2.0.1), `duckdb-go-bindings` v0.20001.0, `go.duckdb.org/libduckdb/windows-amd64` v0.20001.0, Go 1.27.5. Paths below starting `~/go/pkg/mod/` are in the module cache at those versions.

## Short answer

Scoot can link the prebuilt Windows DuckDB with `CGO_ENABLED=1` and a MinGW-w64 **UCRT** GCC. No DLL ships beside the binary: the default build is static. A Linux machine can cross-compile it only with the Debian 13 `g++-mingw-w64-ucrt64` toolchain; none is installed here, so no cross-compile was tried. The compiler version matters (GCC 16 is known to fail; DuckDB's CI uses GCC 15), and the `windows-2022` image's GCC 14.2 is neither tested nor known to fail. Scoot's own code does not compile for Windows today (one file) and has a restart on start-up that would misfire (one file); both go away if the extensions go. The Go table function is part of the driver's own tested surface on Windows.

## 1. C toolchain

- **[source]** The Windows library module links with `-lduckdb_static ... -lws2_32 -lwsock32 -lrstrtmgr -lstdc++ -lm --static` and so needs a GCC-style toolchain for `-lstdc++` and `--static` (`~/go/pkg/mod/go.duckdb.org/libduckdb/windows-amd64@v0.20001.0/prebuilt.go`). The archives are `.a` files, not `.lib`.
- **[source]** Its provenance says the archive is DuckDB's `duckdb-static-libs-windows-mingw.tar.gz` from release v2.0.1 (`provenance.json` in that module). `duckdb-release.json` in the bindings lists the static platform as `windows-mingw`.
- **[docs]** duckdb-go's README, "Installation > Windows > AMD64": install MSYS2, `pacman -S mingw-w64-ucrt-x86_64-gcc`, put `C:\msys64\ucrt64\bin` on `PATH` (`~/go/pkg/mod/github.com/duckdb/duckdb-go/v2@v2.20001.0/README.md`, lines 172-188).
- **[docs]** MSVC is not a supported route for amd64. The only MSVC mention is the Windows ARM64 static route, which still uses llvm-mingw as the compiler and takes MSVC and SDK libraries only for the CRT (bindings README, "Windows ARM64"). So "MinGW-w64 or MSVC" in the ticket resolves to MinGW-w64 only for windows-amd64. **[inference]** `cl.exe` cannot link the `.a` libraries, which are libstdc++ objects.
- **[docs]** The CRT must be UCRT: "the pre-built Windows AMD64 library requires UCRT. MSVCRT-based toolchains can fail with unresolved symbols such as `__stdio_common_vsnprintf_s`" (`docs/cross-compilation.md` in duckdb-go).
- **[docs]** The compiler version matters. duckdb-go-bindings issue #105 (https://github.com/duckdb/duckdb-go-bindings/issues/105, closed unresolved): with MSYS2 GCC 16.1.0 the link fails with `undefined reference to __emutls_v._ZSt15__once_callable`; a maintainer reproduced it with bindings v0.20000.0, said the archives are built upstream by DuckDB with Rtools42 for extension compatibility (https://github.com/duckdb/duckdb/pull/26123, whose summary reads "MinGW artifacts now use Rtools42"), and advised "a complete MSYS2 UCRT64 GCC 15 toolchain". The bindings' own CI ran on GCC 15 (the issue's comments).
- **[docs]** cgo itself: `CC` and `CXX` select the compilers; cgo is off by default when cross-compiling and `CGO_ENABLED=1` turns it on (https://pkg.go.dev/cmd/cgo). **[inference]** Because cgo forces an external link through GCC, the Go linker's output is produced by that same GCC; so the GCC version that matters is the one on the build machine.

## 2. Static or dynamic, and DLLs

- **[source]** Default is static. `cgo.go` in the bindings (`//go:build !duckdb_use_lib`) sets `-DDUCKDB_STATIC_BUILD`, and `prebuilt_windows_amd64.go` imports the library module. The library module holds `libduckdb_static.a` (123,538,650 bytes) and the extension archives; together about 170 MB on disk in the module cache.
- **[docs]** Dynamic is opt-in with `-tags duckdb_use_lib`, needing `duckdb.dll` and its import library, with `duckdb.dll` "beside the application executable or on `PATH`" (duckdb-go README "Linking a Dynamic Library"; bindings README).
- **[docs]** So the default build ships no DuckDB DLL. **[inference]** The binary still links dynamically to system DLLs (kernel32, ws2_32 and the UCRT, `api-ms-win-crt-*`, which Windows 10 and later include). `--static` in the link flags is what folds `libstdc++` and `libgcc` in. I did not inspect a linked Windows binary, so which DLLs it imports is unconfirmed; `objdump -p` on the first real build would show it.
- **[source]** The static build registers the bundled extensions (autocomplete, core_functions, icu, json, parquet, tpcds, tpch) through `duckdb_register_static_extensions` (`cgo.go`, `duckdb_static_extension.h`, `static_extension_loader.c` in the library module).

## 3. Cross-compiling from Linux

- **[docs]** Supported and documented: "Debian 13 amd64 -> windows/amd64: `sudo apt-get install g++-mingw-w64-ucrt64`; `CC=x86_64-w64-mingw32ucrt-gcc CXX=x86_64-w64-mingw32ucrt-g++ CGO_ENABLED=1 GOOS=windows GOARCH=amd64 go build -o app.exe .`", "last verified with bindings v0.20000.0 ... Debian 13 UCRT GCC 14", and the result queried under Wine 10 (`docs/cross-compilation.md`).
- **[docs]** Debian 12 bookworm does not fit: the doc says the UCRT package "requires Debian 13". Scoot's build image is `golang:1.27.5-bookworm` (Dockerfile line 14). **[inference]** A cross build means a Debian 13 builder, or a Windows runner.
- **[docs]** Zig as the C compiler "fails to link the prebuilts with undefined `std::__cxx11` symbols" (same file).
- **[verified here]** This machine has `/usr/bin/gcc` only: no `x86_64-w64-mingw32*` compiler and no zig. `GOOS=windows CGO_ENABLED=1 go vet ./...` stops at `runtime/cgo`: `gcc_libinit_windows.c: fatal error: windows.h: No such file or directory`. No cross build was possible, and none was faked.
- **[verified here]** `GOOS=windows CGO_ENABLED=0 go build ./...` fails with `build constraints exclude all Go files` in the windows-amd64 library module, as expected: the binding is cgo-only. Eleven packages that do not import DuckDB type-check for Windows with cgo off (`internal`, `definition`, `engine`, `numtext`, `plan`, `project`, `source`, `sqltext`, `tools/schemas`, `xmla`, `xmla/xmlatest`), which is why the `ssas.yml` job passes with `CGO_ENABLED=0`.

## 4. What a `windows-2022` job has and needs

From the runner-images repository, `main` branch (https://github.com/actions/runner-images, `images/windows/Windows2022-Readme.md`, `toolsets/toolset-2022.json`, `scripts/build/Install-Mingw64.ps1`), read on 2026-12-20. **[docs]**, and the image changes over time.

- Go 1.26.12 is the default; 1.27.5 is cached. `actions/setup-go` with `go-version-file: go.mod` (as `ssas.yml` does) supplies the right one.
- `gcc 14.2.0`, installed as the niXman MinGW-w64 build at `C:\mingw64`, `version: 14.*`, `runtime: ucrt` (toolset JSON and install script), with `C:\mingw64\bin` added to the machine `PATH`. So **it is already UCRT and already on PATH**; no install step is needed to get a compiler.
- MSYS2 is at `C:\msys64` but "not added to PATH". Visual Studio Enterprise 2022 17.14, LLVM 20.1.8, CMake 3.31.6, Git for Windows (bash) are present.
- `windows-2025` has `gcc 15.2.0` (toolset `15.*`, ucrt). duckdb-go and the bindings run their Windows tests on `windows-2025` with no compiler setup step (`.github/workflows/tests.yaml` and `run_tests.yml`, step "Test windows-amd64: `make test`", shell bash). **[source]** Those jobs run on non-PR events only.
- **[inference]** The tested pairing is therefore prebuilt Rtools42 archives plus GCC 15.2, and the GCC 16 failure shows the link is version sensitive. GCC 14.2 sits between a compiler known to work and one known to fail. **No source says it works or fails.** The first thing the build prototype (#163) should settle is whether `windows-2022`'s GCC 14.2 links, and the fallback is `windows-2025` (the SSAS job needs `windows-2022` for NTLM reasons, but a build job need not) or MSYS2's `mingw-w64-ucrt-x86_64-gcc` pinned to 15.
- Nothing else has to be installed: no CMake, no Visual Studio, no SDK. `pacman` or `choco` is only needed for a different GCC.

## 5. Binary size

- **[source]** Linux, from the earlier spike: Go binary stripped 80 MB, image 228 MB, of which the extensions are 124 MB (`origin/spike/go-duckdb-image:spikes/go-duckdb-image/README.md`, "Size and build time"). The Linux binary already embeds the static DuckDB.
- **[source]** The Windows static archives total about 170 MB on disk, against the Linux module's equivalent set (not measured here). **[inference]** The Windows binary will be in the same range as Linux, roughly 60 to 100 MB stripped, and a release asset can be zipped. This is a guess; the size is not stated by any source and should come from the first build. duckdb-go's README says only "Statically linking DuckDB increases your binary size".
- Dropping the two extensions removes the 124 MB from the Linux image; it does not change the binary.

## 6. Known Windows problems in the binding

Searched the issue trackers of duckdb-go, duckdb-go-bindings and the archived marcboeker/go-duckdb (`gh search issues`, queries "windows", "mingw", "file lock", "antivirus", "long path", "UCRT").

- **Toolchain.** #105 above (GCC 16). duckdb-go #33 (undefined references on Windows amd64, closed pointing at the MSYS2 UCRT instructions; https://github.com/duckdb/duckdb-go/issues/33). duckdb-go #74 (a built executable crashing at `sql.Open`; the reporter fixed it by building against an MSYS2 UCRT64 DuckDB package, not shown to be a binding defect; https://github.com/duckdb/duckdb-go/issues/74).
- **Hang.** duckdb-go #173, an indexing workload hanging only on Windows after a driver upgrade, was closed because the reporter used the archived module, with no reproducer. Unresolved, unreproduced; mentioned for completeness (https://github.com/duckdb/duckdb-go/issues/173).
- **Extension directory regression.** duckdb-go's own tests work around "a DuckDB v1.5.0 regression where the default extension directory is malformed on Windows (duckdb/duckdb#21260)" by always passing `extension_directory`, and use `os.MkdirTemp` because "Windows cleanup failures when DuckDB still holds extension file handles" (`duckdb_test.go` lines 28-41, **[source]**). Whether v2.0.1 still has it is not stated. Scoot sets `extension_directory` on every start today (`internal/duck/duck.go` line 85); **[inference]** keep setting it when the extensions go, or the default may be malformed.
- **File locking on the database file.** duckdb-go #185 (https://github.com/duckdb/duckdb-go/issues/185, closed) is a leak of the file lock when a prepared statement is not closed; the reporter's platform was macOS. **[source]** Scoot opens `sql.Open("duckdb", "")`, an in-memory database (`internal/duck/duck.go` line 121), and no `.duckdb` file is opened outside `_parity`. So a database-file lock does not arise in scoot. (Windows' mandatory locking would make a leaked lock matter more; **[inference]**, not needed here.)
- **Temp directory.** Scoot sets `temp_directory` (`duck.go` line 83) from `SCOOT_TEMP_DIR`, default `/tmp/scoot` (`internal/engine/doctor.go` line 90). I found no issue about DuckDB's spill directory on Windows. See section 8 for the default.
- **Antivirus and long paths.** No issue found in any of the three trackers or in `duckdb/duckdb` (searches "temp_directory windows", "windows long path MAX_PATH" returned nothing). Not found is not the same as fine. **[inference]** Real-time scanning of a spill directory is plausible on a managed Windows desktop and cannot be assessed without a test; a long-path limit would come from DuckDB's C++ file code, which I did not read. Go's own `os` package is not the one doing DuckDB's file I/O.

## 7. Does the Go table function (ADR 0010) work on Windows?

- **[source]** `table_udf.go`, `table_source.go` and their tests are in the portable part of duckdb-go: there is no `_windows.go` file and no `windows` build constraint anywhere in the module (grep of `*.go`). The callbacks use `cgo.Handle`, which is platform independent (bindings `arrow.go`, `handles.go`).
- **[source]** duckdb-go's CI matrix includes windows-amd64 for `make test` (the whole test package, including `table_udf_test.go`) and `make test.examples`, which runs `examples/table_udf/main.go` and `examples/table_udf_parallel/main.go` (`Makefile`, `.github/workflows/tests.yaml`). **[docs]** Those jobs are skipped on pull requests and run on main and release pushes.
- **[inference]** So a Go table function working on Windows is claimed by the driver's own CI, though not by anything I ran. Scoot's use is `CREATE TABLE ... AS SELECT ... FROM <go function>` with a callback on a DuckDB thread, which is the surface duckdb-go tests. The risk left is C-to-Go callbacks from threads DuckDB starts, which Go's runtime supports on Windows (**[inference]**; not verified in the runtime source). The prototype should run `internal/ssas` and `internal/engine/local` SSAS tests on Windows against the fake XMLA server (`xmlatest`), which need no live SSAS.

## 8. Linux-only code in scoot today

Each item is **[source]** unless marked.

**Does not compile on Windows**

1. `internal/engine/local/doctor.go` lines 220-225 use `syscall.Statfs_t` and `syscall.Statfs`. **[verified]** `GOOS=windows go doc syscall.Statfs` and `syscall.Statfs_t` both answer "no symbol". This is the one hard compile error found by reading and by `go doc`. It has no build-constraint split. Fix: free space through `golang.org/x/sys/windows.GetDiskFreeSpaceEx` behind a `_windows.go` file, or drop the "free" figure. I could not run a full Windows type-check (cgo packages cannot be checked here), so there may be others; I grepped the non-test sources for `syscall.`, `x/sys`, `Getuid`, `Chmod`, `Flock`, `Setpgid`, `exec.Command` and found no other use.

**Compiles, behaves wrongly**

2. `internal/duck/preempt.go` (ADR 0009). `syscall.Exec` exists on Windows but returns `EWINDOWS` (`$GOROOT/src/syscall/exec_windows.go` line 453). `self()` looks at `/proc/self/exe`, falls to `os.Executable`, and `init` then fails on every start of every process that links `internal/duck`, printing "scoot: could not restart with asynchronous preemption off (...); reads from SQL Server may fail at random" to stderr. **[inference]** The process carries on, so this is noise and a false warning, not a crash. Under a Windows build the restart cannot work at all, since Windows has no `execve`.
3. `internal/engine/doctor.go` line 90: `DefaultTempDir = "/tmp/scoot"`. On Windows that is a path rooted at the current drive (`\tmp\scoot`). **[inference]** It may be creatable or not depending on the account. A Windows default would be `os.TempDir()`-based.
4. `internal/engine/options.go` line 25: `DefaultExtensionDir = "/opt/scoot/extensions"`, and `internal/duck/duck.go` line 183 builds the extension file path from the platform string. Both go with the extensions.
5. `internal/cli/cli.go` lines 142-145 and `internal/cli/signal.go`: `signal.Notify(..., SIGINT, SIGTERM)`. **[docs]** On Windows "`os.Interrupt` is the only signal that can be used" (`$GOROOT/src/os/signal/doc.go`). `syscall.SIGINT` is `os.Interrupt`'s value on Windows (`syscall/types_windows.go`), so Ctrl+C and Ctrl+Break work and exit 130. SIGTERM is defined but never delivered, so a `taskkill` without `/f` or a console-close ends the process without the clean stop, and the 143 exit code cannot occur. **[inference]** On Windows the clean-stop contract is Ctrl+C only.
6. `internal/ssas/errors.go` uses `syscall.ECONNREFUSED` and `syscall.Errno`; both exist on Windows (`syscall/zerrors_windows.go` line 39), but **[inference]** the real Windows error for a refused connection is `WSAECONNREFUSED` (10061), which `errors.Is(err, syscall.ECONNREFUSED)` may not match; `syscall.Errno.Is` maps some Windows errors only. Needs a test on Windows; not verified.
7. `internal/project/validate.go` lines 284-290: query-file paths are checked with `filepath.FromSlash` and `strings.HasPrefix(written, "/")` before `filepath.IsLocal`. `filepath.IsLocal` is documented to reject `C:\x`, `NUL` and `\x` forms on Windows; the `/` prefix test is written for the portable YAML spelling. **[inference]** Looks right; a Windows run of `internal/project` tests would show.

**Tests and tooling that assume Linux**

8. Tests: `internal/engine/local/ssas_trace_test.go` reads `/proc/self/fd`; `crash_test.go` kills a child with `SIGKILL` and reads `WaitStatus.Signaled()`; `testdb_test.go` sends SIGTERM to a child; `doctor_test.go` uses `os.Chmod(secret, 0)`; `internal/xmla/keepalive_test.go` is `//go:build unix` (already guarded). The `TestImage*` tests in `cmd/scoot` drive Docker. `internal/pins_test.go` and `imports_test.go` read the Dockerfile.
9. `Makefile`: `shasum -a 256`, `curl`, `tar`, `sed`, `docker compose`, and golangci-lint hashes for linux and darwin only (no `windows_amd64`, which is a `.zip`). Every target is POSIX `sh`. Windows has Git for Windows bash and `make` (`mingw32-make` copied to `make.exe`, install script), so the Makefile runs under bash with these gaps: `shasum` is in Git's bash perl usually, unverified.
10. `scripts/*.sh` (`build-image.sh`, `release.sh`, `extension-archive.sh`, `ssas-vm.sh`, `bench-ssas-compare.sh`, `agents/*`) are bash and Docker or Linux specific. `scripts/ssas-runner/*.ps1` is Windows already.
11. `Dockerfile` line 16 refuses anything but linux/amd64. `release.yml`, `pull-request.yml` run on `ubuntu-24.04`. The only Windows job, `ssas.yml`, sets `CGO_ENABLED: "0"` and tests `./internal/xmla` only.
12. `_parity/` (separate module) loads the fork's extension and signals with SIGTERM; not shipped.

**Not Linux-only after all**: `filepath.Join` and `ToSlash` use in `internal/project/load.go` is portable; scoot has no file locking, no pidfile, no flock, no process groups, and opens no `.duckdb` file.

## 9. What follows for the other tickets

Each is **[inference]** from the above.

- **#168 (ADR 0009's restart).** On Windows the restart cannot work (`syscall.Exec` returns `EWINDOWS`) and does not need to: Go preempts on Windows by suspending the thread (`SuspendThread`, `$GOROOT/src/runtime/os_windows.go`), not by a signal, and the failure ADR 0009 describes was a signal interrupting `poll()` in the mssql extension. If the extensions go the whole restart goes. If the restart stays for Linux while an extension remains, split `preempt.go` with `//go:build !windows` and a Windows file that does nothing.
- **#163 (prototype).** Settle first: (a) does GCC 14.2 at `C:\mingw64` on `windows-2022` link the prebuilt Rtools42 archives, or is `windows-2025` or MSYS2 GCC 15 needed; (b) the `Statfs` compile error; (c) `go test` of `internal/duck`, `internal/ssas` and the local-engine SSAS tests with the fake XMLA server; (d) the real binary size and `objdump -p` imports; (e) the `PRAGMA platform` string, which tells whether community extensions could ever load: the community catalogue lists `oracle_scanner` as excluding `windows_amd64_mingw` (**[source]**, `extensions/oracle_scanner/description.yml` in `duckdb/community-extensions`), and the static Windows build is a MinGW build. So the Oracle extension is not available for this build whatever else is done, **[inference]** and the mssql extension is built for `windows_amd64` rather than the MinGW platform, so it may not load either.
- **#170 (release and test).** A Windows release job needs `windows-2022` or `windows-2025`, `actions/setup-go`, `CGO_ENABLED=1`, `-trimpath -ldflags "-s -w -X ..."` (all portable), and a zip. The Linux image tests (`TestImage*`) have no Windows counterpart; the Makefile's checks need a bash-based Windows target or a PowerShell script. Cross-building from Linux needs a Debian 13 builder with `g++-mingw-w64-ucrt64`; the existing bookworm base cannot.
