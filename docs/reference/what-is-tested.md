# What is tested

For anyone who must know what they may rely on: each statement of what scoot was and was not tested against, under the key or the subject it concerns.

## `encrypt: strict`

Of [Encrypting a SQL Server connection](sqlserver-encryption.md):

- `strict` is tested against SQL Server 2022 on Windows only: SQL Server 2017, 2019 and 2022 on Linux refuse it.

## An SSAS source

Of [An SSAS source](ssas-source.md):

- It was tested against SSAS 2022 only.

## The number as shown

Of [The number as shown](workbooks.md#the-number-as-shown):

- **None of this has been compared with Excel itself yet:** the texts scoot is held to are Excel's as the authors of another library recorded them, and cases worked out by hand from the rules. [What is tested](#what-is-tested-of-file-sources).

## Parquet files

Of [Parquet files](parquet-files.md):

- Not tested: a Parquet file loaded by `scoot.exe`. Files written by DuckDB and by Spark 4.3.0 are read in the tests, on Windows too, and files written by pyarrow and pandas were loaded once, by hand. [What is tested of file sources](#what-is-tested-of-file-sources).

## The Windows binary

Of [The binary](../how-to/install-scoot.md#the-binary):

- **What is tested on Windows.** Windows is proven by one pipeline from SQL Server and a few over data files: every release's `scoot.exe` runs them against SQL Server 2022 before it is published. The Windows binary's Oracle read is untested on Windows, and no SSAS pipeline has been run through it. Oracle, SQL Server 2019 and 2017 and the crash-safety tests run on Linux only. Of the pipelines that read data files, those over CSV files and a workbook on the machine's own disk are run through it for every change but one to documents alone: [What is tested of file sources](#what-is-tested-of-file-sources).

## A connection to SQL Server over TLS

Of [Connect to a SQL Server whose certificate is refused](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md):

- Tested in CI on SQL Server 2019: a load under `encrypt: disable`, `encrypt: optional`, `tls_min` and `server_certificate`; on SQL Server 2017, as a source: `certificate`; on SQL Server 2022 on Windows with a security update (KB5136059), as the environment and a source: a load under `encrypt: strict` with `certificate`. `encrypt: strict` is not tested on Linux, where SQL Server 2017, 2019 and 2022 refuse it. Not tested: `tls_min` against a server that offers TLS 1.3 or that agrees a version below 1.2. `tls_min` above the server's is tested against a stand-in, since a real SQL Server 2019 on Linux may end other sessions after it.
- SQL Server 2017 is tested as a source, in CI.
- A chain with an intermediate CA, an expired or wildcard certificate and SQL Server 2016 as the server have not been tested.
- Where the how-to page itself was followed, and what of it was not run: [its row](#the-how-to-pages).

## Operating an Oracle source

Of [Operating an Oracle source](operating-an-oracle-source.md):

- Tested: Oracle XE 21, in CI. By hand, and not by CI: the read of every mapped type on an Oracle whose character set is not UTF-8, and a connect and the same read on one unpatched Oracle 19c. No 19c gates a release.
- Encryption, tested on XE 21 in CI, with the server at its defaults: `tcps` with `SSL_CERT_FILE`, `trust_server_certificate`, `wallet`, and each native level over TCP and over TCPS. By hand, once, on the unpatched 19c: the three TCPS settings, `data_integrity` on its own and the `ORA-12660` refusal work. Not tested: a patched 19c, release 23 over TCPS, a client key in a wallet (mutual TLS), an expired certificate, and `native_encryption: rejected` against a 19c that asks for native encryption.
- [Connect to Oracle over TCPS](../how-to/connect-to-oracle-over-tcps.md) was followed on XE 21 and on Oracle Free 26ai: [its row](#the-how-to-pages).

## Operating a SQL Server source

Of [Operating a SQL Server source](operating-a-sqlserver-source.md):

- Tested: SQL Server 2019 and 2017, in CI. Not tested: a locked or expired login, a table the account has no privilege on, and a server whose messages are not in English.

## The environment's connections

Of [The environment's connections](environment-connections.md):

- Tested: SQL Server 2019, in CI; a load table made and loaded through the driver, on SQL Server 2019 and 2017. Not tested: a lock held for an hour over a real network, and a server whose messages are not in English.

## What is tested of file sources

Of [Operating file sources](operating-file-sources.md):

Tested, in CI, on Linux and into SQL Server 2019: CSV files, Parquet files and workbooks from a `local` source, CSV files under every strategy. CSV files from OpenSSH's SFTP server, from the FTP server vsftpd (explicit TLS, implicit TLS and none) and from the S3-compatible store Versity Gateway over HTTP and HTTPS, each in a container, and Parquet files and workbooks from the SFTP server. The faults of a fetch (a lost connection, a silent server, a file that changes, too little disk) against a server in the tests' own process.

Not tested:

- **Amazon's S3, and the bucket in the host name.** Every `s3` test that reads a file runs against Versity Gateway in a container, with `endpoint` set and `path_style: true`: the bucket in the URL's path. The bucket in the host name, which is how Amazon's S3 is addressed and what a source file with no `endpoint` asks for, has never read a file, and nor has Amazon's S3 itself. Try such a source with `scoot doctor` and `scoot preview` before you rely on it.
- **An FTP server on IIS or in an appliance.** The form of its listing is tested from made-up lines. The container's server has no `MLSD`: that listing, and with it `settled_for` on an `ftp` source, is tested in CI against a server in the tests' own process, and was tried once by hand against pure-ftpd.
- **Most of Windows.** For every change but one to documents alone, `scoot.exe` loads CSV files and a workbook from a `local` root on the machine's own disk into SQL Server 2022, under `append`: only new files on a second run, names in subfolders and on paths with a space, and two runs at once, of which one loads. Not run through `scoot.exe`: a Parquet file, another strategy over data files, an encrypted workbook, an `sftp`, `ftp` or `s3` source, and a mapped or `\\server\share` root. The Go tests that need no server run on Windows besides: the readers of CSV files, Parquet files and workbooks, encrypted ones included, the faults of a fetch, and the lock of the fetched copies' folder, a killed process included.
- **Excel itself. Nothing has been opened in Excel** to compare [the number as shown](workbooks.md#the-number-as-shown) with what Excel shows. Its expected texts are Excel's as the authors of another library recorded them in its tests, or worked out by hand from the rules. The reader of workbooks is compared cell by cell with an independent parser on 41 public workbooks, by hand and not in CI. A workbook from Google Sheets has not been tried.
- **A Parquet file written by a Spark other than 4.3.0, or by another writer.** Files written by DuckDB and by Spark 4.3.0 are read in CI, and files written by pyarrow and pandas were loaded once, by hand. Those written by Spark hold every type of [the type table](parquet-files.md) it can write, with timestamps as INT96, microseconds and milliseconds, and decimals in both of its forms; the reader's tests read them on Linux and on Windows, and two are loaded into SQL Server 2019. A timestamp stated by converted type only, as an old Spark writes it, is tested with a made-up footer that holds no row.
- **The lock of the fetched copies' folder on a network file system,** and a private key's text carried to an `sftp` source through Airflow.

## Calling scoot from Airflow

Of [Call scoot from Airflow](../how-to/call-scoot-from-airflow.md):

- **Tried:** the page's DAG file ran under Airflow 3.1.7 with provider 4.5.2 on 29 December 2026 (`infra/airflow/`): the image through the `DockerOperator`, the project as a bind mount, every connection value from a Connection, and `{{ run_id }}` as the run key, loading from an Oracle and a SQL Server source. A retry skipped the pipeline that had succeeded and loaded the one that had failed, and a task marked failed while it ran was stopped with SIGTERM and recorded as `interrupted`.
- **Not verified:** how the Airflow UI renders a container line that is itself JSON, an Airflow that does not itself run in a container, and a stop that takes scoot's whole 7 seconds under Airflow.

## Stated inside a sentence of another page

A statement that stands inside a sentence about something else stays in its sentence, on its page. Each is quoted here as it stands there:

- "whether a job object's limit counts was not tested", on [The variables scoot reads](variables.md#working-data).
- "A run that holds its lock for hours, over a real network, has not been tested.", on [The environment's connections](environment-connections.md#verifying-tcp-keep-alive).
- "Seen with CU32 on Linux; not tried on Windows or on another version.", on [The environment's connections](environment-connections.md).
- "a locked or expired login (18486, 18487, 18488, not tested)", on [Operating a SQL Server source](operating-a-sqlserver-source.md).
- "With a read-only account the server itself refused every lasting change tried", on [An SSAS source](ssas-source.md#the-account).
- "One refusal was met there, on the Adventure Works sample", on [The statement of an SSAS pipeline](ssas-statements.md#what-an-mdx-author-meets).
- "On the generated workbooks scoot is tested with, about half the drafts of a sheet table read it wrongly.", on [Drafting a pipeline for a workbook](drafting-a-workbook.md).
- "**What was not measured:** scoot on the target's own server or beside it, which spares `full` one of its two crossings, a table larger than these, a target whose index starts with another column, and a watermark column on Oracle that can be NULL.", on [Choosing a strategy](../explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it).

## The tutorial

| Page | Run |
|---|---|
| [Load your first CSV file](../tutorials/load-your-first-csv-file.md) | Walked on 29 December 2026 on the dev machine (Linux), with an image built from the branch and stamped 0.3.0, since 0.3.0 was not published, and the SQL Server 2022 container the page starts. A database test of scoot's runs the page's commands on the page's project and holds the output the page shows. Read cold twice on 30 December 2026, in the same place. The page's `docker rm -f scoot-tutorial-sql`, for a container name already in use, was run that day on a container left from an earlier walk, and removed it. Not run: the pull of the image, macOS, Docker Desktop and PowerShell |

## Windows authentication

Of [How scoot logs in](project-file.md#how-scoot-logs-in):

- Tested in CI, for every change but one to documents alone, and for every release: one pipeline through `scoot.exe` against SQL Server 2022 on the same Windows machine, with `authentication: windows` on the environment and, from a variable, on the SQL Server source. The account is a local account of that machine, which is an administrator of the server. `doctor`'s two lines, and what a connection to a database that is not there says, are tested there too. So is that a wrong password under `authentication: password` is refused, and scoot does not then log in as the account, which has a login on that server. `doctor` connects the project that `scoot init --windows-auth` writes, with nothing in it changed and the server's CA in `SSL_CERT_FILE`; one with a password login has not been connected as `init` writes it.
- Tested on Linux: what `validate` refuses, which variables are needed, and that the Linux binary refuses at connect.
- Not tested: a domain account, Kerberos, a server on another machine than scoot, a group that gives the account its login, an account that has no login at all, an account from a domain the server does not trust, and a scheduled task or a service as the account. Nor were these seen: a login that a server refuses for a Windows account, whose words are held on made-up errors alone; a login that Windows itself could not make, the same; a database that is there and closed to the account; and whether Windows chose NTLM or Kerberos for the login. `CREATE LOGIN … FROM WINDOWS`, the statement that makes the login, is run there for a local account, the one below.

### A Windows account given with its password

Of a `user` with a backslash, `DOMAIN\name`, which is a Windows account and not Windows authentication:

- Tested in CI, for every change but one to documents alone, and for every release, on the same Windows machine as above and with a local account of it: one pipeline through `scoot.exe` whose environment logs in so, and one whose SQL Server source does, over NTLM. `doctor`'s two lines are tested there, and so is what a wrong password (error 18452) and an account with no login on the server (error 18456) are told, on the environment and on the source.
- Tested there too: the NTLM login that the Linux binary and the image send, which the driver makes with code of its own. SQL Server 2022 on Windows took it for the local account. The driver made it on that same Windows machine, without scoot: it was not sent from a Linux machine.
- Tested on Linux: that such a user is sent as a Windows account and not as a SQL login, what a server that cannot check it answers, and that a run then asks that source once. SQL Server in a container takes no such login.
- Not tested: NTLM from Linux, which is a login made by the Linux binary or the image themselves; a domain account; a domain with NTLM switched off; a server on another machine than scoot; Kerberos; and a name or a password with characters outside ASCII.

## The how-to pages

Each how-to page was followed against real servers, and its row says which.

- `target`, `mssql` and `oracle` are the maintainers' three dev servers, virtual machines kept for trying scoot with its source on another server than its target. `target` and `mssql` run SQL Server 2022, and `oracle` runs Oracle Free 26ai.
- The dev machine's containers are the databases and file servers of scoot's test suite, on the machine scoot ran on: SQL Server 2019 unless the row names another, Oracle XE 21, and the SFTP, FTP and S3 servers a row names.
- The SSAS VM is a Windows machine with SSAS 2022, which has a Tabular and a Multidimensional model of the Adventure Works warehouse.

The output a page shows is from those runs, with the page's own names in place of theirs: the database, the host and the login are the ones the page's files give, and nothing else of a line is changed.

Seven pages were read cold on 30 December 2026, each by a reader who had the pages and nothing else: the tutorial, and the how-to pages for a folder of CSV files, a workbook, a broken or changed data file, Oracle over TCPS, changed rows and Airflow. The first four were read on the dev machine's containers, with SQL Server 2022, and the last three with `target`, `mssql` and `oracle`, the Oracle page's TCPS steps on the dev machine's container Oracle.

What those reads corrected on a page, and the output that came with it, was run that day in the same places, with an image built from the branch. The clauses added to those pages and to Install scoot after the reads were run that day on the dev machine's containers. The rows keep the date of each page's first run.

The same seven pages were read cold again on 1 January 2027, in the same places, with an image built from the commit of 0.3.1, and every reader reached its page's end. Two reads corrected a page: the page for a broken or changed data file now says that a target with no `source_file` column gets it from the next run, with a warning, and the Oracle page no longer says where in the refusal `permission denied` stands. Neither corrected page was read again by a new reader.

| Page | Run |
|---|---|
| [Install scoot](../how-to/install-scoot.md) | On 29 December 2026, on the dev machine (Ubuntu, glibc 2.39), with an image built from the branch and stamped 0.3.0, since 0.3.0 was not published: the image saved and loaded, the Linux archive packed from that image, checked and unpacked, and `doctor` and a run from the image and from the binary, reading `mssql` and `oracle` into `target`. The pull from the registry, the sums and the archive were followed with the published v0.1.0. On 31 December 2026, with the published v0.3.0 on the same machine: the pull, with no login to the registry, `doctor` from the image, the image saved and loaded, which answered `Loaded image:` with the page's name, and the Linux archive checked against its sum, unpacked and asked for its version. That day `scoot init` was run too, with a binary built from the branch and stamped 0.3.1, and `validate` and `doctor` on what it wrote: `validate` passed, and `doctor` failed on the certificate of the SQL Server at `localhost`: that project did not connect. On 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published: the image saved and loaded, the binary taken out of it, `init` from the binary and through the image, which wrote the project into the mounted folder with the caller's ownership, and the checks and a run reading `mssql` and `oracle` into `target`. Not run that day: the pull, the download and its sums. CI has the image read a `scoot.env` in the mounted project, and stop at one that it cannot read. Not run: `SSL_CERT_FILE` in that file, which the image's own value wins over, and the steps on Windows |
| [Connect to a SQL Server whose certificate is refused](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md) | Run on 29 December 2026, in two places. On `mssql` and `target`, which present certificates SQL Server made for itself: the refusal, `trust_server_certificate`, the refusals of `encrypt: disable`, `encrypt: strict` and `tls_min: 1.3`, and the load. On the dev machine's containers, a SQL Server 2017 whose certificate a private CA signed and a SQL Server 2019: `SSL_CERT_FILE` with the image and with the binary, `certificate`, `host_name_in_certificate`, `server_certificate` and the load. Not run: Windows, a derived image, a certificate with only a common name, and SQL Server 2022 as first released. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, in the same two places: the same, and a certificate with only a common name, which was refused as the page says |
| [Log in to SQL Server with Windows authentication](../how-to/log-in-to-sql-server-with-windows-authentication.md) | Not followed by hand: the maintainers have no Windows machine in a domain. Its keys and its two `doctor` lines are what the Windows job of CI runs for every change but one to documents alone, with a local account against SQL Server 2022 on the same machine: [Windows authentication](#windows-authentication). The lines the page shows are scoot's words with the page's names, and were not taken from a run. Its section for Linux was not followed either: no login of a Windows account from a Linux machine has been made ([A Windows account given with its password](#a-windows-account-given-with-its-password)). Not run: a domain account, a scheduled task, and each row of the page's table of failures but the Linux binary's and that of `Cannot open database`, which the job meets for a database that is not there. Not followed for 0.3.2, as before, for want of a Windows machine with an account that has a login on a SQL Server, and the Windows job's tests of issue 519 stand in for its new section, [Use a Windows account from Linux](../how-to/log-in-to-sql-server-with-windows-authentication.md#use-a-windows-account-from-linux), though none of them logs in from a Linux machine |
| [Connect to Oracle over TCPS](../how-to/connect-to-oracle-over-tcps.md) | Run on 29 December 2026, in two places, because `oracle` has no TCPS address. On the dev machine's container Oracle XE 21, every step over TCPS: the CA in `SSL_CERT_FILE` and in a wallet, each refusal of the table, `trust_server_certificate` and the load. On `oracle` (Oracle Free 26ai, which requires native encryption): `tcps: true` at the TCP port, a port nothing answers at, the native levels, `ORA-12660` and the load over TCP. Not run: a certificate with only a common name. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, in the same two places: the same, but that the certificate with only a common name was presented by a TLS proxy in front of the container Oracle. A host that does not answer said `i/o timeout` in about one try in ten, where the page says `the server did not answer within 30s`: issue 533 |
| [Load a folder of CSV files, each once](../how-to/load-a-folder-of-csv-files-each-once.md) | Followed in full on the dev machine's containers, 29 December 2026: a `local` folder into SQL Server 2019 |
| [Load a workbook](../how-to/load-a-workbook.md) | Followed in full on the dev machine's containers, 29 December 2026: a `local` folder into SQL Server 2019 |
| [Load an encrypted workbook](../how-to/load-an-encrypted-workbook.md) | Followed in full on the dev machine's containers, 29 December 2026: a `local` folder into SQL Server 2019. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, on the same containers: the same |
| [Read data files from SFTP, FTP or S3](../how-to/read-data-files-from-sftp-ftp-or-s3.md) | Followed in full on the dev machine's containers, 29 December 2026: OpenSSH's SFTP server, vsftpd over explicit TLS and Versity Gateway over HTTPS, into SQL Server 2019. Not run against Amazon's S3. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, on the same containers: the same. Followed again on 1 January 2027, with an image built from the commit of 0.3.2 and stamped so, since 0.3.2 was not published, on the same containers: the same, and each file from vsftpd, whose size the FTP driver now asks for before a fetch, was fetched once and whole |
| [Load only changed rows](../how-to/load-only-changed-rows.md) | Followed in full on 29 December 2026, from the dev server `mssql` into `target`. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, from `mssql` into `target`: the same, with the changed row and the late row made on a copy of the table |
| [Find and load the rows a merge missed](../how-to/find-and-load-the-rows-a-merge-missed.md) | Followed in full on 29 December 2026, from the dev server `oracle` into `target`. Not run: a reread for a record that cannot be read or for a key written in another way. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, from a copy of the tables on `oracle` into `target`: the same |
| [Recover from a failed or interrupted run](../how-to/recover-from-a-failed-run.md) | Run on 29 December 2026, from the dev servers `mssql` and `oracle` into `target`: a run that failed on a refused login, a run stopped by SIGINT, and the retry of each under its run key. Run again on 31 December 2026, from `mssql` into `target`, with an image built from the commit of the release: the same, and a run stopped by SIGINT and by SIGTERM while it extracted, loaded and applied 7.3 million rows, the run straight after it, which failed with `target_lock_held`, a leftover load table that the next run dropped, and four stops with the server silent. Not run: Windows, and `outcome_unknown` (a database test of scoot's holds that its record is left `running` and that the next run loads). Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, from `mssql` and `oracle` into `target`: the refused login, the run stopped by SIGINT and the retry of each. Followed again on 1 January 2027, with an image built from the commit of 0.3.2 and stamped so, since 0.3.2 was not published, from `mssql` and `oracle` into `target`: the refused login, the run stopped by SIGINT and the retry of each; then, from `mssql` into `target` with a table of 7.3 million rows, ten stops by SIGINT and SIGTERM during extract, load and apply with the server answering, which took 0.3 to 1.4 seconds from the signal to the container's exit, and seventeen with the server silent, behind a paused relay or with the container cut from its network, which took 7.2 to 7.5 seconds during extract and load and 4.7 to 4.9 during apply, each exiting 143 before `docker stop`'s kill; the run straight after a stop, which failed with `target_lock_held`; and the later run that marked the rows left `running` and dropped the leftover load table. With the network cut during apply, SQL Server held the stopped run's transaction and the target's lock for 16 minutes after scoot had exited, measured once |
| [Get past a broken or changed data file](../how-to/get-past-a-broken-or-changed-data-file.md) | Each `append` case followed on the dev machine's containers, 29 December 2026: a `local` folder into SQL Server 2019. Not run: the statements about `full`, `--full-refresh`, `--reread` and `group_replace`. Followed again on 1 January 2027, with an image built from the commit of 0.3.2 and stamped so, since 0.3.2 was not published, on the dev machine's containers, a `local` folder into SQL Server 2019: each `append` case again, and with it a file that scoot loaded with a header alone and that came again with rows (`plan` gave it the reason `new` and the run loaded it with no stop and no warning), an accepted file with no rows recorded that came again (`changed_file`, "when it was accepted"), and a file forgotten with its rows left that came back first with no rows and then with rows (loaded beside the old rows). Not run: the statements about `full`, `--full-refresh`, `--reread` and `group_replace` |
| [Find out why a pipeline began to fail](../how-to/find-out-why-a-pipeline-began-to-fail.md) | Followed in full on 29 December 2026, from the dev server `oracle` into `target`, but for a fingerprint that an older engine did not record. Followed again on 31 December 2026, from `mssql` into `target`, with an image built from the commit of the release, but for the same. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, from `mssql` into `target`: the same, and the fingerprint that an older engine did not record, with a success that the image of v0.1.0 recorded |
| [Repair a collation changed by hand](../how-to/repair-a-collation-changed-by-hand.md) | Followed in full on 29 December 2026, from the dev server `oracle` into `target`. The messages shown, and their statements run as printed, are of 30 December 2026 on the dev machine's containers, on SQL Server 2019: for a plain column, for a merge's key in the clustered index, for a `full` run's column in it, after which the run kept the table and its grants, and for a database whose default was changed. After a unique index, or none, the run replaced the table. Followed again in full on 31 December 2026, from `oracle` into `target`, on SQL Server 2022, with an image built from the commit of the release: the same messages, each statement run as printed, and a run that replaces the table for another change, a clustered index added to a `full` pipeline. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, from `oracle` into `target` and on the containers' SQL Server 2019: the same messages |
| [Read an SSAS model in chunks](../how-to/read-an-ssas-model-in-chunks.md) | Run on 29 December 2026 against the SSAS VM's Tabular model of the Adventure Works warehouse (SSAS 2022), into `target`: the page's DAX statement in five chunks, one year alone, the values from a values statement, `chunk_connections: 2` and a chunk with no row. Not run: an MDX statement, the Multidimensional model, a chunk that fails, and an account that is not an administrator. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, against the same model into `target`: the same |
| [Upgrade scoot](../how-to/upgrade-scoot.md) | On 29 December 2026, from the published image of v0.1.0 to an image built from the branch and stamped 0.3.0, reading `mssql` and `oracle` into `target`: every step, with the first run on the new engine made by hand, and the refusals `state_schema_older`, `state_schema_newer` and `engine_version_mismatch` of the new engine. The old engine's `engine_version_mismatch` for a project already at 0.3.0 was run with the published image and no server. Not run: an upgrade while a run is going, the binary, a first run that a scheduler starts, and the first run on a large run record, whose figures are a development machine's. Followed again on 31 December 2026 in the same places, with an image built from the commit of the release. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, from the published image of v0.1.0, reading `mssql` and `oracle` into `target`: every step and the four refusals |
| [Call scoot from Airflow](../how-to/call-scoot-from-airflow.md) | On 29 December 2026, on the dev machine's Airflow 3.1.7 with provider 4.5.2, itself in containers, with an image built from the branch, reading `mssql` and `oracle` into `target`: the DAG file as shown (`infra/airflow/`), its nightly load on the schedule and by a trigger, its full refresh, its sweep, a retry and a task stopped from Airflow. The `airflow` commands of "Try it" were run there again with no server up, against that day's runs. Not run: a DAG for a reread, a sweep as a second task, staged ordering, and `--log-format json`. Followed again on 1 January 2027, with an image built from the commit of 0.3.1 and stamped so, since 0.3.1 was not published, on the same Airflow: the nightly load on the schedule and by a trigger, the full refresh, the sweep, a retry under its run key and a task stopped from Airflow. Followed again on 1 January 2027, with an image built from the commit of 0.3.2 and stamped so, since 0.3.2 was not published, on the same Airflow: the nightly load on the schedule and by a trigger, the full refresh, the sweep, a retry under its run key and a task stopped from Airflow, which left 0.7 seconds after the SIGTERM with exit code 143. A task was also stopped twice with the target made silent by a paused relay: scoot left 4.0 and 4.1 seconds after the signal with exit code 143 and no kill came, and on one of the two Airflow ended its own task process, 5 seconds after asking it to stop, before it had logged scoot's last lines |
