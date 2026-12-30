# Repair a collation changed by hand

For the operator whose `plan` or `run` stopped with `collation_changed`: the statement that puts the column right.

You'll need the message, and a login that may alter the table in the target's database. [A collation changed by hand](../reference/strategies.md#a-collation-changed-by-hand) says when scoot stops for one.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

The examples are of a target `stg.orders` that holds the sales orders of Adventure Works.

Not run for this page: a run that replaces the table for another change. [What is tested](../reference/what-is-tested.md#the-how-to-pages) has its row.

1. Find the statement at the end of the message. It is a whole statement, with the table and the column in it.

   ```
   x orders   collation_changed: the extract cannot be switched into landing_zone.stg.orders because of column ACCOUNT_NUMBER: ACCOUNT_NUMBER has Latin1_General_BIN2 there, and the extract is loaded with the default collation of the database, SQL_Latin1_General_CP1_CI_AS, and a switch takes one collation on both sides; give the table that collation again: run ALTER TABLE [landing_zone].[stg].[orders] ALTER COLUMN [ACCOUNT_NUMBER] nvarchar(15) COLLATE SQL_Latin1_General_CP1_CI_AS NULL
   ```

2. Run it as it is printed. It names the target's database too, so it doesn't matter which one you're connected to.

   ```
   ALTER TABLE [landing_zone].[stg].[orders] ALTER COLUMN [ACCOUNT_NUMBER] nvarchar(15) COLLATE SQL_Latin1_General_CP1_CI_AS NULL
   ```

3. Run `scoot plan` for the pipeline again. It no longer shows the pipeline as blocked, and the next run loads.

What to know:

- **The way out** is what the message gives to run. Scoot does not replace the table to put it right, because the grants made on the table would be lost.
- **A run that replaces the table** for another change does not stop, and makes the column anew.

## If the column is in the clustered index

SQL Server refuses to alter a column that an index holds, so the message gives the statement that drops the index first:

```
… give the table that collation again: run DROP INDEX [scoot_clustered] ON [landing_zone].[stg].[products]; then ALTER TABLE [landing_zone].[stg].[products] ALTER COLUMN [PRODUCT_NUMBER] nvarchar(25) COLLATE SQL_Latin1_General_CP1_CI_AS NULL; the next run builds the clustered index again as the pipeline declares it
```

1. Run the first statement, which drops the clustered index. If the index belongs to a primary key or a unique constraint, the statement drops the constraint.

2. Run the `ALTER TABLE` after it.

3. For a `full` run or a full refresh, the message gives a third statement. Run it before you run the pipeline, because it creates the index again:

   ```
   … give the table that collation again: run DROP INDEX [scoot_clustered] ON [landing_zone].[stg].[orders]; then ALTER TABLE [landing_zone].[stg].[orders] ALTER COLUMN [SALES_ORDER_NUMBER] nvarchar(25) COLLATE SQL_Latin1_General_CP1_CI_AS NULL; then CREATE CLUSTERED INDEX [scoot_clustered] ON [landing_zone].[stg].[orders] ([SALES_ORDER_NUMBER] ASC), the index as it was, not unique: a unique one or none is a change of the table's definition, and the run replaces the table and loses the grants made on it
   ```

   Leave the index not unique, as the statement does. With a unique index, or with none, the table has another definition: the run replaces it, and the grants made on it are lost.

   An ordinary run of the others has no third statement. Where the pipeline declares a clustered index, the next run builds it again itself, and the pipeline's closing line says `added the clustered index on PRODUCT_NUMBER`. Where it declares none, the message ends `the next run leaves the table a heap, because the pipeline declares no clustered index`.

## If the database's own default was changed

Every text column made before the change then differs. The message names five, counts the rest and writes the statement for the first:

```
x orders   collation_changed: the extract cannot be switched into sales_mart.stg.orders because of columns SALES_ORDER_NUMBER, PURCHASE_ORDER_NUMBER, ACCOUNT_NUMBER, CREDIT_CARD_APPROVAL_CODE, ORDER_COMMENT and 1 more: all have SQL_Latin1_General_CP1_CI_AS there, and the extract is loaded with the default collation of the database, Latin1_General_CS_AS, and a switch takes one collation on both sides; give the table that collation again: run ALTER TABLE [sales_mart].[stg].[orders] ALTER COLUMN [SALES_ORDER_NUMBER] nvarchar(25) COLLATE Latin1_General_CS_AS NULL, and the other 5 in the same way, each with its own type and nullability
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

2. Run the statements it wrote, dropping the clustered index first where one holds a column, and creating it again after them, with the statements the message gives. For the six text columns of `stg.orders` the first was:

   ```
   ALTER TABLE [stg].[orders] ALTER COLUMN [SALES_ORDER_NUMBER] nvarchar(25) COLLATE Latin1_General_CS_AS NULL;
   ```

3. Run `scoot plan` again to see that the pipeline is no longer blocked.

On SQL Server 2022 with scoot 0.3.0 you meet this only for a target in another database than the environment's own, here `sales_mart`. There SQL Server refuses to change the default collation of the database that holds scoot's records, with its error 5075.
