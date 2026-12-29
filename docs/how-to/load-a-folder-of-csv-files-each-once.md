# Load a folder of CSV files, each once

For the author whose folder gains a CSV file a day: a pipeline that loads each file once, however often you run it.

You'll need:

- A scoot project whose [environment](../reference/project-file.md) connects to your SQL Server.
- A folder that the machine scoot runs on can read, with its path in the variable `SALES_SHARE_ROOT`. Here it is the folder that holds `sales-orders`.
- The files in it. Here they are Adventure Works' sales orders, one file for each order date: `sales-orders/sales-orders-2022-05-30.csv`, `sales-orders/sales-orders-2022-05-31.csv` and so on, each with a header. They were made from Microsoft's Adventure Works for this guide; yours are your own.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

## Write the source

A `local` source reads a folder, and its one key, `root`, is the folder's path:

```yaml
# sources/sales_share.yaml
type: local
root: {env: SALES_SHARE_ROOT}
```

## Write the pipeline

List the columns you want, each with its type. A column of the file that you don't list isn't loaded, and nothing is guessed from the file.

```yaml
# pipelines/sales/sales_orders.yaml
source: sales_share
files: sales-orders/sales-orders-*.csv
format: csv
target: staging.sales_orders
strategy: append
columns:
  sales_order_id: int
  order_date: date
  due_date: date
  ship_date: date
  status: tinyint
  online_order_flag: bit
  sales_order_number: nvarchar(25)
  customer_id: int
  territory_id: int
  sub_total: "decimal(19,4)"
  tax_amt: "decimal(19,4)"
  freight: "decimal(19,4)"
  total_due: "decimal(19,4)"
  modified_date: datetime2(3)
  source_file: {from: file_name}
```

`strategy: append` is what loads each file once: scoot keeps a list of the files it has loaded into the target, and a run reads only the matching files that aren't on it. `source_file` is a [file column](../reference/file-columns.md). It puts each row's file name beside the row as scoot lists it under the root, `sales-orders/sales-orders-2022-05-30.csv`, which you'll be glad of the day one file has to come out again.

## Check it before you load anything

```sh
scoot validate
scoot preview sales_orders
```

`validate` says `The project is valid`. `preview` reads the newest matching file and shows each column where it found it, then each value as the file has it and as it becomes: an order date written `2022-06-01 00:00:00.000` becomes `2022-06-01`. If a value doesn't fit its column, the preview ends with `A run would fail:` and the reason.

## Run it

```sh
scoot run --select sales_orders
```

The first run creates the table and loads every matching file. With the files of 30 May to 1 June 2022 in the folder, three of them, the pipeline's closing line says it created the table with 52 rows, and ends `from 3 data files`. The run's own line follows it, and ends `1 succeeded`.

## Run it again when a file arrives

Give the same command on whatever schedule suits you. With one new file in the folder, the pipeline's closing line ends:

```text
1 new data file, 3 left out as loaded
```

With nothing new the run still succeeds, and says `no new data file: the 4 matching files are loaded already`. That's the point: you can run it as often as you like, and no file loads twice.

To see what scoot has loaded, ask for the list:

```sh
scoot files list sales_orders
```

## If your folder isn't quite like this

- **A file may still be arriving when a run starts.** Add [`settled_for`](../reference/file-patterns.md#a-file-still-being-written) to the pipeline, and a run leaves a file until nothing has written to it for that long.
- **The folder is sometimes empty.** A run fails when no file matches, because a mistyped pattern looks the same as a quiet day. Where empty is right, add [`no_files: ok`](../reference/file-patterns.md#picking-files-by-a-pattern).
- **A file can't be read, or a loaded file comes again with other bytes.** The pipeline stops with the target untouched until you decide what to do: [Get past a broken or changed data file](get-past-a-broken-or-changed-data-file.md).
- **The files aren't comma-separated UTF-8 with one header row.** [The csv block](../reference/csv-files.md#the-csv-block) has the keys for a delimiter, an encoding and lines above the header.
- **The folder is on someone else's server.** [Read data files from SFTP, FTP or S3](read-data-files-from-sftp-ftp-or-s3.md) has the three sources, and the pipeline stays as it is.

[Loaded files](../reference/loaded-files.md#each-file-loads-once) has every rule of which files a run reads.
