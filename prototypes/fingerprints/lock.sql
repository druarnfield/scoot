SET NOCOUNT ON; CREATE DATABASE scoot_proto_fp260;
GO
USE scoot_proto_fp260; SET NOCOUNT ON;
DROP TABLE IF EXISTS fp, s;
CREATE TABLE fp (target_id binary(16) NOT NULL, group_key binary(16) NOT NULL, rows bigint NOT NULL, hash binary(16) NOT NULL, CONSTRAINT pk_fp PRIMARY KEY CLUSTERED (target_id, group_key));
INSERT fp SELECT 0xAA, HASHBYTES('MD5',CAST(n AS binary(8))), 5, HASHBYTES('MD5',CAST(n+7 AS binary(8))) FROM (SELECT TOP (200000) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) n FROM sys.all_columns a CROSS JOIN sys.all_columns b) x;
INSERT fp SELECT 0xBB, group_key, rows, hash FROM (SELECT TOP (100) * FROM fp) x;
EXEC sp_spaceused 'fp';
DECLARE @t datetime2, @n int=1000, @esc int=0;
WHILE @esc<2 BEGIN
 IF @esc=0 ALTER TABLE fp SET (LOCK_ESCALATION=TABLE) ELSE ALTER TABLE fp SET (LOCK_ESCALATION=DISABLE);
 SET @n=1000;
 WHILE @n<=100000 BEGIN
  DROP TABLE IF EXISTS s; SELECT TOP (@n) group_key, rows, hash INTO s FROM fp WHERE target_id=0xAA ORDER BY hash;
  SET @t=SYSDATETIME(); BEGIN TRAN;
  DELETE f FROM fp f JOIN s ON s.group_key=f.group_key WHERE f.target_id=0xAA;
  INSERT fp SELECT 0xAA, group_key, rows, hash FROM s;
  DECLARE @ms int=DATEDIFF(ms,@t,SYSDATETIME()), @x int, @l int;
  SELECT @x=SUM(IIF(resource_type='OBJECT' AND request_mode='X' AND resource_associated_entity_id=OBJECT_ID('fp'),1,0)), @l=COUNT(*) FROM sys.dm_tran_locks WHERE request_session_id=@@SPID;
  PRINT CONCAT('escalation ',IIF(@esc=0,'on ','off'),' | groups written ',@n,' | ',@ms,' ms | whole-table exclusive lock: ',@x,' | locks held ',@l);
  COMMIT; SET @n*=10; END
 SET @esc+=1; END
