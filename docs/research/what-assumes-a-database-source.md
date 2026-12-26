# What in scoot assumes a source is a database, and what would a file source have to change?

Research for #339, on the map #333. Read from the repo at `main` `11b5e1a`; nothing was run. Every claim cites the file and line it rests on. The words are the glossary's. This records what is there; it decides nothing.

## The answer in short

The interface of ADR 0012 fits a file source almost as it stands: it asks a source kind to fill a named extract table and give its columns first. Three of its ideas were written with a file source in mind. The parts above and around it are a different matter. They assume a source is reached by connecting to a server, holds a source object or answers a statement, and is one of three source kinds. Most of those assumptions are a `switch` over the three source kinds. A file source fits these with a new kind. But many of the switches end in a `default` that treats any kind they do not name as SQL Server, so a case that gets missed misbehaves without failing.

A few seams need changing, not just extending:

- **The pipeline file.** It can only say "table, query or query_file".
- **The `Query` value of the interface.** It is an object or a statement.
- **The run record's `source_object`.** It is a table or "a query".
- **What a watermark records it read.** It is a table or a query's SHA-256.
- **The promise that `plan` reads no source row.**
- **The glossary's words.** They define a source, a source kind, a source object and a chunk in database terms.

## Seam by seam

"Fits as it stands" means no change. "Fits with a new kind" means a file kind is added at each place that already lists the kinds, and nothing else changes. "Needs the seam changed" means the seam's shape or meaning has to change.

### 1. The source interface (ADR 0012)

- **What it asks.** It asks a source to fill a named DuckDB table and return a row count. No row crosses it. The order is connect, open (which gives the columns), then extract or close (`internal/extract/extract.go:1-19`, `docs/adr/0012-a-source-fills-the-extract-table.md:3`).
- **It was written with files in mind.** ADR 0012 turned down a rows interface partly because "DuckDB reads CSV and Parquet files itself, so a file source has no rows in Go to hand over" (`docs/adr/0012-...:5`). It also says file sources come next (`:3`).
- **What a kind implements.** A kind implements `connected` (open, check, close) and `opened` (columns, extract, close) (`extract.go:138-158`).
- **Optional capabilities.** Two are optional: being told where to start (`startable`, `extract.go:160-166`) and lacking columns when there is no row (`columnsLacking`, `extract.go:168-173`).
- **How Connect picks a kind.** `Connect` is the one place a declaration becomes a source of its kind. It is a switch on which pointer of `project.Source` is set, and an unknown kind is "has no type" (`internal/extract/connect.go:26-53`).
- **The one place it does not fit.** A source query is `Object` xor `Statement` (`extract.go:30-36`). A file read is neither a source object nor a statement as the glossary defines them (`GLOSSARY.md:13-15`, `:25-27`).
- **The extras already sit in `Query`.** `Language`, `Rename`, `Overrides` and `Chunks` are fields that "a kind that has no use for them ignores" (`extract.go:30-54`). That is where a format and its options would go too.

**Verdict.** The order and the fill-a-table contract fit as they stand. The `Query` value needs the seam changed, or a file read would have to be pushed into `Object` or `Statement`. The rows-in-Go seam (ADR 0015) is neutral to the kind: "the shared package owns the batches ... and knows nothing of any driver" (`docs/adr/0015-...:16`). A reader in Go, such as excelize, would fit it as it stands.

### 2. Project files and their JSON Schemas

**The source file fits with a new kind:**

- The `type` key is read first, then the keys of that kind's struct are decoded. The list of types is fixed at three (`internal/project/load.go:306-337`).
- `project.Source` has one pointer per kind (`load.go:44-55`).
- The constants are at `internal/project/schema.go:58-63`.
- The schema is generated from the kind structs as a `oneOf` (`internal/project/jsonschema.go:28-39`), with each `type` an enum (`jsonschema.go:62-65`).
- The kind structs are `schema.go:65-144`.

A kind with no host, user or password is no problem to the decoder: each struct declares its own required keys (`schema.go:69-75`).

**The pipeline file needs the seam changed:**

- It is one flat struct for every kind (`schema.go:173-215`), and its schema allows no other key (`schemas/pipeline.schema.json:3`).
- Exactly one of `table`, `query` and `query_file` is required, in the schema (`jsonschema.go:42-43`) and in `validate` (`internal/project/validate.go:269-279`).
- `query_file` must end `.sql`, `.dax` or `.mdx` (`schema.go:183`) and be under `queries/` (`validate.go:317-330`).
- The keys only an SSAS pipeline may give are a fixed list (`internal/project/ssas.go:56-62`). Nothing has keys only a file pipeline takes.

**The fingerprint of the declaration hashes a fixed, named list of the pipeline's files:** `pipeline_file`, `query_file` and `values_statement_file`. "THE METHOD NEVER CHANGES" (`internal/project/fingerprint.go:10-47`). A file pipeline whose whole declaration sits in its pipeline file fits as it stands. A declaration in a second file would need that list extended.

### 3. `validate`

- **Sources fit with a new kind.** `validateSource` is a switch over the three pointers with no default, so a new kind with no case gets no checks and no error (`validate.go:97-133`). The shared `connection` check assumes host, port, user and password (`validate.go:168-193`). A kind without them simply would not call it.
- **Pipelines need the seam changed.** The branch is two-way: SSAS, or every other kind, and every other kind must give `table`, `query` or `query_file` (`validate.go:215-249`). The strategy checks take an `ssas bool` and refuse a watermark only for SSAS (`validate.go:358-389`, `:386-387`).
- **Paths are not checked for existence.** ADR 0017 already holds that `validate` checks no path exists, "since `validate` may run on another machine" (`docs/adr/0017-...:30`). That bears on a local-disk location.

### 4. `plan`

**Fits with a new kind, but many of the switches fall through to SQL Server:**

- `plan.Source.Type`: "empty is SQL Server" (`internal/plan/decide.go:23-25`).
- The plan entry's `source_type`, which defaults to `sqlserver` (`internal/plan/result.go:56`).
- The derivation of the target definition, which defaults to `definition.FromSQLServerTable` (`decide.go:295-305`).
- The watermark's type family, which defaults to `source.SQLServerWatermark` (`internal/plan/watermark.go:82-91`).
- The overlap subtraction, which defaults to `source.SQLServerLess` (`watermark.go:119-125`).
- The cut of a reread's start, which defaults to `source.SQLServerCut` (`internal/plan/reread.go:94-98`).

A file kind missing from any of these would be treated as SQL Server, with no error.

**A concrete trap.** A pipeline with no `table` is treated as a query (`internal/pipelinerun/inspect.go:133`). Every query that is not Oracle or SSAS gets SQL Server's code-page check (`decide.go:311-318`). That check flags any column whose type, lower-cased, is `varchar`, `char` or `text` and whose collation is not `_UTF8` (`internal/source/source.go:172-187`, `internal/definition/sqlserver.go:133-146`). A file kind whose columns carry DuckDB's type name `VARCHAR` and no collation would be blocked as `code_page_string_in_query`. Its plan would tell the author to `CAST` in a query.

**The promise needs the seam changed, if describing a file reads rows.**

- The text form of `plan` says "Metadata only: no source rows were read." (`internal/cli/plan.go:107`).
- `Inspect` "reads no source row" but for an SSAS values statement (`inspect.go:118-125`).
- A plan is "open, read the columns, close" for every kind (`docs/adr/0012-...:13`).

Whether finding a CSV's or an Excel sheet's columns reads rows was not established here (see below). `cli/plan.go:108-112` already adds a caveat for SSAS by kind. That is the precedent for a sentence about one kind.

**How sources are tried.** Each source is tried once per plan, and a connection serves its pipelines until it is spent (`internal/engine/local/plan.go:70-104`). That fits as it stands.

### 5. `doctor`

- **Fits with a new kind.** `doctor` checks every source through `extract.Check` (`internal/engine/local/doctor.go:429-443`, `connect.go:55-65`).
- **Variables it checks.** It checks the environment variables a source refers to, through `Source.EnvVars` (`doctor.go:241-256`). That is a switch over the three kinds with no default (`internal/project/resolve.go:211-242`), so a kind missing from it has no variable checked.
- **Wording.** The success message is a database's: "connected and answered a query" (`doctor.go:441`). For Oracle and SQL Server, `check` has "nothing left to ask: connecting asked a trivial query" (`connect.go:176-182`).

### 6. `status`

- **Fits with a new kind.** It shows `source (kind), object` from the run record (`internal/cli/status.go:214-215`).
- **Documented as three values.** `source_kind` is documented as `oracle`, `sqlserver` or `ssas` (`internal/engine/status.go:278-283`, `docs/specs/step-1-engine-cli.md:498`).
- **Adding a value is allowed.** Field names and code values are a public contract, and a value may be added; renaming or removing one is a breaking change (`docs/adr/0007-engine-result-types-are-the-json-contract.md:9`).

### 7. The run record's source identity

- **What is recorded.** Every pipeline run records `source`, `source_kind` and `source_object` (`internal/state/records.go:97-119`), in columns `nvarchar(128)`, `nvarchar(20)` and `nvarchar(max)` (`internal/state/migrate.go:88-93`).
- **`source_kind` fits with a new kind.** It takes any short name.
- **`source_object` needs the seam changed.** `declarationOf` records the pipeline's `table`, or the words `a query` when there is none (`internal/engine/local/run.go:769-781`, `records.go:109-111`). A file pipeline gives no `table`, so today it would be recorded as "a query". `docs/operations.md:226` documents the same two cases.

### 8. Connection keys (ADR 0017)

- **Fits with a new kind.** Each kind declares its own keys in its own struct (`schema.go:65-144`).
- **The rules that would carry over.** No pass-through of driver options exists, and none is to be added (`docs/adr/0017-...:29`). Scoot offers what the driver has "and nothing on top" (`:7`). `validate` refuses a key that can have no effect beside the others (`:30`). "A path is a string value like `host`: a literal or a reference to an environment variable" (`:25`). That is the existing form for a local directory or a key file.
- **Encryption keys are per kind and per driver.** ADR 0017's keys belong to SQL Server and Oracle alone. SSAS "is reached over HTTP or HTTPS as its URL says" (`:37`).

### 9. Secrets

- **Fits with a new kind, as long as every secret is a password key.** A password is `scoot:"required,ref"` in each kind's struct (`schema.go:75`, `:109`, `:138`), and a literal password is refused (`validate.go:189-192`).
- **What is redacted.** Redaction works on the values of the variables that a password key refers to, gathered by `PasswordEnvVars`. That is a switch over each kind's one `Password` field (`resolve.go:397-416`). ADR 0007: "The engine redacts password values from everything that leaves it" (`docs/adr/0007-...:13`).
- **Secrets under another name need the seam changed.** A location's secret that is not called `password`, such as an S3 secret key or a key passphrase, would not be redacted unless that list grows. So would a second secret on one source. Secrets held in a file, such as an SSH private key named by path, are outside redaction by value altogether.

### 10. The failures named in common (ADR 0018)

- **The four names.** They are `ErrUnreachable`, `ErrLoginRefused`, `ErrNoSuchObject` and `ErrTimeLimit`. Any other failure "has no name here" (`extract.go:108-116`).
- **Only one is acted on outside the package.** Outside `internal/extract`, the only one matched is a refused login. It is remembered for the run so that its pipelines do not connect again (`internal/pipelinerun/run.go:264-275`).
- **How the others arise.** `Connect` puts every other connect failure under "could not connect" (`connect.go:46-52`). "No such source object" is given only when a `table` read's column lookup finds nothing (`connect.go:141-150`). The time limit is SSAS's alone (`internal/extract/ssas.go:76-87`).
- **The other two plan blocks.** In a plan, a failure to open the source query becomes `source_metadata_failed`, whatever its name (`inspect.go:240-258`, `decide.go:271-273`). A failure to connect becomes `source_unreachable` (`decide.go:268-270`).
- **Unreachable and refused login fit with a new kind.** Each is one wrap in the kind's `connect`.
- **"No such source object" needs the seam changed for files.** The glossary defines a source object as a table or view (`GLOSSARY.md:14`), and it arises only from `Object` reads.
- **A file still being written has no name.** It would be an unnamed failure, which the interface allows (`extract.go:108-110`). The map lists these failures as not yet specified.

### 11. The neutral description of a column

- **Fits as it stands.** `source.Column` is a name, a type as "the source's name for the type", a length, a precision and scale, a nullability, a collation, and an Oracle-only `Unconstrained` flag (`internal/source/source.go:10-31`). `Type` is free text.
- **DuckDB type names have a precedent.** An Oracle query's columns already carry DuckDB type names (`internal/definition/definition.go:49-54`, `internal/definition/oraclequery.go:16-23`). A CSV or Parquet read through DuckDB could do the same.
- **Columns with no type have precedents too.** An SSAS measure with no declared type lands as `float`, with a warning that names the override (`internal/definition/ssas.go:24-36`). The SSAS kind already stages columns by the pipeline's column overrides (`extract.go:49-51`, `internal/extract/ssas.go:231-257`). Both bear on an Excel sheet whose author declares every type.
- **Where it does not fit.** A column override is a SQL Server target type and a nullability (`schema.go:237-246`), not a type to read a cell as.

### 12. Mapping source types to a target definition

- **Fits with a new kind.** Each kind has its own derivation, and SQL Server's is the default (`decide.go:295-305`, see section 4). The mapping of source types stays inside each kind (`docs/adr/0012-...:12`).
- **The check before writing is kind-neutral.** It runs in DuckDB over the extract table (`internal/definition/check.go:49-51`).
- **But its message cannot name a cell.** It names a column, a count of rows and up to five values, and ends "handle the values in the query" (`check.go:296-356`). The map wants "a cell that does not fit its declared type fails the run and names the cell". The check cannot say that. The precedent that can is a kind's own decoder failing the extract, "naming the column and the row" (`docs/adr/0018-...:15`).
- **Released spellings are fixed.** A column's `SourceType` spelling is part of the definition history's format (`definition.go:49-55`), so a new kind's spelling is fixed once released.

### 13. Read and stage expressions

- **Fits with a new kind.** Both stay inside each kind (`docs/adr/0012-...:12`). Read expressions are written in the source's own SQL, and stage expressions are DuckDB expressions in the same statement (`docs/adr/0015-...:24`, `docs/adr/0016-...:7-12`).
- **What a file kind would have in their place.** It has no source SQL. Its "read" would be the DuckDB reader call and its options, or Go decoding into the table function's typed columns (`docs/adr/0015-...:16`).
- **Extensions stay off.** DuckDB is opened with extension autoinstall and autoload off (`internal/duck/duck.go:98-107`).

### 14. Watermarks

- **The interface fits as it stands.** Being told where to start is an optional capability, and a kind that cannot limit a read does not offer it (`extract.go:160-166`, `docs/adr/0012-...:24-26`).
- **The amendment's wording assumes SQL.** The filter is "written by the kind, in the source's own SQL" (`docs/adr/0012-...:24`).
- **`validate` refuses a watermark for SSAS alone** (`validate.go:386-387`). A file kind that offers no start would pass `validate` and fail only when `StartAt` is called (`extract.go:249-256`).
- **The family, the overlap and the cut fit with a new kind.** They are per kind and fall back to SQL Server (section 4).
- **What the watermark records needs the seam changed.** A recorded watermark holds `Source` and `Reads`, and `Reads` is "the table as the pipeline declares it, or the SHA-256 of the query's text" (`internal/source/watermark.go:343-345`, `internal/plan/watermark.go:196-204`). The format "never changes" once released (`watermark.go:326-329`).

### 15. Chunks

- **Fits as it stands, for a file kind that does not chunk.** Chunking is private to a kind that offers it (`docs/adr/0012-...:14`).
- **The declared `chunks` key belongs to SSAS.** Its values statement ends `.dax` or `.mdx` (`schema.go:224-235`), and `validate` refuses it for any other kind (`ssas.go:56-62`).
- **The word itself is a database's.** The glossary's chunk is "one statement sent to the source for one chunk value" (`GLOSSARY.md:45-47`).
- **Progress has a hook.** The interface reports a finished chunk through `Progress.ChunkFinished` (`extract.go:77-94`). That is the only hook a per-file progress would have today, under a word that does not fit.

### 16. The words

The glossary assumes a database in these entries:

- A source is "a named connection to a system" (`GLOSSARY.md:13-15`).
- A source kind is "Oracle, SQL Server or SSAS" (`:21-23`).
- A source object is "the table or view a pipeline reads in it" (`:14`).
- A source query is "a source object it names, or a statement its author wrote" (`:25-27`).
- A driver is a Go library per source kind, and "a DuckDB extension is code DuckDB loads; scoot loads none" (`:17-19`).
- A chunk is defined as above (`:45-47`).

A file source reads a set of files, which is none of these. This is the words ticket's to settle.

## What a pipeline file cannot say today

Every key a pipeline takes is listed in `PipelineFile` (`schema.go:173-215`), and no other key is allowed. None of these can be said:

- **Which files.** A path, a pattern, or a choice among several files. What is read can only be `table`, `query` or `query_file`.
- **The format and its options.** CSV, gzip, Parquet or Excel; for CSV, the delimiter, quote, header and encoding.
- **Where in a workbook.** A sheet by name or pattern, a named range, an Excel table, or a table that does not start at A1.
- **The layout of a messy sheet.** Header rows, merged headers, and title, footer, total, subtotal, repeated-header and blank rows to pass over. Values to fill down, and section headings to turn into a column.
- **Columns by header name, not position.**
- **The type to read each column as.** `columns` declares a SQL Server target type and a nullability (`schema.go:237-246`), not how a cell is read. There is no key for which words mean null either.
- **Columns that come from the file.** Its name, a date in its name, the sheet name, a row number.
- **A workbook's password.** There is no secret key on a pipeline at all. Passwords live in source and environment files (`schema.go:75`, `:109`, `:138`).
- **What to do with a file already loaded, changed, withdrawn or still being written.**

## Not established

- **Whether scoot's DuckDB has `read_csv` and `read_parquet` with autoload off** (`duck.go:98-102`). The repo does not say, and nothing was run.
- **Whether finding a CSV's or a sheet's columns reads rows,** and so whether `plan`'s "no source rows were read" could hold for a file source. That rests on DuckDB's and excelize's behaviour, which this read of the repo does not cover.
- **The wider `cli` and `engine` text.** It was not all read line by line for database wording. The places cited are the ones found by searching for the kind names and the four failures.
- **`internal/pipelinerun`, `internal/state` and `internal/tablefunc` were read only where they hold a seam the ticket names.** They were outside the packages the ticket lists.
