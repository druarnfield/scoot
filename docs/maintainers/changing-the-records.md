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
2. **Names stored as values are fixed.** The strategies (`full`, `append`, `group_replace`) and the outcomes (`running`, `succeeded`, `failed`, `skipped`, `interrupted`) are never renamed: rows already written hold them.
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

- **A column added later is empty for old rows.** It means "not recorded": never show it as a zero or a guess.
- **A run record column is in practice permanent,** and so is its meaning, because `status` shows it.
- **Name every constraint and index.** A name SQL Server makes up differs in every database.
- **The version row comes first.** `Migrate` takes it exclusively before the first statement of a migration, and a pipeline run holds it from the start of its apply to the commit. Whatever else changes scoot's records in a transaction calls `state.HoldVersion` as its first statement; taken in another order the two deadlock.
- **A migration waits for each lock for the environment's `lock_wait_seconds`,** and then the run that migrates stops with nothing changed.
- **Other runs wait for a migration for one minute at most** when they start, and for `lock_wait_seconds` in a pipeline run, and then fail. An index on a large run record may take that long to build, so the release notes say when a migration builds one.

**A released migration is closed; the one after it is open until its own release.** Changes go into the open one, and a new one is started only when every one before it is released. Until the open one is released, **no build of `main` runs against a real environment**: a state schema already at its version would never gain what is added to it afterwards.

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
| `TestAMigrationWaitsFromTheCheckAtApplyToTheCommit`, `TestARunThatMigratesWaitsForALiveApplyAndBothSucceed` | A migration and an apply wait for each other, without a deadlock |
| `TestAMigrationThatFailsPartWayLeavesTheRecordsAsTheyWere` | All or nothing |
| `TestAReleasedMigrationIsNeverEdited` | The checksum of each released migration |

How a release's records are saved, and its migrations closed: [Saving a release's records](releasing.md#saving-a-releases-records).
