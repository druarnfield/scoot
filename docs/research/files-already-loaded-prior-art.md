# How other loaders pick files, and remember which they have loaded

Research for issue #337, on the map in #333. Researched on 26 December 2026.

**Question.** For dlt's filesystem source, Airbyte's file-based sources, Snowflake `COPY INTO` and Snowpipe, Databricks Auto Loader, Azure Data Factory, Fivetran's file connectors and Meltano: how a set of files is named; what identifies a file as already loaded; what happens when a loaded file changes, is replaced or is withdrawn; how long the list is kept and what forgetting costs; what operators can do to it. Which cases in their trackers loaded a file twice or missed one.

**Not redone.** The [transcript on what identifies a file][file-id] (the table of four identities against five arrivals) and `docs/research/load-state-prior-art.md` on branch `research/load-state-prior-art` (where state is stored and how its shape is versioned). This note only adds how files are chosen and what each tool keys on.

**Labels.** **[read]** means I read it in the linked source. **[inferred]** is my reading across sources. **[not found]** means the source I read does not say. Docs pages were read through a page fetcher that summarises, so quoted words are the fetcher's quotes of the page; I read the Airbyte, pipelinewise and dlt code as source files. Nothing was run. "Identity" is what a tool compares to decide a file was already loaded.

---

## 1. The answer in one table

| Tool | How files are named | Identity of a loaded file | Changed file under the same name | List kept | Operator levers |
|---|---|---|---|---|---|
| dlt `filesystem` | glob over a bucket URL | modification date as a cursor; `file_url` is the resource's primary key | picked up again if its modification date moved past the cursor (inferred) | one cursor value in pipeline state, plus hashes of items at the cursor value | `dlt pipeline drop --state-paths`, edit state, `end_value` backfill |
| Airbyte file-based (S3, SFTP and others) | globs; a start date | name plus last-modified time, per file, in a `history` map | re-read when last-modified is newer than the recorded time | up to 10,000 files; then a time window of 3 days | reset the stream; `start_date`; days-if-full |
| Snowflake `COPY INTO` | `FILES` list or `PATTERN` regex | per table: name, size, ETag, row count, load time | skipped (same name, same checksum); a re-staged modified file counts as a new file once its modified time or checksum moves | 64 days; older files are skipped by default | `FORCE`, `LOAD_UNCERTAIN_FILES`, `PURGE` |
| Snowpipe | stage path and pattern | file path and name, per pipe | ignored, even if modified, while its record exists | 14 days | recreate the pipe, a documented reload procedure |
| Databricks Auto Loader | path plus `pathGlobFilter` | file path; last-modified too when `allowOverwrites` is on | not reprocessed by default; reprocessed whole with `allowOverwrites` | every file in a RocksDB checkpoint, until `maxFileAge` expires it | `cloud_files_state()`, `cleanSource`, `maxFileAge`, new checkpoint |
| Azure Data Factory copy | wildcard, prefix, list file, folder per date | none: a time window on last-modified, the author's trigger window | copied again if modified in the window | none per file | the window, `deleteFilesAfterCompletion`, rerun a window |
| Fivetran file connectors | base folder plus a regex (or a whole folder) | last-modified date picks files; rows keyed by file name and line | author's choice: replace, append as a new version, or key by a column | not documented | key option fixed after first sync; connection re-sync |
| Meltano taps (pipelinewise `tap-s3-csv`, `tap-spreadsheets-anywhere`) | prefix plus regex; a start date | one bookmark per table: the last-modified of the newest file synced | re-read if newer than the bookmark | one timestamp | edit state with `meltano state`; `start_date` |

**[inferred] Three families.** (a) A high-water mark on modified time (dlt, Meltano taps, Fivetran, Data Factory). (b) A list of files seen (Snowflake, Snowpipe, Auto Loader, and Airbyte as a bounded list on top of a mark). (c) Nothing kept by the tool; the author's schedule is the memory (Data Factory with date folders).

---

## 2. Each tool

### dlt filesystem source

- **[read]** Files are chosen by `bucket_url` and `file_glob`. The glob defaults to non-recursive; `**` makes it recursive. <https://dlthub.com/docs/dlt-ecosystem/verified-sources/filesystem/basic>
- **[read]** The resource is declared with `primary_key="file_url"`, and `incremental` is an optional cursor on listed files, "with `modification_date` being the most common choice". <https://github.com/dlt-hub/dlt/blob/devel/dlt/sources/filesystem/__init__.py>
- **[read]** With `dlt.sources.incremental("modification_date")` dlt will "only load files that have been updated since the last time dlt processed them", by checking metadata. The page does not say how a changed file is treated. <https://dlthub.com/docs/dlt-ecosystem/verified-sources/filesystem/basic>
- **[read]** Where the state sits: in the pipeline state, at `sources.<source>.resources.filesystem.incremental.modification_date.last_value`, as one user read it out of `pipeline.state`. <https://github.com/dlt-hub/dlt/issues/2271>
- **[read]** Generic incremental rules: the newest cursor value is stored and becomes `start_value`; `initial_value` is inclusive and `end_value` exclusive; rows are deduplicated at the boundary by "a content hash", or by the primary key when one is set; dedup is off with `range_start="open"` or a `lag`. A run with `end_value` set "will not modify the existing incremental state". <https://dlthub.com/docs/general-usage/incremental/cursor>
- **[inferred]** For files the boundary hashes are of the `file_url` primary key, so what dlt remembers is one date and the names of files that share the newest date. A file that arrives with an older modified time than the cursor is never picked up. A file replaced under the same name gets a newer modified time and is picked up again. Neither is stated on the page; the second follows from the first claims.
- **[read]** The `replace` shorthand "resets the filesystem incremental on each run, so dlt reads all files again"; the dictionary form keeps the state. <https://dlthub.com/docs/dlt-ecosystem/verified-sources/filesystem/basic>
- **[read]** What operators can do: `dlt pipeline <name> drop --state-paths <path>` resets a slot of state, and `--state-only` wipes state without dropping tables. The page says the command "is still experimental". <https://dlthub.com/docs/reference/command-line-interface>
- **[read]** The change of state shape cost: an open-and-closed issue shows state changing on every run. `unique_hashes` was stored from a Python set, so its order changed per process, the state's version hash changed, and a run that loaded nothing still wrote a load package; one user saw 199 such runs in a row. Fix agreed: store the hashes sorted. <https://github.com/dlt-hub/dlt/issues/4717>
- **[read]** A user found a filesystem pipeline copying every file each run despite the incremental hint. The cause was where the user's copy step sat relative to the incremental filter, not the identity. <https://github.com/dlt-hub/dlt/issues/2271>
- **[read]** A user who loads files by `modification_date` also wanted row-level last-modified merging, and was told dlt does not do that; they moved to `append` and deduplicate downstream. This is the "corrected file under `append`" problem from the transcript, in someone else's words. <https://github.com/dlt-hub/dlt/issues/2145>
- **[not found]** What dlt does when a file is withdrawn. Nothing in the pages or code I read mentions it. **[inferred]** It does nothing: the cursor only moves forward and listing is the only input.

### Airbyte file-based sources

- **[read]** Files are chosen by `globs` (default `["**"]`) relative to the bucket root, plus a `start_date`: "Any file modified before this date will not be replicated". <https://github.com/airbytehq/airbyte-python-cdk/blob/main/airbyte_cdk/sources/file_based/config/file_based_stream_config.py>, <https://docs.airbyte.com/integrations/sources/s3>
- **[read]** State is a `history` map of file name to last-modified time, plus a cursor `_ab_source_file_last_modified` holding "time_file name". A file in the history is synced again only if its last-modified is strictly newer than the recorded one. If it is older than the recorded one, the cursor logs "older than the last time it was synced ... Skipping the file". A file not in the history, with the history not full, is always synced. <https://github.com/airbytehq/airbyte-python-cdk/blob/main/airbyte_cdk/sources/file_based/stream/concurrent/cursor/file_based_concurrent_cursor.py>
- **[read]** The history holds at most 10,000 files (`DEFAULT_MAX_HISTORY_SIZE`). Past that, the oldest entry is dropped for each new one, and syncs then filter on time: files modified within `days_to_sync_if_history_is_full` (default 3) of the earliest history entry, with a tie on modified time broken by file name. The cursor logs a warning that "this sync and future syncs won't be able to use the history to filter out duplicate files". Same file.
- **[inferred]** Forgetting a file here means one of two things. A file dropped from a full history that is still older than the cursor stays skipped; one modified inside the window is loaded again. The cost of the bound is therefore a rule that changes once a source passes 10,000 files, from "know every file" to "trust time".
- **[read]** Files are processed oldest first. "Replicating incremental deletes is not supported." <https://docs.airbyte.com/integrations/sources/s3>
- **[read]** Case, missed: an S3 file is listed with a last-modified of the start of its upload. A large file still uploading while a sync runs becomes visible later with a last-modified older than the stored cursor, so incremental filtering skips it for ever. The issue lists three remedies (remember every file, a cuckoo filter, a grace period of n days) and weighs them; the maintainers lean to a list of files from the last n days. <https://github.com/airbytehq/airbyte/issues/5365> (closed; the later file-based history is the shipped form of the first remedy, **[inferred]**).
- **[read]** Case, loaded twice: moving state from the old S3 connector to the new one turned day-only dates into midnight timestamps, so every real last-modified was "greater" and, to a first approximation, all files were synced again. Files that had dropped off the old shorter history were synced again too. <https://github.com/airbytehq/airbyte/issues/29410> This is a case of changing the identity's shape, as in the load-state note.
- **[read]** Cost of the list: every processed file emitted a state message holding the whole history, so total bytes grew as the square of the file count; a proposed change throttles state to one per 600 seconds and forces a closing state. The report says it overran the platform's memory on large streams. <https://github.com/airbytehq/airbyte-python-cdk/pull/1032> (open when read)
- **[not found]** The operator lever: the docs I read do not say how to forget one file. **[inferred]** Resetting the stream clears the whole history; there is no per-file command.

### Snowflake `COPY INTO`

- **[read]** Files are named by a `FILES` list (at most 1000) or a `PATTERN` regex; with both, only `FILES` is used. <https://docs.snowflake.com/en/sql-reference/sql/copy-into-table>
- **[read]** Per target table Snowflake keeps load metadata: file name, size, ETag, row count, last load time and errors. It "expires after 64 days". Within 64 days a COPY can tell whether a file was loaded and skips it. <https://docs.snowflake.com/en/user-guide/data-load-considerations-load>
- **[read]** A file's "last modified" is when it was first staged or last modified, whichever is later. If the metadata for it has expired, COPY "cannot definitively determine" whether it was loaded, and skips the file by default. `LOAD_UNCERTAIN_FILES = TRUE` loads such files. `FORCE = TRUE` loads every file and "potentially duplicat[es] data". Same page, and the copy-into page above.
- **[read]** To load a corrected file under the same name, the reference says to "modify the file and stage it again, which generates a new checksum". The copy-into page above.
- **[inferred]** So the identity is name plus checksum (or ETag), with a time limit, and a corrected file is a new file once restaged. The pages do not say which of the stored fields decides it; I did not find that stated.
- **[read]** `PURGE = TRUE` deletes staged files after a load, but "if the purge operation fails ... no error is returned". Same page.
- **[inferred]** Forgetting costs a choice: skip the old file (it may be new data missed) or load it (it may be a duplicate). Snowflake picks skip by default and makes the other an opt-in.

### Snowpipe

- **[read]** A pipe's load metadata covers the last 14 days. "Snowpipe ignores any file whose path and name match a file in the pipe's load metadata", even if the file was modified or `ALTER PIPE ... REFRESH` was run; after the record expires, a file with the same name is loaded again. Failed files also stay in the metadata and are not retried, even with `REFRESH`. <https://docs.snowflake.com/en/user-guide/data-load-snowpipe-ts>
- **[read]** Truncating the target table does not clear the pipe's metadata; recreating the pipe does, so `REFRESH` can load files again. Same page.
- **[inferred]** This is path alone as identity, with a 14-day memory. It is the "path" column of the transcript's table: a corrected file is missed, and one that returns after 14 days is loaded twice.
- **[not found]** I did not read Snowflake's issue tracker (it is not public). Reports of Snowpipe loading twice or missing a file were not examined.

### Databricks Auto Loader

- **[read]** Files are named by an input path and `pathGlobFilter`; `modifiedAfter` and `modifiedBefore` filter on modified time; `includeExistingFiles` is read "only when you start a stream for the first time". <https://docs.databricks.com/aws/en/ingestion/cloud-object-storage/auto-loader/options>
- **[read]** "Auto Loader normally ingests each file only once based on its file path." On append or overwrite it "cannot guarantee which file version will be processed". With `cloudFiles.allowOverwrites` the last-modified time also decides, and the whole file is reprocessed, so "you must handle duplicate records yourself". In file notification mode this can ingest the same file twice "even if the file hasn't been updated", because two timestamps arrive. Databricks recommends ingesting only immutable files. <https://docs.databricks.com/aws/en/ingestion/cloud-object-storage/auto-loader/faq>
- **[read]** State: discovered files are kept in the checkpoint in RocksDB "to guarantee that each file is ingested exactly one time". Deleted entries show as tombstones. A cloud lifecycle policy on the checkpoint corrupts it, and then "you must restart the stream from scratch". <https://docs.databricks.com/aws/en/ingestion/cloud-object-storage/auto-loader/production>
- **[read]** Forgetting is opt-in: `cloudFiles.maxFileAge` is "how long a file event is tracked for deduplication"; too short a value risks "already processed files expiring and then being re-processed causing duplicate data" and unprocessed files being ignored. Databricks suggests 90 days. Options page and production page above.
- **[read]** Operators can read the list: `cloud_files_state(<checkpoint>)` returns one row per file with path (the primary key), size, create, discovery, processed and commit times, archive fields and an `ingestion_state` (`INGESTED`, `SKIPPED_CORRUPTED`, `SKIPPED_MISSING` and others). <https://docs.databricks.com/aws/en/sql/language-manual/functions/cloud_files_state> They can also have processed files deleted or moved with `cloudFiles.cleanSource` (`DELETE` or `MOVE`), options page above.
- **[read]** The checkpoint survives a change of source path: it keeps "state information for files ingested from all previously used source directories". <https://docs.databricks.com/aws/en/ingestion/cloud-object-storage/auto-loader/directory-listing-mode>
- **[inferred]** Identity is the path, optionally with modified time. Moving a file to another folder is a new path and loads again; the pages do not discuss it.

### Azure Data Factory

- **[read]** Files are named by a wildcard folder and file name (`*` and `?`), a prefix, or a list file with one relative path per line; `modifiedDatetimeStart` and `modifiedDatetimeEnd` filter on last-modified in UTC; `deleteFilesAfterCompletion` deletes per file, so a failed copy leaves some files copied and deleted and others not. <https://learn.microsoft.com/en-us/azure/data-factory/connector-azure-blob-storage>
- **[read]** The tool's own incremental recipe keeps no list of files. It scans the source, filters on `LastModifiedDate`, and copies "new or updated since last time"; a tumbling window trigger supplies the window. "File scanning is time consuming, even when the amount of data copied is reduced." <https://learn.microsoft.com/en-us/azure/data-factory/tutorial-incremental-copy-lastmodified-copy-data-tool>
- **[read]** A tumbling window trigger fires per fixed window "while retaining state", and a failed or cancelled window can be rerun. <https://learn.microsoft.com/en-us/azure/data-factory/how-to-create-tumbling-window-trigger>
- **[inferred]** What is remembered is which windows ran. A file whose modified time is in a window that already ran is never copied unless the window is rerun; a window rerun copies every file in it again. The pages do not state either.
- **[not found]** Any list of loaded files in Data Factory. I found none in the pages I read.

### Fivetran file connectors

- **[read]** Two modes. Magic Folder: the whole folder; each file becomes a table named from the file name; no incremental sync; changes found by "the last modified date of the files". Merge Mode: a base folder plus a regular expression applied "to everything under the prefix", mapped to a table. <https://fivetran.com/docs/connectors/files/sftp>, <https://fivetran.com/docs/connectors/files/amazon-s3/setup-guide>
- **[read]** For S3 the listing is `complete_listing` (all new and modified files) or `time_based_pattern_listing` for date-named files, which lists only files "lexicographically greater than the last file synced". <https://fivetran.com/docs/connectors/files/amazon-s3/setup-guide>
- **[read]** What a modified file does is the author's choice, set once: upsert on file name and line (a changed file replaces its rows), append with the modified time (each version kept), or upsert on a custom key (latest version wins). "You can't modify your primary key option once the initial sync is successful." Same setup guide; <https://fivetran.com/docs/connectors/files>
- **[read]** Withdrawn or edited: in Magic Folder a modified file deletes the table's previous data and "we don't capture deletes", and a deleted file's table stays. In Merge Mode a deleted file's rows remain; under the custom-key option rows removed from a file stay in the destination. <https://fivetran.com/docs/connectors/files>
- **[read]** Files with the same name and different extensions: only one syncs, the least recently modified. SFTP page above.
- **[read]** Every Merge Mode table gets `_file`, `_line` and `_modified`. Files page above.
- **[not found]** How long Fivetran remembers files, and how it avoids a loaded file being loaded twice; the pages describe change detection by date and do not give the stored state. Its tracker is not public. Operators: the features table lists a connection-level re-sync, and nothing more was found.

### Meltano and the Singer file taps

- **[read]** Meltano holds the Singer state (stored in its database by default); `meltano state get`, `set`, `clear` and `merge` are the operator's levers. The load-state note covers this at length.
- **[read]** `pipelinewise-tap-s3-csv`: `search_prefix` and `search_pattern` (a regex) pick files; `start_date` bounds the first run. One bookmark per table, `modified_since`. A file is taken only if `modified_since < LastModified` (strictly), files are sorted by modified time, and the bookmark is written after each file. Empty (zero-byte) files are skipped. <https://github.com/s7clarke10/pipelinewise-tap-s3-csv/blob/master/tap_s3_csv/s3.py>, `sync.py` in the same folder.
- **[inferred]** From those lines: a file with exactly the bookmark's time is not read again (good), and neither is a file that appears later with an older or equal time (missed, as in the Airbyte case). The code does not discuss it.
- **[read]** `tap-spreadsheets-anywhere` (reads Excel too): the same shape. The README says the last-modified of the most recent file synced is written to state and replaces `start_date`; "while state is maintained, only new files will be processed". <https://github.com/ets/tap-spreadsheets-anywhere/blob/master/README.md>
- **[read]** A user wanted row-level incremental on top of this and found the tap rereads every row of any newer file. <https://github.com/ets/tap-spreadsheets-anywhere/issues/68> The files' own time is the only cursor.
- **[not found]** Any tracker case of a file loaded twice or missed on either tap. I searched both trackers and found none stated as such.

---

## 3. What the cases say

- **[read, from the cases above]** Time as identity misses files that become visible late (Airbyte 5365; the same shape is in the Singer taps, **[inferred]**), and loads files again when its meaning changes (Airbyte 29410; Auto Loader notification timestamps).
- **[read]** Path as identity misses corrected files by design (Snowpipe; Auto Loader's default), and the tools treat it as a feature: Databricks says to ingest only immutable files.
- **[read]** A checksum is what lets Snowflake reload a corrected file after restaging, and the transcript's last row (two identical files, one missed) is not discussed by any tool I read. **[not found]** a case of identical content under two names being missed.
- **[read]** Every tool that keeps a full list bounds it: 64 days, 14 days, `maxFileAge`, 10,000 files. Every bound has the same result when passed: skip (miss data) or load again (duplicate). Snowflake and Airbyte chose skip; Auto Loader says its expired files may be either. The rest do not say.
- **[read]** Few tools let an operator edit the list. dlt and Meltano expose the state; Auto Loader lets you read it; Snowflake and Snowpipe give a flag or recreate the pipe. None of those I read offers "forget this one file" as a command. **[inferred]**
- **[read]** What happens to rows of a changed file is the author's decision in the one tool that exposes it (Fivetran's three key options) and the user's problem elsewhere (dlt, Auto Loader, Meltano). This matches the transcript's warning about corrected files under `append`.

## 4. Not established

- Snowpipe and Fivetran trackers (not public): no cases of loading twice or missing.
- Whether Fivetran and Data Factory keep a list of files at all; only their documented behaviour was read.
- Whether dlt's filesystem dedup holds exactly as inferred in section 2; I read the generic incremental page and the resource's declaration, not the incremental code path for lists of file items.
- What any tool does for the same content under another name, or for a file moved to another folder, beyond the inferences above.
- SFTP and FTP specifics (these tools mostly list by name and modified time; I did not read per-protocol limits such as time zones or time resolution).
- Meltano's own packaged taps beyond the two above.

[file-id]: https://github.com/druarnfield/scoot/blob/8fdbd3003a692fc41e3b58ec22c421c600bf241a/prototypes/one-record-model/transcript/09-what-identifies-a-file.md
