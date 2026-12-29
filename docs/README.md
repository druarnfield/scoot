# Scoot's documentation

For anyone who writes a scoot project or runs one: the pages there are, by what you are trying to do. Words in **bold** on a page are defined in the [glossary](../GLOSSARY.md).

- An author is the person who writes a project's files.
- An operator is the person who runs scoot on a server.

## Reference

- [How a column's values are written](reference/column-values.md): the keys that say how a number, a date or a yes or no is written in a CSV file or a workbook, and the report of the values that do not fit.
- [CSV files](reference/csv-files.md): how a CSV file is split into records and fields, what a column of each type takes, and which files fail.
- [A pipeline that reads data files](reference/data-files.md): the keys of a pipeline file that reads data files, and the page that describes each.
- [Drafting a workbook's declaration](reference/drafting-a-workbook.md): what `scoot suggest` drafts, what it most often gets wrong, and the flags that say where the table is.
- [File columns](reference/file-columns.md): the columns that hold a part of a file's name, the file's name, a row's number or a sheet's name.
- [File patterns](reference/file-patterns.md): how `files` picks data files by a pattern, and how `settled_for` leaves a file that is still being written.
- [An ftp source](reference/ftp-source.md): every key of a source file of type `ftp`, how its connection is encrypted and what its server lists.
- [Loaded files](reference/loaded-files.md): which data files a run reads under each strategy: each file once, a merge over them, and whole groups of them.
- [A local source](reference/local-source.md): every key of a source file of type `local`.
- [Merge](reference/merge.md): what a merge matches rows by, what stops it, what it does not do, and how it keeps the newest row of a key.
- [An Oracle source](reference/oracle-source.md): every key of a source file of type `oracle`, and the keys that encrypt its connection.
- [The types of an Oracle source](reference/oracle-types.md): what each type of an Oracle source lands as, what to write in a query, and how its dates are read.
- [Parquet files](reference/parquet-files.md): what each type a Parquet file states lands as, and what `columns` does for a pipeline that reads Parquet files.
- [The pipeline file](reference/pipeline-file.md): every key of a pipeline file, `pipelines/**/<name>.yaml`.
- [Previewing a data file](reference/previewing-a-data-file.md): what `scoot preview` shows of a workbook and of a CSV file, before anything is loaded.
- [Previewing and checking](reference/previewing-and-checking.md): what `validate`, `plan` and `run` each read, and what a plan shows.
- [The project file](reference/project-file.md): every key of `scoot_project.yaml` and of its environments, and how long runs are kept.
- [The files of a project](reference/project-layout.md): which files a project has, how they are named and how their YAML is read.
- [An s3 source](reference/s3-source.md): every key of a source file of type `s3`, for S3 or for a store that speaks its protocol.
- [Selectors and tags](reference/selectors.md): how `--select` and `--exclude` pick the pipelines of a run.
- [An sftp source](reference/sftp-source.md): every key of a source file of type `sftp`, how it logs in and how it checks the server's key.
- [Encrypting a SQL Server connection](reference/sqlserver-encryption.md): the six keys that encrypt a connection to SQL Server, the same on an environment and on a SQL Server source.
- [A SQL Server source](reference/sqlserver-source.md): every key of a source file of type `sqlserver`.
- [The types of a SQL Server source](reference/sqlserver-types.md): what each type of a SQL Server source lands as, and what to cast in a query.
- [An SSAS source](reference/ssas-source.md): every key of a source file of type `ssas`, and the account it logs in with.
- [The statement of an SSAS pipeline](reference/ssas-statements.md): how a DAX or MDX statement is read in chunks, how its columns are named, and what a result with no row does.
- [The types of an SSAS source](reference/ssas-types.md): what each type an SSAS server declares lands as, and what an override reads from a measure with no declared type.
- [Strategies](reference/strategies.md): what each strategy leaves in the target, and what a first run, a full refresh, a reread, a sweep and a changed definition do.
- [A sweep](reference/sweep.md): what `scoot run --sweep` compares, what it reads again and what it cannot see.
- [What the target looks like](reference/target.md): the columns, the types and the index of the table a pipeline loads.
- [A watermark and its overlap](reference/watermark.md): how a merge reads on from a watermark, how a query is sent past one, and how an overlap catches late rows.
- [What is tested](reference/what-is-tested.md): each statement of what scoot was and was not tested against, under the key or the subject it concerns.
- [How a workbook is read](reference/workbooks.md): every key of the `excel` block and of a workbook's columns, how a sheet's rows and cells are read, what an encrypted workbook needs, and the number as shown.

## How-to

- [Load an encrypted workbook](how-to/load-an-encrypted-workbook.md): the key that gives scoot the password.
- [Repair a collation changed by hand](how-to/repair-a-collation-changed-by-hand.md): the statement that puts the column right.

## Explanation

- [Choosing a strategy](explanation/choosing-a-strategy.md): what each took on measured targets, and which indexes serve them.
- [What a watermark loses in silence](explanation/what-a-watermark-loses-in-silence.md): the rows a merge past one does not load, and says nothing of.

## The guides

These are being moved to pages of their own, a section at a time. What has not moved yet is here.

- [Operating scoot](operations.md), for an operator: installing, connecting, recovering from a failed run, upgrading.
- [Calling scoot from Airflow](airflow.md), for whoever writes the DAG.
