# Get past a broken or changed data file

For the operator whose pipeline is stopped by a data file: the `scoot files` commands for a broken file, a changed file, a file to load again and a target whose list is missing.

You'll need:

- The project, and the variables its environment and the pipeline's source read.
- The name of the stopped pipeline. Here it is `sales_orders`, which appends Adventure Works' daily files `sales-orders/sales-orders-*.csv` to `staging.sales_orders` and keeps each row's file name in a column `source_file`: [Load a folder of CSV files, each once](load-a-folder-of-csv-files-each-once.md).

Every command here changes scoot's list of loaded files and never the target's rows. Add `--dry-run` to `accept` or `forget` to see what it would change first.

If the run failed for another reason, such as a server it couldn't reach, start at [Recover from a failed run](recover-from-a-failed-run.md).

Tested in part: each `append` case on this page was followed, and its statements about `full`, `--full-refresh`, `--reread` and `group_replace` were not ([what is tested](../reference/what-is-tested.md#the-how-to-pages)).

## A broken file

A data file that can't be read stops its pipeline on every run, and the files that came with it wait too. The run fails with `extract_failed` and names the file:

```text
the data file sales-orders/sales-orders-2022-06-03.csv could not be read: record 3 has 9 fields, and its header names 26 columns
```

To go on without it, accept the file and run again:

```sh
scoot files accept sales_orders --file sales-orders/sales-orders-2022-06-03.csv
scoot run --select sales_orders
```

`accept` reads the file once, to record its bytes, and loads none of it. It prints a line for each file, and then how many it recorded:

```text
accepted sales-orders/sales-orders-2022-06-03.csv (962 bytes)
```

**The accepted file is left out as a loaded file is, and a later change to it is noticed.** When its supplier sends it again under the same name it is a changed file, and stops an `append` pipeline with `changed_file`. Then forget it, and the next run loads it: it gave the target no rows, so none is there twice.

```sh
scoot files forget sales_orders --file sales-orders/sales-orders-2022-06-03.csv
scoot run --select sales_orders
```

Before you rely on an acceptance:

- **An acceptance doesn't survive a run that reads every matching file:** any run of a `full` pipeline, and `--full-refresh` or `--reread` of any other. Such a run reads the accepted files too, and one that still can't be read fails it with the target untouched.
- `plan` and the run warn first with their number (`accepted_files_read`). After a success the files it read are loaded files like any other.
- **Under `group_replace` an accepted file is read when its group is read again,** with the same warning and the same end. Until another file of its group is new or changed it is left out.

## A changed file

Under `append` a changed file stops the pipeline, because the rows of its old bytes are in the target. `plan` shows the pipeline as `BLOCKED`, and the run fails with `changed_file` before it touches the target. The message starts `1 loaded file changed on the source sales_share`, and names the file.

It gives two ways out: put back the bytes that were loaded, or run with `--full-refresh`. `scoot files` has two more.

**If the change doesn't matter, accept it:**

```sh
scoot files accept sales_orders --file sales-orders/sales-orders-2022-06-01.csv
```

`accept` records the bytes the file has now, and loads nothing. The target keeps the rows of the old bytes, and the file's row in the list keeps their number in `rows_loaded`.

**If the new bytes are the right ones, take the old rows out and load the file again.** `forget` leaves a file's rows in the target, and the next run would load the file beside them, so delete them first:

```sql
DELETE FROM staging.sales_orders WHERE source_file = N'sales-orders/sales-orders-2022-05-31.csv';
```

```sh
scoot files forget sales_orders --file sales-orders/sales-orders-2022-05-31.csv
scoot run --select sales_orders
```

`forget` says how many rows the file gave, so you know what the `DELETE` should have taken:

```text
forgot sales-orders/sales-orders-2022-05-31.csv (4 rows, run 01a2c14d-2811-7141-ab86-2b195f7c562d)
1 loaded file of landing_zone.staging.sales_orders forgotten: the next run takes what matches of them as new.
The 4 rows they gave stay in the target, and an append pipeline loads the files beside them.
```

## A file to load again

`forget` is for a file whose rows are gone from the target, or were never right:

```sh
scoot files forget sales_orders --file sales-orders/sales-orders-2022-05-31.csv
```

- **Under `append` the rows of a forgotten file stay in the target, and the next run loads the file beside them.** Delete them first, as above, or they are there twice.
- **Under `group_replace`** forgetting one file of a group is enough to have the whole group read again and replaced by the next run, with no row there twice.
- A file that no longer matches the pipeline's `files` can't be loaded again: forgetting it only takes its row out of the list.

## A target whose list is missing

Under `append`, `loaded_files_missing` stops a target that has rows and no list. It is what a target last loaded from a database leaves, and the message says that the target `has 63 rows and no list of loaded files`.

If you know which files its rows came from, accept them, all in one command or in several before the next run. Put a pattern in quotes, so that the shell leaves it alone:

```sh
scoot files accept sales_orders --file 'sales-orders/sales-orders-2022-05-*.csv' 'sales-orders/sales-orders-2022-06-0?.csv'
scoot plan --select sales_orders
```

The first acceptance makes the list, and the pipeline is no longer stopped: **every matching file you left out is new to the next run.** `plan` shows which those are.

## To check what the list holds

```sh
scoot files list sales_orders
```

Each file has a line with its rows, its bytes and the run that loaded it. An accepted file says `accepted by` and who, in place of a run.

[Loaded files by hand](../reference/loaded-files-by-hand.md) has every rule of `scoot files`, and [scoot files](../reference/scoot-files.md) every flag and exit code.
