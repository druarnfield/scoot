-- What scoot 0.3.0 left in a database: its state schema, its targets and the
-- sources it read. Made by the published scoot 0.3.0, by the scenario of
-- internal/testdb/records_save_test.go over the project beside this file.
-- Never edit it: SHA256SUMS holds its checksum.
--
-- $(database) stands for the database's name, and $(files) for the root of
-- the project's file source. The login and host in
-- _scoot.runs.invoked_by are made up.
--
-- SHA-256 of the scoot that ran: 35e0d9695940a82224e0222c56e2c542bb58db36088dc6fc02ee96069d6ecee9

CREATE SCHEMA [_scoot]
GO
CREATE TABLE [_scoot].[definition_history] (
	[project] nvarchar(128) NOT NULL,
	[target] nvarchar(400) NOT NULL,
	[entry] int NOT NULL,
	[format] int NOT NULL,
	[document] nvarchar(max) NOT NULL,
	[run_id] nchar(36) NOT NULL,
	[recorded_at] datetime2(3) NOT NULL,
	CONSTRAINT [pk_scoot_definition_history] PRIMARY KEY NONCLUSTERED ([project], [target], [entry])
)
GO
INSERT INTO [_scoot].[definition_history] ([project], [target], [entry], [format], [document], [run_id], [recorded_at]) VALUES
	(N'shop_dw', N'$(database).mart.customers', 1, 1, N'{"columns":[{"name":"customer_id","type":"int","nullable":true,"source_type":"int"},{"name":"name","type":"nvarchar(60)","nullable":true,"source_type":"nvarchar(60)"},{"name":"country","type":"char(2)","nullable":false,"collation":"SQL_Latin1_General_CP1_CI_AS","source_type":"nchar(2)"}],"clustered_index":["customer_id"]}', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:51.542'),
	(N'shop_dw', N'$(database).mart.customers', 2, 1, N'{"columns":[{"name":"customer_id","type":"int","nullable":true,"source_type":"int"},{"name":"name","type":"nvarchar(60)","nullable":true,"source_type":"nvarchar(60)"},{"name":"country","type":"char(2)","nullable":false,"collation":"SQL_Latin1_General_CP1_CI_AS","source_type":"nchar(2)"},{"name":"region","type":"varchar(20)","nullable":true,"collation":"Latin1_General_100_CI_AI","source_type":"varchar(20)"}],"clustered_index":["customer_id"]}', N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'2026-12-31T01:37:58.082'),
	(N'shop_dw', N'$(database).mart.deliveries', 1, 1, N'{"columns":[{"name":"delivery_no","type":"nvarchar(20)","nullable":true},{"name":"parcels","type":"int","nullable":true},{"name":"signed_by","type":"nvarchar(60)","nullable":true},{"name":"day","type":"date","nullable":true}]}', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:52.019'),
	(N'shop_dw', N'$(database).mart.orders', 1, 1, N'{"columns":[{"name":"order_id","type":"int","nullable":true,"source_type":"int"},{"name":"status","type":"nvarchar(20)","nullable":true,"source_type":"nvarchar(20)"},{"name":"changed_at","type":"datetime2(3)","nullable":true,"source_type":"datetime2(3)"}]}', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:52.632'),
	(N'shop_dw', N'$(database).mart.payments', 1, 1, N'{"columns":[{"name":"payment_id","type":"bigint","nullable":true,"source_type":"bigint"},{"name":"amount","type":"decimal(10,2)","nullable":true,"source_type":"decimal(10,2)"},{"name":"paid_at","type":"datetime2(0)","nullable":true,"source_type":"datetime2(0)"}]}', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:52.926'),
	(N'shop_dw', N'$(database).mart.refunds', 1, 1, N'{"columns":[{"name":"refund_id","type":"int","nullable":true,"source_type":"int"},{"name":"reason","type":"nvarchar(40)","nullable":true,"source_type":"nvarchar(40)"}]}', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:53.238'),
	(N'shop_dw', N'$(database).mart.shipments', 1, 1, N'{"columns":[{"name":"shipment_id","type":"int","nullable":true,"source_type":"int"},{"name":"carrier","type":"nvarchar(20)","nullable":true,"source_type":"nvarchar(20)"}],"clustered_index":["shipment_id"]}', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:53.747'),
	(N'shop_dw', N'$(database).mart.stock_levels', 1, 1, N'{"columns":[{"name":"stock_date","type":"date","nullable":true,"source_type":"date"},{"name":"item","type":"nvarchar(20)","nullable":true,"source_type":"nvarchar(20)"},{"name":"on_hand","type":"int","nullable":true,"source_type":"int"}]}', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:54.383')
GO
CREATE TABLE [_scoot].[load_state] (
	[project] nvarchar(128) NOT NULL,
	[target] nvarchar(400) NOT NULL,
	[kind] nvarchar(40) NOT NULL,
	[format] int NOT NULL,
	[document] nvarchar(max) NOT NULL,
	[pipeline] nvarchar(64) NOT NULL,
	[run_id] nchar(36) NULL,
	[written_at] datetime2(3) NOT NULL,
	CONSTRAINT [pk_scoot_load_state] PRIMARY KEY NONCLUSTERED ([project], [target], [kind])
)
GO
INSERT INTO [_scoot].[load_state] ([project], [target], [kind], [format], [document], [pipeline], [run_id], [written_at]) VALUES
	(N'shop_dw', N'$(database).mart.deliveries', N'loaded_files', 1, N'{"kind":"local","host":"","root":"$(files)","reading":"5814393636f9a14b612cc87f93cb55f7eae91884882a1d980eb8d54e3a2906da"}', N'deliveries', N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'2026-12-31T01:37:58.517'),
	(N'shop_dw', N'$(database).mart.orders', N'watermark', 1, N'{"column":"changed_at","family":"datetime","source_type":"datetime2(3)","value":"2026-12-02 11:15:00.500000","source":"shop","reads":"shop.orders"}', N'orders', N'01a2c9bf-4244-70e9-8ce4-b8c3a3554058', N'2026-12-31T01:38:06.204')
GO
CREATE TABLE [_scoot].[loaded_files] (
	[project] nvarchar(128) NOT NULL,
	[target] nvarchar(400) NOT NULL,
	[file_name] nvarchar(450) COLLATE Latin1_General_100_BIN2 NOT NULL,
	[size_bytes] bigint NOT NULL,
	[modified_at] datetime2(7) NOT NULL,
	[etag] nvarchar(400) NULL,
	[sha256] char(64) NOT NULL,
	[rows_loaded] bigint NOT NULL,
	[loaded_at] datetime2(3) NOT NULL,
	[run_id] nchar(36) NULL,
	[pipeline] nvarchar(64) NOT NULL,
	[accepted] bit NOT NULL CONSTRAINT [df_scoot_loaded_files_accepted] DEFAULT ((0)),
	[accepted_by] nvarchar(300) NULL,
	CONSTRAINT [pk_scoot_loaded_files] PRIMARY KEY NONCLUSTERED ([project], [target], [file_name])
)
GO
INSERT INTO [_scoot].[loaded_files] ([project], [target], [file_name], [size_bytes], [modified_at], [etag], [sha256], [rows_loaded], [loaded_at], [run_id], [pipeline], [accepted], [accepted_by]) VALUES
	(N'shop_dw', N'$(database).mart.deliveries', N'in/deliveries-2026-12-01.csv', 59, N'2026-12-01T05:12:40.1234567', NULL, N'292a3bcf7ee6f6bacf609785051b1fe5cd825ec069a32c50079c8adcd66389ee', 2, N'2026-12-31T01:37:52.002', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'deliveries', 0, NULL),
	(N'shop_dw', N'$(database).mart.deliveries', N'in/deliveries-2026-12-02.csv', 50, N'2026-12-01T05:12:40.1234567', NULL, N'1fe6c5f9b30c0489cba6daf6390c8c2e84386cdda2a82e3bc412d2179b8bb3b0', 1, N'2026-12-31T01:37:58.522', N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'deliveries', 0, NULL)
GO
CREATE TABLE [_scoot].[pipeline_runs] (
	[run_id] nchar(36) NOT NULL,
	[pipeline] nvarchar(64) NOT NULL,
	[target] nvarchar(400) NOT NULL,
	[strategy] nvarchar(20) NOT NULL,
	[group_by] nvarchar(max) NULL,
	[discarded] bit NULL,
	[started_at] datetime2(3) NOT NULL,
	[finished_at] datetime2(3) NULL,
	[outcome] nvarchar(20) NOT NULL,
	[skip_reason] nvarchar(max) NULL,
	[extract_ms] bigint NULL,
	[check_ms] bigint NULL,
	[load_ms] bigint NULL,
	[apply_ms] bigint NULL,
	[rows_extracted] bigint NULL,
	[rows_inserted] bigint NULL,
	[rows_deleted] bigint NULL,
	[groups_replaced] bigint NULL,
	[definition_change] nvarchar(max) NULL,
	[error_code] nvarchar(64) NULL,
	[error_number] int NULL,
	[error_message] nvarchar(max) NULL,
	[declaration_fingerprint] nchar(64) NULL,
	[source] nvarchar(128) NULL,
	[source_kind] nvarchar(20) NULL,
	[source_object] nvarchar(max) NULL,
	[total_rows] bigint NULL,
	[read_from] nvarchar(max) NULL,
	[read_to] nvarchar(max) NULL,
	[read_reason] nvarchar(40) NULL,
	[late_rows] bigint NULL,
	[furthest_late] float(53) NULL,
	[sweep_compared] bigint NULL,
	[sweep_missing] bigint NULL,
	[sweep_different] bigint NULL,
	[sweep_not_at_source] bigint NULL,
	[sweep_ranges] int NULL,
	[sweep_ms] bigint NULL,
	[file_pattern] nvarchar(max) NULL,
	[files_listed] bigint NULL,
	[files_matched] bigint NULL,
	[files_read] bigint NULL,
	[files_left_out] bigint NULL,
	[rows_dropped] bigint NULL,
	[files_changed] int NULL,
	[files_group_read_again] int NULL,
	[files_settling] int NULL,
	[files_reread] int NULL,
	CONSTRAINT [pk_scoot_pipeline_runs] PRIMARY KEY CLUSTERED ([run_id], [pipeline])
)
GO
CREATE NONCLUSTERED INDEX [ix_scoot_pipeline_runs_running] ON [_scoot].[pipeline_runs] ([run_id], [pipeline]) WHERE ([outcome]=N'running')
GO
CREATE NONCLUSTERED INDEX [ix_scoot_pipeline_runs_pipeline] ON [_scoot].[pipeline_runs] ([pipeline], [started_at]) INCLUDE ([outcome], [finished_at])
GO
INSERT INTO [_scoot].[pipeline_runs] ([run_id], [pipeline], [target], [strategy], [group_by], [discarded], [started_at], [finished_at], [outcome], [skip_reason], [extract_ms], [check_ms], [load_ms], [apply_ms], [rows_extracted], [rows_inserted], [rows_deleted], [groups_replaced], [definition_change], [error_code], [error_number], [error_message], [declaration_fingerprint], [source], [source_kind], [source_object], [total_rows], [read_from], [read_to], [read_reason], [late_rows], [furthest_late], [sweep_compared], [sweep_missing], [sweep_different], [sweep_not_at_source], [sweep_ranges], [sweep_ms], [file_pattern], [files_listed], [files_matched], [files_read], [files_left_out], [rows_dropped], [files_changed], [files_group_read_again], [files_settling], [files_reread]) VALUES
	(N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'customers', N'$(database).mart.customers', N'full', NULL, 0, N'2026-12-31T01:37:49.906', N'2026-12-31T01:37:51.521', N'succeeded', NULL, 20, 131, 126, 814, 2, 2, 0, NULL, NULL, NULL, NULL, NULL, N'331ed9471be8c44e82568870273344f0905b7a7bc445abe04f354ea6be1b6baa', N'shop', N'sqlserver', N'shop.customers', 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'deliveries', N'$(database).mart.deliveries', N'append', NULL, 0, N'2026-12-31T01:37:51.560', N'2026-12-31T01:37:51.969', N'succeeded', NULL, 37, 21, 141, 16, 2, 2, 0, NULL, NULL, NULL, NULL, NULL, N'6bff4701c64affc2b7d6b624fbca49f098c19642105e354a8234d90d65211be9', N'drop', N'local', N'', 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'in/deliveries-{day}.csv', 1, 1, 1, 0, 0, 0, 0, 0, 0),
	(N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'orders', N'$(database).mart.orders', N'merge', NULL, 0, N'2026-12-31T01:37:52.089', N'2026-12-31T01:37:52.594', N'succeeded', NULL, 6, 6, 133, 6, 2, 2, 0, NULL, NULL, NULL, NULL, NULL, N'32e6cdd89ecf4ab6b896b3834bb964a91e5490924a2396deb8a4e6350752aa5b', N'shop', N'sqlserver', N'shop.orders', 2, NULL, N'2026-12-01 09:30:00.250000', N'first_run', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'payments', N'$(database).mart.payments', N'append', NULL, 0, N'2026-12-31T01:37:52.669', N'2026-12-31T01:37:52.912', N'succeeded', NULL, 16, 3, 93, 22, 2, 2, 0, NULL, NULL, NULL, NULL, NULL, N'495e6166356b9fa05e59ec3b79cf0460b584105743658d28f7c349e9b4f618f1', N'shop', N'sqlserver', N'shop.payments', 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'refunds', N'$(database).mart.refunds', N'append', NULL, 0, N'2026-12-31T01:37:52.947', N'2026-12-31T01:37:53.212', N'succeeded', NULL, 46, 4, 91, 12, 1, 1, 0, NULL, NULL, NULL, NULL, NULL, N'ec9f66e814ebd417544e283c737fc53f2bf5c17dc3cf9185ad1de245a410673d', N'shop', N'sqlserver', N'shop.refunds', 1, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'shipments', N'$(database).mart.shipments', N'append', NULL, 0, N'2026-12-31T01:37:53.264', N'2026-12-31T01:37:53.734', N'succeeded', NULL, 33, 11, 266, 7, 2, 2, 0, NULL, NULL, NULL, NULL, NULL, N'4e4970b9367d15d94db8e9f0ca43b32d5b8432a6cc731a0f4bee8047fecb28db', N'shop', N'sqlserver', N'shop.shipments', 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'stock_levels', N'$(database).mart.stock_levels', N'group_replace', N'["stock_date"]', 0, N'2026-12-31T01:37:53.777', N'2026-12-31T01:37:54.264', N'succeeded', NULL, 79, 26, 112, 99, 2, 2, 0, 2, NULL, NULL, NULL, NULL, N'144672322a9cee86c1f87ffbbaf58d4ab4146473207fb20f429e3881580fa11f', N'shop', N'sqlserver', N'a query', 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'customers', N'$(database).mart.customers', N'full', NULL, 1, N'2026-12-31T01:37:57.547', N'2026-12-31T01:37:58.060', N'succeeded', NULL, 12, 70, 62, 13, 3, 3, 2, NULL, N'added column region varchar(20) COLLATE Latin1_General_100_CI_AI', NULL, NULL, NULL, N'331ed9471be8c44e82568870273344f0905b7a7bc445abe04f354ea6be1b6baa', N'shop', N'sqlserver', N'shop.customers', 3, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'deliveries', N'$(database).mart.deliveries', N'append', NULL, 0, N'2026-12-31T01:37:58.098', N'2026-12-31T01:37:58.496', N'succeeded', NULL, 29, 30, 116, 21, 1, 1, 0, NULL, NULL, NULL, NULL, NULL, N'6bff4701c64affc2b7d6b624fbca49f098c19642105e354a8234d90d65211be9', N'drop', N'local', N'', 3, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'in/deliveries-{day}.csv', 2, 2, 1, 1, 0, 0, 0, 0, 0),
	(N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'orders', N'$(database).mart.orders', N'merge', NULL, 0, N'2026-12-31T01:37:58.562', N'2026-12-31T01:37:59.062', N'succeeded', NULL, 45, 6, 61, 23, 2, 2, 1, NULL, NULL, NULL, NULL, NULL, N'32e6cdd89ecf4ab6b896b3834bb964a91e5490924a2396deb8a4e6350752aa5b', N'shop', N'sqlserver', N'shop.orders', 3, N'2026-12-01 09:30:00.250000', N'2026-12-02 11:15:00.500000', N'record', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'payments', N'$(database).mart.payments', N'append', NULL, 0, N'2026-12-31T01:37:59.087', N'2026-12-31T01:37:59.353', N'succeeded', NULL, 16, 6, 31, 13, 2, 2, 0, NULL, NULL, NULL, NULL, NULL, N'495e6166356b9fa05e59ec3b79cf0460b584105743658d28f7c349e9b4f618f1', N'shop', N'sqlserver', N'shop.payments', 4, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'refunds', N'$(database).mart.refunds', N'append', NULL, NULL, N'2026-12-31T01:37:59.374', N'2026-12-31T01:37:59.583', N'failed', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'source_metadata_failed', NULL, N'the columns of shop.refunds could not be read from the source shop: [shop].[refunds] does not exist on the source, or the login cannot see it', N'ec9f66e814ebd417544e283c737fc53f2bf5c17dc3cf9185ad1de245a410673d', N'shop', N'sqlserver', N'shop.refunds', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'stock_levels', N'$(database).mart.stock_levels', N'group_replace', N'["stock_date"]', 0, N'2026-12-31T01:37:59.617', N'2026-12-31T01:37:59.970', N'succeeded', NULL, 20, 20, 71, 33, 3, 3, 1, 2, NULL, NULL, NULL, NULL, N'144672322a9cee86c1f87ffbbaf58d4ab4146473207fb20f429e3881580fa11f', N'shop', N'sqlserver', N'a query', 4, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-378a-762a-a58a-c8ae72976472', N'payments', N'$(database).mart.payments', N'append', NULL, NULL, N'2026-12-31T01:38:02.968', N'2026-12-31T01:38:02.968', N'skipped', N'already succeeded in run 01a2c9bf-2514-77dc-97ee-adf508afcb6a at 2026-12-31T01:37:59Z under the run key "nightly-2026-12-02"', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'495e6166356b9fa05e59ec3b79cf0460b584105743658d28f7c349e9b4f618f1', N'shop', N'sqlserver', N'shop.payments', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-378a-762a-a58a-c8ae72976472', N'refunds', N'$(database).mart.refunds', N'append', NULL, NULL, N'2026-12-31T01:38:03.037', N'2026-12-31T01:38:03.358', N'failed', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'source_metadata_failed', NULL, N'the columns of shop.refunds could not be read from the source shop: [shop].[refunds] does not exist on the source, or the login cannot see it', N'ec9f66e814ebd417544e283c737fc53f2bf5c17dc3cf9185ad1de245a410673d', N'shop', N'sqlserver', N'shop.refunds', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-4244-70e9-8ce4-b8c3a3554058', N'orders', N'$(database).mart.orders', N'merge', NULL, 0, N'2026-12-31T01:38:05.060', N'2026-12-31T01:38:06.195', N'succeeded', NULL, 622, 6, 96, 39, 3, 3, 2, NULL, NULL, NULL, NULL, NULL, N'32e6cdd89ecf4ab6b896b3834bb964a91e5490924a2396deb8a4e6350752aa5b', N'shop', N'sqlserver', N'shop.orders', 4, N'2026-12-02 11:15:00.500000', N'2026-12-02 11:15:00.500000', N'record', 2, 8.3700500000000000e+004, 3, 1, 1, 1, 1, 590, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-49ea-71d6-9c53-0e326c50fde8', N'shipments', N'$(database).mart.shipments', N'append', NULL, NULL, N'2026-12-31T01:38:07.194', N'2026-12-31T01:38:07.803', N'interrupted', NULL, 34, 17, 73, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'4e4970b9367d15d94db8e9f0ca43b32d5b8432a6cc731a0f4bee8047fecb28db', N'shop', N'sqlserver', N'shop.shipments', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2c9bf-5013-7a85-84a3-6bdecee7c734', N'shipments', N'$(database).mart.shipments', N'append', NULL, NULL, N'2026-12-31T01:38:08.424', NULL, N'running', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'4e4970b9367d15d94db8e9f0ca43b32d5b8432a6cc731a0f4bee8047fecb28db', N'shop', N'sqlserver', N'shop.shipments', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL)
GO
CREATE TABLE [_scoot].[runs] (
	[run_id] nchar(36) NOT NULL,
	[project] nvarchar(128) NOT NULL,
	[environment] nvarchar(128) NOT NULL,
	[engine_version] nvarchar(64) NOT NULL,
	[selectors] nvarchar(max) NOT NULL,
	[excludes] nvarchar(max) NOT NULL,
	[full_refresh] bit NOT NULL,
	[run_key] nvarchar(200) NULL,
	[invoked_by] nvarchar(300) NOT NULL,
	[started_at] datetime2(3) NOT NULL,
	[finished_at] datetime2(3) NULL,
	[outcome] nvarchar(20) NOT NULL,
	[reread] bit NOT NULL CONSTRAINT [df_scoot_runs_reread] DEFAULT ((0)),
	[sweep] bit NOT NULL CONSTRAINT [df_scoot_runs_sweep] DEFAULT ((0)),
	CONSTRAINT [pk_scoot_runs] PRIMARY KEY CLUSTERED ([run_id])
)
GO
CREATE NONCLUSTERED INDEX [ix_scoot_runs_run_key] ON [_scoot].[runs] ([project], [environment], [run_key])
GO
CREATE NONCLUSTERED INDEX [ix_scoot_runs_started_at] ON [_scoot].[runs] ([project], [environment], [started_at])
GO
CREATE NONCLUSTERED INDEX [ix_scoot_runs_running] ON [_scoot].[runs] ([project], [environment]) WHERE ([outcome]=N'running')
GO
INSERT INTO [_scoot].[runs] ([run_id], [project], [environment], [engine_version], [selectors], [excludes], [full_refresh], [run_key], [invoked_by], [started_at], [finished_at], [outcome], [reread], [sweep]) VALUES
	(N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'shop_dw', N'nightly', N'0.3.0', N'[]', N'[]', 0, NULL, N'loader@batch01', N'2026-12-31T01:37:49.877', N'2026-12-31T01:37:54.503', N'succeeded', 0, 0),
	(N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'shop_dw', N'nightly', N'0.3.0', N'[]', N'["shipments"]', 0, N'nightly-2026-12-02', N'loader@batch01', N'2026-12-31T01:37:57.483', N'2026-12-31T01:37:59.986', N'failed', 0, 0),
	(N'01a2c9bf-378a-762a-a58a-c8ae72976472', N'shop_dw', N'nightly', N'0.3.0', N'["payments","refunds"]', N'[]', 0, N'nightly-2026-12-02', N'loader@batch01', N'2026-12-31T01:38:02.890', N'2026-12-31T01:38:03.371', N'failed', 0, 0),
	(N'01a2c9bf-4244-70e9-8ce4-b8c3a3554058', N'shop_dw', N'nightly', N'0.3.0', N'["orders"]', N'[]', 0, N'sweep-2026-12-02', N'loader@batch01', N'2026-12-31T01:38:04.985', N'2026-12-31T01:38:06.244', N'succeeded', 0, 1),
	(N'01a2c9bf-49ea-71d6-9c53-0e326c50fde8', N'shop_dw', N'nightly', N'0.3.0', N'["shipments"]', N'[]', 0, NULL, N'loader@batch01', N'2026-12-31T01:38:06.874', N'2026-12-31T01:38:07.816', N'interrupted', 0, 0),
	(N'01a2c9bf-5013-7a85-84a3-6bdecee7c734', N'shop_dw', N'nightly', N'0.3.0', N'["shipments"]', N'[]', 0, N'nightly-2026-12-02', N'loader@batch01', N'2026-12-31T01:38:08.384', NULL, N'running', 0, 0)
GO
CREATE TABLE [_scoot].[schema_version] (
	[version] int NOT NULL
)
GO
INSERT INTO [_scoot].[schema_version] ([version]) VALUES
	(5)
GO
CREATE TABLE [_scoot].[targets] (
	[project] nvarchar(128) NOT NULL,
	[target] nvarchar(400) NOT NULL,
	[pipeline] nvarchar(64) NOT NULL,
	[strategy] nvarchar(20) NOT NULL,
	[group_by] nvarchar(max) NULL,
	[created_run_id] nchar(36) NOT NULL,
	[last_success_run_id] nchar(36) NOT NULL,
	[created_at] datetime2(3) NOT NULL,
	[last_success_at] datetime2(3) NOT NULL,
	[merge_key] nvarchar(max) NULL,
	CONSTRAINT [pk_scoot_targets] PRIMARY KEY NONCLUSTERED ([project], [target])
)
GO
INSERT INTO [_scoot].[targets] ([project], [target], [pipeline], [strategy], [group_by], [created_run_id], [last_success_run_id], [created_at], [last_success_at], [merge_key]) VALUES
	(N'shop_dw', N'$(database).mart.customers', N'customers', N'full', NULL, N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'2026-12-31T01:37:51.529', N'2026-12-31T01:37:58.064', NULL),
	(N'shop_dw', N'$(database).mart.deliveries', N'deliveries', N'append', NULL, N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'2026-12-31T01:37:51.974', N'2026-12-31T01:37:58.501', NULL),
	(N'shop_dw', N'$(database).mart.orders', N'orders', N'merge', NULL, N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'01a2c9bf-4244-70e9-8ce4-b8c3a3554058', N'2026-12-31T01:37:52.598', N'2026-12-31T01:38:06.200', N'["order_id"]'),
	(N'shop_dw', N'$(database).mart.payments', N'payments', N'append', NULL, N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'2026-12-31T01:37:52.916', N'2026-12-31T01:37:59.357', NULL),
	(N'shop_dw', N'$(database).mart.refunds', N'refunds', N'append', NULL, N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:53.216', N'2026-12-31T01:37:53.216', NULL),
	(N'shop_dw', N'$(database).mart.shipments', N'shipments', N'append', NULL, N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'2026-12-31T01:37:53.738', N'2026-12-31T01:37:53.738', NULL),
	(N'shop_dw', N'$(database).mart.stock_levels', N'stock_levels', N'group_replace', N'["stock_date"]', N'01a2c9bf-0599-739f-9e04-ab2c8aa5efcc', N'01a2c9bf-2514-77dc-97ee-adf508afcb6a', N'2026-12-31T01:37:54.278', N'2026-12-31T01:37:59.974', NULL)
GO
CREATE SCHEMA [mart]
GO
CREATE TABLE [mart].[customers] (
	[customer_id] int NULL,
	[name] nvarchar(60) NULL,
	[country] char(2) NOT NULL,
	[region] varchar(20) COLLATE Latin1_General_100_CI_AI NULL
)
GO
CREATE CLUSTERED INDEX [scoot_clustered] ON [mart].[customers] ([customer_id])
GO
INSERT INTO [mart].[customers] ([customer_id], [name], [country], [region]) VALUES
	(1, N'Zoë Marsh', N'NZ', N'Waikato'),
	(2, N'Ben O''Hara', N'NZ', NULL),
	(3, N'Ana Silva', N'AU', N'Tasmania')
GO
CREATE TABLE [mart].[deliveries] (
	[delivery_no] nvarchar(20) NULL,
	[parcels] int NULL,
	[signed_by] nvarchar(60) NULL,
	[day] date NULL
)
GO
INSERT INTO [mart].[deliveries] ([delivery_no], [parcels], [signed_by], [day]) VALUES
	(N'D-1001', 3, N'Ana Silva', N'2026-12-01'),
	(N'D-1002', 1, NULL, N'2026-12-01'),
	(N'D-1003', 2, N'Zoë Marsh', N'2026-12-02')
GO
CREATE TABLE [mart].[orders] (
	[order_id] int NULL,
	[status] nvarchar(20) NULL,
	[changed_at] datetime2(3) NULL
)
GO
INSERT INTO [mart].[orders] ([order_id], [status], [changed_at]) VALUES
	(1, N'cancelled', N'2026-12-01T20:00:00'),
	(2, N'paid', N'2026-12-02T10:00:00'),
	(3, N'new', N'2026-12-02T11:15:00.500'),
	(4, N'new', N'2026-12-01T12:00:00')
GO
CREATE TABLE [mart].[payments] (
	[payment_id] bigint NULL,
	[amount] decimal(10,2) NULL,
	[paid_at] datetime2(0) NULL
)
GO
INSERT INTO [mart].[payments] ([payment_id], [amount], [paid_at]) VALUES
	(1, 10.50, N'2026-12-01T09:00:00'),
	(2, 20.00, NULL),
	(3, 30.25, N'2026-12-02T10:30:00'),
	(4, 40.00, N'2026-12-02T11:45:00')
GO
CREATE TABLE [mart].[refunds] (
	[refund_id] int NULL,
	[reason] nvarchar(40) NULL
)
GO
INSERT INTO [mart].[refunds] ([refund_id], [reason]) VALUES
	(1, N'damaged')
GO
CREATE TABLE [mart].[scoot_load_shipments] (
	[shipment_id] int NULL,
	[carrier] nvarchar(20) NULL
)
GO
INSERT INTO [mart].[scoot_load_shipments] ([shipment_id], [carrier]) VALUES
	(3, N'north'),
	(4, N'east')
GO
CREATE TABLE [mart].[shipments] (
	[shipment_id] int NULL,
	[carrier] nvarchar(20) NULL
)
GO
CREATE CLUSTERED INDEX [scoot_clustered] ON [mart].[shipments] ([shipment_id])
GO
INSERT INTO [mart].[shipments] ([shipment_id], [carrier]) VALUES
	(1, N'north'),
	(2, N'south')
GO
CREATE TABLE [mart].[stock_levels] (
	[stock_date] date NULL,
	[item] nvarchar(20) NULL,
	[on_hand] int NULL
)
GO
INSERT INTO [mart].[stock_levels] ([stock_date], [item], [on_hand]) VALUES
	(N'2026-11-30', N'lamp', 9),
	(N'2026-12-01', N'desk', 4),
	(N'2026-12-01', N'lamp', 7),
	(N'2026-12-02', N'lamp', 5)
GO
CREATE SCHEMA [shop]
GO
CREATE TABLE [shop].[customers] (
	[customer_id] int NOT NULL,
	[name] nvarchar(60) NOT NULL,
	[country] nchar(2) NOT NULL,
	[region] varchar(20) COLLATE Latin1_General_100_CI_AI NULL
)
GO
INSERT INTO [shop].[customers] ([customer_id], [name], [country], [region]) VALUES
	(1, N'Zoë Marsh', N'NZ', N'Waikato'),
	(2, N'Ben O''Hara', N'NZ', NULL),
	(3, N'Ana Silva', N'AU', N'Tasmania')
GO
CREATE TABLE [shop].[orders] (
	[order_id] int NOT NULL,
	[status] nvarchar(20) NOT NULL,
	[changed_at] datetime2(3) NOT NULL
)
GO
INSERT INTO [shop].[orders] ([order_id], [status], [changed_at]) VALUES
	(1, N'cancelled', N'2026-12-01T20:00:00'),
	(3, N'new', N'2026-12-02T11:15:00.500'),
	(4, N'new', N'2026-12-01T12:00:00')
GO
CREATE TABLE [shop].[payments] (
	[payment_id] bigint NOT NULL,
	[amount] decimal(10,2) NOT NULL,
	[paid_at] datetime2(0) NULL
)
GO
INSERT INTO [shop].[payments] ([payment_id], [amount], [paid_at]) VALUES
	(3, 30.25, N'2026-12-02T10:30:00'),
	(4, 40.00, N'2026-12-02T11:45:00')
GO
CREATE TABLE [shop].[refunds] (
	[refund_id] int NOT NULL,
	[reason] nvarchar(40) NULL
)
GO
INSERT INTO [shop].[refunds] ([refund_id], [reason]) VALUES
	(2, N'late'),
	(3, N'wrong item')
GO
CREATE TABLE [shop].[shipments] (
	[shipment_id] int NOT NULL,
	[carrier] nvarchar(20) NOT NULL
)
GO
INSERT INTO [shop].[shipments] ([shipment_id], [carrier]) VALUES
	(3, N'north'),
	(4, N'east')
GO
CREATE TABLE [shop].[stock_levels] (
	[stock_date] date NOT NULL,
	[item] nvarchar(20) NOT NULL,
	[on_hand] int NOT NULL
)
GO
INSERT INTO [shop].[stock_levels] ([stock_date], [item], [on_hand]) VALUES
	(N'2026-12-01', N'desk', 4),
	(N'2026-12-01', N'lamp', 7),
	(N'2026-12-02', N'lamp', 5)
GO
