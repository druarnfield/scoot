-- The relational source of the larger Multidimensional cube (#550): one fact
-- table, every value made from the row's number v. Its customers and days
-- meet once each (a dense grid of $(Rows) cells); its products and days meet
-- in one cell of five.
IF DB_ID('benchsrc') IS NOT NULL DROP DATABASE benchsrc;
CREATE DATABASE benchsrc;
GO
USE benchsrc;
SELECT CAST(v % 20000 AS int) AS customer,
       CAST((v / 20000) % 500 AS int) AS day,
       CAST((v * 7) % 5000 AS int) AS product,
       CAST(v % 4 AS int) AS channel,
       CAST(v % 17 + 1 AS int) AS quantity,
       CAST((v * 31) % 1000003 / 100.0 AS money) AS amount
INTO dbo.fact
FROM (SELECT TOP ($(Rows)) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) - 1 AS v
      FROM sys.all_objects a CROSS JOIN sys.all_objects b CROSS JOIN sys.all_objects c) AS numbers;
GO
-- Who reads it: the SSAS service, which processes the cube, and the account
-- that defines it.
DECLARE @name sysname, @names nvarchar(max) = N'$(Readers)';
DECLARE names CURSOR FOR SELECT value FROM STRING_SPLIT(@names, ',');
OPEN names;
FETCH NEXT FROM names INTO @name;
WHILE @@FETCH_STATUS = 0
BEGIN
    IF SUSER_ID(@name) IS NULL EXEC('CREATE LOGIN ' + QUOTENAME(@name) + ' FROM WINDOWS');
    EXEC('CREATE USER ' + QUOTENAME(@name) + ' FOR LOGIN ' + QUOTENAME(@name) + '; ALTER ROLE db_datareader ADD MEMBER ' + QUOTENAME(@name));
    FETCH NEXT FROM names INTO @name;
END
SELECT COUNT(*) AS fact_rows FROM dbo.fact;
