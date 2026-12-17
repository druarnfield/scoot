# Scoot

Scoot loads data from source systems into tables on a SQL Server target. This glossary fixes the words used for how a load behaves.

## Language

### Loading

**Pipeline**:
The declaration of one load: one source query into one target table, under one strategy.
_Avoid_: Job, task, model

**Target**:
The SQL Server table a pipeline loads into.
_Avoid_: Destination, sink

**Extract**:
The set of rows one run of a pipeline reads from its source.
_Avoid_: Batch, payload

**Strategy**:
The rule a pipeline declares for how an extract changes its target.
_Avoid_: Mode, load type

### Strategies

**Full**:
The strategy under which the target becomes exactly the extract.
_Avoid_: Truncate-and-load, replace-all, reload

**Append**:
The strategy under which every row of the extract is added to the target and no existing row is touched.
_Avoid_: Insert-only, incremental

**Group**:
The rows that share one combination of values in a pipeline's grouping columns. A NULL is a value like any other.
_Avoid_: Partition, slice, chunk

**Group replace**:
The strategy under which every group present in the extract replaces that group's rows in the target. Groups absent from the extract are left alone.
_Avoid_: Partition overwrite, delete-insert, replace-every-group as a description of full

### Running

**Full refresh**:
A run that discards a target's rows and rebuilds them from the current extract, whatever the pipeline's strategy.
_Avoid_: Rebuild, reset, backfill

**Protected pipeline**:
A pipeline that declares its target must never be discarded, so a full refresh skips it.
_Avoid_: Locked, frozen

**Managed target**:
A target that scoot created and has a record of. Scoot writes only to managed targets.
_Avoid_: Owned table, scoot table
