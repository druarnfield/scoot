# Get past a broken or changed data file

For the operator whose pipeline is stopped by a data file: the `scoot files` commands for a broken file, a changed file, a file to load again and a target whose list is missing.

You'll need:

- The project, and the variables its environment and the pipeline's source read.
- The name of the stopped pipeline. Here it is `sales_orders`, which appends Adventure Works' daily files `sales-orders/sales-orders-*.csv` to `staging.sales_orders` and keeps each row's file name in a column `source_file`: [Load a folder of CSV files, each once](load-a-folder-of-csv-files-each-once.md).

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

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
1 file recorded as loaded into landing_zone.staging.sales_orders, and no row of any was loaded.
```

The run then succeeds, and loads the files that waited behind the broken one.

**The accepted file is left out as a loaded file is, and a later change to it is noticed.** When its supplier sends it again under the same name it is a changed file, and stops an `append` pipeline with `changed_file`. The message says that scoot recorded no rows from it, and gives the command to forget it: run that, and the next run loads the file, since it gave the target no rows and none is there twice.

```sh
scoot files forget sales_orders --file sales-orders/sales-orders-2022-06-03.csv
scoot run --select sales_orders
```

An acceptance doesn't survive a run that reads every matching file, such as a `--full-refresh`: [what a run does with an accepted file](../reference/loaded-files-by-hand.md#what-a-run-does-with-an-accepted-file).

## A changed file

Under `append` a changed file stops the pipeline, because the rows of its old bytes may be in the target and an append can't take them back.

One changed file doesn't stop it: a file that scoot loaded itself when it held no rows, such as one that came with a header and nothing under it. Those bytes gave the target nothing, so when the file comes again under its name the next run loads it as new, and there's nothing for you to do. `scoot files list` shows such a file with `0` under `ROWS` and `run` with the run's id under `BY`, where an accepted file says `accepted by`.

For any other, `plan` shows the pipeline as `BLOCKED`, and the run fails with `changed_file` before it touches the target. The message starts `1 loaded file changed on the source sales_share`, and names the file.

What it says next goes by the rows scoot recorded when the file was loaded:

- **With rows recorded,** it says they are in the target, and gives two ways out: put back the bytes that were loaded, or run with `--full-refresh`. `scoot files` has two more, below.
- **With none recorded,** the file is one you accepted, and the target may hold rows of it or none: a broken file you accepted gave none, and one you accepted for [a target whose list is missing](#a-target-whose-list-is-missing) gave rows that scoot didn't count. The message puts `scoot files forget` first, for when the target holds no rows of the file: a run then loads it as new, once no other changed file stops the pipeline. Otherwise the two ways out above are yours too.

When files of both kinds changed, one message names each kind apart. Forgetting the files with no rows recorded leaves the pipeline stopped by the others.

The examples are of the file `sales-orders/sales-orders-2022-05-31.csv`, and you take one way or the other.

**If the change doesn't matter, accept it:**

```sh
scoot files accept sales_orders --file sales-orders/sales-orders-2022-05-31.csv
```

`accept` records the bytes the file has now, and loads nothing. The pipeline is no longer stopped, and its next run goes on as before. The target keeps the rows of the old bytes, and the file's row in the list keeps their number in `rows_loaded`.

**If the new bytes are the right ones, take the old rows out and load the file again.** `forget` leaves a file's rows in the target, and the next run would load the file beside them, so delete them first, in the target's database with your own SQL client:

```sql
DELETE FROM staging.sales_orders WHERE source_file = N'sales-orders/sales-orders-2022-05-31.csv';
```

```sh
scoot files forget sales_orders --file sales-orders/sales-orders-2022-05-31.csv
scoot run --select sales_orders
```

`forget` says how many rows the file gave, which is what the `DELETE` should have taken. It can't see that you deleted them, so its last line still says they stay:

```text
forgot sales-orders/sales-orders-2022-05-31.csv (4 rows, run 01a2c14d-2811-7141-ab86-2b195f7c562d)
1 loaded file of landing_zone.staging.sales_orders forgotten: the next run takes what matches of them as new.
The 4 rows they gave stay in the target, and an append pipeline loads the files beside them.
```

## A file to load again

`forget` is for a file whose rows are gone from the target, or were never right:

```sh
scoot files forget sales_orders --file sales-orders/sales-orders-2022-05-31.csv
scoot run --select sales_orders
```

- **Under `append` the rows of a forgotten file stay in the target, and the next run loads the file beside them.** Delete them first, as above, or they are there twice.

Under `group_replace`, and for a file the pipeline no longer matches, see [what a run does with a forgotten file](../reference/loaded-files-by-hand.md#what-a-run-does-with-a-forgotten-file).

## A target whose list is missing

Under `append`, `loaded_files_missing` stops a target that has rows and no list. It is what a target last loaded from a database leaves, and the message says that the target `has 63 rows and no list of loaded files`.

If you know which files its rows came from, accept those and no others, all in one command or in several before the next run. A file you accept is left out of every ordinary run, so the first line below ends `--dry-run`: it writes nothing, and says `would accept` for each file it would record. Put a pattern in quotes, so that the shell leaves it alone:

```sh
scoot files accept sales_orders --file 'sales-orders/sales-orders-2022-05-*.csv' 'sales-orders/sales-orders-2022-06-0?.csv' --dry-run
scoot files accept sales_orders --file 'sales-orders/sales-orders-2022-05-*.csv' 'sales-orders/sales-orders-2022-06-0?.csv'
scoot plan --select sales_orders
```

The first acceptance makes the list, and the pipeline is no longer stopped: **every matching file you left out is new to the next run.** `plan` counts them, as `1 new`, and `scoot plan --select sales_orders --format json` names each under `file_set`. Then run the pipeline as usual, and it loads them.

A file accepted this way has `0` under `ROWS` in the list, because scoot loaded none of its rows itself.

If the target has no column `source_file` yet, the next run adds it, and `plan` and the run warn that the rows of the accepted files stay NULL there (`loaded_files_lack_column`): [Each file loads once](../reference/loaded-files.md#each-file-loads-once). A `DELETE` by `source_file` doesn't find those rows.

## To check what the list holds

```sh
scoot files list sales_orders
```

Each file has a line with its rows, its bytes and the run that loaded it. An accepted file says `accepted by` and who, in place of a run: the SQL Server login, and the name of the machine or container that gave the command.

[Loaded files by hand](../reference/loaded-files-by-hand.md) has every rule of `scoot files`, and [scoot files](../reference/scoot-files.md) every flag and exit code.
