# Get past a broken or changed data file

For the operator whose pipeline is stopped by a data file: the `scoot files` commands for a broken file, a changed file, a file to load again and a target whose list is missing. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## A broken file

A data file that cannot be read stops its pipeline on every run, and the files that came with it wait too. To go on without it:

```sh
scoot files accept orders --file in/orders-2026-11-03.csv
scoot run --select orders
```

**The accepted file is left out as a loaded file is, and a later change to it is noticed.** When its supplier sends it again under the same name it is a changed file, and stops an `append` pipeline. Then forget it, and the next run loads it: it gave the target no rows, so none is there twice.

**An acceptance does not survive a run that reads every matching file:** any run of a `full` pipeline, and `--full-refresh` or `--reread` of any other. Such a run reads the accepted files too, and one that still cannot be read fails it with the target untouched. `plan` and the run warn first with their number (`accepted_files_read`). After a success the files it read are loaded files like any other.

**Under `group_replace` an accepted file is read when its group is read again,** with the same warning and the same end. Until another file of its group is new or changed it is left out.

## A changed file

Under `append` a changed file stops the pipeline, because the rows of its old bytes are in the target. Beside the two ways out in [Operating file sources](../reference/operating-file-sources.md):

- **`scoot files accept` records the bytes it has now,** and loads nothing: the target keeps the rows of the old bytes, and the row in the list keeps their number in `rows_loaded`. Use it when the change does not matter.
- **`scoot files forget` loads the file again whole,** beside the rows it gave before. Delete those from the target first, or they are there twice.

## A file to load again

**Under `group_replace`** forgetting one file of a group is enough to have the whole group read again and replaced by the next run, with no row there twice.

`forget` is for a file whose rows are gone from the target, or were never right. **Under `append` the rows of a forgotten file stay in the target, and the next run loads the file beside them.** The command says how many there are. A file that no longer matches cannot be loaded again: forgetting it only takes its row out of the list.

## A target whose list is missing

Under `append`, `loaded_files_missing` stops a target that has rows and no list. If you know which files its rows came from, accept them, all in one command or in several before the next run:

```sh
scoot files accept orders --file 'in/2026-10-*.csv' 'in/2026-11-0?.csv'
scoot plan --select orders
```

The first acceptance makes the list, and the pipeline is no longer stopped: **every matching file you left out is new to the next run.** `plan` shows which those are.

[Loaded files by hand](../reference/loaded-files-by-hand.md) has every rule of `scoot files`.
