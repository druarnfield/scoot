# Make the dataset of the how-to guides

The how-to guides read Microsoft's Adventure Works: as tables on the dev servers' two sources, and as CSV files, Parquet files and workbooks on the dev machine. One script makes all of it, `scripts/adventure-works-dataset.sh`. Run it when the dev servers have been built again, when a page needs the files on a machine that has none, or after a change to the script.

Nothing it fetches or makes is committed. The repository holds one piece of the dataset, the tutorial's extract, which `scripts/adventure-works-extract.sh` makes.

## You need

- `curl`, `awk`, `sha256sum` and [uv](https://docs.astral.sh/uv/), for the files.
- Docker, for the two servers: the script runs `sqlcmd`, `sqlplus` and SQL*Loader from the images the test databases use.
- The dev servers `mssql` and `oracle` running, and `~/dev-servers/connection.env`. Starting a server needs the owner's yes: [the dev servers](../agents/dev-servers.md).
- SSH to `mssql` with the dev machine's key.

## Make it

1. Pick a folder outside every git repository. The script refuses one that is inside.

2. Run the script:

   ```
   scripts/adventure-works-dataset.sh ~/adventure-works
   ```

   It prints a line for each of its three steps, `files`, `mssql` and `oracle`. From nothing, the files take about 20 seconds, the SQL Server source 15 and the Oracle source 40.

3. Run it again. Each step says its work is there already, and nothing is fetched, sent or changed:

   ```
   files: already made in /home/you/adventure-works
   mssql: the database AdventureWorks2022 is already there, with its 31465 sales orders
   oracle: the schema ADVENTUREWORKS already has every table, with all its rows
   ```

To run some steps only, name them after the folder: `scripts/adventure-works-dataset.sh ~/adventure-works files` needs no server. The `oracle` step loads from the folder's `tables/`, so `files` comes before it.

## What it leaves

| Where | What |
|---|---|
| `tables/` in the folder | Nine tables, each a CSV file with a header |
| `sales-orders/` | The sales orders again, as one CSV file for each order date: 1,124 files, `sales-orders-2022-05-30.csv` to `sales-orders-2025-06-29.csv` |
| `parquet/` | The nine tables, each a Parquet file with its types |
| `workbooks/` | `sales-by-territory-2022.xlsx` to `-2025.xlsx`, each with a title above its header, a subtotal after each territory and a total row; and `pay-rates.xlsx`, encrypted with the made-up password that `scripts/adventure-works/files.py` names |
| `microsoft/` | What was fetched, as Microsoft publishes it |
| `ADVENTURE-WORKS-LICENSE.txt` | Microsoft's licence |
| The server `mssql` | The database `AdventureWorks2022`, restored from Microsoft's backup: all 71 tables |
| The server `oracle` | The schema `ADVENTUREWORKS`, a user nobody can log in as, with the nine tables |

The nine tables, their columns, their types and their row counts are in `scripts/adventure-works/tables.txt`. The largest is `sales_order_detail`, of 121,317 rows.

- **The dates differ between the two sources.** Microsoft's backup has sales orders from 2011 to 2014. Its CSV files, at the commit the script pins, have the same orders eleven years later, from 2022 to 2025. The files and the Oracle tables come from the CSV files.
- **Three columns have another name in Oracle,** where theirs is a reserved word: `ORDER_COMMENT` for `comment`, `PRODUCT_SIZE` for `size` and `TERRITORY_GROUP` for `group`.
- **The backup stays on the dev machine,** 200 MB in the folder's `microsoft/`. On the server it is in `/tmp` for the length of the restore.

## Change what it makes

- **Another table:** add it to `tables.txt` with the SHA-256 and the row count of Microsoft's file. A file that has another hash or another count stops the script.
- **Another commit of Microsoft's repository:** the pin is the `commit=` line of `scripts/adventure-works-extract.sh`, which the tutorial's extract shares. Every hash in `tables.txt` changes with it.
- After either, the `files` step makes every file again, and the `oracle` step makes again each table whose row count is not the list's. To make a table again whose count is unchanged, drop it first.

`make test-dataset` tests the script with made-up tables and stand-ins for the servers. It does not run `files.py`, a restore or a load: those are proved by running the script.
