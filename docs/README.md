# Scoot's documentation

For anyone who writes a scoot project or runs one: the pages there are, by what you are trying to do. Words in **bold** on a page are defined in the [glossary](../GLOSSARY.md).

- An author is the person who writes a project's files.
- An operator is the person who runs scoot on a server.

## Tutorial

- [Load your first CSV file](tutorials/load-your-first-csv-file.md), for a newcomer with Docker: from an empty folder to 500 sales orders in a table, and a second run that loads nothing.

## Reference

- [The codes](reference/codes.md): every code scoot gives in a log, a plan, `status` or `doctor`, with what it means and where the way out is.
- [How a column's values are written](reference/column-values.md): the keys that say how a number, a date or a yes or no is written in a CSV file or a workbook, and the report of the values that do not fit.
- [CSV files](reference/csv-files.md): how a CSV file is split into records and fields, what a column of each type takes, and which files fail.
- [A pipeline that reads data files](reference/data-files.md): the keys of a pipeline file that reads data files, and the page that describes each.
- [The checks before a first run](reference/doctor-checks.md): what `scoot doctor` checks, what it does for each source kind, and what scoot creates itself.
- [Drafting a pipeline for a workbook](reference/drafting-a-workbook.md): what `scoot suggest` drafts, what it most often gets wrong, and the flags that say where the table is.
- [The environment's connections](reference/environment-connections.md): what scoot sets on its connections to the environment's SQL Server, what to expect of them, and how to verify TCP Keep Alive.
- [File columns](reference/file-columns.md): the columns that hold a part of a file's name, the file's name, a row's number or a sheet's name.
- [File patterns](reference/file-patterns.md): how `files` picks data files by a pattern, and how `settled_for` leaves a file that is still being written.
- [An ftp source](reference/ftp-source.md): every key of a source file of type `ftp`, how its connection is encrypted and what its server lists.
- [Loaded files by hand](reference/loaded-files-by-hand.md): what `scoot files list`, `forget` and `accept` show and change of a target's list of loaded files.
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
- [A reread](reference/reread.md): what `scoot run --reread` and `--reread-from` read, what they refuse, and what a reread does over data files.
- [The run record as `status` shows it](reference/run-record.md): what `scoot status` shows of the last runs, of one run and of one pipeline's history, line by line and field by field.
- [An s3 source](reference/s3-source.md): every key of a source file of type `s3`, for S3 or for a store that speaks its protocol.
- [`scoot doctor`](reference/scoot-doctor.md): every flag of `scoot doctor`, its exit codes and its JSON document.
- [`scoot files`](reference/scoot-files.md): every flag of `scoot files list`, `forget` and `accept`, their exit codes and the JSON document of `list`.
- [`scoot plan`](reference/scoot-plan.md): every flag of `scoot plan`, its exit codes and its JSON document.
- [`scoot preview`](reference/scoot-preview.md): every flag of `scoot preview`, its exit codes and its JSON document.
- [`scoot run`](reference/scoot-run.md): every flag of `scoot run`, its exit codes and what it prints.
- [`scoot status`](reference/scoot-status.md): every flag of `scoot status`, its exit codes and its JSON document.
- [`scoot suggest`](reference/scoot-suggest.md): every flag of `scoot suggest`, its exit codes and its JSON document.
- [`scoot validate`](reference/scoot-validate.md): every flag of `scoot validate`, its exit codes and its JSON document.
- [Selectors and tags](reference/selectors.md): how `--select` and `--exclude` pick the pipelines of a run.
- [An sftp source](reference/sftp-source.md): every key of a source file of type `sftp`, how it logs in and how it checks the server's key.
- [Encrypting a SQL Server connection](reference/sqlserver-encryption.md): the six keys that encrypt a connection to SQL Server, the same on an environment and on a SQL Server source.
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

## How-to

- [Call scoot from Airflow](how-to/call-scoot-from-airflow.md): one thin example DAG that runs scoot's image, and notes on what to set in it.
- [Connect to a SQL Server whose certificate is refused](how-to/connect-to-a-sql-server-whose-certificate-is-refused.md): what each refusal means, and how to supply a CA, a name or a pinned certificate.
- [Connect to Oracle over TCPS](how-to/connect-to-oracle-over-tcps.md): where a private CA goes, what the certificate must name, and what a refusal means.
- [Find and load the rows a merge missed](how-to/find-and-load-the-rows-a-merge-missed.md): a wider overlap for one run, a sweep that finds and loads them, and a reread of every row or from a value.
- [Find out why a pipeline began to fail](how-to/find-out-why-a-pipeline-began-to-fail.md): where `scoot status --history` says to look first.
- [Get past a broken or changed data file](how-to/get-past-a-broken-or-changed-data-file.md): the `scoot files` commands for a broken file, a changed file, a file to load again and a target whose list is missing.
- [Install scoot](how-to/install-scoot.md): the image, the binary, and a server that cannot reach the registry.
- [Load a folder of CSV files, each once](how-to/load-a-folder-of-csv-files-each-once.md): an `append` pipeline over a folder that gains a file a day.
- [Load a workbook](how-to/load-a-workbook.md): a draft from `scoot suggest`, a check with `scoot preview`, then a run.
- [Load an encrypted workbook](how-to/load-an-encrypted-workbook.md): the key that gives scoot the password, and how to draft, preview and run with it.
- [Load only changed rows](how-to/load-only-changed-rows.md): a merge that reads on from a watermark, and an overlap for the rows that arrive late.
- [Read an SSAS model in chunks](how-to/read-an-ssas-model-in-chunks.md): how to split a DAX or MDX statement by a column's values, and load only the periods you name.
- [Read data files from SFTP, FTP or S3](how-to/read-data-files-from-sftp-ftp-or-s3.md): the three sources, and `scoot doctor` to check each.
- [Recover from a failed or interrupted run](how-to/recover-from-a-failed-run.md): what the run left behind, and how to run it again.
- [Repair a collation changed by hand](how-to/repair-a-collation-changed-by-hand.md): the statement that puts the column right.
- [Upgrade scoot](how-to/upgrade-scoot.md): what to set, when to do it, and what the first run on the new engine does.

## Explanation

- [Choosing a strategy](explanation/choosing-a-strategy.md): what each took on measured targets, and which indexes serve them.
- [What a watermark loses in silence](explanation/what-a-watermark-loses-in-silence.md): the rows a merge past one does not load, and says nothing of.
