-- One measured case: rebuild the target, then replace groups by the chosen method.
SET NOCOUNT ON;
GO
CREATE OR ALTER PROCEDURE scoot_spike.jgr_case
    @G int, @pct decimal(7,4), @storage varchar(4),
    @method varchar(20) = 'join_replace',   -- join_replace | truncate_load | swap_rename | swap_switch
    @match varchar(10) = 'intersect',       -- intersect | or | isnull | equals
    @tablock bit = 1, @keys_indexed bit = 0, @label varchar(40) = ''
AS
BEGIN
    SET NOCOUNT ON; SET XACT_ABORT ON;
    IF @method <> 'join_replace' AND @pct <> 100 THROW 50000, 'full-refresh methods need @pct = 100', 1;

    IF NOT EXISTS (SELECT 1 FROM scoot_spike.jgr_state
                   WHERE total_groups = @G AND pct = @pct AND keys_indexed = @keys_indexed)
        EXEC scoot_spike.jgr_prepare @G, @pct, @keys_indexed;
    EXEC scoot_spike.jgr_build_target @G, @storage;

    DECLARE @cols nvarchar(200) = N'id, g1, g2, g3, amount, qty, dt, note';
    DECLARE @hint nvarchar(20) = CASE WHEN @tablock = 1 THEN N' WITH (TABLOCK)' ELSE N'' END;
    DECLARE @pred nvarchar(max) = CASE @match
        -- SQL Server 2019 has no IS NOT DISTINCT FROM; these are the candidates.
        WHEN 'intersect' THEN N'EXISTS (SELECT t.g1, t.g2, t.g3 INTERSECT SELECT k.g1, k.g2, k.g3)'
        WHEN 'or'        THEN N't.g1 = k.g1 AND (t.g2 = k.g2 OR (t.g2 IS NULL AND k.g2 IS NULL))
                                            AND (t.g3 = k.g3 OR (t.g3 IS NULL AND k.g3 IS NULL))'
        WHEN 'isnull'    THEN N't.g1 = k.g1 AND ISNULL(t.g2, -2147483648) = ISNULL(k.g2, -2147483648)
                                            AND ISNULL(t.g3, ''~null~'') = ISNULL(k.g3, ''~null~'')'
        WHEN 'equals'    THEN N't.g1 = k.g1 AND t.g2 = k.g2 AND t.g3 = k.g3'   -- not null-safe; the control
        END;
    IF @pred IS NULL THROW 50000, 'unknown @match', 1;

    DECLARE @remove nvarchar(max), @insert nvarchar(max), @load_into sysname = N'jgr_target';
    IF @method = 'join_replace'
        SET @remove = N'DELETE t FROM scoot_spike.jgr_target AS t' + @hint
                    + N' INNER JOIN scoot_spike.jgr_keys AS k ON ' + @pred + N'; SET @rc = ROWCOUNT_BIG();';
    ELSE IF @method = 'truncate_load'
        SET @remove = N'TRUNCATE TABLE scoot_spike.jgr_target; SET @rc = NULL;';
    ELSE IF @method = 'swap_rename'
        SELECT @load_into = N'jgr_target_new', @remove = N'
            EXEC sys.sp_rename ''scoot_spike.jgr_target'', ''jgr_target_old'';
            EXEC sys.sp_rename ''scoot_spike.jgr_target_new'', ''jgr_target''; SET @rc = NULL;';
    ELSE IF @method = 'swap_switch'
        SELECT @load_into = N'jgr_target_new', @remove = N'
            TRUNCATE TABLE scoot_spike.jgr_target;
            ALTER TABLE scoot_spike.jgr_target_new SWITCH TO scoot_spike.jgr_target; SET @rc = NULL;';
    ELSE THROW 50000, 'unknown @method', 1;

    SET @insert = N'INSERT INTO scoot_spike.' + QUOTENAME(@load_into) + @hint + N' (' + @cols + N')
                    SELECT ' + @cols + N' FROM scoot_spike.jgr_stage; SET @rc = ROWCOUNT_BIG();';

    DECLARE @rows_before bigint, @sum_before decimal(38,2), @rows_after bigint, @sum_after decimal(38,2),
            @removed bigint, @inserted bigint, @log_remove bigint, @log_insert bigint,
            @logfile_before int, @logfile_after int, @res_before int, @res_after int,
            @t0 datetime2(7), @remove_ms int, @insert_ms int, @commit_ms int, @total_ms int, @tc datetime2(7),
            @key_count int, @stage_rows bigint, @others int;
    SELECT @key_count = key_count, @stage_rows = stage_rows FROM scoot_spike.jgr_state;
    SELECT @rows_before = COUNT_BIG(*), @sum_before = SUM(amount) FROM scoot_spike.jgr_target;
    SELECT @res_before = SUM(reserved_page_count) / 128 FROM sys.dm_db_partition_stats
        WHERE object_id = OBJECT_ID('scoot_spike.jgr_target');
    SELECT @others = COUNT(*) FROM sys.dm_exec_requests r JOIN sys.dm_exec_sessions s ON s.session_id = r.session_id
        WHERE s.is_user_process = 1 AND r.session_id <> @@SPID AND r.command <> 'WAITFOR';
    CHECKPOINT;  -- SIMPLE recovery: let earlier log be reused, so growth below belongs to this case
    SELECT @logfile_before = total_log_size_in_bytes / 1048576 FROM sys.dm_db_log_space_usage;

    DECLARE @start datetime2(7) = SYSUTCDATETIME();
    IF @method IN ('join_replace', 'truncate_load')
    BEGIN
        -- remove and insert in one transaction
        BEGIN TRANSACTION;
        SET @t0 = SYSUTCDATETIME();
        EXEC sys.sp_executesql @remove, N'@rc bigint OUTPUT', @rc = @removed OUTPUT;
        SET @remove_ms = DATEDIFF(MILLISECOND, @t0, SYSUTCDATETIME());
        SELECT @log_remove = database_transaction_log_bytes_used FROM sys.dm_tran_database_transactions
            WHERE transaction_id = CURRENT_TRANSACTION_ID() AND database_id = DB_ID();
        SET @t0 = SYSUTCDATETIME();
        EXEC sys.sp_executesql @insert, N'@rc bigint OUTPUT', @rc = @inserted OUTPUT;
        SET @insert_ms = DATEDIFF(MILLISECOND, @t0, SYSUTCDATETIME());
        SELECT @log_insert = database_transaction_log_bytes_used - ISNULL(@log_remove, 0)
            FROM sys.dm_tran_database_transactions
            WHERE transaction_id = CURRENT_TRANSACTION_ID() AND database_id = DB_ID();
        SET @tc = SYSUTCDATETIME();
        COMMIT;
        SET @commit_ms = DATEDIFF(MILLISECOND, @tc, SYSUTCDATETIME());
    END
    ELSE
    BEGIN
        -- load a new table beside the target, then swap it in with a metadata-only transaction
        SET @t0 = SYSUTCDATETIME();
        EXEC scoot_spike.jgr_create_table 'jgr_target_new', @storage;
        BEGIN TRANSACTION;
        EXEC sys.sp_executesql @insert, N'@rc bigint OUTPUT', @rc = @inserted OUTPUT;
        SELECT @log_insert = database_transaction_log_bytes_used FROM sys.dm_tran_database_transactions
            WHERE transaction_id = CURRENT_TRANSACTION_ID() AND database_id = DB_ID();
        COMMIT;
        SET @insert_ms = DATEDIFF(MILLISECOND, @t0, SYSUTCDATETIME());
        SET @t0 = SYSUTCDATETIME();
        BEGIN TRANSACTION;
        EXEC sys.sp_executesql @remove, N'@rc bigint OUTPUT', @rc = @removed OUTPUT;
        SELECT @log_remove = database_transaction_log_bytes_used FROM sys.dm_tran_database_transactions
            WHERE transaction_id = CURRENT_TRANSACTION_ID() AND database_id = DB_ID();
        COMMIT;
        SET @remove_ms = DATEDIFF(MILLISECOND, @t0, SYSUTCDATETIME());
        SET @tc = SYSUTCDATETIME();   -- "commit" here is dropping the leftover table
        DROP TABLE IF EXISTS scoot_spike.jgr_target_old, scoot_spike.jgr_target_new;
        SET @commit_ms = DATEDIFF(MILLISECOND, @tc, SYSUTCDATETIME());
    END
    SET @total_ms = DATEDIFF(MILLISECOND, @start, SYSUTCDATETIME());

    SELECT @logfile_after = total_log_size_in_bytes / 1048576 FROM sys.dm_db_log_space_usage;
    SELECT @res_after = SUM(reserved_page_count) / 128 FROM sys.dm_db_partition_stats
        WHERE object_id = OBJECT_ID('scoot_spike.jgr_target');
    SELECT @rows_after = COUNT_BIG(*), @sum_after = SUM(amount) FROM scoot_spike.jgr_target;

    INSERT scoot_spike.jgr_results (label, total_groups, pct, key_count, storage, method, match, tablock, keys_indexed,
        rows_before, rows_removed, rows_inserted, rows_after, remove_ms, insert_ms, commit_ms, total_ms,
        log_bytes_remove, log_bytes_insert, log_file_mb_before, log_file_mb_after,
        reserved_mb_before, reserved_mb_after, other_requests, verify_ok)
    VALUES (@label, @G, @pct, @key_count, @storage, @method, @match, @tablock, @keys_indexed,
        @rows_before, @removed, @inserted, @rows_after, @remove_ms, @insert_ms, @commit_ms, @total_ms,
        @log_remove, @log_insert, @logfile_before, @logfile_after, @res_before, @res_after, @others,
        CASE WHEN @rows_after = @rows_before AND @sum_after = @sum_before + @stage_rows THEN 1 ELSE 0 END);

    SELECT label, total_groups AS G, pct, key_count, storage, method, match, tablock AS tl, keys_indexed AS ki,
           rows_removed, rows_inserted, remove_ms, insert_ms, commit_ms, total_ms,
           log_bytes_remove / 1048576 AS log_rm_mb, log_bytes_insert / 1048576 AS log_ins_mb,
           reserved_mb_before AS res_b, reserved_mb_after AS res_a, other_requests AS busy, verify_ok
    FROM scoot_spike.jgr_results WHERE run_id = SCOPE_IDENTITY();
END;
GO
