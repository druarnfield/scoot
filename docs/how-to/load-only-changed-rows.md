# Load only changed rows

For the person whose table is too large to read whole on every run: a merge that reads on from a watermark, so that each run loads only the rows that are new or changed.

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

You'll need a project whose environment scoot can reach, and a SQL Server or Oracle source with a login that can read the table. The table needs a key, and a column that rises whenever a row changes. The examples read `Sales.SalesOrderHeader` of Adventure Works from a SQL Server source: its key is `SalesOrderID`, and its `ModifiedDate` is that column.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

The dates in the output on this page are that source's.

## Write the pipeline

1. Declare the source, if the project doesn't have it yet. Every connection value is a variable, so the file is the same on your machine and in your scheduler.

```yaml
# sources/aw_sqlserver.yaml
type: sqlserver
host: {env: AW_SQLSERVER_HOST}
database: AdventureWorks2022
user: {env: AW_SQLSERVER_USER}
password: {env: AW_SQLSERVER_PASSWORD}
```

2. Write the pipeline. `key` names the columns that identify one row, and `watermark` the column that rises.

```yaml
# pipelines/orders.yaml
source: aw_sqlserver
table: Sales.SalesOrderHeader
target: stg.orders
strategy: merge
key: [SalesOrderID]
watermark: ModifiedDate
```

If the source is Oracle, write the names in upper case, as `ADVENTUREWORKS.SALES_ORDER_HEADER`, `SALES_ORDER_ID` and `MODIFIED_DATE`. If you read a query and not a table, [a query past a watermark](../reference/watermark.md#a-query-past-a-watermark) says what the query must look like.

3. Look before you run. `plan` reads no source row, and says what the run will do.

   ```sh
   scoot plan --select orders
   ```

   ```
     PIPELINE  STRATEGY  TARGET                   ACTION        DEFINITION  NOTES
   ! orders    merge     landing_zone.stg.orders  CREATE TABLE  new         one row for each SalesOrderID; reads every row, then keeps a watermark on ModifiedDate; creates schema
   ```

   The `!` marks a pipeline with something to review, here its first run: [scoot plan](../reference/scoot-plan.md) has the marks.

   If `plan` refuses the watermark column, it is of a type no watermark can have: [the types a watermark takes](../reference/watermark.md#read-on-from-a-watermark).

## Run it

1. Run the pipeline. The first run reads every row and records the greatest `ModifiedDate` it read, which is the **watermark**.

   ```sh
   scoot run --select orders
   ```

   ```
   2026-12-29T10:32:40Z INFO orders succeeded: created landing_zone.stg.orders with 31,465 rows in 1.6 s; the watermark on ModifiedDate is 2014-07-07 00:00
   ```

2. Run it again whenever you like, with the same command. Each later run reads the rows from the watermark on, and `scoot plan --select orders` says from where.

   ```
     orders    merge     landing_zone.stg.orders  merge   unchanged   one row for each SalesOrderID; reads ModifiedDate from 2014-07-07 00:00 on
   ```

3. Check the pipeline's closing line of a later run. There is nothing to do at the source for this step: it shows what your own runs say once a row has changed. Here one order had changed at the source, and the run read it and the 40 rows that have the watermark's own value.

   ```
   2026-12-29T10:33:03Z INFO orders succeeded: merged 41 rows into landing_zone.stg.orders: replaced 41 rows, added 0 in 3.5 s; the watermark on ModifiedDate is 2014-07-08 09:30
   ```

   The rows at the watermark are read on every run and load nothing twice, because each replaces itself by its key. With nothing changed at the source, the line says `merged 40 rows`, and the watermark stays where it was.

## Catch the rows that arrive late

A row can arrive with a value below the watermark: a transaction that was open while a run read the source commits a row stamped an hour ago. An **overlap** starts each read that far below the watermark, so the next run finds the row.

1. Add an overlap to the pipeline file, longer than the longest transaction that writes to the source.

```yaml
# part of a pipeline file: pipelines/orders.yaml
overlap: 1 day
```

2. Check the start of the read with `scoot plan --select orders`.

   ```
     orders    merge     landing_zone.stg.orders  merge   unchanged   one row for each SalesOrderID; reads ModifiedDate from 2014-07-07 09:30 on (the watermark 2014-07-08 09:30 less 1 day)
   ```

3. Watch the pipeline's closing line of each run that follows; there is nothing to bring about. Each says how late its rows were, when there were any, and you set the overlap from that. A run with no late row says nothing of them.

   ```
   2026-12-29T10:33:10Z INFO orders succeeded: merged 2 rows into landing_zone.stg.orders: replaced 2 rows, added 0 in 1.2 s; the watermark on ModifiedDate is 2014-07-08 09:30; 1 row arrived below the watermark, the furthest by 7h30m
   ```

   `scoot status --history orders` shows the same for each past run that had an overlap, as `late rows: 1, the furthest by 7h30m`, or as `late rows: 0`.

A row that arrives later than the overlap is not read by any ordinary run, and nothing says so. [Find and load the rows a merge missed](find-and-load-the-rows-a-merge-missed.md) has the way to find it.

## What this doesn't do

- **A row deleted at the source stays in the target.** [What a merge does not do](../reference/merge.md#merge-by-key) has the rest, and [full refresh](../reference/strategies.md#full-refresh) is what removes such rows.
- **An SSAS source takes no watermark.** [A watermark and its overlap](../reference/watermark.md) has every rule of the two keys.

Whether a merge is the right strategy for your table at all is in [Choosing a strategy](../explanation/choosing-a-strategy.md#when-merge-is-worth-it-and-which-indexes-to-have).
