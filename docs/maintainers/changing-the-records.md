# Changing scoot's records

For the contributor who changes what scoot keeps in the `_scoot` state schema: the migrations in `internal/state/migrate.go`, a column scoot writes, or what a recorded value means. Words such as **scoot's records**, **load state** and **target record** are those of the [glossary](../../GLOSSARY.md); the tables are in [the step 1 spec](../specs/step-1-engine-cli.md), section 10.

## The compatibility contract

> After an engine upgrade, with the project unchanged except its `engine` key, the next ordinary run of every pipeline loads correctly from the records already there, and never stops to ask for a full refresh because of the upgrade.

- **It covers every kind of record.** Old runs also stay visible in `status`.
- **It reaches back to v0.1.0, for ever.** An environment may go from any release to any later one in one step.
- **One exception:** an older release had a bug and recorded something wrong. The engine may then stop the affected targets, and only those, and the release notes say so. A change of design is never a reason.
- **It goes one way.** An older engine refuses a newer state schema, and nothing takes a schema back.

One principle sits under the rules below: a new engine compares only what the old record holds, by the method it was made with, and records what it now knows.

## Rules for every change

1. **The schema version is the only gate.** Every new kind of record and every new format raises it, even when no table changes.
2. **Names stored as values are fixed.** The strategies (`full`, `append`, `group_replace`, `merge`) and the outcomes (`running`, `succeeded`, `failed`, `skipped`, `interrupted`) are never renamed: rows already written hold them. Nor are the source kinds (`oracle`, `sqlserver`, `ssas`, `local`) and `a query`, which stands in the place of a source object; the kind of load state, `watermark`; and the reasons a merge's read started where it did (`record`, `first_run`, `full_refresh`, `reread`, `watermark_missing`, `watermark_changed`, `column_added`, `no_value_recorded`, `no_watermark`). A new one may be added.
3. **An unchanged project never looks changed** because a new engine derives a setting differently.
4. **There is no list of work an upgrade leaves pending.** A record is usable as it is, or a migration or a conversion on read makes it so.

## What a migration may do

A migration is a fixed list of T-SQL statements. `run` alone applies the missing ones, in order, in one transaction under the migration lock: all of them happen, or none.

| Allowed | Forbidden |
|---|---|
| Create a table or an index | Delete or rewrite load state or the target record |
| Add a column that is nullable or has a default | Change what an existing column or value means |
| Widen a column | Touch a table outside `_scoot` |
| Drop a column whose value is held elsewhere for every old row, or that nothing reads | Edit a released migration |

- **A column added later is empty for old rows.** It means "not recorded": never show it as a zero or a guess. Give the column a line in `notRecorded` (`internal/state/status.go`), which says when the value applies: that is how `status` tells "not recorded" from "does not apply".
- **A column that no older engine could have filled needs no line there,** and says why in a comment: what a sweep found is empty only where no comparison was made, or where the pipeline run did not succeed.
- **A run record column is in practice permanent,** and so is its meaning, because `status` shows it.
- **Name every constraint and index.** A name SQL Server makes up differs in every database.
- **An index is chosen by measurement** and serves a query by name: [The run record's indexes](run-record-indexes.md).
- **Build an index with `MAXDOP = 1`.** In parallel, a server short of memory failed to build one on a large run record, after minutes in which it answered nobody.
- **The version row comes first.** `Migrate` takes it exclusively before the first statement of a migration, and a pipeline run holds it from the start of its apply to the commit. Whatever else changes scoot's records in a transaction calls `state.HoldVersion` as its first statement; taken in another order the two deadlock.
- **A new kind of row that must always stay** also goes into what pruning keeps (`FindPrunable` in `internal/state/prune.go`). An older engine that is still running stops pruning when it sees the newer schema version, which is one more reason for rule 1.
- **A migration waits for each lock for the environment's `lock_wait_seconds`,** and then the run that migrates stops with nothing changed.
- **Other runs wait for a migration for one minute at most** when they start, and for `lock_wait_seconds` in a pipeline run, and then fail. `plan`, `status` and `doctor` wait for `lock_wait_seconds`, at least 5 seconds. An index on a large run record may take that long to build: [how long, and at what size](run-record-indexes.md#how-long-the-migration-takes). So the release notes say when a migration builds one.

**A migration is open until its checksum is recorded,** which is done [before the first release that holds it](releasing.md#closing-a-migration). Changes go into the open one, and a new one is started only when every one before it is closed. Until the open one is closed, **no build of `main` runs against a real environment**: a state schema already at its version would never gain what is added to it afterwards.

## The migrations so far

| | Brings | State |
|---|---|---|
| 1 | The four tables of v0.1.0 | Closed |
| 2 | The records foundation (#265): what a pipeline run declares and reads, the definition history, the run record's indexes | Closed |
| 3 | Merge past a watermark (#286): the load state, a merge's key, what it read and how late its rows were, whether a reread was asked for | Closed |
| 4 | Sweep (#321): whether a sweep was asked for, on `runs`, and on `pipeline_runs` the rows compared, missing, different and no longer at the source, the number of ranges, and how long the key read and the comparison took | Closed |
| 5 | File sources (#394): on `pipeline_runs` the file pattern, the files listed, matched, read and left out, and the rows dropped | Open |

**Migration 5 is open** until its own checksum is recorded, so the changes the file sources work makes to scoot's records are added to it, and no build that holds it may run against a real environment.

**Migration 5 adds columns only so far:** six that are nullable, all empty for a pipeline of any other source. It adds one name stored as a value, the source kind `local`. A pipeline that reads data files records an empty `source_object`, never `a query` and never NULL, so that `status` can tell it from a row whose engine was too old to record one.

**Migration 4 adds columns only:** one with a default, six that are nullable. It builds no index, adds no kind and no format, and adds no name stored as a value. Its values only inform, so no run reads one back.

## The fingerprint of the declaration

Each pipeline run records the fingerprint of the declaration it was made from (`pipeline_runs.declaration_fingerprint`), so that the first failure can be compared with the last success. It only informs. Always call it by its whole name: a **Fingerprint** in the glossary covers a target's rows.

**The method never changes.** A pipeline run holds only the result, so a new method would make every declaration look edited. It is the SHA-256, as 64 lower-case hexadecimal characters, of these texts, those the pipeline has, in this order:

| Name | Text |
|---|---|
| `pipeline_file` | The pipeline file |
| `query_file` | The file its `query_file` names |
| `values_statement_file` | The file the `query_file` of its `chunks` names |

Each is written as its name, one space, its length in bytes in decimal, one LF, and then the text itself. Nothing comes between them or after the last. The text is the file's UTF-8 bytes, changed in two ways only: one byte order mark at the start is taken off, and each CR LF becomes LF. Any other CR stays. The length is that of the changed text.

- **An edited comment is a change,** and so is a line break added at the end of a file.
- **What a file is called is no part of it,** so a pipeline can be renamed or moved. A query file that is renamed changes the pipeline file that names it.
- **Nothing outside those files is in it:** no source file, no project file and no environment variable's value.

To work one out by hand, for a pipeline with all three files:

```sh
part() { printf '%s %d\n' "$1" "$(sed 's/\r$//' "$2" | wc -c)"; sed 's/\r$//' "$2"; }
{ part pipeline_file pipelines/sales.yaml
  part query_file queries/sales.dax
  part values_statement_file queries/months.dax; } | sha256sum
```

This is for files with no byte order mark. The saved declarations in `internal/project/testdata/declarations` and their fingerprints were worked out this way, and not by scoot. Neither is ever edited; a new case is a new file.

## What a format covers

A record too varied for typed columns is a document with a format number. Two tables hold them: [the definition history](#the-definition-history) and [the load state](#the-load-state).

- **A format covers fields, encoding and meaning.** Encoding includes type, precision, time zone or none, and collation.
- **A change to any of them is a new number,** with a conversion from the one before. An engine that only spells a type differently needs one too, or every target would seem to change.
- **Every released format stays readable, for ever.** Conversion happens on read; a migration never rewrites a document.

## The definition history

`_scoot.definition_history` keeps how each managed target's definition changed: an entry is what the target had after a successful pipeline run, written in that run's control transaction when it differs from the entry before. It only informs: `plan` and `run` compare with the live table and never decide anything from it. An entry is never pruned and never rewritten.

An entry's columns are the project and the target, which is the three-part name lower-cased; its number, from 1; its format; its document; and the run that wrote it, with the time.

### Format 1

A document is one JSON object. The order of its keys and the white space mean nothing.

| Key | Holds |
|---|---|
| `columns` | A list, never empty, in the target's column order |
| `clustered_index` | The names of the key columns, in key order. **Left out for a heap.** An empty list is a clustered index with no key, a columnstore, which scoot never builds and can only find |

Each column is an object:

| Key | Holds |
|---|---|
| `name` | The column's name, as the target spells it |
| `type` | The type as SQL Server's metadata gives it, in lower case with no space and with no collation: `decimal(18,4)`, `nvarchar(max)`, `datetime2(6)`, `float` |
| `nullable` | `true` or `false` |
| `collation` | For a `char` or `varchar` column alone, its collation, also where that is the database's default. **Left out for every other type** |
| `source_type` | The type of the source's column. **Left out where the source declares none**, as for an MDX measure |

No other key may be there. `source_type` is written by where the column came from:

| Source | `source_type` |
|---|---|
| A SQL Server table or query | The type as `type` is written, without its collation: `text`, `datetime2(7)`, `timestamp` |
| An Oracle table | The dictionary's `DATA_TYPE`. A string and a `RAW` have their length, `VARCHAR2(20)`, a string's always in characters. `NUMBER(10,0)` always has its scale, `NUMBER(*,0)` is one with a scale alone, and `NUMBER` has neither. `FLOAT(126)` has its binary precision |
| An Oracle query | The DuckDB type scoot reads the column as: `DECIMAL(9,2)`, `VARCHAR` |
| An SSAS statement | The XML Schema type its result declares: `xsd:long` |

An example, which has white space only to be read here:

```json
{
  "columns": [
    {"name": "month", "type": "date", "nullable": false, "source_type": "DATE"},
    {"name": "code", "type": "varchar(20)", "nullable": true, "collation": "Latin1_General_CI_AS", "source_type": "VARCHAR2(20)"}
  ],
  "clustered_index": ["month"]
}
```

### What is a difference

Two entries of format 1 are compared by their values and never as text. A difference is an added or a removed column, another type, collation or nullability, another source type, or another clustered index: other key columns, or the same in another order.

None of these is: another column order, another case of a name, or a type spelled another way (`decimal` and `decimal(18, 0)`). A source type too is compared without its case and white space.

An entry with none before it, or whose last one cannot be read, has nothing to be compared with. It is written, and `status` does not show it as a change.

### How a later format is compared

A new format says more than the one before. Its first comparison is with an entry of an older format, which says nothing of what is new:

| Compare | When nothing has changed | When the new detail changes later |
|---|---|---|
| The text | Shows a change that never happened | Shown |
| What the old entry holds, and write nothing when it is equal | Right | **Missed** |
| **What the old entry holds. When it is equal and the format is newer, write one entry marked "more detail, no change"** | Right: the entry is not shown as a change | Shown |

**The third is the rule.** Scoot has only format 1, so nothing writes a marked entry yet; the first later format does, and says how it is marked.

A later format also needs a new schema version (rule 1), its own section here, a case in `ReadHistoryEntry` (`internal/definition/history.go`) beside those of the older ones, and a saved document in `internal/definition/testdata/definition_history`, written by hand from its section. Once a release has written a format, neither its section nor its saved documents are edited.

## The load state

`_scoot.load_state` keeps how a target's rows were loaded, where the next run needs more than the columns of `targets` say. There is a row for each project, target and kind, with the target as the three-part name lower-cased. A row has its kind, its format and its document, and the pipeline and run that wrote it with the time. The run may no longer be recorded.

- **It is about the target's rows and not the pipeline:** a renamed pipeline keeps it, and a new target has none.
- **It is read under the target's lock and written only in the control transaction,** after the version is held, in the commit that changes the target. `plan` reads it without the lock.
- **After a success only what that run vouches for remains, whatever the strategy.** Every successful pipeline run deletes the target's rows here and writes back what it knows. A run that does not succeed changes nothing.
- **It is never pruned.**
- **A record that cannot be read stops every strategy but `full`:** a kind or a format the engine does not know, or a document that is not of its format. `ReadLoadState` (`internal/state/load_state.go`) reads every kind, whatever the pipeline declares, so a new kind is added there. A reread passes over a damaged record, but under append, and replaces it.

There is one kind so far, `watermark`.

### The watermark, format 1

A document is one JSON object. The order of its keys and the white space mean nothing. Every key is always there, and no other may be.

| Key | Holds |
|---|---|
| `column` | The column's name, as the source spells it |
| `family` | The type family: `number`, `datetime` or `rowversion` |
| `source_type` | The type of the source's column when the value was read, written as [the definition history](#format-1) writes a source type |
| `value` | The value, a string as below; `null` when none is recorded, because no row had one that could be the watermark |
| `source` | The source's name in the project |
| `reads` | What was read: the source object as the pipeline declares it, or for a query the SHA-256 of its text, as 64 lower-case hexadecimal characters |

**The value is the greatest among the rows of the last extract that had one,** and the next read starts at it, itself included, less the overlap the pipeline then declares. A NULL is never the value, nor is a date more than a day ahead of scoot's clock in UTC. A run that finds no value keeps the recorded `value` and its `source_type`, and writes the other keys as they are for that run. One that passed over the record, as a full refresh, a reread of every row and a run with another watermark column do, writes `null` then.

The value is that of the source's column as it was read, before any column override. `source_type` is used to read it back: when the column has another type of the same family by then, the value is cut down to what that type can hold, and it goes by the recorded type whether the value was itself rounded up as it was read. The read never starts above the value. A `source_type` scoot does not know is no damage. How it is written depends on the family:

| Family | Written | Example |
|---|---|---|
| `number` | In full, in decimal digits: a `-` when it is negative, then the digits, at least one, then a point and as many places as the read gives the column, and neither where it gives none. No exponent and no thousands separator | `-1204000.50`, `0.50000` from a `decimal(5,5)`, `42` |
| `datetime` | `YYYY-MM-DD HH:MM:SS.ffffff`: always a time, always six decimals and never a time zone. What the source has past the sixth decimal is cut off, not rounded | `2026-12-20 10:00:00.123000` |
| `rowversion` | Its eight bytes as sixteen hexadecimal digits in upper case, with nothing before them | `00000000000A07D1` |

**A value can be a little more than the one it came from in one case.** An Oracle `NUMBER` with no precision is read to 10 decimal places, and one with a scale over 38 to 38 places, and both are rounded. The filter made from the value allows for half of the last place.

**The text of a query** is that of `query` or of the file `query_file` names, treated as for [the fingerprint of the declaration](#the-fingerprint-of-the-declaration): one byte order mark at the start is taken off and each CR LF becomes LF. Nothing is written before it, so `sed 's/\r$//' queries/orders.sql | sha256sum` gives the same for a file with no byte order mark. The method never changes: another one would make every query look edited.

An example:

```json
{
  "column": "changed_at",
  "family": "datetime",
  "source_type": "datetime2(3)",
  "value": "2026-12-20 10:00:00.123000",
  "source": "erp",
  "reads": "dbo.orders"
}
```

A later format also needs a new schema version (rule 1), its own section here, a case in `ReadWatermark` (`internal/source/watermark.go`) beside those of the older ones, and saved documents in `internal/source/testdata/load_state`: one for each family, one with no value and one of a query, written by hand from its section. Once a release has written a format, neither its section nor its saved documents are edited.

## What holds this

These run on every pull request:

| Test | Holds |
|---|---|
| `TestARunGoesOnFromTheRecordsOfEveryRelease` | Every strategy loads on from what each release really left |
| `TestAMigratedStateSchemaIsTheSameAsANewOne` | A migrated environment and a new one end the same |
| `TestEachIndexOfTheRunRecordServesAQuery` | Each index has a query that reads it |
| `TestAMigrationWaitsFromTheCheckAtApplyToTheCommit`, `TestARunThatMigratesWaitsForALiveApplyAndBothSucceed` | A migration and an apply wait for each other, without a deadlock |
| `TestPruningStopsWhenTheStateSchemaHasMoved` | An older engine prunes nothing once a newer one has migrated |
| `TestAMigrationThatFailsPartWayLeavesTheRecordsAsTheyWere` | All or nothing |
| `TestAReleasedMigrationIsNeverEdited` | The checksum of each closed migration |
| `TestTheFingerprintsOfTheSavedDeclarationsNeverChange` | The method of the fingerprint of the declaration |
| `TestEveryFormatOfTheDefinitionHistoryIsStillRead` | A saved document for every format, and the values it gives |
| `TestAnEntryIsWrittenInTheFormatOfTheSavedDocuments` | What scoot writes under the current number |
| `TestEveryFormatOfTheWatermarkIsStillRead`, `TestAWatermarkIsWrittenInTheFormatOfTheSavedDocuments` | The same two, for the watermark and each of its families |
| `TestAMergeFromSQLServerRecordsItsWatermarkInFormat1`, `TestAMergeFromOracleRecordsItsWatermarkInFormat1` | What a merge really leaves in `load_state`, whole, for each family, a query and no value |
| `TestAMergeLoadsInAnEnvironmentOfEveryRelease` | A merge, and the load state it needs, in an environment a release has filled |

Before each release, a rehearsal included, [the upgrade test](releasing.md#the-upgrade-test) runs the last published engine and then the new image against one database, and a failure stops the release.

How a migration is closed: [Closing a migration](releasing.md#closing-a-migration). How a release's records are saved: [Saving a release's records](releasing.md#saving-a-releases-records).
