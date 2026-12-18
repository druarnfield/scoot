EXEC [dw].sys.sp_executesql N'CREATE SCHEMA [fact]';
DROP TABLE IF EXISTS [dw].[fact].[scoot_load_activity];
CREATE TABLE [dw].[fact].[scoot_load_activity] ([Year] smallint NULL, [Account Id] int NULL, [tiny] tinyint NULL, [big] bigint NULL, [amount] decimal(18,4) NULL, [rate] numeric(9,0) NULL, [name] nvarchar(80) NULL, [note] nvarchar(max) NULL, [booked_at] datetime2(0) NULL, [exact_at] datetime2(6) NULL, [closed] bit NULL, [odd]]name] int NULL);
EXEC [dw].sys.sp_rename N'[fact].[scoot_load_activity]', N'activity';
