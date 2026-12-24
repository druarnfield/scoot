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
2. **Names stored as values are fixed.** The strategies (`full`, `append`, `group_replace`) and the outcomes (`running`, `succeeded`, `failed`, `skipped`, `interrupted`) are never renamed: rows already written hold them. Nor are the source kinds (`oracle`, `sqlserver`, `ssas`) and `a query`, which stands in the place of a source object.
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
- **A run record column is in practice permanent,** and so is its meaning, because `status` shows it.
- **Name every constraint and index.** A name SQL Server makes up differs in every database.
- **Other runs wait for a migration for one minute at most,** and then fail. An index on a large run record may take that long to build, so the release notes say when a migration builds one.

**A released migration is closed; the one after it is open until its own release.** Changes go into the open one, and a new one is started only when every one before it is released. Until the open one is released, **no build of `main` runs against a real environment**: a state schema already at its version would never gain what is added to it afterwards.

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

A record too varied for typed columns is a document with a format number. No table holds one yet.

- **A format covers fields, encoding and meaning.** Encoding includes type, precision, time zone or none, and collation.
- **A change to any of them is a new number,** with a conversion from the one before. An engine that only spells a type differently needs one too, or every target would seem to change.
- **Every released format stays readable, for ever.** Conversion happens on read; a migration never rewrites a document.

## What holds this

These run on every pull request:

| Test | Holds |
|---|---|
| `TestARunGoesOnFromTheRecordsOfEveryRelease` | Every strategy loads on from what each release really left |
| `TestAMigratedStateSchemaIsTheSameAsANewOne` | A migrated environment and a new one end the same |
| `TestAMigrationThatFailsPartWayLeavesTheRecordsAsTheyWere` | All or nothing |
| `TestAReleasedMigrationIsNeverEdited` | The checksum of each released migration |
| `TestTheFingerprintsOfTheSavedDeclarationsNeverChange` | The method of the fingerprint of the declaration |

How a release's records are saved, and its migrations closed: [Saving a release's records](releasing.md#saving-a-releases-records).
