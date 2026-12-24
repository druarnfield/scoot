SET NOCOUNT ON; SET QUOTED_IDENTIFIER ON;
CREATE DATABASE scoot_proto_fp260; 
GO
USE scoot_proto_fp260; SET NOCOUNT ON;
CREATE TABLE dst (grp int NOT NULL, id bigint NOT NULL, day date, amount decimal(18,4), price decimal(18,4), qty int, code nvarchar(20), name nvarchar(40), status nvarchar(10), changed datetime2(3));
INSERT dst WITH (TABLOCK) SELECT n%10000,n,DATEADD(day,n%3000,'2018-01-01'),n*1.2345,n%977,n%50,CONCAT(N'code ',n%10007),CONCAT(N'the name of row ',n),N'open',DATEADD(second,n,'2020-01-01') FROM (SELECT TOP (1000000) CAST(ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS bigint)-1 n FROM sys.all_columns a CROSS JOIN sys.all_columns b) x;
SELECT * INTO ld FROM dst WHERE grp<1000;
DECLARE @t datetime2=SYSDATETIME(), @i int=0;
WHILE @i<2 BEGIN
 BEGIN TRAN; SET @t=SYSDATETIME();
 DELETE t FROM dst AS t WITH (TABLOCK) INNER JOIN (SELECT DISTINCT grp FROM ld) AS k ON EXISTS (SELECT t.grp INTERSECT SELECT k.grp);
 PRINT CONCAT('delete 10% ms ', DATEDIFF(ms,@t,SYSDATETIME())); SET @t=SYSDATETIME();
 INSERT dst WITH (TABLOCK) SELECT * FROM ld;
 PRINT CONCAT('insert ms ', DATEDIFF(ms,@t,SYSDATETIME())); SET @t=SYSDATETIME();
 ROLLBACK; PRINT CONCAT('rollback ms ', DATEDIFF(ms,@t,SYSDATETIME())); SET @i+=1; END
