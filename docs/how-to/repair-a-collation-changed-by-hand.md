# Repair a collation changed by hand

For the operator whose `plan` or `run` stopped with `collation_changed`: the statement that puts the column right. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

[A collation changed by hand](../reference/strategies.md#a-collation-changed-by-hand) says when scoot stops for one.

- **The way out** is the `ALTER COLUMN` that the message gives. Scoot does not replace the table to put it right, because the grants made on the table would be lost.
- **If the column is in the clustered index,** drop that index first. For a `full` run or a full refresh, create it again before you run: without it the table has another definition and is replaced. An ordinary run of the others builds it again.
- **A run that replaces the table** for another change does not stop, and makes the column anew.
- **Where the database's own default was changed,** every text column made before the change differs. The message names five, counts the rest and writes one statement. This query, run in the target's database with your table's name, writes one for each:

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
