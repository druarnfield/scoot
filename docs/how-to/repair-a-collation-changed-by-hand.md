# Repair a collation changed by hand

For the operator whose `plan` or `run` stopped with `collation_changed`: the statement that puts the column right.

You'll need the message, and a login that may alter the table in the target's database. [A collation changed by hand](../reference/strategies.md#a-collation-changed-by-hand) says when scoot stops for one.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

The examples are of a target `stg.orders` that holds the sales orders of Adventure Works.

Not run for this page: a run that replaces the table for another change. [What is tested](../reference/what-is-tested.md#the-how-to-pages) has its row.

1. Find the statement at the end of the message. It names the column, and gives the `ALTER COLUMN` that puts it right.

   ```
   x orders   collation_changed: the extract cannot be switched into landing_zone.stg.orders because of column ACCOUNT_NUMBER: ACCOUNT_NUMBER has Latin1_General_BIN2 there, and the extract is loaded with the default collation of the database, SQL_Latin1_General_CP1_CI_AS, and a switch takes one collation on both sides; give the table that collation again: alter it with ALTER COLUMN [ACCOUNT_NUMBER] nvarchar(15) COLLATE SQL_Latin1_General_CP1_CI_AS NULL
   ```

2. Run it in the target's database, after `ALTER TABLE` and the table's name.

   ```
   ALTER TABLE stg.orders ALTER COLUMN [ACCOUNT_NUMBER] nvarchar(15) COLLATE SQL_Latin1_General_CP1_CI_AS NULL;
   ```

3. Run `scoot plan` for the pipeline again. It no longer shows the pipeline as blocked, and the next run loads.

What to know:

- **The way out** is the `ALTER COLUMN` that the message gives. Scoot does not replace the table to put it right, because the grants made on the table would be lost.
- **A run that replaces the table** for another change does not stop, and makes the column anew.

## If the column is in the clustered index

SQL Server refuses to alter a column that an index holds, so the message tells you to drop the index first, and names it:

```
… give the table that collation again: drop its clustered index scoot_clustered, which the next run builds again as the pipeline declares it, and then alter it with ALTER COLUMN [PRODUCT_NUMBER] nvarchar(25) COLLATE SQL_Latin1_General_CP1_CI_AS NULL
```

1. Drop the clustered index the message names, as `DROP INDEX scoot_clustered ON stg.products`.

2. Run the `ALTER COLUMN` as above.

3. For a `full` run or a full refresh, create the index again before you run, on the columns the message gives. It must not be unique: with a unique index, or with none, the table has another definition and the run replaces it.

   ```
   … then create the clustered index again on ([SALES_ORDER_NUMBER]), or the run replaces the table and the grants made on it are lost
   ```

   ```
   CREATE CLUSTERED INDEX scoot_clustered ON stg.orders ([SALES_ORDER_NUMBER]);
   ```

   An ordinary run of the others builds it again, and the pipeline's closing line says `added the clustered index on PRODUCT_NUMBER`.

## If the database's own default was changed

Every text column made before the change then differs. The message names five, counts the rest and writes one statement:

```
x orders   collation_changed: the extract cannot be switched into sales_mart.stg.orders because of columns SALES_ORDER_NUMBER, PURCHASE_ORDER_NUMBER, ACCOUNT_NUMBER, CREDIT_CARD_APPROVAL_CODE, ORDER_COMMENT and 1 more: all have SQL_Latin1_General_CP1_CI_AS there, and the extract is loaded with the default collation of the database, Latin1_General_CS_AS, and a switch takes one collation on both sides; …
```

1. Run this query in the target's database, with your table's name. It writes one statement for each column.

   ```sql
   SELECT 'ALTER TABLE ' + QUOTENAME(SCHEMA_NAME(t.schema_id)) + '.' + QUOTENAME(t.name)
        + ' ALTER COLUMN ' + QUOTENAME(c.name) + ' ' + TYPE_NAME(c.system_type_id)
        + '(' + CASE c.max_length WHEN -1 THEN 'max' ELSE CAST(c.max_length / 2 AS varchar(4)) END + ')'
        + ' COLLATE ' + CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS varchar(128))
        + CASE c.is_nullable WHEN 1 THEN ' NULL;' ELSE ' NOT NULL;' END
   FROM sys.columns c JOIN sys.tables t ON t.object_id = c.object_id
   WHERE t.object_id = OBJECT_ID('stg.orders')
     AND TYPE_NAME(c.system_type_id) IN ('nchar', 'nvarchar')
     AND c.collation_name <> CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS varchar(128));
   ```

2. Run the statements it wrote, dropping the clustered index first where one holds a column. For the six text columns of `stg.orders` the first was:

   ```
   ALTER TABLE [stg].[orders] ALTER COLUMN [SALES_ORDER_NUMBER] nvarchar(25) COLLATE Latin1_General_CS_AS NULL;
   ```

3. Run `scoot plan` again to see that the pipeline is no longer blocked.

On SQL Server 2022 with scoot 0.3.0 you meet this only for a target in another database than the environment's own, here `sales_mart`. There SQL Server refuses to change the default collation of the database that holds scoot's records, with its error 5075.
