# Every place the code names a source kind or a format

The inventory for #521, a ticket of the map #520. It decides nothing. It was made by reading `internal/` and `cmd/` at commit `315892c` (main, 31 December 2026), and every line number is of that commit. Paths are under `internal/` unless they start with another folder.

How it was made: a search for every way a kind or a format can be named (the constants of `project`, the fields and types of a declaration, a string literal, an import of a kind's package, a type assertion in `extract`), and then a read of each place found and of the code around it. Tests were read where they hold a list of kinds or formats; a test that only uses one kind as its fixture is not listed.

Two words, as the glossary has them: a **source kind** is `oracle`, `sqlserver`, `ssas`, `local`, `sftp`, `ftp` or `s3`, and the last four are the kinds of **file source**. A **format** is `csv`, `parquet` or `excel`.

## 1. In short

- **A kind is named in about 40 places of the product's code**, in 5 packages: `project` (17), `extract` (9), `plan` (12), `cli` (3 lists in 1 file) and `state` (1). 18 of them are a switch, a list or a set of types with a case for each kind. The others name one kind, or the file sources as a class, for a rule of its own.
- **`pipelinerun` and `engine/local` name no kind**, and a test holds them to it (`TestTheEngineNamesNoSourceKind`). `pipelinerun` passes `Source.Type` through as a string, and calls two SSAS functions and one Oracle function of `definition` without asking the kind (section 3.4).
- **The twelve switches of `kindSwitches` are all there**, and the test's walk reaches each. Six places with a case for each kind are outside the walk (section 7.2). The most exposed are the two lists of literals in `cli/plan.go`, which no test holds to `project.SourceKinds`.
- **`extract` already has a contract for a connected kind**: the interfaces `connected` and `opened`, and five optional ones found by type assertion (`extract/extract.go:173-225`, `extract/files.go:209`). What a kind can do *after* it is connected is said there. What it can do *before* is said by switches in `project` and `plan`.
- **A format is named in about 45 places**, in 9 packages. No place has a case for each format: each is an `if` for one format inside code the others share.
- **Adding a kind today is 11 to 14 files edited, at about 18 places, and 2 to 5 new files, tests and docs apart** (section 8). Adding a format is about 15 files edited.

## 2. The three findings of #457

| # | Finding | Verdict |
|---|---|---|
| 1 | A new kind or format is added in about a dozen places | **Holds for a kind by files (11 to 14 edited), and is low by places (about 18).** The nine files it names are right. It misses `project/load.go` (the declaration's field and the decoding switch), `project/secrets.go`, `project/files.go` (the article of a kind), `extract/files.go` (`Reached`, and one `s3` rule), `plan/sweep.go`, `state/status.go` and the two test lists in `extract/silent_test.go` and `user_docs_keys_test.go`. It is right that the walk makes a missed switch fail, but six places are outside the walk (section 7.2). **For a format it does not hold as written**: there is no dozen switches, there are about 45 single-format branches (section 6). |
| 2 | The same shape is declared again at each layer | **Holds for a format's keys, with a correction.** The path is `project` → `pipelinerun.queryOf` → `extract.Files` → `fileread.Read`, and a column's keys are copied field by field twice (section 6.3). But the CSV keys and the conversion's keys are *not* copied field by field: they cross as one value. A new key of a column is 4 edits, of the `excel` block's sheet table 4, of the `csv` block's dialect 3, of the conversion 2. The preview's types (five layers) were not counted: the map rules them out of scope. |
| 3 | Excel is a branch inside shared code | **Holds, and so is Parquet.** `fileread.Read.into` sends Parquet away first (`fileread/fileread.go:247`), then picks between two fillers with `if r.Format == Excel` (`:277`). `conversion.Column` holds `noSerials`, `date1904`, `shortDate` and `refusal` (`conversion/conversion.go:167-176`), and `conversion.Place` holds `Sheet`, `Row` and `Col` beside a CSV file's `Record` (`:88-93`). One correction: the workbook's own decoding is already a package of its own, `internal/workbook` (ADR 0027). What is a branch is the part of the read that sits in `fileread`. |

## 3. Every place that names a kind, by what it asks

"Each" means a case for each of the seven kinds. "Class" means it asks only whether the source is a file source, and names no file kind. The last column says whether the place could read one description of the kind, and what it would need from it.

### 3.1 The declaration and its keys

| Place | Names | What it asks | From one description? |
|---|---|---|---|
| `project/schema.go:64-78` | each | The seven constants, the values of `type` | Yes: the kind's name |
| `project/kinds.go:11` `SourceKinds` | each | The list every walk reads, in the order a message lists them | Yes: it becomes the list of descriptions. The order is in an error's wording (`load.go:518`) |
| `project/kinds.go:15,18` `FileSourceKinds`, `IsFileSource` | 4 file kinds | Which kinds are file sources | Yes: one fact of the kind |
| `project/schema.go:81-255` | each | A struct for each kind's keys, read by reflection for decoding and for the schema. `SFTPSource`, `FTPSource`, `S3Source` also have rules in files of their own (`sftp.go`, `ftp.go`, `s3.go`) | Yes: the kind's own type |
| `project/load.go:52-58` | each | `Source` has a pointer field for each kind, and `Type` says which is set | Needs a way to hold any kind's declaration. `TestEveryDeclarationOfASourceIsOfAListedKind` counts these fields |
| `project/load.go:524-544` `decodeSource` | each | Reads `type` first, then decodes into the kind's struct | Yes: a new empty declaration of the kind |
| `project/validate.go:107-158` `validateSource` | each | The rules of a source file. Oracle, SQL Server and SSAS share `c.connection`; `local` is inline; the others call `c.sftp`, `c.ftp`, `c.s3` | Yes: a check of the kind. It needs the loader's `check` to report by position |
| `project/jsonschema.go:64-90` `schemaGen.source` | each | The schema of a source file: the struct, a title, and for SSAS and SFTP extra rules (`not`, `oneOf`, `dependentRequired`) | Yes: the struct, the title and the extra rules |
| `project/jsonschema.go:95-112` `enums` | each | `<Kind>Source.Type` is the one value; and the closed sets of five keys of four kinds | Yes: the same |
| `project/files.go:40-45` `aKind` | `sftp`, `ssas`, `ftp`, `s3` | "a" or "an" before the kind in a message | Yes: the article, or the kind's name in a sentence |

### 3.2 Secrets and connection values

| Place | Names | What it asks | From one description? |
|---|---|---|---|
| `project/secrets.go:17-35` `Source.secrets` | each | The keys that are secrets. It panics on a kind it does not name, so that none is printed | Yes: the list. `local` has none; SFTP has three, S3 two |
| `project/resolve.go:214-262` `Source.EnvVars` | each | Every variable the source refers to. Listed key by key for four kinds; FTP and S3 have `refs` methods | Yes: could be derived from the struct, every `Value` field |
| `project/resolve.go:268-289` `Source.ResolveProblems` | each | Calls the kind's `ResolveAt` and keeps the problems | Yes |
| `project/resolve.go:294-497`, `ftp.go:71`, `s3.go:159` | each | A `Resolved<Kind>Source` type and a `ResolveAt` for each kind | Yes: the kind's own. Its result is what `extract` connects with |

`engine/local` calls `EnvVars`, `ResolveProblems` and `SecretEnvVars` for doctor, run, preview and suggest, and names no kind doing it (`doctor.go:244-265,474,523`, `run.go:677-702`, `preview.go:60-67`, `suggest.go:204-211`, `events.go:43`).

### 3.3 The connection

| Place | Names | What it asks | From one description? |
|---|---|---|---|
| `extract/connect.go:38-56` `Connect` | each | "The one place a declaration becomes a source of its kind": calls the kind's connect function | Yes: the function. Its signature differs only for SSAS, which takes `ConnectOptions` (retry, progress, warn) |
| `extract/oracle.go`, `sqlserver.go` | 1 each | Resolve, convert the resolved source to the driver's `Config` (the same fields, by a type conversion), connect, name a refused login, wrap as `cataloguedSource[O]` with the kind's object parser, its "no such object" error and its note | The kind's own |
| `extract/ssas.go:36-62` (352 lines in all) | `ssas` | Resolve, open the XMLA trace, connect with or without retry. The rest of the file is the SSAS read: chunks, the time limit, the columns an MDX statement lacks | The kind's own. It is the one kind whose read is written in `extract` and not in its package |
| `extract/sftp.go`, `ftp.go`, `s3.go`, `files.go:303-315` `connectLocal` | 1 each | Resolve, copy the resolved source into the driver's `Config` field by field, connect, check, word the failure by its step, give the shared `fileSource` a `dial` to connect again, an `Address` and a note | The kind's own: section 5 |
| `extract/connect.go:60,94` | class | `to.(*fileSource)`: gives a file source the lookup (for a workbook's password), and reads `ageUnknown` for doctor | Needs no kind. Both could be part of what any connected source answers |
| `extract/files.go:290-301` `Reached` | `local`, `s3`, class | What doctor's `source_connects` says was done. A database kind gets the default | Yes: a sentence of the kind |
| `extract/connect.go:71-80` `Checked.Note` | none | Each kind's connect sets the note: which setting leaves the connection unencrypted or unchecked, and for FTP whether the server offers MLSD | Already the kind's own, through `connected.check` |

### 3.4 What a plan decides by

`plan` gets the kind as `Source.Type`, a string, and never a connection.

| Place | Names | What it asks | From one description? |
|---|---|---|---|
| `plan/decide.go:201-209` `Source.kind` | each (by `SourceKinds`) | The kind by its name; an empty type is SQL Server; any other panics | Yes: a lookup |
| `plan/decide.go:198` `readsFiles` | class | Used at `decide.go:432,438,1227`, `reread.go:138,164,166`, `sweep.go:77`, `parquet.go:128` | Yes: one fact |
| `plan/decide.go:1145-1166` | each | Which function of `definition` derives the target definition from the source's columns. Oracle picks by table or query; a file source by Parquet or not | Yes: the function, given the query and the format |
| `plan/decide.go:1119-1130` | `ssas` | The server's column names are turned into target names (`definition.NameSSASColumns`) | Yes: an optional step of the kind |
| `plan/decide.go:1175` | `sqlserver` | A query's code-page strings are refused | Yes: an optional check of the kind |
| `plan/watermark.go:82-113` | each | The watermark's type family. SQL Server and Oracle ask `source`; SSAS has none; a file source has only the age of a row (ADR 0022) | Yes: a function, or "none" |
| `plan/watermark.go:143-155` `less` | `sqlserver`, `oracle` | A recorded value less the overlap. Panics on any other kind | Yes: part of a kind that takes a watermark |
| `plan/watermark.go:158-167` `cut` | `sqlserver`, `oracle` | A reread's start held to what its column holds. Panics on any other | Yes: the same |
| `plan/decide.go:429` | `ssas` | An SSAS failure to connect is already whole sentences, and is worded apart | Yes: a flag, or the kind words its own failure |
| `plan/decide.go:935-943` | `s3` | Warns that `settled_for` waits for nothing on S3 | Yes: one fact of the kind (a listed file is whole) |
| `plan/sweep.go:83` | `ssas` | Why a sweep has no effect, worded for SSAS | Yes: follows from "takes no watermark" |
| `plan/result.go:55` | each | `source_type` in the plan's JSON document is the kind's name | Yes: the name. The value is a JSON contract |

Before any of that, `project` decides by kind what a pipeline may declare:

| Place | Names | What it asks | From one description? |
|---|---|---|---|
| `project/validate.go:246-264` | each, in three groups | SSAS: `statementKeys`, and query files end `.dax` or `.mdx`. Oracle and SQL Server: one of `table`, `query`, `query_file`, `files`. File kinds: `fileKeys`, `csvBlock`, `excelBlock`. Panics on any other | Yes: which of the three ways of reading the kind takes |
| `project/validate.go:271-288` | `ssas`, class | SSAS: language, chunks, the placeholder, the read-only guard (`guard.go`), `rename`, the time limit. Any other kind: `ssasOnly` refuses those keys. File sources: `fileStrategy` and `fileColumns`; any other: `strategy`, `noFiles`, `overrides` | Yes for the grouping. The SSAS rules themselves are the kind's own |
| `project/validate.go:407-476` | `ssas` | `watermark`, `duplicate_keys: newest` and `overlap` are refused for SSAS, each with its own sentence | Yes: "takes no watermark", and the reason as text |

`pipelinerun` names no kind, and still does three things for one. `inspect.go:447-493` (`takeColumns`) gives an MDX extract with no row its columns, when `SourceQuery.NoRow` says so. `check.go:42` asks every definition for its `OracleDates`, which only a definition derived from Oracle has. `queryOf` (`inspect.go:497-539`) fills `Language`, `Rename`, `Overrides` and `Chunks` for every kind, and a kind with no use for them ignores them (`extract/extract.go:45-68`).

### 3.5 The read

Inside `extract` the read is already behind interfaces, so few places name a kind.

| Place | Names | What it asks | From one description? |
|---|---|---|---|
| `extract/extract.go:173-225` | none | `connected` (open, check, close) and `opened` (columns, extract, close); and `startable`, `narrowable`, `ranged`, `columnsLacking`, found by type assertion | This is the contract a kind implements today |
| `extract/connect.go:103-249` | `oracle`, `sqlserver` by type | `catalogued[O]` and `cataloguedSource[O]`: one implementation for the two kinds whose columns come from a catalogue | Shared by two kinds, generic over the object's type |
| `extract/files.go:316-339` `fileSource` | class | One implementation for the four file kinds, over `filesource.Driver` | Section 5 |
| `extract/files.go:366` | `s3` | A listing is not widened to the whole folder on S3, which lists by prefix alone | Yes: one fact of the driver |
| `extract/extract.go:79-83`, `connect.go:16-26` | `ssas` in comments | `Options.TimeLimit` and `ConnectOptions.Retry` are read by SSAS alone | Already optional |

Under `extract`, each kind has a package: `oracle`, `sqlserver` (over `mssql`), `ssas` (over `xmla`), `sftpsource`, `ftpsource`, `s3source`, and `filesource` holds the local driver. `source` and `definition` hold pure functions named by kind: section 4.

### 3.6 The wording of the CLI

`cli` imports `engine` and `engine/local` alone, so it cannot read `project`'s lists and repeats them as literals.

| Place | Names | What it asks | From one description? |
|---|---|---|---|
| `cli/plan.go:86` `sourceTypeSSAS` | `ssas` | `plan.go:162`: "A clean plan does not prove the account may read the rows" | Not from `project`. Needs the fact in the plan's document, or a description `cli` may import |
| `cli/plan.go:92` `fileSourceTypes` | 4 file kinds | `readsFiles`: the pipeline reads data files, even when none was listed | The same |
| `cli/plan.go:93` `fetchedSourceTypes` | `sftp`, `ftp`, `s3` | `plan_files.go:83`: "fetched" or "read in place" | The same. In `extract` this is `fileSource.local == nil` |
| `cli/status.go:203-213`, `status_history.go:206-228` | none | Print the recorded kind and source type as text | Needs nothing |
| `cli/cli.go:75-96`, `cli/log.go:170` | formats, `ssas` in help text | Words only | Needs nothing |

### 3.7 The records

| Place | Names | What it asks | From one description? |
|---|---|---|---|
| `extract/sftp.go:56`, `ftp.go:46`, `s3.go:50,82-95`, `files.go:314` | 1 each | `Address{Kind, Host, Root}`: where the files are, compared for ever. Each kind writes its host its own way | Yes: the kind's own. The values are recorded, so none may change |
| `pipelinerun/matching.go:21`, `state/loaded_files.go:34-81` | none | Keep the address as a JSON document | Needs nothing |
| `engine/local/run.go:816`, `state/records.go:110` | none | `source_kind` of a run's record is `Source.Type` | The name, which is a record and never renamed |
| `state/status.go:166` | class | A record of a file source must have a file pattern (`IsFileSource`) | Yes: one fact |

## 4. The pure packages (for #523)

`project`, `source`, `definition` and `plan` import no DuckDB (`imports_test.go:80`). Each names kinds:

| Package | Switches with a case for each kind | Lists | Named for one kind |
|---|---|---|---|
| `project` | 7: `decodeSource`, `validateSource`, the pipeline's rules, `EnvVars`, `ResolveProblems`, `secrets`, `schemaGen.source` | `SourceKinds`, `FileSourceKinds`, `enums` | 7 declaration structs, 7 resolved structs, 7 `ResolveAt`; `sftp.go`, `ftp.go`, `s3.go`, `ssas.go`, `encryption.go`; `aKind`; the SSAS rules in `validate.go` and `guard.go` |
| `plan` | 2: the derivation, the watermark's family (and `less`, `cut` for two kinds) | none of its own: it reads `project.SourceKinds` | 5 single-kind branches (section 3.4) |
| `source` | none | none | `ParseSQLServerObject`, `SQLServerSelect`, `SQLServerQueryFrom`, `SQLServerUnicodeType`, `SQLServerWatermark`, `SQLServerCut`, `SQLServerLess`; the same for Oracle, with `OracleQuery`, `OracleQueryWatermark`, `OracleTimestamp`, `OracleEmptyFlags`, `OracleCompanion` |
| `definition` | none | none | `FromSQLServerTable`, `FromOracleTable`, `FromOracleQuery`, `FromOracleResult`, `OracleDates`, `FromSSASStatement`, `NameSSASColumns`, `ShortSSASName`, `ServerSSASName`, `FromFileColumns`, `FromParquetColumns`, `ParquetStaged`, `ParquetLandsAs` |

What this means for one description of a kind:

- **Everything `project` and `plan` ask of a kind is pure today.** A description that held only those parts (the declaration, its rules, its secrets, its variables, what a pipeline may declare, the derivation, the watermark) could live in a pure package.
- **The connection is not pure.** A kind's connect function takes a `*duck.DB` and imports its driver. One description that also held the connection could not be imported by `project` or `plan` under the rule as it stands.
- **The kind's packages already import the pure ones**: `oracle`, `sqlserver` and `ssas` may import `project`, `source`, `definition` and `plan` (`imports_test.go:199-210`). The three file drivers import `filesource` alone, and get their configuration from `extract`.
- **Functions of one kind in `source` and `definition` are called from both sides**: `plan` calls `source.OracleWatermark` and `definition.FromOracleTable`; the `oracle` package calls `source.OracleSelect`. They are the pure half of a kind already, spread over two packages by what they do and not by kind.
- **`plan` imports `project` only for names**: the kind constants, `SourceKinds`, `IsFileSource`, `UnnamedKindError`, the strategies and `FormatParquet`.

## 5. The file kinds (for #525)

A file kind crosses two seams: the switch in `extract.Connect`, as any kind, and `filesource.Driver` under the shared `fileSource`.

**`filesource.Driver`** (`filesource/filesource.go:40-63`): `Check`, `List`, `Fetch`, `Close`. One optional interface, `ListedFetcher` (`:69`), which S3 alone implements (`s3source/s3source.go:131`) and `extract/fetch.go:346` finds by type assertion. Two errors a driver marks: `ErrNoFolder` and `ErrLost`. One suite every driver passes: `filesource/drivertest`.

**What `extract` asks of a file kind beyond `Driver`**, each written in the kind's connect function:

| Asked | `local` | `sftp` | `ftp` | `s3` |
|---|---|---|---|---|
| Resolved source copied to the driver's `Config` | the root alone | 10 fields | 10 fields | 12 fields |
| A `dial` to connect again after a lost connection | none | yes | yes | yes |
| Read in place, not fetched (`fileSource.local`) | yes | no | no | no |
| A failure worded by its step, and a refused login named | no | `sftpsource.Error` | `ftpsource.Error` | `s3source.Error` |
| `Address.Host` | empty | `host:port` | `host:port` | `s3://bucket` or `host:port/bucket` (`s3Host`) |
| The note of doctor | none | `trust_host_key` | encryption, and MLSD | `http://`, or the certificate |
| `ageUnknown` | no | no | when the server has no MLSD | no |
| A method of the concrete driver | `Stat`, `Path` | none | `OffersMLSD` | none |

The three remote connect functions have the same shape: resolve, build the config, connect, check, wrap the error, return a `fileSource`. The error wrapping is written three times (`sftp.go:35-47`, `ftp.go:67-80`, `s3.go:64-77`) over three error types with the same two fields, `Part` and `Refused`.

**Where a place names a file kind, and where only the class:**

| Names a file kind | Why |
|---|---|
| Every "each" row of section 3 | A case for each kind |
| `extract/files.go:292-294` `Reached` | `local` and `s3` have sentences of their own |
| `extract/files.go:366` | `s3` lists by prefix alone |
| `plan/decide.go:936` | `settled_for` on `s3` |
| `cli/plan.go:93` | `sftp`, `ftp`, `s3` are fetched |
| `project/files.go:41` | the article |
| `extract/silent_test.go:32-34` | `local` has no connection to go silent |

| Names only the class | |
|---|---|
| `project/validate.go:254` (the four are listed, and treated as one), `:283-304` | what a pipeline may declare |
| `plan`: `readsFiles` at 8 places; the derivation and the watermark's family list the four and treat them as one | |
| `extract/connect.go:60,94`; all of `files.go`, `fetch.go`, `parquet.go`, `preview.go`, `file_columns.go` but line 366 | |
| `state/status.go:166`; `cli/plan.go:92` | |
| `project.Pipeline.ReadsFiles` (`load.go:92`) asks the pipeline and not the source: it has `files`. `pipelinerun` and `engine/local` use it at 10 places, and `plan/reread.go:72` at one | |

So below `extract.Connect`, three facts are all that tell one file kind from another outside its driver: read in place or fetched, a listed file is whole (S3), and the listing is by prefix alone (S3).

## 6. The formats (for #526)

### 6.1 Where a format is named

No place has a case for each format. `project.formats` and `builtFormats` (`project/schema.go:270-273`) are the only lists, and both hold all three.

| Package | Place | Format | What it asks |
|---|---|---|---|
| `project` | `schema.go:262-273` | all | The constants and the two lists |
| | `schema.go:330,332` | `csv`, `excel` | `PipelineFile.CSV` and `.Excel`, the blocks. Parquet has none |
| | `files.go:87-97` `format` | all | The format is one of the list, and built |
| | `files.go:113`, `jsonschema.go:44` | `csv`, `excel` | The keys that need `files`, twice |
| | `files.go:141` | `parquet` | `parquetColumns` (`parquet.go`): a Parquet pipeline's columns have rules of their own |
| | `files.go:198-222`, `csv.go:144-156`, `file_columns.go:201`, `sheet_layout.go:157,176` | `excel` | A branch in the rules CSV and Excel share: a column by its letter, `serials`, `short_date`, the workbook's column keys, `from: sheet_name` |
| | `csv.go:51-56`, `files.go:229-250` | `csv`, `excel` | A block is of its own format alone |
| | `load.go:140-160` `FileBlock` | `csv`, `excel` | The conversion's keys from whichever block |
| | `load.go:183`, `csv.go:28-48` | `excel`, `csv` | `SheetTable`, `CSVKeys` |
| | `secrets.go:38-55`, `file_columns.go:80`, `undeclared_sheet.go` | `excel` | The workbook's password, sheet parts, a pipeline with no columns |
| | `fingerprint.go:89,142-145` | all, `excel` | The format and the sheet table are in the fingerprint |
| `pipelinerun` | `inspect.go:257` | `parquet` | Only a Parquet column's entry is an override |
| | `inspect.go:395-420` `compareFiles` | `parquet` | Footers are compared before a plan, when `ComparesFiles` says so |
| | `inspect.go:497-530` `queryOf` | all | Copies every format's keys into `extract.Files`, whatever the format |
| | `preview.go:105-126` | all | Which of three previews; and "not yet built" for any other |
| | `suggest.go` | `excel` | Drafts from a workbook |
| `extract` | `files.go:29-65` `Files` | all | `Format`, `CSV`, `Excel`, `Block`, `PasswordVar` side by side |
| | `files.go:400,406` | `excel`, `parquet` | The password is looked up; a Parquet column's declared type is dropped |
| | `parquet.go` | `parquet` | `ComparesFiles`, `CompareFiles`, `FileFooter` |
| | `preview.go` | `csv`, `excel` | `FileRecords`; `FileSheets`, `DraftBook`, `NoWorkbookPassword` |
| | `files.go:788-806` `readerOf` | none | Builds one `fileread.Read` for any format |
| `fileread` | `fileread.go:31`, `excel.go:38`, `parquet.go:21` | 1 each | The constants, again, as strings equal to `project`'s |
| | `fileread.go:245-251` | all | Parquet goes to `r.parquet`; any unknown is "not built" |
| | `fileread.go:277-292` | `excel` | `excelReader` or `csvReader`, both a `tablefunc.Filler` |
| | `holds.go:26` | `parquet` | A footer says whether a file holds a row |
| | `preview.go:85`, `sheetwatch.go:195,627`, `draftbook.go:22` | 1 each | A method of `Read` that refuses any other format |
| | `row_columns.go:62` | `excel` | Only a workbook gives a sheet's name or part |
| | `fileread.go:34-76,129-156` | all | `Column` has `FillDown`, `HeadingIn`, `Like`, `RightOf` (workbook), `AsWritten` (CSV), `FileType` (Parquet). `Read` has `CSV`, `Excel`, `FirstRecord` (CSV), `watch` (workbook) |
| `conversion` | `conversion.go:88-104,167-176`, `keys.go:37-57`, `stored.go`, `reason.go` | `excel` | `Place.Sheet/Row/Col`; `Column.noSerials/date1904/shortDate/refusal`; `Keys.NoSerials/ShortDate`; `Block.ShortDate`; `Stored` and `Cell`; the reasons of a cell |
| `plan` | `decide.go:83-84`, `parquet.go`, `decide.go:1161` | `parquet` | `Files.Format`, `Files.Parquet`, `readsParquet`, the derivation |
| `definition` | `files.go`, `parquet.go` | CSV and Excel together; `parquet` | `FromFileColumns`; `FromParquetColumns`, `ParquetStaged`, `ParquetLandsAs` |
| `engine/local` | `local.go:83-108`, `run.go:326` | `excel` | A workbook with a password is held in memory |
| | `suggest.go:50-161` | `excel` | Suggest is of workbooks alone |
| `cli` | `preview.go:18,73,99,109`, `preview_sheets.go:17` | `parquet`, `excel` | The constants a third time, as literals; which preview to print |

`internal/workbook` is the Excel format reader as ADR 0027 names it, and `internal/suggest` drafts from a workbook. CSV's tokenizer is in `fileread` (`tokenizer.go`, `start.go`, `header.go`, `cut.go`, `decode.go`, `csv.go`); Parquet is read by DuckDB from `fileread/parquet.go`.

### 6.2 How the three formats differ in the read

| | CSV | Excel | Parquet |
|---|---|---|---|
| Who decodes the file | `fileread`'s tokenizer | `internal/workbook` | DuckDB |
| How rows reach DuckDB | `tablefunc.Filler` (`csvReader`) | `tablefunc.Filler` (`excelReader`) | a statement over `read_parquet` |
| Goes through `conversion` | yes, as text | yes, as text or a stored value | no: the types are the file's |
| Columns known | from the pipeline | from the pipeline | from the footers, compared first |
| A block of its own | `csv` | `excel` | none |
| Preview | records | sheets, and the stored cells | columns and types |
| Asked before the extract | nothing | the password | footers, `CompareFiles` |

Two of the three share one path (`fileread.go:252-292`) and differ in the filler. Parquet shares only the `Read` struct and `Into`.

### 6.3 A format's keys across the layers

| Shape | `project` | `pipelinerun.queryOf` | `extract` | `fileread` | Edits for one new key |
|---|---|---|---|---|---|
| A column's keys of how it is found (`header`, `column`, `optional`, `fill_down`, `heading_in`, `like`, `right_of`) | `ColumnOverride` in `schema.go` → `FileColumn` (`load.go:96-135`) | copied field by field (`inspect.go:510-516`) | `FileColumn` (`files.go:79-92`), copied field by field in `listedColumns` (`:823-834`) | `Column` (`fileread.go:34-76`) | 4 struct fields and 3 copies |
| The sheet table (`sheet`, `range`, `header_rows`, `every_row_has`, ...) | `Excel` in `schema.go` → `SheetTable` (`load.go:162-200`) | copied field by field (`inspect.go:504-509`) | `ExcelKeys`, an alias of `fileread`'s | `ExcelKeys` (`excel.go:42`) | 3 struct fields and 2 copies |
| The CSV dialect | `CSV` in `schema.go` → `CSVKeys` (`csv.go:16-48`) | one type conversion, `extract.CSVKeys(p.CSVKeys())` | an alias of `fileread`'s | `CSVKeys` | 3 struct fields and 1 copy; the two `CSVKeys` must match field for field or the conversion does not compile |
| The conversion's keys of a column and of the block | `conversion.Keys`, `conversion.Block`, built in `project` (`FileBlock`, `conversionKeys`) | passed as they are | aliases | aliases | 1 struct field and 1 copy: `conversion` owns the shape |

So the conversion's keys already cross unchanged, owned by `conversion`, which `project` imports. The other three are owned twice, by `project` and by `fileread`, and `project` may not import `fileread`, which imports DuckDB.

## 7. The tests' own lists (for #528)

### 7.1 Lists with a line for each kind

| Test | List | Held to `SourceKinds`? | What a new kind adds |
|---|---|---|---|
| `source_kinds_test.go` | `kindSwitches`, 12 checks | — | nothing, unless it brings a new switch |
| | `kindSamples`, 7 samples of 11 fields | yes: a kind with no sample fails | one sample |
| | `TestEveryDeclarationOfASourceIsOfAListedKind` | counts the pointer fields of `project.Source` | nothing |
| `imports_test.go` | `kinds`, 6 packages (`local` has none) | no | its package |
| | `allowed`, a line for each package | a package not in the table fails | 1 to 3 lines |
| | `kindNames`, 28 names, 4 for each kind | no | 4 names |
| | `usesGoOra`, `usesGoMSSQLDB`, `usesSFTP`, `usesFTP`, `usesS3`, and a path constant and a check for each library | no | a list, a constant and a rule in `checkImport` |
| `extract/silent_test.go` | `overConnection`, 10 lines, and `noConnection` | yes: a kind in neither fails | a line for each sort of connection it has, and a `find` function |
| `user_docs_keys_test.go:129` | walks `SourceKinds` | yes | a page `docs/reference/<kind>-source.md` with every key of its schema |
| `user_docs_examples_test.go:77-85` | `goodSources`, 7 files | no | one source file |
| `file_sources_docs_test.go:136-145` | the `Address` of each file kind, by the text of its Go line | no | one line, for a file kind |
| `filesource/drivertest` | the suite every driver passes | a driver calls it from its own test | a call |

### 7.2 Places with a case for each kind that the walk of `kindSwitches` does not reach

| Place | What happens if a new kind is missed |
|---|---|
| `cli/plan.go:92-93`, the two lists of literals | Nothing fails. A new file kind is still seen to read files once it lists any (`p.Files != nil`), but a pipeline whose source was not reached is worded as a table's, and a fetched kind is said to be read in place |
| `project/jsonschema.go:95-101` `enums` | The schema's `type` has no enum, and `checkSchema` fails: reached, but by another switch's check |
| `project/load.go:524-544` `decodeSource` | The kind cannot be declared, and `checkValidate` fails: reached the same way |
| `project/kinds.go:15` `FileSourceKinds` | A file kind is taken for a database wherever the class is asked. By reading, the walk's `checkFamily` fails: `plan` then starts a read at the watermark (`decide.go:1227`) where the sample wants the rows aged. Not run |
| `project/files.go:41` `aKind` | A message says "a" where it should say "an" |
| `extract/files.go:290` `Reached` | The default sentence, which is right for a kind with a login |
| `imports_test.go` `kinds` and `kindNames` | `engine/local` and `pipelinerun` could name the new kind unseen |

### 7.3 Lists of formats

There is no test that walks the formats as `source_kinds_test.go` walks the kinds. `user_docs_examples_test.go:93-99` has a known-good pipeline for each format. `user_docs_keys_test.go:247,261` lists the blocks `csv`, `excel`, `chunks`. `csv_read_floor_test.go` and `excel_read_floor_test.go` hold the two read floors. `imports_test.go:55-57` names `internal/workbook` as the one format reader that imports the standard library alone.

## 8. What adding one costs today

Counted as files edited and files made, from the places above. Tests and docs are counted apart.

### 8.1 A kind

| | A database kind | A file kind |
|---|---|---|
| `project/schema.go`: the constant and the struct | 1 | 1 |
| `project/kinds.go`: the lists | 1 | 1 |
| `project/load.go`: the field and the case | 1 | 1 |
| `project/validate.go`: a source's rules; the pipeline's group | 1 | 1 |
| `project/resolve.go`: `EnvVars`, `ResolveProblems`; the resolved type and `ResolveAt` | 1 | 1 |
| `project/secrets.go` | 1 | 1 |
| `project/jsonschema.go`: `source` and `enums` | 1 | 1 |
| `project/files.go`: `aKind`, by the kind's first sound | 0 or 1 | 0 or 1 |
| `extract/connect.go` | 1 | 1 |
| `plan/decide.go`: the derivation | 1 | 1 |
| `plan/watermark.go`: the family; `less` and `cut` with a watermark | 1 | 1 |
| `cli/plan.go`: the lists | 0 | 1 |
| `extract/files.go`: `Reached`, if the default is wrong | 0 | 0 or 1 |
| `schemas/source.schema.json`, generated | 1 | 1 |
| **Files edited** | **11 or 12** | **12 to 14** |
| New: the kind's package | 1 | 1 |
| New: `extract/<kind>.go` | 1 | 1 |
| New: `project/<kind>.go`, as `sftp.go`, `ftp.go` and `s3.go` are | 0 or 1 | 1 |
| New: files of `source` and `definition` for its statements, types and watermark | 2 or more | 0 |
| **Files made** | **4 or 5** | **2 or 3** |
| **Places edited inside those files** | **about 18** | **about 19** |

Tests: a sample in `source_kinds_test.go`; four edits in `imports_test.go`; lines in `extract/silent_test.go`; a file in `user_docs_examples_test.go`; for a file kind a line in `file_sources_docs_test.go` and a call of `drivertest`; a fixture in `testdb` and a service in `compose.yaml`. Docs: `docs/reference/<kind>-source.md`, held by a test, and the pages that list kinds, which were not read for this ticket.

### 8.2 A format

There is no walk to follow, so this is counted from the places an Excel branch sits in today, for a format that is read as text through `conversion`, as CSV and Excel are.

| File edited | Why |
|---|---|
| `project/schema.go` | the constant, both lists, its block's field and struct |
| `project/files.go` | the keys that need `files`; its block's rules; the branches on Excel |
| `project/jsonschema.go` | `dependentRequired` |
| `project/load.go` | `FileBlock`, and what its block says |
| `project/csv.go`, `file_columns.go`, `sheet_layout.go` | where a column's keys are of one format |
| `project/fingerprint.go` | its block's keys |
| `pipelinerun/inspect.go` | `queryOf` |
| `pipelinerun/preview.go` | the preview's switch |
| `extract/files.go` | `Files`, and `readerOf` |
| `extract/preview.go` | what a preview asks of it |
| `fileread/fileread.go` | the switch, the filler, `Read`'s fields |
| `cli/preview.go` | the constant and what is printed |
| `schemas/pipeline.schema.json`, generated | |
| **About 15 files edited**, and its own new files in `fileread` | |

A format that is not read through `conversion`, as Parquet is not, also edits `plan/decide.go` and adds files to `plan`, `definition` and `extract`, as `parquet.go` is in each.

## 9. What was not read

- The reference pages and the tutorials that list kinds or formats. The docs tests that name them are in section 7.
- The kind packages themselves, below their exported functions: what `oracle`, `ssas` or `s3source` does inside is the kind's own.
- The preview's types across `extract`, `pipelinerun`, `engine`, `engine/local` and `cli`, which the map rules out of scope.
