# Operating scoot

For the person who runs scoot on a server. Words in **bold** are defined in the [glossary](../GLOSSARY.md).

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

- **Linux needs glibc 2.34 or newer and the `libstdc++` of GCC 11 or newer.** Every release is started on CentOS Stream 9 and Ubuntu 22.04 before it is published. Enterprise Linux 8 is below the floor and cannot run it: use the image there. The program loads `libstdc++` and `libgcc_s` from the machine; a server installed without them needs the package (`libstdc++` on Enterprise Linux, `libstdc++6` on Ubuntu). The binary inside the image is this same file.
- **Windows needs nothing beside the program**: it loads system DLLs only.
- **Neither binary is signed.** Windows SmartScreen may warn about a `scoot.exe` that was downloaded, and antivirus software may flag or hold it. Check the archive against `SHA256SUMS`, then allow the file in the way your site does.
- **What is tested on Windows.** Windows is proven by one pipeline from SQL Server and a few over data files: every release's `scoot.exe` runs them against SQL Server 2022 before it is published. The Windows binary's Oracle read is untested on Windows, and no SSAS pipeline has been run through it. Oracle, SQL Server 2019 and 2017 and the crash-safety tests run on Linux only. Of the pipelines that read data files, those over CSV files and a workbook on the machine's own disk are run through it for every change: [What is tested of file sources](#what-is-tested-of-file-sources).

## Connecting with TLS

This is about SQL Server; for Oracle see [below](#connecting-to-oracle-with-tls). SQL Server connections are encrypted by default; the keys that change it are in [Encrypting a SQL Server connection](reference/sqlserver-encryption.md), the same on the environment and on a SQL Server source. `scoot doctor` tests every connection without a run. `environment_connects` and `source_connects` say which setting is in force when a session is not fully encrypted (`encrypt: disable` or `optional`); that is information, and the check passes.

A certificate that is refused fails the connection with Go's reason, starting `x509:`, and advice that names only what can help under the settings in force:

- `certificate signed by unknown authority`: supply the CA in the file `SSL_CERT_FILE` names or in `certificate`, or trust the certificate. With `certificate` set, check that the file holds the CA: one that holds no certificate is not an error of its own, and refuses every server this way.
- `certificate is valid for <names>, not <host>`: set `host_name_in_certificate`, or trust the certificate.
- `doesn't contain any IP SANs`: the server was reached by an address and the certificate names none. If it names a host, set `host_name_in_certificate` to that name; if it names none, it is the next case.
- `not valid for any names` or `relies on legacy Common Name field`: the certificate has no subject alternative name. `host_name_in_certificate` cannot help, because Go checks a name against the alternative names only and never against the common name. Set `server_certificate` to a file that holds that certificate, have it reissued with an alternative name, or set `trust_server_certificate: true`.

Four refusals have no `x509:` reason, and scoot words them by the setting in force:

- **The certificate is not the one `server_certificate` names.** If the server's certificate was replaced, put the new one in the file. SQL Server's self-signed fallback certificate is made afresh each time the server starts, so do not pin that one.
- **`encrypt: disable`** to a server that forces encryption: leave `encrypt` out.
- **`tls_min`** above what the server offers: set a lower one or leave it out.
- **`encrypt: strict`** to a server that has no TDS 8, or no certificate set up for it: leave `encrypt` out.

`environment_connects`, and every command that connects, fails with that reason after `could not connect to the SQL Server at`, or says that the server refused the login.

**`encrypt: strict`** to SQL Server 2022 as first released, build 16.0.1000.6, is not refused when connecting, and scoot does not word it: the connection is made and the run then fails with `state_unwritable` and SQL Server error 8005, "The incoming tabular data stream (TDS) remote procedure call (RPC) protocol stream is incorrect". That build refuses every procedure call under TDS 8, and a run starts with one. It is Microsoft's known issue "RPC calls fail with `Encrypt=Strict`", fixed from build 16.0.1050.5 (KB5021522) and in every cumulative update: update the server, or leave `encrypt` out until it is.

### Supplying a CA bundle

The image ships only public CAs. For a server whose certificate a private CA signed, mount the CA bundle, **readable by user 65532**, and set `SSL_CERT_FILE`:

```sh
docker run --rm --env-file prod.env \
  -v /etc/pki/corp-ca.pem:/certs/ca.pem:ro -e SSL_CERT_FILE=/certs/ca.pem \
  -v /srv/finance_dw:/project:ro scoot:0.3.0 doctor
```

`SSL_CERT_FILE` names the CA file scoot reads in place of the system's bundle file. Scoot also reads the system's certificate directories, so in the image the public CAs stay trusted beside the CAs in your file. `SSL_CERT_DIR` names directories to read in place of the system's. Alternatively, build a derived image that carries the bundle, or name the CA file in one connection's `certificate`: mount it readable by user 65532, too. It is then the only CA file that connection is checked against. The `ca_bundle` check in `doctor` fails when the path does not exist, is unreadable by the user scoot runs as, or the file holds no certificate.

With the Linux binary the same two variables work, the file needs to be readable only by the user who runs scoot, and a CA already in the system's trust store needs no variable.

On Windows a private CA goes in the Windows certificate store, among the trusted root certificates, and scoot then needs no variable. `SSL_CERT_FILE` and `SSL_CERT_DIR` work there too, and are read in place of the store: with either one set, a CA that only the store holds is not trusted.

### Names, pinned certificates and trust

- A server reached by an alias or an address, whose certificate names it otherwise, needs `host_name_in_certificate: <the name on the certificate>` in the environment (or SQL Server source).
- A server presenting SQL Server's self-signed fallback certificate is reached with `trust_server_certificate: true`, which accepts any certificate, or, until the server next starts, with `server_certificate`.
- A server with a lasting certificate that has no names is reached with `server_certificate`, which still proves it is that server.

The lowest TLS version is Go's default, 1.2, unless `tls_min` says otherwise; an old instance that cannot speak it needs `tls_min: 1.0` or `1.1`. To the environment and to a SQL Server source scoot always gives the driver `encrypt` and `trustservercertificate` written out, as your settings or scoot's defaults (`mandatory`, `false`) have them, since the driver's own defaults encrypt only the login and check no certificate. It never sets the driver's `connection timeout`.

Tested in CI on SQL Server 2019: a load under `encrypt: disable`, `encrypt: optional`, `tls_min` and `server_certificate`; on SQL Server 2017, as a source: `certificate`; on SQL Server 2022 on Windows with a security update (KB5136059), as the environment and a source: a load under `encrypt: strict` with `certificate`. `encrypt: strict` is not tested on Linux, where SQL Server 2017, 2019 and 2022 refuse it. Not tested: `tls_min` against a server that offers TLS 1.3 or that agrees a version below 1.2. `tls_min` above the server's is tested against a stand-in, since a real SQL Server 2019 on Linux may end other sessions after it.

SQL Server 2017 is tested as a source, in CI. A SQL Server 2017 can make itself a certificate with a negative serial number, which Go refuses by default; scoot is built to accept one, so such a server is reached as before, with `trust_server_certificate: true`. A chain with an intermediate CA, an expired or wildcard certificate and SQL Server 2016 as the server have not been tested.

### Connecting to Oracle with TLS

An Oracle connection is as the server and the author's settings make it. With no encryption key on the source it is plain TCP, and native network encryption and data integrity are on only if the server asks for them. The keys are in [Encrypting an Oracle connection](reference/oracle-source.md#encrypting-an-oracle-connection). `doctor`'s `source_connects` says which setting is in force when a connection is not sure to be encrypted; that is information, and the check passes.

With `tcps: true` the server's certificate is checked against the CAs scoot trusts and against the source's `host`:

- **A private CA** goes in the file `SSL_CERT_FILE` names, as above, or in a wallet: mount a directory that holds an auto-login `cwallet.sso`, **readable by user 65532**, and name it in `wallet`. The wallet's certificates replace the system's CAs and `SSL_CERT_FILE` for that source. A wallet that holds no certificate changes nothing: the system's CAs are used.
- **The name must match.** The certificate needs an alternative name equal to `host`, with a wallet too. Oracle has no `host_name_in_certificate`: write `host` as the certificate names it.
- **A certificate with only a common name** and no alternative names is refused. Only `trust_server_certificate: true` reaches that server.
- **"The server closed the connection during the handshake"** with `tcps: true` most often means that `port` is the listener's TCP port.

`ORA-12660` is the server refusing the level `native_encryption` or `data_integrity` asked for. Scoot reports it as could not connect and names both keys' values.

## Working data

DuckDB runs in memory with no database file; it spills to disk under pressure. What it spills is the rows of the pipeline being run, unencrypted, so `SCOOT_TEMP_DIR` wants the care the data does. The one exception is a pipeline that declares [`excel.password`](reference/workbooks.md#an-encrypted-workbook): it runs on a DuckDB of its own that spills nothing, says so in an INFO line, and fails for want of memory where another pipeline would have spilled. A copy of its workbook fetched from a remote source is still put there, encrypted as the source has it.

| Variable | Default | Sets |
|---|---|---|
| `SCOOT_TEMP_DIR` | `/tmp/scoot`; on Windows `scoot` under the user's temp directory | Where DuckDB spills, and where the fetched copies of the data files of an `sftp`, `ftp` or `s3` source go. Give a large, writable mount for large extracts. `doctor`'s `temp_dir` check reports its free space |
| `SCOOT_MEMORY_LIMIT` | 80% of the machine's memory, or of the memory limit of the container or cgroup scoot runs in; on Windows about 78% | DuckDB's memory limit, written as DuckDB writes one (for example `8GB`). `doctor`'s `memory_limit` check reports the one in effect |

So a binary on a shared server takes up to 80% of the whole machine's memory before it spills, whatever else runs there: set `SCOOT_MEMORY_LIMIT` on such a server. On Linux a hard limit on scoot's own cgroup counts (`docker run --memory`, or `MemoryMax=` on the systemd service that runs it); a limit set only on a parent, such as a slice, does not, and neither does `MemoryHigh=`. On Windows it comes to about 78% of the installed memory (12.5 GiB of 16), and whether a job object's limit counts was not tested.

## Verifying TCP Keep Alive

A run holds one connection (its run lock) for its whole length, and each pipeline run holds another while it waits. Both hold an application lock in an open transaction and are otherwise idle. Two things keep firewall and NAT state alive on them: TCP Keep Alive, which scoot turns on at its own end at 30 seconds and SQL Server has on at its default of 30 seconds, and a trivial statement scoot sends on each about once a minute. The statement stays until a lock held for an hour against a server on another machine has been seen to survive without it; that hold has passed over loopback only. To verify the keep-alive, capture traffic on the scoot host while a run waits (for example `tcpdump -n port 1433` filtered to the server; on Windows, `pktmon` or Wireshark) and confirm a small packet crosses about every 30 seconds on an otherwise idle connection; check too that no firewall on the path has an idle timeout shorter than that. A run that holds its lock for hours, over a real network, has not been tested. A dropped connection already stops the run cleanly at its next pipeline, and a run-key retry redoes what is left.

## Recovery is "run it again"

Scoot retries nothing itself, apart from an SSAS source's chunks (see [SSAS sources](#ssas-sources)). After a failed or interrupted run, find out what happened and run it again.

- **`scoot status`** shows each pipeline's last outcome and, for a failed or interrupted one, its error. Beside the four outcomes a run records (`succeeded`, `failed`, `skipped`, `interrupted`) it shows `running` for a run, or a pipeline run, that has started and not finished while its process is still alive; only `status` shows it. It needs the environment's variables, and neither a source's variables nor a connection to one. `--run <id>` shows one run instead (see [What one run recorded](#what-one-run-recorded)). It takes `--select` and `--exclude` to filter, never writes, and shows a run whose process died as interrupted. It exits 0 whatever outcomes it shows, and 2 (with nothing on stdout) when it cannot read them. Before any run in an environment it says the `_scoot` state schema does not exist yet.
- **`scoot status --runs`** lists the project's recent runs in the environment, newest first, each with its id, outcome, run key, start (UTC) and duration: use it to find last night's run, then `scoot status --run <id>` to see its pipelines. It shows the newest 20, and `--limit <n>` another number. A run still going shows as `running` and one whose process died as `interrupted`, both without a duration; once a later run has recorded the dead one as `interrupted`, its duration runs to that moment and not to when the process died. With `--format json` the list is the `runs` field of the same document, where `pipelines` is then `[]`; in every other view `runs` is `[]`. `--run`, `--select` and `--exclude` do not go with `--runs`, nor `--limit` with any view but this and `--history`: each is a usage error. Like the rest of `status` it writes nothing and exits 0 whatever outcomes it shows.
- **`scoot status --history <pipeline>`** shows one pipeline's pipeline runs, newest first: use it to see when it began to fail or to slow down, and whether its declaration changed just before (see [One pipeline's history](#one-pipelines-history)).
- A dead run leaves the target as it was, because the target changes only in one transaction that SQL Server rolls back: an interrupted pipeline run left its target untouched. The one exception is a run that died after the commit: that pipeline run is `succeeded` and only the run itself is `running`.
- There are no stale locks: SQL Server frees them when the connection goes. At the start of every `scoot run`, scoot marks as `interrupted` every run of the same project and environment that is still `running` with its lock free. Nothing is judged by elapsed time, and you never clear anything by hand.
- A pipeline run that finds its target's lock held fails at once (`target_lock_held`) and the run carries on. Run it again when the other run is done.
- **`--run-key <string>`** makes a retry redo only what did not succeed: a pipeline that already succeeded under the same project, environment and run key is skipped, and failed, interrupted and never-started pipelines run. Use one key per piece of work, the same across its attempts and different between schedules. A constant key skips every pipeline after its first success. Where the environment sets a retention period, a key is forgotten with the runs that carried it: a later retry loads an `append` pipeline again, and scoot cannot detect it (see [Pruning old runs](#pruning-old-runs)). Without a run key every selected pipeline runs every time.
- When a commit's outcome cannot be read back, the pipeline run fails as `outcome_unknown`: check `status` before running it again.
- A `full` or `--full-refresh` run that fails leaves the old rows in place for readers. A leftover `scoot_load_<table>` table, which a run killed just after the commit of a `full` or `--full-refresh` load can leave too, is dropped by the next pipeline run of its target that loads; `doctor` lists those that no pipeline owns, with the `DROP TABLE` statement, and never drops one.
- SIGTERM and SIGINT stop scoot within about 5 seconds: it rolls back, records `interrupted`, starts nothing else, and exits 143 or 130. If it has not stopped 15 seconds after the signal it logs a warning and exits with the signal's code anyway; a second signal ends it at once. A run ended that way may be left `running` in the state schema, and the next run records it as `interrupted`.
- On Windows Ctrl+C stops a run in the same way, and it exits 130. Exit code 143 is Linux only: Windows has no SIGTERM to send. A process ended from Task Manager has no chance to stop: it is a dead run, which leaves its target as it was, and the next run records it as `interrupted`.

### Reading every row again

`scoot run --reread` reads every row of each selected pipeline again and discards nothing. A merge passes over its recorded watermark, replaces each row by its key and records a new watermark in the commit that changes the target. Rows the source has purged stay. Select the pipelines you mean, and look first:

```sh
scoot plan --reread --select orders
scoot run --reread --select orders
```

**When to use it:**

- **Rows were missed** below the watermark: they came later than the overlap, a query was widened, or [a number far too large](explanation/what-a-watermark-loses-in-silence.md) became the watermark. Correct such a number at the source first. For rows that came late, [`--sweep`](#finding-what-a-merge-missed) finds and loads them without reading every row.
- **A record cannot be read,** under merge and group replace: `load_state_damaged`. See [scoot's records](#scoots-records).
- **A merge stopped on a key that the source writes in another way now,** `A1` for the `a1` the target holds. [Read the risk first](reference/merge.md#merge-by-key): if the source has purged `a1` and `A1` is another row, `a1` is lost. A reread is no way out where one extract holds both `a1` and `A1`: under [`duplicate_keys: newest`](reference/merge.md#keep-the-newest-row-of-a-key) every run that reads both fails, and the query has to write the key in one way or the key needs one more column.

**What to know:**

- **If it fails or is cancelled,** the target and the old watermark are as they were, and the next ordinary run goes on from there.
- **An `append` pipeline is refused,** because its rows would be loaded twice. If one is selected nothing is run, no run is recorded and the exit code is 2 (`reread_refused`): leave it out with `--exclude`. So is `--reread` together with `--full-refresh`. `plan` refuses the same.
- **A `protected` pipeline is reread** like any other, since nothing is discarded.
- **Over data files it reads every matching file,** under `merge` and `group_replace` ([Reading data files again](#reading-data-files-again)). The rest of this list is of tables and queries as well as of files.
- **It has no effect where every run reads every row already:** under `full`, on a first run, and for a table or a query under `group_replace` and on a merge with no watermark declared or recorded. The log says so for each. Two things it does all the same: it gets a group replace past a damaged record, and it lets a merge with no watermark replace a key the source writes in another way now.
- **It does not clear a changed key,** strategy or definition: those need `--full-refresh`.
- **Under a run key it skips what already succeeded** under that key, as any run does. Give a reread a key of its own, or none.
- **A query that limits itself** is read again only as far as it goes.

- **`--reread-from` is refused for a pipeline that reads data files** (`reread_refused`): a watermark there is only the age of a row, and no read starts from it.

`status --run` says that a run was a reread, and for each pipeline run why its read started where it did.

#### Reading again from a value

When you know how far back the damage goes, give the value to read from, and the years before it are left alone. Say a merge on `changed_at` missed rows in the week from 13 December 2026:

```sh
scoot plan --reread-from 2026-12-13 --select orders
scoot run --reread-from 2026-12-13 --select orders
```

The run reads the rows from that value on, itself included, and those with no value there, and merges them. It records the greatest value it read, and the next ordinary run goes on from it. Rows below the value are not read and stay as they are. `status --run` shows a reread and the value it started from.

- **Write the value as `plan` and `status` show a watermark:** `"2026-12-13 08:30"` (in quotes, for the space), `1200`, or a rowversion's 16 hexadecimal digits. A date alone is its midnight. The value must be one the column can hold: `1200.5` is refused for a whole number, and the error shows the form expected.
- **No overlap is taken off.** The value is used as it is.
- **It takes one pipeline,** a merge that declares a `watermark`. For any other selection, and beside `--full-refresh` or `--reread`, nothing is run, no run is recorded and the exit code is 2 (`reread_refused`).
- **If no row is found from the value on,** the recorded watermark stays. To repair a number that was far too large, use a plain `--reread`.

Some refusals show only once the target is looked at. `plan` then shows the pipeline as blocked and `run` fails it, both with exit code 1, and nothing is read or changed:

| When | Do this |
|---|---|
| The value is past where the run would have started, the overlap taken off: the rows between would be skipped (`reread_refused`) | Give the value the error names, or one before it |
| The run would read every row anyway: a first run, no watermark or no value recorded, another watermark column or type family, an added column (`reread_refused`) | Run without the option. A partial read would record a new watermark and hide that older rows were never read |
| The record is damaged (`load_state_damaged`) | Run a plain `--reread` |
| The source writes a key in another way than the target holds it (`check_failed`, once the rows are read) | [Read the risk](reference/merge.md#merge-by-key), then run a plain `--reread`: only that sees every key |

### Finding what a merge missed

`scoot run --sweep` finds the rows a merge past a watermark has missed, without reading every row. For each selected merge that declares a `watermark`, of a table or of a query, the run reads the key columns and the watermark column of every source row, compares them with the target on the target's instance, and reads again, with its ordinary read, the rows below that read that are missing or different. [What it finds, and what it cannot see](reference/sweep.md). Look first:

```sh
scoot plan --sweep --select orders
scoot run --sweep --select orders
```

`plan --sweep` reads no source row, so it says which pipelines will be compared and not what a sweep would find:

```
reads changed_at from 2026-12-19 09:00 on (the watermark 2026-12-20 09:00 less 1 day); sweeps: compares the key and changed_at of every row, and reads those below that are missing or differ
```

The run says at the start of the pipeline run that it sweeps, then what it found and which ranges of the watermark column it reads as well, and on its closing line:

```
the sweep compared 150,000 rows in 476 ms: 1 missing, 1 different, read again in 1 range
```

Where the target holds rows whose key the source no longer has, it also says so, as a warning:

```
dw.stg.orders holds 2 rows whose key the source no longer has: they were deleted or purged there, or their key was changed; they stay
```

[What that warning proves, and what it does not](#rows-the-source-no-longer-has).

Where the ranges hold more than half of the rows it compared, it says that too, before it reads them:

```
the sweep reads most of the source again: 149,250 of the 150,000 rows of sales.orders it compared; a full refresh (--full-refresh) would probably be quicker, and discards the rows the source no longer has
```

That is a line of the ordinary output and not a warning. The run goes on with the sweep, and its outcome and exit code are what they would have been. It comes of rows missing all over the table, and [a full refresh was quicker every time that was measured](explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it). You can stop the run there, which leaves the target as it was, and run that pipeline alone with `--select` and `--full-refresh` instead, unless the target must keep rows the source has purged. For a `protected` pipeline the line says that a full refresh skips it.

When to run one:

- **On a schedule of its own,** such as weekly, beside the ordinary runs: it catches the row that arrived later than the overlap, which nothing else reports. [What it costs in time, and when a full refresh or a reread is better](explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it).
- **After a source was restored or corrected in place,** when rows changed far below the watermark and you do not want to read the whole table again.
- **Not for a change that leaves the watermark column where it was.** A sweep compares the key and the watermark column and nothing else. Use [`--reread`](#reading-every-row-again) for that.

What to know:

- **Every other selected pipeline runs as on any run.** No pipeline is refused or blocked because of `--sweep`. `plan` and the log say of each pipeline the sweep has no effect on that it has none, and why: a `full`, `append` or `group_replace` pipeline, a pipeline that reads data files (`plan` and the log name `--reread` there), a merge with no watermark, which every merge of an SSAS source is, and a run that reads every row anyway, such as a first run.
- **It is refused beside `--full-refresh`, `--reread` and `--reread-from`,** whatever is selected: nothing is run, no run is recorded and the exit code is 2 (`sweep_refused`). `plan` refuses the same. A full refresh discards rows and a sweep discards none; a reread reads the rows again without comparing them first. Give one of them.
- **It can take the place of that night's run.** A sweep does all that an ordinary run does, for every selected pipeline, and then more. Give `--sweep` to the usual selection and leave out the ordinary run.
- **Under a run key it skips what already succeeded** under that key, as any run does. So under the key of that night's run, once that has succeeded, it sweeps nothing. Give a sweep a key of its own ([in Airflow](airflow.md#notes)), and then select only merges: every other selected pipeline runs again too, and an `append` pipeline would load its rows a second time.
- **A `protected` pipeline is swept** like any other, since nothing is discarded.
- **A damaged record stops it** as it stops an ordinary run (`load_state_damaged`), with the target as it was. A sweep passes over nothing: run once with [`--reread`](#reading-every-row-again), which reads every row, so nothing is left for a sweep to load.
- **It costs the source** a read of the key and watermark columns of every row, on a second connection. Where an index holds those columns the source need not touch the table. For a query, the source may still do all the work of the query, once for the key read and once for the extract.
- **After a query was changed,** the warning of a changed query says that the sweep looks for the rows the change brings in below the watermark. It loads them, and the next run does not warn. A change to what the query computes in another column still needs a [`--reread`](#reading-every-row-again).
- **It costs the target's instance** a table of those columns beside the load table, `scoot_load_<target table>$keys`, written and logged in the target's database and dropped when the pipeline run ends. What a killed run leaves of it, the pipeline's next run drops, and `doctor` lists one that no pipeline owns. [How much space, log and memory that is](#what-a-sweep-costs-the-targets-server).
- **It can fail where the ordinary runs succeed,** with `check_failed` and the target and the watermark as they were: a NULL in the key of an old row, or one key on two rows that no extract ever held together. The error says so. The key does not name one row: [correct it](reference/merge.md#merge-by-key), and until then run without `--sweep`.
- **What it found is merged as any extract is.** A row whose key only compares as equal to the target's still stops the run and names `--reread`.
- **The watermark it records** is the one an ordinary run would record, and the next ordinary run goes on from it.
- **The rows it loads from below the recorded watermark count as late rows,** with an overlap or with none: how many, and how far below the furthest was, on the closing line and in `status`. A row the target had lost counts too. It gives no warning of them, because the advice of that warning is to sweep.
- **What was found is read again in up to 200 ranges of the watermark column.** Rows found far apart are read in a range each, and the rows between them are not read. Where rows are found in more than 200 places, the places with the fewest rows between them are joined and those rows read too; the rows the target already holds are then left out before the merge, and the closing line counts them. Rows missing evenly all over a large table make the run read most of it.
- **The run result has the numbers:** for each pipeline run `sweep`, with `compared`, `missing`, `different`, `not_at_source`, `ranges` and `ms`, absent where nothing was compared. A pipeline run that succeeded records them, and [`status --run` and `status --history` show them](#what-one-run-recorded).

#### What a sweep costs the target's server

Measured on targets of ten million rows, 1.5 GB each, on a SQL Server 2019 with 16 GB. [The figures](maintainers/merge-on-a-large-target.md#the-key-table-and-the-log).

| | A key of whole numbers | A key of text, 20 characters at most |
|---|---|---|
| The key table, in the target's database until the pipeline run ends | 309 MB | 425 MB |
| Log written to fill it, under the `SIMPLE` recovery model | 4 MB | 5 MB |
| Log written to fill it, under `FULL` | 331 MB | 455 MB |

- **Reckon with 31 to 43 MB of data for each million source rows,** and more for a longer key. Under `FULL` recovery reckon with a little more than that in the log too, on every sweep, whatever it finds.
- **Rows missing all over the table cost far more:** nearly the whole source is loaded beside the target, and the rows the target already holds are deleted there again. That needs space for nearly a second copy of the rows, and wrote 2.5 to 3.4 GB of log under `SIMPLE`. With rows of 1,100 bytes, five million of them, it wrote [6 to 11 GB](maintainers/merge-on-a-large-target.md#where-the-time-goes-across-servers). Under `FULL` it was not measured: allow for more. Every other sweep wrote at most 58 MB under `SIMPLE`.
- **That delete alone took 27 seconds to 4.8 minutes,** and on one server 0.1% missing cost as much as 1%. **A full refresh was quicker every time it was measured,** at 0.8 to 5.5 minutes against 2 to 12.7 for the sweep, and `full` across servers wrote at most 0.16 GB of log. Prefer it for such a table, unless the target must keep rows the source has purged. The run [says when a sweep reads most of its source](#finding-what-a-merge-missed), before it does. [Time and log, case by case](explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it).
- **It takes memory from whatever else runs there.** The comparison took all that SQL Server gives one statement, 2.6 GB of the 16, and wrote up to 656 MB to tempdb. On a SQL Server with 28 GB it took 4.7 for the same rows, and wrote as much. Two of its other statements took about 2 GB each. So run one large sweep at a time, at a quiet hour.

#### Rows the source no longer has

A sweep reads the key of every source row, so it can also count the target's rows whose key is not among them, whatever their watermark value. Keys are compared as the target compares them: one that the source now writes in another case is not counted where the target's collation ignores case. The rows are counted and kept. After a sweep the target holds the source's rows and those counted, unless the source changed while the run was reading it.

**The warning does not prove that a row was deleted.** Each of these looks the same to a sweep:

- The row was deleted at the source.
- The source purged it, as one that keeps only recent years does. The target may be the only place that still has it.
- Its key was changed at the source. The row is loaded under its new key, and the old one stays beside it.
- The source table was emptied, restored or replaced, or the pipeline now names another one.
- The pipeline's query was narrowed. Every row it now leaves out is counted: the count is of what the query returns now.
- Someone else wrote the row to the target.

What to do about it:

- **Nothing, where the source purges its history.** The count then grows with every purge.
- **Look at the source where the count jumps,** before anything else: a table that is half empty by mistake shows here first.
- **Run a [full refresh](reference/strategies.md#full-refresh) where the rows must go.** Nothing else removes them: no sweep, no reread and no ordinary run does. It discards every row the source no longer has, purged ones too, and they cannot be read again.

The warning changes neither the run's outcome nor its exit code, and nothing acts on the count. A pipeline that the sweep did not compare has no count.

### What one run recorded

`scoot status --run <id>` shows one run and its pipeline runs. The run's id is in the first and last lines of its log.

The header gives the run's outcome, start and finish, its run key and selectors, the engine version that made it, whether it was a full refresh, a [reread](#reading-every-row-again) or a [sweep](#finding-what-a-merge-missed), and who invoked it: the SQL Server login and the host scoot ran on, as `login@host` (in a container, the container's host name).

Each pipeline run has its row and, when it failed or was interrupted, its error. For a failed check before writing, for a merge that failed over its keys and for a [data file that is not as declared](#file-sources), the error here is shorter than the run's own: it keeps the columns and the counts and none of the values it shows, and says that they are in the run's log. Beneath are the values it recorded, each only where it applies:

| Line | JSON field | Shown for |
|---|---|---|
| `skip reason` | `skip_reason` | A skipped pipeline run |
| `source` | `source`, `source_kind`, `source_object`, `file_pattern` | Every pipeline run: the source's name, its source kind, and the source object as the pipeline declares it. For a pipeline that reads a query it is `a query`: scoot does not look inside one for its tables. A pipeline that reads data files has no source object: `source_object` is empty, and the line ends with `files` and what the pipeline's `files` declares |
| `files` | `files_listed`, `files_matched`, `files_read`, `files_changed`, `files_group_read_again`, `files_reread`, `files_left_out`, `files_settling`, `rows_dropped` | A pipeline run that reads data files and got as far as listing them: how many matched, how many it read and how many it left out, and after them the rows its rules dropped, when there are any: `files: 36 matched, 3 read (1 new, 1 changed, 1 read again with its group), 33 left out; 14 rows dropped`. In brackets are the files read, counted apart: new ones, changed ones, and, when there are some, loaded files read again with their group. An accepted file read with its group is one of the last, where the run's closing line counts it as `accepted`. A run that reads every matching file, as a `full` pipeline's and a full refresh do, counts each as new, as its closing line does. `files_changed`, `files_group_read_again` and `files_reread` are the three counts in JSON, and the new files are `files_read` less all three. `files_read`, those three and `rows_dropped` are there once the pipeline run succeeded. A [reread](#reading-data-files-again) counts the loaded files it read apart, accepted ones among them, as in `3 read (1 new, 0 changed, 2 read for the reread)`: such a file is neither new nor known to have changed, and its log line counts it as `reread`. Of the files left out, those still within the settling time, or waiting for one that is, follow in brackets when there are some, as in `33 left out (2 still settling)`; `files_settling` is their count in JSON, and the others were loaded files. A record made without `files_changed` and `files_group_read_again` shows `2 read` alone and names them in `not_recorded`. The JSON has also how many names the source listed, and `rows_dropped` when it is 0 |
| `strategy` | `strategy`, `group_by` | Every pipeline run. Under group replace the grouping columns follow it |
| `stages` | `extract_ms`, `check_ms`, `load_ms`, `apply_ms` | Each stage that finished. A failed pipeline run shows the stages before the one it failed in; one whose process died shows none |
| `rows discarded` | `discarded` | A pipeline run that succeeded: `yes` when a later full run or a full refresh discarded what the target held. A first run, an append, a group replace and a merge discard nothing |
| `read from` | `read_from` | A merge that got as far as its read: the value it started from, or `every row`, which is `null` in JSON |
| `reason for the read` | `read_reason` | The same. See below |
| `watermark recorded` | `read_to` | A merge with a watermark that succeeded and has a value: what the next run starts from |
| `late rows` | `late_rows`, `furthest_late` | A merge that started an overlap below the recorded watermark, or swept, and succeeded: how many rows arrived below the watermark, and how far below it the furthest was. See below |
| `sweep`, `rows the source no longer has` | `sweep` | A pipeline run of a sweep that compared its source with its target and succeeded: what it compared and found. See below |
| `total rows` | `total_rows` | A pipeline run that succeeded: how many rows its target held afterwards. See below |
| `definition change` | `definition_change` | A pipeline run that changed its target's definition |
| `fingerprint of the declaration` | `declaration_fingerprint` | Every pipeline run. See below |

**Did the declaration change?** Compare the fingerprint of the declaration of two pipeline runs, say the first that failed and the last that succeeded. It is a hash of the text of the pipeline file, of its query file and of its values statement's query file. The same fingerprint of the declaration means the same declaration: look at the source or the data instead. An edited comment changes it. A Windows and a Linux checkout, another value of an environment variable, and an engine upgrade do not. Nor does an edit to the source's file or the project file.

**How far to trust the total rows.** Scoot works them out: the rows the target held before, less those the pipeline run deleted, plus those it inserted. For a full pipeline, a first run and a full refresh they are the rows inserted. The rows before come from SQL Server's own table metadata, a count it documents as approximate, read before the extract. So a total that does not follow from the one before it can only hint that something other than scoot changed the table: count the rows to be sure.

**Why is a row missing?** Under merge, look at what each past run read. A run that failed or was interrupted has where it started and why, and no watermark recorded, so the next run started where it did. A skipped one read nothing. The reasons:

| Reason | The read |
|---|---|
| `record` | From the recorded watermark |
| `first_run` | Every row: the run created the target |
| `full_refresh` | Every row: the target's rows were discarded |
| `reread` | From the value `--reread-from` was given. With no value, every row: the run was asked for a reread, and passed over the recorded watermark or a damaged one |
| `watermark_missing` | Every row: no watermark was recorded |
| `watermark_changed` | Every row: the one recorded was of another column or type family, or a value the column's type can no longer hold |
| `column_added` | Every row: the run added a column to the target, and old rows get its value only by being read again |
| `no_value_recorded` | Every row: no row until then had a value that could be the watermark |
| `no_watermark` | Every row: the pipeline reads a table or a query and declares no watermark |
| `new_files` | A merge over data files: the files that were new or changed since its list of loaded files was written, and none where there was none. Such a merge records `first_run`, `full_refresh` or `reread` when that is why it read every matching file |

A run that was asked for a reread and would have read every row without it keeps the reason it would have had. A later engine may add a reason. These values only inform: changing them changes nothing about what a run reads.

**Is the overlap long enough?** Compare it with the late rows of the past weeks, in `scoot status --history <pipeline>`. `late rows: 2, the furthest by 20h0m` means that two new or changed rows had a value below the recorded watermark; an overlap under 20 hours would have missed at least one of them. `late rows: 0` means that none was late. No line, and `null` in JSON, means that they were not counted: the run read every row, had no overlap and did not sweep, or did not succeed. A run with [`--sweep`](#finding-what-a-merge-missed) counts every one it loads, with or without an overlap, so its furthest can be far more than the overlap: that is what the overlap missed. An ordinary run warns when the furthest was over three quarters of the overlap, and names `--sweep`: others may have been later still. In JSON `furthest_late` is in seconds where `read_from` is a date and time, and otherwise the difference of the two numbers; it is `null` where no row was late, and for a `rowversion`, whose values tell no distance.

**What did a sweep find?** A pipeline run that a sweep compared has two lines, which say what the closing line of its log and its warning said:

```
sweep: compared 150,000 rows in 476 ms: 1 missing, 1 different, read again in 1 range
rows the source no longer has: 2
```

In JSON that is `sweep`, with `compared`, `missing`, `different`, `not_at_source`, `ranges` and `ms`, as in the run result. The time is that of the key read and the comparison, and is part of the extract stage's. Under `duplicate_keys: newest` the rows compared are one for each key, the newest. No line, and `null` in JSON, means that nothing is recorded of a comparison: the run was no sweep, the sweep had [no effect on the pipeline](#finding-what-a-merge-missed), or the pipeline run did not succeed, and then what it found is in its log only. Whether the run was a sweep is in the header, and in JSON the run's `sweep`, which is `false` for every run made before a sweep could be asked for. Neither is ever "not recorded". No range and no key is kept, and these values only inform: `scoot status --history <pipeline>` shows the same for each pipeline run, so what the sweeps of the past weeks found can be read there.

**"Not recorded"** is what the source, the total rows and the fingerprint of the declaration show for a pipeline run made by an engine too old to record them, v0.1.0. In JSON such a field is `null` and its name is in the pipeline run's `not_recorded` list, which is `[]` otherwise.

The JSON of plain `status` has the same fields for each pipeline's latest pipeline run; its text does not show them. In JSON a value that does not apply is `null` and is not in `not_recorded`, and `group_by` is `[]` where there is no grouping.

### One pipeline's history

`scoot status --history <pipeline>` shows the pipeline runs of one pipeline of the project in the environment, newest first. Each has its start, outcome, duration, rows in and run id, and beneath them what `--run` shows of it (see [What one run recorded](#what-one-run-recorded)). A pipeline run that loaded another target than the newest one did has a line `target` too. It shows the newest 20, and `--limit <n>` another number.

**Where it began to fail.** When the pipeline has failed since it last succeeded, the lines above the list name its last success and the first failure after it, even where `--limit` leaves them out of the list, and say whether the declaration changed between the two. That is where to look first:

| It says | Look first at |
|---|---|
| The declaration changed | The pull request that changed the pipeline's files. An edited comment counts as a change |
| The declaration did not change | The source and its data, then the error itself |
| It is not known: the fingerprint of the declaration was not recorded | Either. An older engine, v0.1.0, made one of the two or both. Nothing is said to be unchanged |
| No success of this pipeline is recorded | The error. There is nothing to compare with |

Only a pipeline run that `failed` counts as a failure here: an `interrupted` one is in the list and is not where the pipeline is said to have begun to fail.

**How the target's definition changed** is the list `Target definition`, newest first: when each definition was recorded, by which run, and what changed since the one before. A line is an added, removed or changed column, a changed clustered index, or a changed source type, which can change while the target's own type stays the same.

- **The oldest entry is where the record begins,** and is no change. For a target made by v0.1.0 that is its first successful pipeline run on a newer engine.
- **All of it is shown,** whatever `--limit` says, and nothing prunes it. An entry may name a run that is no longer recorded.
- **It is the target's, not the pipeline's.** A renamed pipeline, a full refresh and a target dropped by hand leave it. A pipeline given another target shows that target's.
- **An entry is what the target had after the run.** An empty extract under append, group replace or merge leaves a definition change waiting, and the change is recorded by the run that makes it.
- **It only informs.** `plan` and `run` compare with the table itself. A last entry that cannot be read, because it was edited by hand, is a warning in the log: the run goes on and records a new entry, which is not shown as a change.

**How the target's rows were loaded** is the block `Load state of the target`: what is recorded that the next run goes on from.

| Line | What it says |
|---|---|
| `key` | The merge key of the last successful pipeline run into the target |
| `watermark column`, `watermark` | The column a merge reads past, and the recorded value: the next run reads from it, less any overlap. `plan` says from where |
| `watermark: no value yet` | A merge has found no value to record, so the next run reads every row |
| `written` | When the record was written, and by which run. That run may have been pruned from the run record |
| `no watermark is recorded` | A merge with a key and no watermark recorded |
| `damaged` | The record cannot be read, and why. See [Scoot's records](#scoots-records) for what it stops and the way out. `status` still exits 0 and shows everything else |
| `a run is writing it now` | A run holds the record and has not committed it. `status` does not wait for it: ask again |

- **There is no block where nothing is recorded:** a target loaded by another strategy with no damaged record, or one no pipeline run has loaded yet.
- **It is the target's,** as the target definition is: a renamed pipeline shows it, and a pipeline given another target shows that one's from its first pipeline run into it. Until then the view still names the old target.
- **It is true only while scoot is the target's only writer.** Changing it by hand is tolerated, not supported: see [Scoot's records](#scoots-records).
- **Plain `status` does not show it,** and nor do `--runs` and `--run`.
- **A target with loaded files** has no watermark, and none is said to be missing: the block is there for a merge key or a damaged record.

**Which data files the target's rows came from** is the block `Loaded files of the target`, for a target that has a [list of loaded files](#file-sources):

```
Loaded files of the target
    36 loaded files, 1 of them accepted
    newest loaded: 2026/sales-12.csv, 2026-12-02 02:00:09 by run 0190a2b4-0000-7000-8000-000000000002
```

| Line | What it says |
|---|---|
| The count | How many files the list holds, and how many of them an operator [accepted](#loaded-files-by-hand), which scoot did not load. `no loaded file` is a list with every file forgotten |
| `newest loaded` | The file scoot loaded last, and by which run, which may have been pruned from the run record. Of files loaded at the same moment it is the last by name. An accepted file is never it, and there is no line when every file listed is accepted |

There is no block for a target with no list, nor where the load state is damaged or a run is writing it, which the block `Load state of the target` then says. [`scoot files list`](#loaded-files-by-hand) shows every file.

**A pipeline that has left the project** is shown from its records, and the text says so. A name that has neither a file in the project nor a record in the environment is the error `unknown_pipeline`, with exit code 2. After a pipeline is renamed, each name has its own pipeline runs, and both show the definitions of the one target.

With `--format json` the view is the `history` object of the same document, where `pipelines` and `runs` are then `[]`; in every other view `history` is `null`. Its `pipeline_runs` have the fields of a pipeline in plain `status`, with `last_success_at` always `null`. Its `failure` is `null` when the pipeline has not failed since it last succeeded. In it `declaration_changed` is `true` or `false`, or `null` where it cannot be told: `not_recorded` then names it when an older engine is why.

Its `definition_history` has every column of each definition, where the text has only what changed: `columns`, each with its `type`, `nullable` and `source_type`, and `clustered_index`, `null` for a heap. `changes` is what changed since the entry that `compared_with` numbers. That is `null`, and `changes` is `[]`, for the first entry, for one that cannot be read, which says why in `unreadable`, and for the one after it.

Its `load_state` is `null` where the text has no block, and otherwise has `key` (`[]` for none), `watermark`, `damaged` and `being_written`. `watermark` is `null` or has `column`, `value` (`null` for no value yet), `run_id` and `written_at`; `damaged` is `null` or says why. The stored document is never in it. In a database with `READ_COMMITTED_SNAPSHOT` on, a record that a run holds is shown as it was before that run, and `being_written` is `false`.

Its `loaded_files` is `null` where the text has no block for them, and otherwise has `files`, `accepted` and `newest`. `newest` is `null` or has `file_name`, `loaded_at` and `run_id` (`null` where the list names no run).

`--runs`, `--run`, `--select` and `--exclude` do not go with `--history`: each is a usage error. It writes nothing and exits 0 whatever outcomes it shows, and a pipeline run whose process died shows as `interrupted`.

## Pruning old runs

Where the environment sets [`retention_days`](reference/project-file.md#how-long-runs-are-kept), `scoot run` ends by pruning the project's older runs in that environment. That page says what always stays and what pruning forgets.

- **When.** After the run's record is closed, so it is not in the run's duration, and before the closing line. A run that was cancelled or stopped early does not prune.
- **How much.** At most 1,000 rows in a transaction, oldest first, and for at most 60 seconds: the next run goes on from there. So the first runs after the setting is added to an old environment may each take a minute longer. An info line says how many rows went.
- **A failure to prune is a warning** and changes neither the outcome nor the exit code; the next run tries again. Pruning waits at most 5 seconds for a lock, whatever `lock_wait_seconds` says, and gives way in a deadlock. When a newer engine has migrated the state schema meanwhile it stops, because that engine may keep rows this one does not know of.
- **One run at a time prunes in a database,** whatever its project. A run that ends while another is at it does not prune, and says so in an info line: a later run will. If one project's runs say it every time, move them to end at another time than the others'.
- **A cancel while it prunes** stops it within about 5 seconds. The run was already over: its outcome stays, and the exit code is the signal's.

## Upgrading scoot

Set the project's `engine` key to the new version and use that release's image or binary. The first `scoot run` then migrates the `_scoot` state schema, whole or not at all, and loads on from what the older engine recorded: an upgrade never asks for a full refresh, from any release since v0.1.0.

- **Do not upgrade while a run is in progress.** Let every run in the environment's database end first, those of other projects included. Scoot v0.1.0 checks the state schema's version only when a run starts, so a migration can change the tables under it: the pipeline run it is in can still finish, and it cannot start or skip another. A later engine protects itself, as below, but its run then stops.
- **There is no way back.** An older engine refuses a newer state schema and names both versions. Projects whose environments use the same database share its state schema, so upgrade them together.
- **The first run after an upgrade from v0.1.0 builds indexes on scoot's records, so pick a quiet time for it.** With a few thousand recorded runs that takes about a second. On a development machine it took 8 seconds with 500,000 recorded pipeline runs and 32 seconds with 1,500,000, which puts one minute at about 2,700,000; a slower server takes longer. Other runs in the same database wait for it for at most one minute and then fail; run them again. `SELECT COUNT_BIG(*) FROM _scoot.pipeline_runs` says how large your record is. If that first run fails or is stopped meanwhile, nothing has changed and the next one starts again.
- **The first run on a new engine may not be previewed.** Where the state schema is older than the engine, `plan` and `status` refuse and say that the next run will migrate it.

What happens when a run and a migration by a newer engine do meet:

| When | What scoot does |
|---|---|
| A run starts | It migrates an older state schema and refuses a newer one (`state_schema_newer`). It leaves a current one alone, so runs of one engine never wait for each other's applies |
| A pipeline run has just taken its target's lock | It reads the version again, before it reads the source. A migration may still come and finish during the extract and the load |
| A pipeline run begins its apply, before it touches the target | It reads the version once more and holds it to the commit, also when no row moves: a migration that comes now waits for the apply |

- **A run that finds the state schema newer stops.** The pipeline run fails with `state_schema_newer` and its target is as it was; no later pipeline is started, and the exit code is 2. Run it again on the new engine: with a run key, what had already succeeded is skipped.
- **A migration waits for `lock_wait_seconds`** for an apply, or for anyone else using scoot's records. Then the run that would migrate stops with `state_unwritable` and nothing changed; run it again.
- **A pipeline run waits as long for a migration**, and then fails with `lock_timeout` and a message that names the migration. The run goes on, unless the migration also keeps it from recording the failure: it then stops with `state_unwritable`. For anything of scoot's records but their version, a run outside an apply waits at least 5 seconds, however short the setting.
- **`plan`, `status` and `doctor` wait for it no longer than that either,** and then say what they waited for. `plan` and `status` end with exit code 2, and `doctor` fails its `state_schema` check. Ask again when the migration is over.
- **A run that starts while another run migrates** waits for it for one minute.

## Scoot's records

What scoot keeps in `_scoot` is true only while scoot is the target's only writer. It does not see rows that something else adds, changes or deletes there. Changing the records themselves by hand, in SQL, is tolerated, not supported: scoot does not check for it, and the next run acts on what it finds.

**A record that cannot be read stops the pipeline.** `load_state` holds what the next run goes on from, such as a merge's watermark. When it has a record of a kind or in a format this engine does not know, or one whose text is damaged, `plan` and `run` say `load_state_damaged`, with which record and why, and nothing is changed:

| Strategy | What happens | The way out |
|---|---|---|
| `merge`, `group_replace` | The pipeline run fails | [`--reread`](#reading-every-row-again), which passes over the record, reads every row, discards nothing and records anew. It works on a `protected` pipeline too |
| `append` | The pipeline run fails | `--full-refresh`, which discards the target's rows and loads the current extract. A `protected` pipeline is skipped under it, so take the protection out first |
| `full` | It goes on, since it replaces every row, and clears the record | |

## Oracle sources

Scoot reads Oracle through a Go driver built into the binary.

What scoot sets on every Oracle connection, none of it a setting of yours but the encryption:

- The session time zone is `+00:00`.
- `FAST LOGIN` is off. The driver hangs connecting to a release 23 server with it on.
- `PREFETCH_ROWS` is 25,000, so Oracle sends that many rows for each round trip, and LOBs are read inline.

Encryption is yours to set: see [Connecting to Oracle with TLS](#connecting-to-oracle-with-tls).

What to expect:

- **Errors.** A failed connect, extract or metadata read carries the server's own code and message (`ORA-…`), the host and the port. Scoot adds no statement, password or cell value to it. An unconstrained `NUMBER` that does not fit `decimal(38,10)` fails the read with an error that names the column and not the value.
- **A refused login** is `ORA-01017`, `ORA-28000`, `ORA-28001` or `ORA-01045`. It is remembered for the run: scoot does not try that source's login again for another pipeline. Every other failure to connect says "could not connect". Nothing is retried.
- **Cancel.** A cancelled run returns promptly, whether Oracle was still working on the statement, sending rows, or no longer answering.
- **Native network encryption does not work on an unpatched Oracle 19c.** Whichever side turns it on, over TCP or TCPS, the driver fails while connecting; scoot reports it as could not connect, and says so. TCPS to such a server that *requires* native encryption fails under every setting, with "the server closed the connection during the handshake". `data_integrity` on its own works.
- **Speed.** An extract is one statement on one connection, read in one stream. The build is held to 1.25 times the time the `oracle_scanner` extension took on the same table, measured on a CI runner. That is what the build is held to, not a promise for your tables.

Tested: Oracle XE 21, in CI. By hand, and not by CI: the read of every mapped type on an Oracle whose character set is not UTF-8, and a connect and the same read on one unpatched Oracle 19c. No 19c gates a release.

Encryption, tested on XE 21 in CI, with the server at its defaults: `tcps` with `SSL_CERT_FILE`, `trust_server_certificate`, `wallet`, and each native level over TCP and over TCPS. By hand, once, on the unpatched 19c: the three TCPS settings, `data_integrity` on its own and the `ORA-12660` refusal work. Not tested: a patched 19c, release 23 over TCPS, a client key in a wallet (mutual TLS), an expired certificate, and `native_encryption: rejected` against a 19c that asks for native encryption.

Text that is not valid in a UTF-8 database's character set, which a client that misstates its own character set can store, fails the read with an error that names the column. Scoot does not replace or drop the bytes.

## SQL Server sources

Scoot reads a SQL Server source through a Go driver built into the binary.

What scoot sets on every connection to a SQL Server source, none of it a setting of yours but the encryption:

- The whole session is encrypted and the certificate is checked, unless [the encryption keys](reference/sqlserver-encryption.md) say otherwise.
- Packets are 16 K.
- No connection timeout: a read has no time limit.
- One connection for each pipeline run, opened fresh and never reused after an extract, a cancel or an error.

What to expect:

- **Errors.** A failed connect, extract or metadata read carries the server's message, followed by `(SQL Server error N, state S)`, with the procedure and line when the error came from one; a reply with several errors gives every message in the order sent. A failure to connect names the host and the port. Scoot adds no statement, password or cell value. The words the extension put in front (`MSSQL connection validation failed:`, `Authentication failed for user`, `Invalid Error:`) are gone from a source's errors: match on the error code, never on the text. SQL Server's message is passed on as sent, and two of its messages quote part of a cell value: error 245 (a failed conversion) and error 2628 (a value too long for its column). Two more quote a key's values, where somebody has put a unique constraint (2627) or a unique index (2601) on a target. An error text, a log line or the run's row in the state schema can therefore hold part of a value.
- **A refused login** is SQL Server's error 18456. It is remembered for the run: scoot does not try that source's login again for another pipeline, so a wrong password is one bad login. Every other failure to connect says "could not connect", a database that cannot be opened and a locked or expired login (18486, 18487, 18488, not tested) included, and is tried again for each pipeline. Nothing is retried within a pipeline run.
- **A column scoot cannot read** (a `sql_variant`, a CLR type such as `geography`, or a `char`, `varchar` or `text` column of a query in a collation that is not `_UTF8`) is refused by `plan` and `run` by its name before a row is read, as before.
- **Cancel.** A cancelled run returns promptly, whether SQL Server was still working on the statement, sending rows, or no longer answering: the driver tells the server to stop, and scoot closes the connection when the server does not confirm it within 2 seconds.
- **A lost connection** fails the extract, saying how many rows had arrived. A connection to the environment that is lost fails the load or the apply. The message does not say why the connection went: run with `--log-level debug`, and the log has the driver's own reason, for Oracle too.
- **Speed.** An extract is one statement on one connection, read in one stream. The build is held to 1.25 times the time the `mssql` extension took on the same table, measured on a CI runner. That is what the build is held to, not a promise for your tables.

Tested: SQL Server 2019 and 2017, in CI. Not tested: a locked or expired login, a table the account has no privilege on, and a server whose messages are not in English.

## The environment's connections

Scoot reaches the environment's SQL Server through the same Go driver, for everything: the lock, the control transaction that changes a target, the reads of what a target is, the state schema, the creation of a load table and the load into it.

What scoot sets, none of it a setting of yours but the encryption:

- The whole session is encrypted and the certificate is checked, unless [the encryption keys](reference/sqlserver-encryption.md) say otherwise. Packets are 16 K. No connection timeout is set.
- One pool of connections for the environment. A statement runs on one connection and is sent once: nothing is sent again on another.
- The run lock and each pipeline run's control transaction each hold one connection of their own for as long as they last. Both are application locks (`sp_getapplock`) owned by a transaction, so SQL Server frees them when the transaction or the connection ends.
- `SET XACT_ABORT ON` is the first statement of the control transaction, before the lock: any error in it rolls the whole transaction back on the server.
- A load uses one connection for each 100,000 rows of the extract, up to `load_connections`. Each is one atomic bulk copy (`INSERT BULK` with `TABLOCK`, `KEEP_NULLS`, `CHECK_CONSTRAINTS` and `FIRE_TRIGGERS`) into the load table. The rows the server counts across them must equal the extract's. An empty extract sends no copy.

What to expect:

- **Cancel.** A cancelled run stops a statement that is waiting, for a lock or for a reader of the target, as promptly as one that is working: the driver tells the server to stop, and the server rolls the control transaction back and frees its lock. A load in progress stops too.
- **A commit or rollback the server does not answer** within 10 seconds, or within half a second of a cancel, ends with scoot closing the connection, at which the server rolls back whatever was open. After a commit that ended so, the pipeline run's row is read again to find out whether it landed, as after any commit that returns an error (`outcome_unknown` when that cannot be read).
- **What a target is can be held by another run.** SQL Server keeps the columns, indexes and row counts of all tables of a database together, and another run's swap of any of them holds that for the moment it lasts. A run or a `plan` that reads its target waits for it for `lock_wait_seconds`, at least 5 seconds, and then the pipeline run fails with `lock_timeout`, nothing changed, or `plan` ends with exit code 2.
- **A first run can wait for more than its own table.** The new table is given its name in the apply, and SQL Server lets that wait for another run's swap in the same database. It also prepares the statement once for each database, about half a second, for one session of the whole server at a time. With the default of 60 seconds that is not noticed; with a `lock_wait_seconds` of 1 or 2 a first run may fail with `lock_timeout`, and the next run loads it.
- **A load that fails or is cancelled** leaves the target untouched and at most a load table, which scoot tries to drop. The first failure stops the other load connections.
- **Errors.** As for a SQL Server source: the server's message, then `(SQL Server error N, state S)`, with procedure and line when there are any. `sql_error_number` is the first error of the reply of severity 11 or higher. `lock_timeout` is SQL Server's error 1222 anywhere in the reply.
- **A refused TLS version can end someone else's session, on SQL Server 2019 on Linux.** When any client, scoot or not, asks for a TLS version the server does not have, the server refuses it, and may then end a healthy encrypted session at some later moment. A load it hits fails with `the connection to the SQL Server at … was lost`, the target is untouched, and the next run loads it. The server's error log then has error 4014 with `input error: -2146893052`. If you see it, look for a client, or a security scanner, that offers only TLS versions the server lacks. Seen with CU32 on Linux; not tried on Windows or on another version.
- **A failed load** is `load_failed`, and its message starts `the load into <table> failed:`, naming the load table, followed by the first error only.
- **A value scoot cannot send** is a `load_failed` that calls itself a fault in scoot and names the column and the kind of value: the check before writing should have stopped it. Please report it, with the target column's type.
- **Speed.** The build is held to 1.25 times the time the `mssql` extension took to load the same table over the same number of connections, measured on a CI runner. That is what the build is held to, not a promise for your tables.

Tested: SQL Server 2019, in CI; a load table made and loaded through the driver, on SQL Server 2019 and 2017. Not tested: a lock held for an hour over a real network, and a server whose messages are not in English.

## SSAS sources

- **Time limit.** `time_limit_minutes` (default 30 minutes, on the source or the pipeline) bounds each statement from the moment it is sent until its last row is read, including time spent waiting on DuckDB. It applies to each chunk's statement, to `plan`'s statement and to a values statement. Reaching it closes that connection's socket; nothing is sent to the server, so the query may keep running there.
- **Retries.** A chunk, or an unchunked extract, is read in up to three attempts, each on a new connection with no wait between attempts. Only a connection failure and a lock conflict from a processing commit (`0xC11C0009`) are retried. A refused login, a bad response, any other server error (permission errors included), a cancel and the time limit are never retried, and a values statement is tried once. A login the source refuses is tried once in a run: the pipelines that read the same source after it fail with the same error and do not connect, so a wrong password is one bad login and does not lock the account. A source that could not be reached is tried again for each pipeline. When a chunk's attempts are spent, the chunks in flight are cancelled and the extract fails naming the chunk value.
- **Log lines.** Each finished chunk logs `chunk_finished` (its value, rows and seconds). Each failed attempt that will be retried logs `attempt_retried`, a warning with that attempt's cause.
- **A failed extract** is `extract_failed`. Its error carries the chunk value, the server's code in hex and its message, how many rows had arrived for a late error, the host and port and "after 3 attempts" for a connection failure, and the account and a hint for a refused login. For `0xC1180001` it says the database does not exist or the account has no role on it. It never holds the statement, a cell's value or the password. The server's message and a chunk value can hold real model names, so never paste scoot's output into the tracker.
- **`doctor`** reports one of five failures for an SSAS source, and a run that fails at the same step uses the same words: the SQL Server Browser on port 2382 cannot be reached ("cannot reach the SQL Server Browser"); the instance is unknown ("knows no Analysis Services instance named"); the instance is known but stopped ("is known to the SQL Server Browser but refused the connection"); the login is refused ("closed the connection during login"); the database cannot be opened ("could not be opened", code `0xC1180001`). It makes one attempt and retries nothing.
- **The trace.** `SCOOT_XMLA_TRACE=/path` appends the plaintext of everything sent to and received from the server to that file, for run, plan and doctor. Scoot logs a warning at start: the file holds real names and data, including the statement and every cell. Never attach it to an issue. A file that cannot be opened fails the source. A slow disk slows the statement and counts against its time limit.
- **`plan` and a values statement.** A pipeline whose chunk values come from a values statement is not free for `plan`: it runs that statement to its end to get a first chunk value, under the time limit, though its header still says no source rows were read.
- **A pipeline run is retried whole.** There is no resume by chunk: a retry under a run key reads every chunk again.

## File sources

- **`doctor`** checks that a `local` source's root exists, is a folder and can be listed (`source_connects`), and says which of the three failed. It opens no data file, so it says nothing of any. For an `sftp` source it connects, logs in and lists the root once, and fetches nothing. A failure says which step failed: `could not reach the host`, `could not check the host key`, `could not log in` or `could not list the root`. Success says `connected, logged in and listed the root`, and names `trust_host_key: true` when it is in force.
- **For an `ftp` source `doctor` does the same,** and the steps are `could not reach the host`, `could not encrypt the connection`, `could not check the certificate`, `could not log in` and `could not list the root`. A server that has no TLS is named as one that refused `AUTH TLS`, with what it said. Success names `encrypt: disable` or `trust_server_certificate: true` when it is in force, and says whether the server offers `MLSD`. When it does not, and pipelines declare `settled_for` on the source, `doctor` warns (`settled_for_without_mlsd`) and names them: each is blocked with `settling_time_unknown`, whatever its files. Take `settled_for` out of them, and have the files uploaded under another name and renamed once whole. The warning does not change the exit code.
- **An `ftp` server's passive ports** must be open to scoot. A failure that names a port the server `opened for the data` is a firewall between the two, or a server that names ports it does not listen on. The control connection stands idle while a large file is fetched, and a firewall that forgets it meanwhile makes the fetch a lost connection though every byte arrived.
- **For an `s3` source `doctor` lists the root once with the source's keys,** one name of it, and fetches nothing. A failure says which step failed: `could not reach the store`, `could not check the store's certificate`, `could not sign in with the access key` (the store refused the key's id or its secret; the id is named), `could not use the region` or `could not list the bucket`. Success says `reached the store with the access key and listed the root`, and names what is in force when the connection is not fully checked: `trust_server_certificate: true`, or an `http://` endpoint. A failure under `path_style: false` with an `endpoint` says that the bucket was asked for at a host name of its own, and that a store which takes it in the path needs `path_style: true`. A `root` that holds nothing passes: a bucket has no folders to be missing.
- **An `s3` source is given its keys and nothing else.** No profile, `AWS_…` variable, single sign-on, machine role or proxy variable is read, on any machine. A key the store refuses is not asked again in the run, as a refused login is not.
- **A file of an `s3` source is fetched as an `sftp` source's is,** whole, to a fetched copy, with the same three attempts and the same silent minute. The store is asked for the object by the ETag its listing gave: one replaced meanwhile fails the pipeline run with `extract_failed`, as a file that changed while it was fetched, and is not tried again. Scoot has the bytes checked against the checksum the store holds for the object; bytes that do not match fail the attempt, and after three the run. The S3 library's own retries are off, so three is the whole count, and none of its log lines reaches the run log.
- **The list of loaded files keeps an `s3` object's ETag** (`etag`), and a listing whose ETag differs from the one kept has moved, as one whose size or time differs has. The source's `host` in the record beside the list is the bucket and where it is, written as an address: `store.example:7070/example-archive` at a store, or `s3://example-archive` in S3 itself. For `sftp` and `ftp` it is `host:port`. On `s3` another bucket or another store is a move (`root_moved`), and `http://` to `https://` at the same host is not.
- **`settled_for` on an `s3` source** is warned of by `plan` and by each run with `settled_for_no_effect`: a listed object is finished, so the wait only delays the load. The files are still left until they have waited.
- **A file of an `sftp` or `ftp` source is fetched whole** to a fetched copy on scoot's machine, and the copy is what is read. A run fetches its whole file set before it reads any of it, so a connection lost while fetching fails the pipeline run before a row is read. The copies are in a folder of the run's own, `fetched-…` under `SCOOT_TEMP_DIR`, so `SCOOT_TEMP_DIR` needs room for the run's whole file set beside what DuckDB spills. They are deleted once the extract table is filled, and when the run fails or is cancelled.
- **On Linux only scoot's account can read the copies.** On Windows the folder has the permissions of the folder it is in, and scoot sets none of its own: where other accounts can read `SCOOT_TEMP_DIR`, they can read the copies while a run holds them. The default, under the user's own temp directory, is normally closed to other accounts but administrators. A folder such as `D:\scoot` may not be, so set its permissions before you name it.
- **A scoot that is killed deletes nothing, and the next fetch clears up after it.** Each `fetched-…` folder holds a file named `lock` that its process keeps locked, and the system gives the lock up when the process ends, however it ends. Before a run or a plan fetches, it removes every `fetched-…` folder under `SCOOT_TEMP_DIR` whose lock nobody holds, and no other file there. So a leftover folder stays until some scoot next fetches into the same `SCOOT_TEMP_DIR`, and may be deleted by hand before that if no scoot is running. The lock is the operating system's own (`flock` on Linux, `LockFileEx` on Windows); on a network file system it is as good as that file system's locks, so give `SCOOT_TEMP_DIR` a local disk.
- **Before it fetches, scoot adds up the listed sizes** of the files it is about to fetch and fails with `extract_failed` if they exceed the free space under `SCOOT_TEMP_DIR`. The message gives both numbers, and nothing was fetched. Another process can still fill the disk meanwhile, which fails the fetch. A disk whose free space cannot be read is fetched to.
- **A lost connection is retried:** up to three attempts at a data file, each on a new connection and from the file's first byte. A fetch during which no byte arrives for a minute counts as a lost connection, and so does a new connection that cannot be made. Each failed attempt that will be tried again logs `attempt_retried`, a warning that names the file and gives the attempt's cause; the third failure fails the pipeline run with `extract_failed`, and its message starts `after 3 attempts`. A login the server refuses is not asked again: the pipeline run fails, and the run's later pipelines on that source fail without connecting. Neither number is a setting.
- **A file that changes while it is fetched fails the pipeline run** with `extract_failed`, naming the file, before the target is touched, and is not retried: run again once the file is whole. Two things show it. The bytes that arrived are counted against the size the listing gave. Fewer may also mean that the transfer was cut short, which an `ftp` server does not always say: the message then names both, and running again cures both. And once the files are fetched scoot lists them again and compares each one's size and modified time with the first listing; a file that is gone from the second listing has changed too. Size and time are only ever compared between two listings of the server. From an `ftp` server without `MLSD` the time is to the minute at best, so a file written again within the minute at the same size is not noticed. A file that was written again after it was listed fails this way with or without `settled_for`. An upload that stands still throughout is not caught: `settled_for` is for that.
- **Cancelling** closes the connection under a fetch, and the run stops within the usual 5 seconds.
- **A fetched file is hashed as it arrives,** so it is read from the server once, and its fetched copy once. The check that a local file did not change while it was read is not made of a fetched file: the bytes hashed are the bytes read.
- **A host key mismatch** fails with `source_unreachable`, and the message shows the key the server presented and its type. A server whose owner changed its key, and a machine standing in for the server, look the same from here: ask the owner before you change `host_key`.
- **Connecting and logging in** have 30 seconds together. A listing during which the server sends nothing for a minute fails, as a lost connection does; a fetch is tried again.
- **A root that is gone when a run starts** fails each pipeline that reads it with `source_unreachable`, as a database that is down does. A folder under the root that cannot be listed is `source_metadata_failed`, and so is a folder the file pattern names that is not there, whatever `no_files` says; an `s3` source has no folders and cannot tell.
- **No matching file** fails the pipeline run with `no_matching_file`, and blocks it in `plan`. The message says how many names were listed, under which start of a name, and how many that fit the pattern were hidden or left out by `except`. A name's case counts on every machine. The message names the listed names that fit only when case is ignored. Where other files do match, such names are not read, and `plan` and the run warn with `file_name_case`, naming up to ten of them: rename them, or write the pattern as they are named. Only names in the folder the pattern's start is in are looked at; under a pattern that reads folders below its start, and on `s3`, only those that begin as the pattern does. A pipeline that declares `no_files: ok` succeeds instead: its closing line says that no data file matches, the target and its load state are as they were, and none is created. `plan --format json` then has the outcome `would_run` and a null `action`.
- **A name that can be read in two ways** fails the pipeline run with `ambiguous_file_name`, and blocks it in `plan`. The message names the first such data file and two readings of it, and counts the others.
- **A name part that does not fit its type** fails the pipeline run with `invalid_name_part`, and blocks it in `plan`, before any data file is read. The message names up to ten such files, each with the text and why it does not fit, and counts the others. Loaded files are held to it too, so a pipeline whose name part is given a type stops at an old name the type does not take. Correct the name, change the entry of the name part under `columns`, or leave the file out with `except`. A loaded file that is renamed is a new file, and an `append` pipeline loads it again.
- **A name the list of loaded files cannot hold** fails the pipeline run with `invalid_file_name`, and blocks it in `plan`, before any data file is read. That is a matching file whose name under the root is over 450 characters, ends in a space, which SQL Server does not tell from the name without it, or is not valid UTF-8. The message names up to ten such files, each with why, and counts the others. Rename the file, or leave it out with `except`.
- **The list of loaded files** is `_scoot.loaded_files`: a row for each data file a target's rows came from, with `project`, `target` (the three-part name in lower case), `file_name`, the `size_bytes` and `modified_at` (UTC) the file had when it was read (an `ftp` server without `MLSD` does not state its time zone, and its time is recorded as if it were UTC), the `sha256` of its bytes, the `rows_loaded` it gave the extract, and the `loaded_at`, `run_id` and `pipeline` of the pipeline run that loaded it. It is written in the commit that changes the target. `accepted` marks a file an operator recorded without loading it, `accepted_by` says who, and its `run_id` is NULL ([Loaded files by hand](#loaded-files-by-hand)). `etag` is an `s3` object's, and NULL for a file of any other source. `file_name` has a binary collation, so that a name's case counts: to join it to a column of another collation write `file_name COLLATE DATABASE_DEFAULT`. The list is load state: it is never pruned, and the run it names may no longer be in the run record.
- **Which files a run reads.** A `full` pipeline, and any `--full-refresh`, reads every matching file and replaces the target's list with them. An `append` pipeline leaves out each matching file whose name, size and modified time are in the list. One whose size or time has moved is read once more to hash it: with the bytes that were loaded it loads nothing and the list takes its new size and time, and with other bytes it is a changed file. The closing line counts the data files read and those left out as loaded, and `files_left_out` records the latter, with the files still settling.
- **Files still settling.** Under `settled_for` each of these leaves out a matching file that was modified more recently than that ([A file still being written](reference/file-patterns.md#a-file-still-being-written)). `plan` counts them and the closing line does, as in `2 new data files, 34 left out as loaded, 1 left as still settling`. Neither names them. Where nothing is left to read the pipeline run succeeds with the target as it was: `no settled data file: the 2 matching files are still settling`. A file that never settles is one something keeps writing to, or one dated ahead of the clock of the machine scoot runs on: compare the two. A file that was modified between the listing and the read fails the pipeline run with `extract_failed`, and the next run after it settles reads it. To load a file sooner, lower `settled_for` or take it out for one run.
- **A loaded file still settling holds what a run would replace:** its group under `group_replace`, and the whole target under `full` and in a full refresh. No file of what is held is read, the list keeps the file's record and the target its rows, and `plan` and the run warn with `held_while_settling`, naming up to ten such files and counting the new and changed files that wait with them. Those are counted among the files still settling. A run reads what was held once the files have gone unmodified for the settling time.
- **Which files a `group_replace` run reads.** Every matching file of each group that has a new or a changed file, and none of any other group ([Groups of files](reference/loaded-files.md#groups-of-files)). The closing line counts the new files, the changed files, the files read again with their group and the accepted files read with it apart, as in `1 new data file, 2 read again with their group, 34 left out as loaded`. Each file read has its row in the list written again, under this run.
- **Loaded files gone from a group that is read again** are warned of with the code `loaded_files_gone`, by `plan` and by the run before it reads a row. The message names up to ten, and gives the rows they gave as the list has them. Their rows leave the target with the group, and their records leave the list in the same commit. To keep the rows, put the files back before the run.
- **A loaded file that holds no row now,** under `group_replace`, takes the rows of its old bytes out of the target where every grouping column comes from the file's name. They are in the run's `rows_deleted` and in the closing line, as in `replaced 0 groups in dw.stg.sales: deleted 1,200 rows, inserted 0 rows`: the groups counted are those present in the extract, and such a file brings none. Where a column of the data or the sheet's name is in `group_by` as well, those rows stay, and `plan` and the run warn with the code `loaded_files_empty` and the names of up to ten such files. Run with `--full-refresh` to take the rows out: it fails on an empty extract where no matching file holds a row, and the warning says so. The run warns once, when it reads the file: later runs find it loaded and say nothing.
- **Loaded files gone under `--full-refresh`** are warned of with the same code, before the target is touched: the names of up to ten, and the rows they gave, which will not come back. Every other run of an `append`, `merge` or `group_replace` pipeline keeps them. A `full` pipeline is not warned of, since each of its runs loads only the files that match.
- **A `merge` or `group_replace` target with rows and no list** is not stopped: every matching file is new to it and is read, those files become the list, and `plan` and the run warn first (`loaded_files_missing`). The rows of other keys and other groups stay.
- **A list whose record cannot be read** stops every strategy but `full` with `load_state_damaged`. The way out under `merge` and `group_replace` is `--reread`, and under `append` `--full-refresh`. Each makes the list anew.
- **A new column** is added to the target by the next run that reads a file, and that run reads no file for it that it would not read anyway: the rows of the other loaded files stay NULL there. `plan` and the run warn with their number (`loaded_files_lack_column`). `--reread` fills them, and `--full-refresh` under `append`, which takes no reread.
- **A target that was dropped** while its list still names files a run loaded is loaded again under any strategy from every matching file, loaded or accepted, and the files read become the list. `plan` and the run warn first (`loaded_files_without_target`), with the loaded files that no longer match and the rows they gave, which will not come back.
- **A source that moved,** to another kind, host or root, is warned of with `root_moved` and both places. The run hashes every matching file once, whatever its size and time, and so does each `plan` before it, which from an `sftp` or `ftp` source means that it fetches them all: a file with the name and the bytes of a loaded file is still a loaded file. The first run that succeeds records the new place, though it may have nothing to load, and nothing is said again. Another `files` pattern or another name for the source is no move.
- **After a move, a loaded file under another name** stops an `append` pipeline with `loaded_file_renamed`, and blocks it in `plan`: it is what a move into other folders leaves, and its rows would load twice. The message gives both names. Give the file its old name back, or [accept it](#loaded-files-by-hand) under the new one. If its rows are to be loaded as well, as those of a daily file that did not change, leave it out with `except` for one run, which records the new place, and then take the `except` out. A loaded file with no rows stops nothing.
- **Files read another way than before,** because the `format`, its block or `columns` changed, are warned of with `reading_changed` by the next run that succeeds, and by no later one. The loaded files that run does not read keep the rows they were read with. To have them all read the new way, use `--reread`, or `--full-refresh` under `append`.
- **A changed file** fails an `append` pipeline run with `changed_file`, and blocks it in `plan`, before the target is touched. The message names up to ten such files. Nothing of the run's file set is loaded, the new files included. Put back the bytes that were loaded, or run with `--full-refresh`, which loads the target again from the files that match now. [`scoot files`](#a-changed-file) has two more ways out.
- **A changed file under `merge`** is read again whole, with the run's new files, and its rows replace those of their keys. The closing line counts it apart: `2 new data files, 1 changed, 33 left out as loaded`. Where the pipeline does not declare `duplicate_keys: newest`, the later read wins: `plan` and the run warn with the code `changed_file_read_again` and the files' names, and the closing line ends with a warning too. If the target held newer rows of those keys, they now have the file's values; the files that hold the newer rows put them back when they are read again (`scoot files forget`, then a run).
- **Rows left out by a file merge.** Under `duplicate_keys: newest` the closing line counts the rows it extracted and did not load: `left out 3 rows of a key that has a newer one` for the older rows of a key within the run's files, and `left out 2 rows whose key has a newer row in <target>` for rows older than what the target holds, as when an old file arrives late. Such a file is a loaded file from then on, and is not read again. The watermark of a file merge is only the age of a row: none is recorded, and `status` shows none.
- **One key in two files of one run** fails a `merge` that does not keep the newest row with `check_failed`, with the target untouched. The message names, for up to five keys, the two files the rows came from, or the one file that has both. Keep one row of each key in the files, name a key that tells them apart, or declare a `watermark` and `duplicate_keys: newest`. To name the files scoot loads the key columns of the extract a second time, into a table beside the load table that it drops with it, so the failure takes a little longer than the check.
- **A target with rows and no list** fails an `append` pipeline run with `loaded_files_missing`: scoot cannot tell which files the rows came from. It is what a target last loaded from a database leaves. `--full-refresh` loads it from the files that match now, and [`scoot files accept`](#a-target-whose-list-is-missing) makes the list without loading anything.
- **Parquet files that differ** fail the pipeline run with `files_differ`, and block it in `plan`, before any row is read. Scoot compares the footers of the run's files by column name, and the message names the first column that some file lacks or that two files state different types for, with those two files. A file whose footer cannot be read, one with a BSON column included, fails with `extract_failed` and is named, and so does one that has a column with the name of a [file column](reference/file-columns.md). A column of a type with no SQL Server type is `refused_type`. To compare the footers `plan` reads each file a run would read, unless the pipeline lists every column with a type: its header and `fetched` count those files and their bytes, as `compared`. From an `sftp` or `ftp` source each of those files is fetched whole for it, and the header says `fetched` where it says `read` of a local file.
- **`scoot preview <pipeline>`** shows what a pipeline would read from one data file against what it declares: each loaded column with where it was found and the type it lands as, each [file column](reference/file-columns.md) with what the file's name gives it, and the file's columns that are not loaded. For CSV it then shows [each record beside what it becomes](reference/previewing-a-data-file.md#preview-a-csv-file), the first 20 of them, the first N with `--records N` or every one with `--all-records`; the whole file is read and converted whatever is shown. For a workbook it goes through [each sheet row by row](reference/previewing-a-data-file.md#preview-a-workbook), saying what became of each row, with the values of its first 20 rows of data, or as `--records N` or `--all-records` says; `--table` shows the table instead, and the rows not read by reason, and a workbook whose pipeline lists no `columns` yet is shown as its stored cells, with `scoot suggest` named to draft them. For Parquet it shows each column's type in the file and reads no row, and with `--all-files` it compares the footers of every matching file and says where two differ. It reads the newest matching file, or the one `--file` names as scoot lists it under the root. What a run would fail on is given in the run's own words: a malformed record, a missing column, values that do not fit, a workbook that is encrypted, damaged or over a limit, with the sheet's name beside the part's, and any matching file whose name does not fit its name parts, whichever file is shown. The output holds values from the file. It needs the variables of the pipeline's source and no environment: it connects to no SQL Server and writes nothing. Of the project's files it needs the project file, the pipeline's own and its source's: a problem in one of those stops it (`invalid_project`), and a problem in another pipeline's file or another source's is passed over, as `validate` still reports it. `--format json` prints the same as one document; the text is no contract. It exits 0, 1 when it shows something a run would fail on, and 2 when there is nothing to preview (`preview_refused`): the pipeline reads no data file, no file matches, the source cannot be listed, or `--all-files` is given for CSV files or workbooks, which are not compared with each other. `--table` beside any format but Excel is a usage error. Every record shown is held in memory: a file of 1,000,000 records and 10 columns took 2.3 GB with every record shown, as `--all-records` now asks, and with `--records 5` 0.7 GB.
- **`scoot suggest <pipeline or file>`** prints a [draft of a workbook's declaration](reference/drafting-a-workbook.md) and then the preview of what a pipeline run would read through it. It is given a pipeline with a source, `files` and `format: excel`, whose newest matching workbook it drafts from, or the path of an `.xlsx` or `.xlsm` file, for which it needs no project. `--sheet NAME`, `--range CELLS` and `--header ROW` or `--header FIRST:LAST` say where the table is; `--records N`, `--all-records` and `--table` are preview's, but that the preview under a draft shows the first 10 rows of data and the last 5 of each sheet. The draft is a guess, made from the first 1,000 rows of each sheet that hold a cell, and the only one scoot makes: a run reads what is declared. Its `source`, `target` and `strategy` are blank, so `validate` refuses it as it stands. It writes no file, connects to no SQL Server, passes over the problems of other pipelines' and other sources' files as preview does, and for a pipeline needs the variables of its source, with that of its `excel.password` where the workbook is encrypted; an encrypted workbook given by its path is opened with `--password-env NAME`, the name of the environment variable that holds its password, which the draft then declares as `excel.password: {env: NAME}`, and is refused without it. The flag beside a pipeline is refused: a pipeline declares its own. The workbook is read twice, once for the guess and once for the preview, so from an `sftp` or `ftp` source it is fetched twice. The output holds values from the workbook. `--format json` prints the draft and its preview as one document; the text is no contract. It exits 0, 1 when the preview shows something a run through the draft would fail on or the draft cannot be read back as a pipeline file, and 2 when there is nothing to draft from (`suggest_refused`): the pipeline reads no workbooks, no file matches, the path is of no `.xlsx` or `.xlsm` file, the workbook cannot be opened, or no row of it looks like a header.
- **Loaded content under a new name** is loaded, and the run logs a warning with the code `same_content_loaded` and both names. So are two new files of one run that have the same bytes: both load, and the warning names the two. A file with no rows is passed over. `plan` does not look for it, and says so; only after a move, above, does it look, as the run does.
- **A file that changes while it is read** fails the pipeline run with `extract_failed`, naming the file with its size and modified time before and after. Scoot hashes each data file in one more read before its rows are read, and compares the two from before the hash to after the read. It is not retried.
- **What is listed.** Scoot lists the names that start as the file pattern does before its first wildcard or name part, and matches the rest itself. A pattern with a wildcard, a name part or `**` for a folder looks in every folder below that start, however deep, so a pattern that starts with one walks the whole root. No listing is cut short. A link to a folder is followed, but for one that leads back to a folder it is in.
- **Log lines.** The fetch of a run's file set from an `sftp` or `ftp` source logs `files_fetched` once it is whole, with the fields `files`, `bytes` and `duration_ms`; its time is part of the extract stage's. A file fetched while the file set was decided, for its hash or its footer, is counted and not fetched again. A failed attempt at a file's fetch that is tried again logs `attempt_retried`, a warning. Each data file read to its end logs `file_finished`, with the fields `file`, `rows`, `bytes` and `duration_ms`. It has also `rows_dropped`, the rows the pipeline's rules dropped, which is 0 for a CSV or a Parquet file, and for a workbook `dropped`, an object with the count for each rule: `blank`, `repeated_header`, `heading` where a column has `heading_in`, and `drop_rows: <text>` for each text of `drop_rows`, a rule that dropped nothing included, and `totals_row` where the totals row of an Excel table was dropped. The run record's `rows_dropped` is the total over the run's files; it holds no rule's name, since a rule's name holds the pipeline's text. It is logged for a file whose values did not fit too: the file was read to its end before the pipeline run failed.
- **A failure found only by reading a file** is `extract_failed`: a header that lacks a listed column, a row with too many or too few fields, a value that does not fit its column's type, a NULL in a column declared `nullable: false`. In a Parquet file a value fits when it converts, and such a NULL or a value too long for its column fails the check before writing (`check_failed`). So the same bad value has a code that goes by the format: for a NULL that may not be, or a value too long, in a CSV file or a workbook the code is `extract_failed`, and in a Parquet file `check_failed`. For a workbook it is also a sheet that is not found or not the only one that fits, a row without a column of `every_row_has`, a table whose `ends_at` is never found, an error cell, a formula with no saved value, and a file that is encrypted, cut short or no workbook; a value is then named by its sheet and its cell. The target is untouched. The message names the data file and, for a value, its record, the value, the declared type and, where one would have made it fit, the key to declare; it can hold data from the file, in the run's result and its log. The run record's `error_message`, which `status --run` shows, keeps each column's count and the places of its first values and none of the values. Of a merge that fails over its keys, such as one key on more than one row, it keeps how many keys, which columns are the key, and the rows and data files of up to five of them, and no key's value. Of a file that lacks a listed column it keeps the missing columns and how many columns the row taken for a header names, or in a workbook the number of the nearest row, and not the names: in a file that came without its header they are values. Of a header that two columns fit, that stands in another place than its entry says or that is a file column's name, it keeps the places and not the header. Of a Parquet file whose rows DuckDB cannot read it keeps the file's name and not DuckDB's words, which can quote a value. It names the cell of a damaged workbook and not what the cell holds. Every column of the whole file set is reported in the one message, each with its count and its first five values.
- **`plan --format json`** has a `files` object on each pipeline, `null` for a pipeline of any other source: `listed` and `matched`, the count `hidden` of names that fit the file pattern and start with `.` or `~$` or are in such a folder, which are not among the matched, the counts `settling` and `loaded` of matching files a run would leave out, `fetched` with its `files` and `bytes` and the counts `compared` and `hashed` of why they were read, and `file_set`, an entry for each data file a run would read with its `name`, its `reason` and its `name_parts`. `reason` is `new`, `changed` for a loaded file with other bytes, `group_read_again` for a loaded file read because its group is, `accepted` for an accepted file that a run would read, because it reads every matching file or the file's group, or `reread` for any other loaded file that a reread would read, changed or not. A plan loads no row of a data file, and reads one in a single case: under a `group_replace` that groups by more than the file's name gives, it looks for a first row in each changed file that gave rows before, to warn of one that holds none (`loaded_files_empty`). It has read that file's bytes already, to hash it, and its header says that a plan reads no row into a table. Under `--reread` nothing is hashed, and only the run warns. It reads the bytes of each loaded file whose size or modified time has moved, to hash it, and of every matching file after the source moved: `hashed` counts those files. It reads the footer of each Parquet file a run would read, unless every column is listed with a type: `compared` counts those. A file read for both is in both counts and once in `files`, and the plan's header gives the same counts. The text shows the counts, and for a pipeline marked `!` or `x` the first ten files; past ten it gives each name part's values with how many files have each.
- **The record.** `source_kind` is `local`, `sftp`, `ftp` or `s3`, `source_object` is empty, and `file_pattern` and the file counts are filled, as [`status --run`](#what-one-run-recorded) shows them.

### What is tested of file sources

Tested, in CI, on Linux and into SQL Server 2019: CSV files, Parquet files and workbooks from a `local` source, CSV files under every strategy. CSV files from OpenSSH's SFTP server, from the FTP server vsftpd (explicit TLS, implicit TLS and none) and from the S3-compatible store Versity Gateway over HTTP and HTTPS, each in a container, and Parquet files and workbooks from the SFTP server. The faults of a fetch (a lost connection, a silent server, a file that changes, too little disk) against a server in the tests' own process.

Not tested:

- **Amazon's S3, and the bucket in the host name.** Every `s3` test that reads a file runs against Versity Gateway in a container, with `endpoint` set and `path_style: true`: the bucket in the URL's path. The bucket in the host name, which is how Amazon's S3 is addressed and what a source file with no `endpoint` asks for, has never read a file, and nor has Amazon's S3 itself. Try such a source with `scoot doctor` and `scoot preview` before you rely on it.
- **An FTP server on IIS or in an appliance.** The form of its listing is tested from made-up lines. The container's server has no `MLSD`: that listing, and with it `settled_for` on an `ftp` source, is tested in CI against a server in the tests' own process, and was tried once by hand against pure-ftpd.
- **Most of Windows.** For every change `scoot.exe` loads CSV files and a workbook from a `local` root on the machine's own disk into SQL Server 2022, under `append`: only new files on a second run, names in subfolders and on paths with a space, and two runs at once, of which one loads. Not run through `scoot.exe`: a Parquet file, another strategy over data files, an encrypted workbook, an `sftp`, `ftp` or `s3` source, and a mapped or `\\server\share` root. The Go tests that need no server run on Windows besides: the readers of CSV files, Parquet files and workbooks, encrypted ones included, the faults of a fetch, and the lock of the fetched copies' folder, a killed process included.
- **Excel itself. Nothing has been opened in Excel** to compare [the number as shown](reference/workbooks.md#the-number-as-shown) with what Excel shows. Its expected texts are Excel's as the authors of another library recorded them in its tests, or worked out by hand from the rules. The reader of workbooks is compared cell by cell with an independent parser on 41 public workbooks, by hand and not in CI. A workbook from Google Sheets has not been tried.
- **A Parquet file written by Spark.** Files written by DuckDB are read in CI, and files written by pyarrow and pandas were loaded once, by hand.
- **The lock of the fetched copies' folder on a network file system,** and a private key's text carried to an `sftp` source through Airflow.

### Reading data files again

`scoot run --reread` reads every matching file of each selected `merge` and `group_replace` pipeline, whether it is loaded or not, and discards nothing. Use it after a column was added, after `format`, its block or `columns` changed, or when the target's rows were changed by hand.

- **It reads accepted files too,** which end as loaded files or fail the run. `plan` and the run warn first (`accepted_files_read`).
- **A file still settling is left,** as by any run.
- **Under `merge` a file that is gone keeps its rows and its place in the list.** Under `group_replace` it leaves the group with its rows when another file of the group is read, and the run warns first (`loaded_files_gone`).
- **All matching files are one extract.** Under a `merge` one key in two of them fails the run with `check_failed`, though each file loaded on a day of its own: a pipeline whose files repeat keys needs [`duplicate_keys: newest`](reference/loaded-files.md#a-merge-over-data-files) before it can be reread.
- **The closing line** counts them apart: `1 new data file, 35 reread, 0 left out as loaded`.
- **An `append` pipeline is refused.** `--full-refresh` is what loads its files again, and only those that are still there.

### Loaded files by hand

`scoot files` shows a target's list of loaded files and changes it by hand. Each command is for one pipeline, named right after it, in one environment, and takes `--environment` and `--project-dir` as `run` does.

| Command | Does |
|---|---|
| `scoot files list <pipeline>` | Shows the loaded files, or with `--file` some of them. It reads scoot's records only, and needs neither the source nor its variables |
| `scoot files forget <pipeline> --file <name>` | Takes files out of the list, so that the next run treats them as new. It reads and writes scoot's records only |
| `scoot files accept <pipeline> --file <name>` | Records matching files as loaded without loading them, with who did it and when. It connects to the source and reads each file once, to hash it. A file whose name the list cannot hold (over 450 characters, ending in a space, or not valid UTF-8) is refused before any is read, as a run refuses it |

- **`--file` takes exact names or file patterns,** one or more. A name is written as the list shows it, from the source's root. Put a pattern in quotes, or the shell may expand it: `--file 'in/2026-11-*.csv'`. A value that is the exact name of a file is that file, whatever characters it holds. A pattern given here also takes a name that starts with `.` or `~$`.
- **`forget` and `accept` need `--file`,** and never ask for confirmation. `--dry-run` prints what they would change and writes nothing; `accept --dry-run` still reads the files to hash them.
- **A value that picks no file refuses the whole command** (`files_refused`, exit 2) with nothing changed. For `forget` it must pick a file of the list. For `accept` it must pick a matching file as the source is now, by the pipeline's `files` and `except`. `list` shows nothing for it and exits 0.
- **Neither touches the target.** `forget` leaves the rows a file gave where they are, and `accept` loads none.
- **They take the target's lock,** as a pipeline run does, and do not wait for it: while a run is loading the target they stop with `target_lock_held` and exit 2, and a run that starts while they write fails with the same code. `list` and `--dry-run` take no lock.
- **They migrate nothing.** In an environment with no state schema, or an older one, `accept` stops with `state_schema_older`: the next run creates or migrates it.
- **A commit that gives no answer** stops with `state_unwritable`, and the message says that the change may have landed: `scoot files list` shows whether it did.
- **`list --format json`** has `project`, `environment`, `pipeline`, `target`, `state_schema_exists`, `list_exists` (`false` where the target has no list, which is not a list with no file in it), `damaged` (why the load state cannot be read, else `null`) and `files`. Each file has the columns of `_scoot.loaded_files` under their own names, with times in UTC, and `null` where the column is NULL.

#### A broken file

A data file that cannot be read stops its pipeline on every run, and the files that came with it wait too. To go on without it:

```sh
scoot files accept orders --file in/orders-2026-11-03.csv
scoot run --select orders
```

**The accepted file is left out as a loaded file is, and a later change to it is noticed.** When its supplier sends it again under the same name it is a changed file, and stops an `append` pipeline. Then forget it, and the next run loads it: it gave the target no rows, so none is there twice.

**An acceptance does not survive a run that reads every matching file:** any run of a `full` pipeline, and `--full-refresh` or `--reread` of any other. Such a run reads the accepted files too, and one that still cannot be read fails it with the target untouched. `plan` and the run warn first with their number (`accepted_files_read`). After a success the files it read are loaded files like any other.

**Under `group_replace` an accepted file is read when its group is read again,** with the same warning and the same end. Until another file of its group is new or changed it is left out.

#### A changed file

Under `append` a changed file stops the pipeline, because the rows of its old bytes are in the target. Beside the two ways out above:

- **`scoot files accept` records the bytes it has now,** and loads nothing: the target keeps the rows of the old bytes, and the row in the list keeps their number in `rows_loaded`. Use it when the change does not matter.
- **`scoot files forget` loads the file again whole,** beside the rows it gave before. Delete those from the target first, or they are there twice.

#### A file to load again

**Under `group_replace`** forgetting one file of a group is enough to have the whole group read again and replaced by the next run, with no row there twice.

`forget` is for a file whose rows are gone from the target, or were never right. **Under `append` the rows of a forgotten file stay in the target, and the next run loads the file beside them.** The command says how many there are. A file that no longer matches cannot be loaded again: forgetting it only takes its row out of the list.

#### A target whose list is missing

Under `append`, `loaded_files_missing` stops a target that has rows and no list. If you know which files its rows came from, accept them, all in one command or in several before the next run:

```sh
scoot files accept orders --file 'in/2026-10-*.csv' 'in/2026-11-0?.csv'
scoot plan --select orders
```

The first acceptance makes the list, and the pipeline is no longer stopped: **every matching file you left out is new to the next run.** `plan` shows which those are.

## What you may rely on

**Stable contracts** (fields and values may be added; none is renamed or removed without a new engine version: a minor version before 1.0 and a major one after, with the change listed in the release notes):

- the **exit codes**: 0 did its job and found nothing bad (a `run` where every pipeline is skipped included); 1 did its job and reports a problem (a failed pipeline run, a blocked plan, a validation problem, a failed check); 2 could not do its job (a usage error or any engine error); 130 and 143 for SIGINT and SIGTERM. The highest applies;
- the **`--format json`** documents of `plan`, `status`, `files list`, `doctor` and `validate`;
- the **JSON log lines** (`--log-format json` or `SCOOT_LOG_FORMAT=json`): the field names `time`, `level`, `msg`, `run_id`, `event`, and where they apply `pipeline`, `stage`, `rows`, `duration_ms`, `file`, `bytes`, `code` (on a warning that has one), `outcome`, `counts` (on the line that ends a run: `succeeded`, `failed`, `skipped`, `interrupted`, `not_started`), `error`, and every `event` value;
- every **code set**: block, skip, warning, action, error and check codes.

A pipeline's error carries SQL Server's number in `sql_error_number` when SQL Server refused a statement, a bulk copy of the load included.

**Not stable: every text form** (the `plan` table, `status` rows, what `files` prints, `doctor` and `validate` lines, text log lines). **Do not parse them.** Read `--format json`, the JSON log or the exit code.

Output streams: stdout carries only a command's result; stderr carries the log and errors. `run` has no result document: everything it prints is a log line on stderr, ending with a closing line that names the run id and outcome. With `--format json`, exit 0 or 1 means the document is complete and exit 2 means stdout is empty.

Secrets: before any line is written, on both streams, every occurrence of the value of a variable referenced by a secret key is replaced with `***`, but only for values of 6 characters or more. The secret keys are `password`, of an environment, of a source and of a pipeline's `excel` block (the password of an encrypted workbook), and, on an `sftp` source, `private_key` and `private_key_passphrase`. On an `s3` source they are `secret_access_key` and `session_token`; `access_key_id` is not one, and is printed as a `user` is. A value of many lines is replaced as its whole text and as each of its lines of 6 characters or more. `doctor` warns (`short_password`, naming the variable) when one is shorter.

## The checks before a first run

`scoot doctor` is read-only and runs every check it can, even after one fails: the engine and DuckDB versions, the CA bundle, the temp directory, the memory limit, every referenced variable, the environment's connection, the state schema, each database, the right to create schemas, and every source. A warning (an orphan load table or key table, a target whose pipeline is gone) never changes its exit code. When `doctor` cannot list a database's load tables it says so in a warning of its own (`load_tables_unread`): no orphan load table is reported for that database then, and there may be one. In the same way, when it cannot read the managed targets from `_scoot` it says so (`targets_unread`): no `target_without_pipeline` is reported then, and there may be a target without a pipeline. `plan` needs read-only credentials for the environment, including the `_scoot` schema, and for each source.

Every driver is compiled into scoot, so `doctor` always tries the environment and every source whose variables are set.

For an SSAS source, `doctor` looks the instance up when the source names one, logs in and runs one fixed statement, `EVALUATE ROW("ok", 1)`. It never sends a pipeline's own statement. Its message says which step failed: the SQL Server Browser, the instance, the login or the database. A run that fails at the same step says the same.

For a `local` file source, `doctor` checks that the root exists, is a folder and can be listed, and opens no data file. For an `sftp` source it connects, logs in and lists the root, and fetches nothing ([File sources](#file-sources)). For an `ftp` source it does the same, and says whether the server offers `MLSD`. For an `s3` source it lists the root with the source's keys, and fetches nothing.

Scoot never creates a database: create each one a project writes to first. It creates the `_scoot` schema, and any schema a target needs when `create_schemas` is true.
