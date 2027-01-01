# Scoot

Scoot loads data from source systems into tables on a SQL Server target. This glossary fixes the words used for how a load behaves.

## Language

### Loading

**Project**:
The directory of files that declares a set of sources and pipelines loading one SQL Server instance.
_Avoid_: Repo, workspace

**Starter project**:
The project `scoot init` writes: a project file with one environment, and no source or pipeline. It is valid as written.
_Avoid_: Scaffold (a starter project is finished, only empty), template (nothing is filled in from the author's answers), skeleton, "example" for it (the tutorial's project is an example: it loads data)

**Source**:
A named connection to a system that pipelines read from or, for a file source, a named place where files live. The table or view a pipeline reads in it is a source object; an SSAS source and a file source have none.
_Avoid_: Connection, source system; "source" for the table or the files read

**Driver**:
The Go library scoot reads a source kind through, or writes SQL Server through: a fork of `sijms/go-ora` for Oracle, a fork of `microsoft/go-mssqldb` for SQL Server. The XMLA client plays the part for SSAS. For a file source it is what reaches the files, and a `local` one needs none.
_Avoid_: Extension (a DuckDB extension is code DuckDB loads; scoot loads none), connector, plugin; "driver" for what decodes a data file (that is a format reader)

**Source kind**:
The sort of system a source connects to: Oracle, SQL Server or SSAS; or, for a file source, where its files live: `local`, `sftp`, `ftp` or `s3`.
_Avoid_: Source type (a type is a column's), "format" for the kind (a format is the pipeline's), "driver" for the kind (a driver is a library scoot reads a source through), dialect

**Source query**:
What a pipeline reads from its source: a source object it names, a statement its author wrote or, from a file source, the data files it picks and how it reads them. Reading a named table is a source query too, and so is reading files.
_Avoid_: "Query" alone for all three (a query is a statement the author wrote), "read" as a noun for it (to read is what scoot does to a source)

**Pipeline**:
The declaration of one load: one source query into one target table, under one strategy.
_Avoid_: Job, task, model

**Target**:
The SQL Server table a pipeline loads into.
_Avoid_: Destination, sink

**Environment**:
A named set of connection settings for the SQL Server instance a run writes to, such as dev or prod. Every run uses exactly one.
_Avoid_: Target (a target is a table), profile, connection

**Windows authentication**:
Logging in to a SQL Server or an SSAS server as the Windows account that scoot is running as, with no user or password given. An environment, a SQL Server source or an SSAS source asks for it by name; scoot never falls back to it.
_Avoid_: Integrated authentication (that would take in Kerberos from Linux, which scoot does not do), trusted connection, single sign-on

**Kerberos service name**:
The name scoot gives Windows for the SSAS service it is logging in to under **Windows authentication**, which Windows uses to ask for Kerberos.
_Avoid_: Target name (a target is a table, and its name is the table's), service name (an Oracle source's key), SPN for what scoot asks (an SPN is what an administrator registers on the server's account; when no SPN matches the Kerberos service name, Windows logs in by NTLM)

**Windows account login**:
Logging in to a SQL Server as a Windows account that the file names, with its password: a `user` written `DOMAIN\name`. Not **Windows authentication**, which is the account scoot runs as and takes no password.

**Env file**:
A file of `NAME=value` lines that gives scoot environment variables the shell has not set. It is a developer's own, kept beside the project and out of its repository.
_Avoid_: Dotenv, "secrets file" (it may hold any variable), "override" (it changes no project file, and the shell's value wins over it)

**Extract**:
The set of rows one pipeline run reads from its source.
_Avoid_: Batch, payload

**Chunk**:
One of the parts in which a pipeline run reads its extract: one statement sent to the source for one chunk value. A chunk is a part of the read and has no tie to a group, unless the pipeline declares a chunk column and groups by it.
_Avoid_: Partition, slice, page (a chunk is not a page of results), batch; "chunk" for one data file of a file set

**Chunk value**:
The value that tells one chunk's statement which part of the source to read.
_Avoid_: Partition key, period (a chunk value need not be a period)

**Chunk column**:
A column of the extract that scoot fills with the chunk value its row was read under, not from what the source returned. The author declares it, and a pipeline has at most one.
_Avoid_: Period column, partition column, file column (that one comes from a data file)

**Local values query**:
A query that scoot runs itself, and not on the source, to get a pipeline run's chunk values. It may work them out from the run date.
_Avoid_: Period pattern (the older tools' feature), calendar, "values statement" for this (a values statement is sent to the source)

**Full-refresh values query**:
The local values query a pipeline gives for a full refresh. It returns the chunk values of the whole history the target should hold.
_Avoid_: Backfill query, history query

**Run date**:
The date a pipeline run takes as today, in UTC. It is the day the run starts unless the run is told another.
_Avoid_: Now (now is the moment on the clock, which a run reads for its timings and its records; the run date is a day, and a run may be told another), current date, logical date, execution date

**Strategy**:
The rule a pipeline declares for how an extract changes its target.
_Avoid_: Mode, load type

### File sources

**File source**:
A source whose kind says where its files live, down to one root. `local` is files opened by path on the machine the run is on, a mounted share included; `ftp` includes FTPS, and `s3` any S3-compatible store. It never says what format its files have.
_Avoid_: Location, file system, "bucket" or "folder" for the source (either may be its root)

**Root**:
The folder or bucket, or folder in a bucket, that a file source reads under. Pipelines name data files relative to it and never outside it.
_Avoid_: Base path, prefix (a load table's name has a prefix), home directory

**Data file**:
One file in a file source, whatever its kind and format.
_Avoid_: Source file (the project file that declares a source), "file" alone where a project's own files could be meant, object (an S3 object is a data file; a source object is a table or view), blob, document (a document is what a piece of load state is kept as)

**Format**:
What a data file holds its rows as: CSV, Parquet or Excel. A pipeline that reads a file source declares exactly one. Compression, such as gzip, is not a format.
_Avoid_: File type (a type is a column's), "source kind" for it (the kind says where the files live)

**Response encoding**:
What an SSAS server sends a reply as: binary XML or text XML. An SSAS source asks for one by name, and scoot reads what the server sends. Compression is not a response encoding.
_Avoid_: Format (a format is what a data file holds its rows as), protocol format (the name Microsoft's clients give it), content type (a content type is one reply's own label on the wire, which also says whether it is compressed)

**Format reader**:
What turns a data file of one format into rows. It goes with the format, not with the source kind.
_Avoid_: Driver (a driver reaches the source), parser, "reader" alone

**File pattern**:
What a pipeline declares to pick data files, relative to the root. A plain path is a file pattern that picks one. It may hold name parts.
_Avoid_: Glob, wildcard, selector (a selector picks pipelines)

**Name part**:
A named piece of a file pattern, or of the pattern that picks sheets, whose matched text is a value for the rows read. One in a file pattern is known before the data file is fetched; one in a sheet's name is not.
_Avoid_: Capture, group (a group is what group replace replaces), partition

**Listing**:
What a file source says of the names under its root at the moment a run or a command looks: each data file's name, size and modified time and, on S3, its ETag. It is compared with what load state holds of a loaded file before any byte of the file is read.
_Avoid_: Inventory, "index" for it (an index is a table's)

**Matching file**:
A data file that a pipeline's file pattern picks at the moment a run looks, and that the pipeline does not name as an exception. No matching file is not the same as an empty file set.
_Avoid_: Candidate, "new file" (a matching file may have been loaded already)

**File set**:
The data files one pipeline run reads for its extract: the matching files, less any it leaves because they are loaded files, are still within their settling time, or wait for a loaded file that is. It can be empty though files match.
_Avoid_: Batch, "the files" for either the matching files or the file set

**Settling time**:
How long a data file must have gone unmodified before a pipeline run reads it, where the pipeline declares one. A matching file still within it is left for a later run. A loaded file still within it holds back what a run would replace, its group or the whole target, and no file of that is read until it has settled.
_Avoid_: Least age, minimum age, quiet period, delay

**Loaded file**:
A data file that load state records as loaded into the target, by its name under the root and its content. A pipeline run leaves it out of the file set, except where the run reads every matching file, or where group replace reads it again to keep its group whole. An append also reads one as new when it comes with other content and scoot's record says that a run loaded it with no rows.
_Avoid_: Processed file, seen file

**Changed file**:
A matching file with the name of a loaded file and other content. A new modified time alone does not make one.
_Avoid_: Modified file, updated file, "new version" for it (a version is a release's)

**Accepted file**:
A loaded file that an operator recorded as loaded without scoot loading it.
_Avoid_: Skipped file (a pipeline run is skipped), ignored file

**Fetched copy**:
The copy of a remote data file that scoot makes on the machine the run is on, for one pipeline run or plan to read. A `local` data file is read where it is and has none.
_Avoid_: Download (a build tool downloads a Go module), cache (it is never reused), staging file

**File column**:
A column of the extract whose value scoot takes from the data file or the sheet a row came from, not from the row's cells: a part of the file's or the sheet's name, the file's name, the sheet's name, or the row's number. The author declares each one.
_Avoid_: Metadata column, virtual column, derived column, audit column

**Workbook**:
A data file in the Excel format. It holds one or more sheets.
_Avoid_: Spreadsheet, Excel file

**Sheet**:
One named grid of cells in a workbook.
_Avoid_: Worksheet, tab, page (a code page is a character set)

**Range**:
A rectangle of cells on a sheet, given by its address. A named range is one that the workbook itself names. A range says where to look, not what is a row of data.
_Avoid_: Region (a time zone may be named by a region), area, block (a plan is blocked)

**Excel table**:
A range that the workbook itself marks as a table and names.
_Avoid_: "Table" alone (a table is in a database), list object

**Sheet table**:
The table a pipeline reads off a sheet: its header rows and the rows of data under them, without the titles above, the footers below or the total rows between. A sheet may hold several, and one need not be an Excel table or a named range.
_Avoid_: "Table" alone, block (a plan is blocked), region (a time zone may be named by a region), "range" for it (a range may take in rows the sheet table leaves out)

**Blank cell**:
A cell that shows nothing to a person looking at the sheet: one the workbook does not hold, or one that holds empty text or only spaces. A blank row is a row whose cells are all blank.
_Avoid_: Null cell (NULL is what a row is loaded with; a blank cell is what the sheet holds)

**Record**:
One row of a CSV or a Parquet data file, numbered from 1 in its own file with the header not counted. In a CSV file it may run over several lines. A workbook has rows of a sheet, each under the number the sheet gives it.
_Avoid_: Line (a quoted value may hold a line break); "record" alone for what scoot keeps (that is the run record, the target record or load state)

**Preview**:
What `scoot preview` shows a person of one data file against what its pipeline declares: each column with where it was found, each record or row with what became of it, and what a run would fail on. Nothing of it is loaded.
_Avoid_: Dry run (`scoot files` has one, which says what a change to the loaded files would be), "plan" for it (a plan says what a run would do and shows no row)

**Draft**:
The text of a pipeline file that `scoot suggest` guesses from one workbook, for a person to check and finish. It is not a pipeline: its source, target and strategy are blank, and `validate` refuses it as it stands.
_Avoid_: "Declaration" for it (a declaration is what an author has written), "suggestion" (the command suggests; what it prints is a draft)

**Null word**:
A text the author lists that stands for no value, such as `-` or `N/A`. A cell or field that reads as one is loaded as NULL, whatever its column's type.
_Avoid_: Null value, null string, missing marker, sentinel

**Number as shown**:
The text a stored number makes under its cell's number format, such as `1,200.50` for 1200.5. It is what a text column loads from a cell that holds a number.
_Avoid_: Displayed value, formatted value, cell text (a cell may hold text of its own)

### Strategies

**Full**:
The strategy under which the target becomes exactly the extract.
_Avoid_: Truncate-and-load, replace-all, reload

**Append**:
The strategy under which every row of the extract is added to the target and no existing row is touched.
_Avoid_: Insert-only, incremental

**Group**:
The rows that share one combination of values in a pipeline's grouping columns. A NULL is a value like any other.
_Avoid_: Partition, slice, chunk (a chunk is a part of the read)

**Group replace**:
The strategy under which every group present in the extract replaces that group's rows in the target. Groups absent from the extract are left alone, but for the group of a data file that gave no row, where the file's name alone says which group that is: its rows are deleted.
_Avoid_: Partition overwrite, delete-insert, replace-every-group as a description of full

**Key**:
The columns a merge pipeline declares to identify one row. The target compares two keys, so its collation decides whether they are equal.
_Avoid_: Primary key, unique key (scoot makes neither); "key" alone for the columns of a clustered index

**Merge**:
The strategy under which each row of the extract replaces the target's row with the same key, or is added if there is none. Rows absent from the extract are left alone.
_Avoid_: Upsert, sync; "merge" for adding rows without a key (that is append)

**Watermark**:
The greatest value of one declared column among the rows of the last extract that had one, from which the next extract reads on, that value included. It can go down, and a date more than a day ahead is never it. It is load state. On a pipeline that reads data files the declared column is only the age of a row: nothing reads on from it, and no value is recorded.
_Avoid_: Cursor, bookmark, high-water mark, checkpoint

**Overlap**:
How far below the watermark a merge's extract starts, in the watermark's own unit, so that a late row inside it is still read. It counts back from the watermark and not from now. It is declared, and is not load state.
_Avoid_: Lookback, grace period; "window" (that is group replace's, and counts periods)

**Late row**:
A row that appears at the source, new or changed, with a watermark value below the one already recorded. One later than the overlap is read only by a sweep, and one that is merely read again is not late.
_Avoid_: Straggler, out-of-order row

**Window**:
The most recent periods that a pipeline run reads again in case the source has changed them, counted back from the newest period loaded.
_Avoid_: Lookback, date range; "overlap" for this (an overlap counts back from a watermark, and is a merge's)

**Reread**:
A pipeline run that is asked to read again rows that earlier runs have read, discarding nothing from the target. Append does not allow it.
_Avoid_: Refresh (a full refresh discards the target's rows), backfill, reset, replay

**Sweep**:
A pipeline run under merge that first compares the key and watermark of every source row with the target, and reads again the ranges of the watermark that hold those that are missing or differ, however old.
_Avoid_: Reconcile, resync, backfill; "reread" for this (a reread compares nothing first)

**Fingerprint**:
A hash and row count that stand for all the rows of one group, or of a whole target under full, by which a pipeline run tells whether they have changed since they were last loaded. It is load state.
_Avoid_: Checksum, signature (a signature proves who sent a message), row hash (a fingerprint covers a group)

**Fingerprint of the declaration**:
A hash of the text of a pipeline's files, which each pipeline run records, by which to tell whether the declaration changed between two of them. It only informs, and is not load state.
_Avoid_: "Fingerprint" alone (a fingerprint covers a target's rows)

### Target tables

**Target definition**:
The columns of a target, each with its name, type and nullability, and for a `char` or `varchar` column its collation, together with the target's clustered index if it has one.
_Avoid_: Schema (a schema is the SQL Server namespace a target sits in), DDL, table shape

**Load table**:
The table a pipeline run fills on the SQL Server instance before it changes its target. It exists only for the length of that pipeline run.
_Avoid_: Staging table (the extract is held in an extract table before it is sent), temp table, shadow table

**Key read**:
The read a sweep makes first, of the key columns and the watermark column of every source row and of no other column. It fills the key table.
_Avoid_: Key scan, pre-read

**Key table**:
The table a sweep fills beside the load table with the key columns and the watermark column of every source row, to compare them with the target. It exists only for the length of that pipeline run.
_Avoid_: Sweep table, shadow table

**Extract table**:
The DuckDB table that holds a pipeline run's extract from the extract stage until the load stage has sent it.
_Avoid_: Stage table, staging table (a stage is a part of a pipeline run), staged extract

**Column override**:
A pipeline's declaration of the type or nullability of one target column, replacing what scoot would derive from the source. A pipeline that reads data files lists every column it loads; an entry there is an override only where the data file states a type of its own, as Parquet does.
_Avoid_: Column mapping, cast, column config

**Definition change**:
A difference between the target definition a pipeline now derives and the definition its managed target has.
_Avoid_: Schema drift, migration

### Running

**Run**:
One invocation of scoot that executes a selection of pipelines.
_Avoid_: Job, execution, batch

**Pipeline run**:
The execution of one pipeline within a run.
_Avoid_: Task, step

**Stage**:
One of the four parts of a pipeline run, always in this order: extract (read the source), check (test the extract against the target definition), load (fill the load table) and apply (change the target). Only apply touches the target.
_Avoid_: Step, phase; "swap" for the last stage (a swap is what full does during apply)

**Declared check**:
A test of the extract that a pipeline's author declares, such as a minimum row count. It is carried out within its own pipeline run and can stop that run before the target changes, or only warn.
_Avoid_: "Check" alone (check is a stage, in which scoot also makes tests of its own), data test, assertion, quality rule

**Outcome**:
How a run or pipeline run ended: succeeded, failed, skipped or interrupted. A run is never skipped; a pipeline run is skipped when its pipeline is protected under a full refresh or has already succeeded under the run key.
_Avoid_: Status (the command that shows outcomes), state, result

**Interrupted**:
The outcome of a run or pipeline run whose process ended before it recorded any other outcome. An interrupted pipeline run left its target as it was.
_Avoid_: Crashed, killed, stale, abandoned

**Run key**:
A label the caller gives a run to mark it as an attempt at one piece of work. A pipeline that has succeeded under a run key is skipped by later runs carrying the same key, for as long as the earlier run is recorded.
_Avoid_: Idempotency key, batch id, resume token; "run id" (scoot's own identifier for one run)

**Tag**:
A label a pipeline declares so that selectors can pick it.
_Avoid_: Group (a group is a set of rows), label, category

**Selector**:
An expression that picks pipelines by name or by tag.
_Avoid_: Filter, pattern (a file pattern picks data files)

**Full refresh**:
A run in which each pipeline run discards its target's rows and rebuilds them from the current extract, whatever the pipeline's strategy.
_Avoid_: Rebuild, reset, backfill

**Protected pipeline**:
A pipeline that declares its target must never be discarded, so a full refresh skips it.
_Avoid_: Locked, frozen

**Managed target**:
A target that scoot created and has a record of. Scoot writes only to managed targets.
_Avoid_: Owned table, scoot table

**Scoot's records**:
Everything scoot records in an environment about its runs and its targets. There are three kinds: load state, the run record and the target record. The state schema is the place that holds them.
_Avoid_: Metadata (what a source or SQL Server says about its own tables), state (alone), "state schema" for the records themselves

**Load state**:
What scoot records about how the rows a target holds were loaded, so that the next pipeline run into that target loads correctly. It is replaced when those rows are discarded. The run record is not load state.
_Avoid_: Metadata (what a source or SQL Server says about its own tables), state (alone), checkpoint

**Run record**:
What scoot keeps in an environment about each run and pipeline run: what was asked, what happened and how it ended. It is an account of the past; only the run key's skip lets it change what a later run loads.
_Avoid_: History, log (the log is what a run prints as it goes), audit trail

**Retention period**:
How long an environment keeps its run record, in days from a run's start; without one it is kept for ever. A run ends by pruning what is older, except what always stays, such as each pipeline's latest success. A run key is forgotten with the runs that carried it.
_Avoid_: Expiry, time to live, archive

**Target record**:
What scoot keeps in an environment about each managed target itself: that scoot created it, and its target definitions over time. How its rows were loaded is load state.
_Avoid_: Catalogue, schema history

**Definition history**:
The part of the target record that keeps how a managed target's definition changed: an entry for each definition it has had, with the source type each column came from and the run that recorded it. It belongs to the target and not to a pipeline, and only informs: a definition change is a difference from the live table, never from the last entry. Two entries may differ in a source type alone, which is no definition change.
_Avoid_: Schema history, change log

**Compatibility contract**:
The promise that an engine upgrade leaves scoot's records usable: with the project unchanged except its `engine` key, the next run of every pipeline loads correctly from what any older engine recorded, and the upgrade never forces a full refresh. It does not promise that an older engine can use what a newer one recorded.
_Avoid_: "Contract" alone (the JSON documents are a contract too), backwards compatibility, migration guarantee

### Releasing

**Engine**:
The scoot program that plans and runs pipelines. It has a version, and a project names the one version it runs under.
_Avoid_: Runner, CLI (the commands are only how the engine is called)

**Release**:
The unit of release: one engine version together with the DuckDB version it was built with. A release is published as an image and two binaries, all built from the same commit.
_Avoid_: Version (a release has a version; the engine version names it), distribution

**Image**:
A release as a container image.
_Avoid_: Container (a container is one running copy of an image), build, package

**Binary**:
A release as a single program file for one platform: `linux-amd64` or `windows-amd64`. The Linux binary is the file inside the image.
_Avoid_: Executable (a binary need not be run to be a binary), installer (a binary is run as it is; nothing installs it)
