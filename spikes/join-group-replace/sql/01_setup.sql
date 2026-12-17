-- Join-based group replace spike: objects.
-- Everything lives in the scoot_spike schema and is prefixed jgr_ so it cannot
-- collide with other spikes sharing the schema.
SET NOCOUNT ON;
IF SCHEMA_ID('scoot_spike') IS NULL THROW 50000, 'schema scoot_spike is missing', 1;
GO

-- 0 .. @n-1
CREATE OR ALTER FUNCTION scoot_spike.jgr_numbers(@n bigint) RETURNS TABLE AS RETURN
WITH d AS (SELECT v FROM (VALUES (0),(1),(2),(3),(4),(5),(6),(7),(8),(9)) x(v))
SELECT TOP (@n) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) - 1 AS n
FROM d a, d b, d c, d e, d f, d g, d h, d i;
GO

-- A group id maps to three grouping columns, two of them nullable.
-- NULL stands in for one distinct value in g2 and in g3, so a NULL is a real
-- group: 1% of groups have g3 NULL, and (from 10,000 groups up) 1% have g2 NULL.
-- With 100 groups g2 is NULL in every group.
CREATE OR ALTER FUNCTION scoot_spike.jgr_gcols(@gid bigint) RETURNS TABLE AS RETURN
SELECT CAST(@gid / 10000 AS int)                                   AS g1,
       NULLIF(CAST((@gid / 100) % 100 AS int), 0)                  AS g2,
       CAST(NULLIF(CONCAT('r', @gid % 100), 'r0') AS varchar(8))   AS g3;
GO

CREATE OR ALTER PROCEDURE scoot_spike.jgr_build_base @rows bigint AS
BEGIN
    SET NOCOUNT ON; SET XACT_ABORT ON;
    DROP TABLE IF EXISTS scoot_spike.jgr_base;
    CREATE TABLE scoot_spike.jgr_base (
        id     bigint        NOT NULL,
        amount decimal(18,2) NOT NULL,
        qty    int           NOT NULL,
        dt     datetime2(3)  NOT NULL,
        note   varchar(40)   NOT NULL);
    INSERT scoot_spike.jgr_base WITH (TABLOCK)
    SELECT n,
           CAST((n * 7919) % 1000000 AS decimal(18,2)) / 100,
           CAST(n % 1000 AS int),
           DATEADD(SECOND, CAST(n % 31536000 AS int), CAST('2025-01-01' AS datetime2(3))),
           CONCAT('note-', n % 100000, '-', REPLICATE('x', CAST(n % 20 AS int)))
    FROM scoot_spike.jgr_numbers(@rows);
END;
GO

DROP TABLE IF EXISTS scoot_spike.jgr_state;
CREATE TABLE scoot_spike.jgr_state (
    total_groups int NOT NULL, pct decimal(7,4) NOT NULL, keys_indexed bit NOT NULL,
    key_count int NOT NULL, stage_rows bigint NOT NULL);
GO

IF OBJECT_ID('scoot_spike.jgr_results') IS NULL
CREATE TABLE scoot_spike.jgr_results (
    run_id            int IDENTITY PRIMARY KEY,
    run_at            datetime2(0) NOT NULL DEFAULT SYSUTCDATETIME(),
    label             varchar(40)  NOT NULL,
    total_groups      int          NOT NULL,
    pct               decimal(7,4) NOT NULL,
    key_count         int          NOT NULL,
    storage           varchar(4)   NOT NULL,  -- heap | ci
    method            varchar(20)  NOT NULL,  -- join_replace | truncate_load | swap_rename | swap_switch
    match             varchar(10)  NOT NULL,  -- intersect | or | isnull | equals
    tablock           bit          NOT NULL,
    keys_indexed      bit          NOT NULL,
    rows_before       bigint, rows_removed bigint, rows_inserted bigint, rows_after bigint,
    remove_ms         int,     -- delete, truncate, or the swap itself
    insert_ms         int,
    commit_ms         int,
    total_ms          int,
    log_bytes_remove  bigint,  -- log written by this transaction, from sys.dm_tran_database_transactions
    log_bytes_insert  bigint,
    log_file_mb_before int, log_file_mb_after int,   -- the database log file; shared with other sessions
    reserved_mb_before int, reserved_mb_after int,   -- space reserved by the target table
    other_requests    int,     -- other sessions' requests active on the server when the case started (contention)
    verify_ok         bit);    -- row count unchanged and SUM(amount) moved by exactly the staged rows
GO

CREATE OR ALTER PROCEDURE scoot_spike.jgr_create_table @name sysname, @storage varchar(4) AS
BEGIN
    SET NOCOUNT ON;
    DECLARE @sql nvarchar(max) = N'
        DROP TABLE IF EXISTS scoot_spike.' + QUOTENAME(@name) + N';
        CREATE TABLE scoot_spike.' + QUOTENAME(@name) + N' (
            id     bigint        NOT NULL,
            g1     int           NOT NULL,
            g2     int           NULL,
            g3     varchar(8)    NULL,
            amount decimal(18,2) NOT NULL,
            qty    int           NOT NULL,
            dt     datetime2(3)  NOT NULL,
            note   varchar(40)   NOT NULL);';
    -- "Aligned with the grouping": a non-unique clustered index on exactly the grouping columns.
    IF @storage = 'ci' SET @sql += N'
        CREATE CLUSTERED INDEX cix ON scoot_spike.' + QUOTENAME(@name) + N' (g1, g2, g3);';
    EXEC sys.sp_executesql @sql;
END;
GO

-- The target: every base row, assigned to group id % @G, so groups are spread
-- evenly through the table in load order (on a heap, every group touches every page range).
CREATE OR ALTER PROCEDURE scoot_spike.jgr_build_target @G int, @storage varchar(4) AS
BEGIN
    SET NOCOUNT ON; SET XACT_ABORT ON;
    DROP TABLE IF EXISTS scoot_spike.jgr_target_old, scoot_spike.jgr_target_new;
    EXEC scoot_spike.jgr_create_table 'jgr_target', @storage;
    INSERT scoot_spike.jgr_target WITH (TABLOCK) (id, g1, g2, g3, amount, qty, dt, note)
    SELECT b.id, g.g1, g.g2, g.g3, b.amount, b.qty, b.dt, b.note
    FROM scoot_spike.jgr_base b CROSS APPLY scoot_spike.jgr_gcols(b.id % @G) g;
END;
GO

-- The changed-group key table and the staged replacement rows.
-- Changed groups are a pseudo-random @pct percent of the @G groups.
CREATE OR ALTER PROCEDURE scoot_spike.jgr_prepare @G int, @pct decimal(7,4), @keys_indexed bit = 0 AS
BEGIN
    SET NOCOUNT ON; SET XACT_ABORT ON;
    DECLARE @K int = CEILING(@G * @pct / 100.0);
    DROP TABLE IF EXISTS scoot_spike.jgr_changed, scoot_spike.jgr_keys, scoot_spike.jgr_stage;

    CREATE TABLE scoot_spike.jgr_changed (gid int NOT NULL PRIMARY KEY);
    INSERT scoot_spike.jgr_changed (gid)
    SELECT TOP (@K) n FROM scoot_spike.jgr_numbers(@G)
    ORDER BY (n * 2654435761) % 4294967296;

    CREATE TABLE scoot_spike.jgr_keys (g1 int NOT NULL, g2 int NULL, g3 varchar(8) NULL);
    IF @keys_indexed = 1 CREATE UNIQUE CLUSTERED INDEX ux ON scoot_spike.jgr_keys (g1, g2, g3);
    INSERT scoot_spike.jgr_keys (g1, g2, g3)
    SELECT g.g1, g.g2, g.g3 FROM scoot_spike.jgr_changed c CROSS APPLY scoot_spike.jgr_gcols(c.gid) g;

    EXEC scoot_spike.jgr_create_table 'jgr_stage', 'heap';
    INSERT scoot_spike.jgr_stage WITH (TABLOCK) (id, g1, g2, g3, amount, qty, dt, note)
    SELECT b.id, g.g1, g.g2, g.g3, b.amount + 1, b.qty, b.dt, b.note
    FROM scoot_spike.jgr_base b
    JOIN scoot_spike.jgr_changed c ON c.gid = b.id % @G
    CROSS APPLY scoot_spike.jgr_gcols(c.gid) g;
    DECLARE @stage_rows bigint = ROWCOUNT_BIG();

    DELETE scoot_spike.jgr_state;
    INSERT scoot_spike.jgr_state VALUES (@G, @pct, @keys_indexed, @K, @stage_rows);
END;
GO
