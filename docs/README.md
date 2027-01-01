# Scoot's documentation

For anyone who writes a scoot project or runs one: every page there is, first by what you are trying to do and then by the kind of page it is.

Two words for readers come up on these pages:

- An author is the person who writes a project's files.
- An operator is the person who runs scoot on a server.

Scoot's own words, such as pipeline, target and strategy, are in the [glossary](../GLOSSARY.md), and a page that marks one in bold says so.

## What are you trying to do?

New here? [Load your first CSV file](tutorials/load-your-first-csv-file.md) takes you from an empty folder to 500 sales orders in a table, and needs Docker, Git and a bash or zsh terminal.

### Set scoot up

| You want to | Read |
|---|---|
| Put scoot on a server | [Install scoot](how-to/install-scoot.md) |
| Start a project | [Start a project](how-to/install-scoot.md#start-a-project) |
| Move a project to a newer scoot | [Upgrade scoot](how-to/upgrade-scoot.md) |
| Run it on a schedule | [Call scoot from Airflow](how-to/call-scoot-from-airflow.md) |
| Connect to a SQL Server that refuses the certificate | [Connect to a SQL Server whose certificate is refused](how-to/connect-to-a-sql-server-whose-certificate-is-refused.md) |
| Connect to Oracle with TLS | [Connect to Oracle over TCPS](how-to/connect-to-oracle-over-tcps.md) |
| Log in to SQL Server with no password, on Windows | [Log in to SQL Server with Windows authentication](how-to/log-in-to-sql-server-with-windows-authentication.md) |
| Log in to SQL Server with a Windows account, from Linux | [Use a Windows account from Linux](how-to/log-in-to-sql-server-with-windows-authentication.md#use-a-windows-account-from-linux), which is not tried from a Linux machine yet |

### Load something

| You want to | Read |
|---|---|
| Load a table and then only its changed rows | [Load only changed rows](how-to/load-only-changed-rows.md) |
| Load a folder that gains a file a day | [Load a folder of CSV files, each once](how-to/load-a-folder-of-csv-files-each-once.md) |
| Load a workbook | [Load a workbook](how-to/load-a-workbook.md), and [Load an encrypted workbook](how-to/load-an-encrypted-workbook.md) where it has a password |
| Read files that are on another server | [Read data files from SFTP, FTP or S3](how-to/read-data-files-from-sftp-ftp-or-s3.md) |
| Read a large SSAS model | [Read an SSAS model in chunks](how-to/read-an-ssas-model-in-chunks.md) |
| Write a pipeline from nothing | [The files of a project](reference/project-layout.md), then [The pipeline file](reference/pipeline-file.md) for every key |

### Put something right

| You have | Read |
|---|---|
| A code from a log, a plan or `status` | [The codes](reference/codes.md), which has each one's way out |
| A run that failed or was interrupted | [Recover from a failed or interrupted run](how-to/recover-from-a-failed-run.md) |
| A pipeline that has failed since some earlier day | [Find out why a pipeline began to fail](how-to/find-out-why-a-pipeline-began-to-fail.md) |
| A data file that stops its pipeline | [Get past a broken or changed data file](how-to/get-past-a-broken-or-changed-data-file.md) |
| Rows that a merge didn't load | [Find and load the rows a merge missed](how-to/find-and-load-the-rows-a-merge-missed.md) |
| A run stopped by `collation_changed` | [Repair a collation changed by hand](how-to/repair-a-collation-changed-by-hand.md) |

### Decide, or understand

| You want to know | Read |
|---|---|
| Whether a failed run can harm a table | [How a run works](explanation/how-a-run-works.md) |
| Which strategy to declare | [Choosing a strategy](explanation/choosing-a-strategy.md) |
| What a watermark can miss | [What a watermark loses in silence](explanation/what-a-watermark-loses-in-silence.md) |
| Why you declare every column of a file | [Why scoot never guesses a data file](explanation/why-scoot-never-guesses-a-data-file.md) |
| How scoot tells a new file from a loaded one | [How scoot knows a data file](explanation/how-scoot-knows-a-data-file.md) |
| What scoot was tested against | [What is tested](reference/what-is-tested.md) |
| What a script or a scheduler may depend on | [What you may rely on](reference/what-you-may-rely-on.md) |

## Tutorial

A lesson: you follow it from start to finish, and it works.

- [Load your first CSV file](tutorials/load-your-first-csv-file.md), for a newcomer with Docker: from an empty folder to 500 sales orders in a table, and a second run that loads nothing.

## How-to

One goal a page, for a reader with real servers. Each opens with what you'll need.

- [Call scoot from Airflow](how-to/call-scoot-from-airflow.md): one thin example DAG that runs scoot's image, and notes on what to set in it.
- [Connect to a SQL Server whose certificate is refused](how-to/connect-to-a-sql-server-whose-certificate-is-refused.md): what each refusal means, and how to supply a CA, a name or a pinned certificate.
- [Connect to Oracle over TCPS](how-to/connect-to-oracle-over-tcps.md): where a private CA goes, what the certificate must name, and what a refusal means.
- [Find and load the rows a merge missed](how-to/find-and-load-the-rows-a-merge-missed.md): a wider overlap for one run, a sweep that finds and loads them, and a reread of every row or from a value.
- [Find out why a pipeline began to fail](how-to/find-out-why-a-pipeline-began-to-fail.md): where `scoot status --history` says to look first.
- [Get past a broken or changed data file](how-to/get-past-a-broken-or-changed-data-file.md): the `scoot files` commands for a broken file, a changed file, a file to load again and a target whose list is missing.
- [Install scoot](how-to/install-scoot.md): the image, the binary, a server that cannot reach the registry, and a short name that gives the image the other pages' commands.
- [Load a folder of CSV files, each once](how-to/load-a-folder-of-csv-files-each-once.md): an `append` pipeline over a folder that gains a file a day.
- [Load a workbook](how-to/load-a-workbook.md): a draft from `scoot suggest`, a check with `scoot preview`, then a run.
- [Load an encrypted workbook](how-to/load-an-encrypted-workbook.md): the key that gives scoot the password, and how to draft, preview and run with it.
- [Load only changed rows](how-to/load-only-changed-rows.md): a merge that reads on from a watermark, and an overlap for the rows that arrive late.
- [Log in to SQL Server with Windows authentication](how-to/log-in-to-sql-server-with-windows-authentication.md): the key that has `scoot.exe` log in as the account it runs as, and what a failed login tells you.
- [Read an SSAS model in chunks](how-to/read-an-ssas-model-in-chunks.md): how to split a DAX or MDX statement by a column's values, and load only the periods you name.
- [Read data files from SFTP, FTP or S3](how-to/read-data-files-from-sftp-ftp-or-s3.md): the three sources, and `scoot doctor` to check each.
- [Recover from a failed or interrupted run](how-to/recover-from-a-failed-run.md): what the run left behind, and how to run it again.
- [Repair a collation changed by hand](how-to/repair-a-collation-changed-by-hand.md): the statement that puts the column right.
- [Upgrade scoot](how-to/upgrade-scoot.md): what to set, when to do it, and what the first run on the new engine does.

## Reference

One subject a page, to look something up. A page of keys, flags or codes has its table first.

- [The codes](reference/codes.md): every code scoot gives in a log, a plan, `status` or `doctor`, with what it means and where the way out is.
- [How a column's values are written](reference/column-values.md): the keys that say how a number, a date or a yes or no is written in a CSV file or a workbook, and the report of the values that do not fit.
- [CSV files](reference/csv-files.md): how a CSV file is split into records and fields, what a column of each type takes, and which files fail.
- [A pipeline that reads data files](reference/data-files.md): the keys of a pipeline file that reads data files, and the page that describes each.
- [The checks before a first run](reference/doctor-checks.md): what `scoot doctor` checks, what it does for each source kind, and what scoot creates itself.
- [Drafting a pipeline for a workbook](reference/drafting-a-workbook.md): what `scoot suggest` drafts, what it most often gets wrong, and the flags that say where the sheet table is.
- [The environment's connections](reference/environment-connections.md): what scoot sets on its connections to the environment's SQL Server, what to expect of them, and how to verify TCP Keep Alive.
- [File columns](reference/file-columns.md): the columns that hold a part of a file's name, the file's name, a row's number or a sheet's name.
- [File patterns](reference/file-patterns.md): how `files` picks data files by a pattern, and how `settled_for` leaves a file that is still being written.
- [An ftp source](reference/ftp-source.md): every key of a source file of type `ftp`, how its connection is encrypted and what its server lists.
- [Loaded files by hand](reference/loaded-files-by-hand.md): what `scoot files list`, `forget` and `accept` show and change of a target's list of loaded files, and what a run does with an accepted or a forgotten file.
- [Loaded files](reference/loaded-files.md): which data files a run reads under each strategy: each file once, a merge over them, and whole groups of them.
- [A local source](reference/local-source.md): every key of a source file of type `local`.
- [Merge](reference/merge.md): what a merge matches rows by, what stops it, what it does not do, and how it keeps the newest row of a key.
- [Operating a SQL Server source](reference/operating-a-sqlserver-source.md): what scoot sets on every connection to a SQL Server source, and what to expect of its errors, logins, cancels and speed.
- [Operating an Oracle source](reference/operating-an-oracle-source.md): what scoot sets on every Oracle connection, and what to expect of its errors, logins, cancels and speed.
- [Operating an SSAS source](reference/operating-an-ssas-source.md): the time limit, the retries, the log lines, the failures and the trace of an SSAS source.
- [Operating file sources](reference/operating-file-sources.md): what `doctor`, `plan`, a run and scoot's records do with the data files of a `local`, `sftp`, `ftp` or `s3` source.
- [An Oracle source](reference/oracle-source.md): every key of a source file of type `oracle`, and the keys that encrypt its connection.
- [The types of an Oracle source](reference/oracle-types.md): what each type of an Oracle source lands as, what to write in a query, and how its dates are read.
- [Parquet files](reference/parquet-files.md): what each type a Parquet file states lands as, and what `columns` does for a pipeline that reads Parquet files.
- [The pipeline file](reference/pipeline-file.md): every key of a pipeline file, `pipelines/**/<name>.yaml`.
- [Previewing a data file](reference/previewing-a-data-file.md): what `scoot preview` shows of a workbook and of a CSV file, before anything is loaded.
- [The project file](reference/project-file.md): every key of `scoot_project.yaml` and of its environments, and how long runs are kept.
- [The files of a project](reference/project-layout.md): which files a project has, how they are named and how their YAML is read.
- [A release: the image and the binaries](reference/releases.md): what a release is published as, what the image and each binary need, what an archive holds and how each is called.
- [A reread](reference/reread.md): what `scoot run --reread` and `--reread-from` read, what they refuse, and what a reread does over data files.
- [The run record as `status` shows it](reference/run-record.md): what `scoot status` shows of the last runs, of one run and of one pipeline's history, line by line and field by field.
- [An s3 source](reference/s3-source.md): every key of a source file of type `s3`, for S3 or for a store that speaks its protocol.
- [`scoot doctor`](reference/scoot-doctor.md): every flag of `scoot doctor`, its exit codes and its JSON document.
- [`scoot files`](reference/scoot-files.md): every flag of `scoot files list`, `forget` and `accept`, their exit codes and the JSON document of `list`.
- [`scoot init`](reference/scoot-init.md): every flag of `scoot init`, what it writes, its exit codes and its JSON document.
- [`scoot plan`](reference/scoot-plan.md): every flag of `scoot plan`, its exit codes and its JSON document.
- [`scoot preview`](reference/scoot-preview.md): every flag of `scoot preview`, its exit codes and its JSON document.
- [`scoot run`](reference/scoot-run.md): every flag of `scoot run`, its exit codes and what it prints.
- [`scoot status`](reference/scoot-status.md): every flag of `scoot status`, its exit codes and its JSON document.
- [`scoot suggest`](reference/scoot-suggest.md): every flag of `scoot suggest`, its exit codes and its JSON document.
- [`scoot validate`](reference/scoot-validate.md): every flag of `scoot validate`, its exit codes and its JSON document.
- [Selectors and tags](reference/selectors.md): how `--select` and `--exclude` pick the pipelines of a run.
- [An sftp source](reference/sftp-source.md): every key of a source file of type `sftp`, how it logs in and how it checks the server's key.
- [Encrypting a SQL Server connection](reference/sqlserver-encryption.md): the six keys that encrypt a connection to SQL Server, the same on an environment and on a SQL Server source, and what scoot gives the driver.
- [A SQL Server source](reference/sqlserver-source.md): every key of a source file of type `sqlserver`.
- [The types of a SQL Server source](reference/sqlserver-types.md): what each type of a SQL Server source lands as, and what to cast in a query.
- [An SSAS source](reference/ssas-source.md): every key of a source file of type `ssas`, and the account it logs in with.
- [The statement of an SSAS pipeline](reference/ssas-statements.md): how a DAX or MDX statement is read in chunks, how its columns are named, and what a result with no row does.
- [The types of an SSAS source](reference/ssas-types.md): what each type an SSAS server declares lands as, and what an override reads from a measure with no declared type.
- [Scoot's records](reference/state-schema.md): what scoot keeps in `_scoot`, what a record that cannot be read stops, how old runs are pruned, and what a run does when a newer engine migrates the records.
- [Strategies](reference/strategies.md): what each strategy leaves in the target, and what a first run, a full refresh, a reread, a sweep and a changed definition do.
- [A sweep](reference/sweep.md): what `scoot run --sweep` compares, what it reads again and what it cannot see.
- [What the target looks like](reference/target.md): the columns, the types and the index of the table a pipeline loads.
- [Previewing and checking](reference/validate-plan-and-run.md): what `validate`, `plan` and `run` each read, and what a plan shows.
- [The variables scoot reads](reference/variables.md): the environment variables that scoot itself reads, and what its working data needs.
- [A watermark and its overlap](reference/watermark.md): how a merge reads on from a watermark, how a query is sent past one, and how an overlap catches late rows.
- [What is tested](reference/what-is-tested.md): each statement of what scoot was and was not tested against, under the key or the subject it concerns.
- [What you may rely on](reference/what-you-may-rely-on.md): the exit codes, documents, log fields and codes that stay as they are, and the text forms that do not.
- [How a workbook is read](reference/workbooks.md): every key of the `excel` block and of a workbook's columns, how a sheet's rows and cells are read, what an encrypted workbook needs, and the number as shown.

## Explanation

Pages to read away from the keyboard: why scoot works as it does.

- [Choosing a strategy](explanation/choosing-a-strategy.md): what each strategy is for, and what a merge, a sweep, a reread and a full refresh took on measured targets.
- [How a run works](explanation/how-a-run-works.md): the four stages, why a load happens whole or not at all, and what scoot records.
- [How scoot knows a data file](explanation/how-scoot-knows-a-data-file.md): why a file is known by its name and its content, and what a changed file does.
- [What a watermark loses in silence](explanation/what-a-watermark-loses-in-silence.md): the rows a merge past one doesn't load, and what catches each kind.
- [Why scoot never guesses a data file](explanation/why-scoot-never-guesses-a-data-file.md): why you declare what looks obvious, and why a number is shown one fixed way.
