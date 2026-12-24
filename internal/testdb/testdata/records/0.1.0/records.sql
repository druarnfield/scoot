-- What scoot 0.1.0 left in a database: its state schema, its targets and the
-- sources it read. Made by the published scoot 0.1.0, by the scenario of
-- internal/testdb/records_save_test.go over the project beside this file.
-- Never edit it: SHA256SUMS holds its checksum.
--
-- $(database) stands for the database's name. The login and host in
-- _scoot.runs.invoked_by are made up.
--
-- SHA-256 of the scoot that ran: 21d57718088ad9ec39e3982f33f583a8bf1843eff628fd5c84cd56c024d06281

CREATE SCHEMA [_scoot]
GO
CREATE TABLE [_scoot].[pipeline_runs] (
	[run_id] nchar(36) NOT NULL,
	[pipeline] nvarchar(64) NOT NULL,
	[project] nvarchar(128) NOT NULL,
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
	CONSTRAINT [pk_scoot_pipeline_runs] PRIMARY KEY CLUSTERED ([run_id], [pipeline])
)
GO
INSERT INTO [_scoot].[pipeline_runs] ([run_id], [pipeline], [project], [target], [strategy], [group_by], [discarded], [started_at], [finished_at], [outcome], [skip_reason], [extract_ms], [check_ms], [load_ms], [apply_ms], [rows_extracted], [rows_inserted], [rows_deleted], [groups_replaced], [definition_change], [error_code], [error_number], [error_message]) VALUES
	(N'01a2a6e3-455c-708d-be46-5e2615bae444', N'customers', N'shop_dw', N'$(database).mart.customers', N'full', NULL, 0, N'2026-12-24T07:10:42.315', N'2026-12-24T07:10:43.384', N'succeeded', NULL, 6, 126, 99, 629, 2, 2, 0, NULL, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-455c-708d-be46-5e2615bae444', N'payments', N'shop_dw', N'$(database).mart.payments', N'append', NULL, 0, N'2026-12-24T07:10:43.415', N'2026-12-24T07:10:43.549', N'succeeded', NULL, 6, 4, 47, 4, 2, 2, 0, NULL, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-455c-708d-be46-5e2615bae444', N'refunds', N'shop_dw', N'$(database).mart.refunds', N'append', NULL, 0, N'2026-12-24T07:10:43.575', N'2026-12-24T07:10:43.711', N'succeeded', NULL, 6, 4, 44, 6, 1, 1, 0, NULL, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-455c-708d-be46-5e2615bae444', N'shipments', N'shop_dw', N'$(database).mart.shipments', N'append', NULL, 0, N'2026-12-24T07:10:43.737', N'2026-12-24T07:10:43.881', N'succeeded', NULL, 10, 5, 47, 6, 2, 2, 0, NULL, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-455c-708d-be46-5e2615bae444', N'stock_levels', N'shop_dw', N'$(database).mart.stock_levels', N'group_replace', N'["stock_date"]', 0, N'2026-12-24T07:10:43.907', N'2026-12-24T07:10:44.035', N'succeeded', NULL, 10, 9, 45, 14, 2, 2, 0, 2, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-4e2d-7796-97e2-d91069176701', N'customers', N'shop_dw', N'$(database).mart.customers', N'full', NULL, 1, N'2026-12-24T07:10:44.548', N'2026-12-24T07:10:44.911', N'succeeded', NULL, 8, 61, 57, 14, 3, 3, 2, NULL, N'added column region varchar(20) COLLATE Latin1_General_100_CI_AI', NULL, NULL, NULL),
	(N'01a2a6e3-4e2d-7796-97e2-d91069176701', N'payments', N'shop_dw', N'$(database).mart.payments', N'append', NULL, 0, N'2026-12-24T07:10:44.932', N'2026-12-24T07:10:45.148', N'succeeded', NULL, 14, 6, 52, 11, 2, 2, 0, NULL, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-4e2d-7796-97e2-d91069176701', N'refunds', N'shop_dw', N'$(database).mart.refunds', N'append', NULL, NULL, N'2026-12-24T07:10:45.196', N'2026-12-24T07:10:45.424', N'failed', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'source_metadata_failed', NULL, N'the columns of shop.refunds could not be read from the source shop: [shop].[refunds] does not exist on the source, or the login cannot see it'),
	(N'01a2a6e3-4e2d-7796-97e2-d91069176701', N'stock_levels', N'shop_dw', N'$(database).mart.stock_levels', N'group_replace', N'["stock_date"]', 0, N'2026-12-24T07:10:45.519', N'2026-12-24T07:10:46.074', N'succeeded', NULL, 11, 8, 169, 73, 3, 3, 1, 2, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-56fd-7db6-9eb4-bf41a9657a75', N'payments', N'shop_dw', N'$(database).mart.payments', N'append', NULL, NULL, N'2026-12-24T07:10:46.868', N'2026-12-24T07:10:46.868', N'skipped', N'already succeeded in run 01a2a6e3-4e2d-7796-97e2-d91069176701 at 2026-12-24T07:10:45Z under the run key "nightly-2026-12-02"', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-56fd-7db6-9eb4-bf41a9657a75', N'refunds', N'shop_dw', N'$(database).mart.refunds', N'append', NULL, NULL, N'2026-12-24T07:10:46.916', N'2026-12-24T07:10:47.043', N'failed', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, N'source_metadata_failed', NULL, N'the columns of shop.refunds could not be read from the source shop: [shop].[refunds] does not exist on the source, or the login cannot see it'),
	(N'01a2a6e3-59e3-7425-8d77-2f9ff55a4b7b', N'shipments', N'shop_dw', N'$(database).mart.shipments', N'append', NULL, NULL, N'2026-12-24T07:10:47.564', N'2026-12-24T07:10:47.883', N'interrupted', NULL, 21, 18, 56, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL),
	(N'01a2a6e3-5d15-7777-91e9-2fc776bd0611', N'shipments', N'shop_dw', N'$(database).mart.shipments', N'append', NULL, NULL, N'2026-12-24T07:10:48.318', NULL, N'running', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL)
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
	CONSTRAINT [pk_scoot_runs] PRIMARY KEY CLUSTERED ([run_id])
)
GO
INSERT INTO [_scoot].[runs] ([run_id], [project], [environment], [engine_version], [selectors], [excludes], [full_refresh], [run_key], [invoked_by], [started_at], [finished_at], [outcome]) VALUES
	(N'01a2a6e3-455c-708d-be46-5e2615bae444', N'shop_dw', N'nightly', N'0.1.0', N'[]', N'[]', 0, NULL, N'loader@batch01', N'2026-12-24T07:10:42.298', N'2026-12-24T07:10:44.056', N'succeeded'),
	(N'01a2a6e3-4e2d-7796-97e2-d91069176701', N'shop_dw', N'nightly', N'0.1.0', N'[]', N'["shipments"]', 0, N'nightly-2026-12-02', N'loader@batch01', N'2026-12-24T07:10:44.526', N'2026-12-24T07:10:46.114', N'failed'),
	(N'01a2a6e3-56fd-7db6-9eb4-bf41a9657a75', N'shop_dw', N'nightly', N'0.1.0', N'["payments","refunds"]', N'[]', 0, N'nightly-2026-12-02', N'loader@batch01', N'2026-12-24T07:10:46.826', N'2026-12-24T07:10:47.051', N'failed'),
	(N'01a2a6e3-59e3-7425-8d77-2f9ff55a4b7b', N'shop_dw', N'nightly', N'0.1.0', N'["shipments"]', N'[]', 0, NULL, N'loader@batch01', N'2026-12-24T07:10:47.546', N'2026-12-24T07:10:47.897', N'interrupted'),
	(N'01a2a6e3-5d15-7777-91e9-2fc776bd0611', N'shop_dw', N'nightly', N'0.1.0', N'["shipments"]', N'[]', 0, N'nightly-2026-12-02', N'loader@batch01', N'2026-12-24T07:10:48.291', NULL, N'running')
GO
CREATE TABLE [_scoot].[schema_version] (
	[version] int NOT NULL
)
GO
INSERT INTO [_scoot].[schema_version] ([version]) VALUES
	(1)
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
	CONSTRAINT [pk_scoot_targets] PRIMARY KEY NONCLUSTERED ([project], [target])
)
GO
INSERT INTO [_scoot].[targets] ([project], [target], [pipeline], [strategy], [group_by], [created_run_id], [last_success_run_id], [created_at], [last_success_at]) VALUES
	(N'shop_dw', N'$(database).mart.customers', N'customers', N'full', NULL, N'01a2a6e3-455c-708d-be46-5e2615bae444', N'01a2a6e3-4e2d-7796-97e2-d91069176701', N'2026-12-24T07:10:43.392', N'2026-12-24T07:10:44.915'),
	(N'shop_dw', N'$(database).mart.payments', N'payments', N'append', NULL, N'01a2a6e3-455c-708d-be46-5e2615bae444', N'01a2a6e3-4e2d-7796-97e2-d91069176701', N'2026-12-24T07:10:43.549', N'2026-12-24T07:10:45.153'),
	(N'shop_dw', N'$(database).mart.refunds', N'refunds', N'append', NULL, N'01a2a6e3-455c-708d-be46-5e2615bae444', N'01a2a6e3-455c-708d-be46-5e2615bae444', N'2026-12-24T07:10:43.711', N'2026-12-24T07:10:43.711'),
	(N'shop_dw', N'$(database).mart.shipments', N'shipments', N'append', NULL, N'01a2a6e3-455c-708d-be46-5e2615bae444', N'01a2a6e3-455c-708d-be46-5e2615bae444', N'2026-12-24T07:10:43.885', N'2026-12-24T07:10:43.885'),
	(N'shop_dw', N'$(database).mart.stock_levels', N'stock_levels', N'group_replace', N'["stock_date"]', N'01a2a6e3-455c-708d-be46-5e2615bae444', N'01a2a6e3-4e2d-7796-97e2-d91069176701', N'2026-12-24T07:10:44.039', N'2026-12-24T07:10:46.074')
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
