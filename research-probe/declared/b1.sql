-- the session's time zone, and the calendar
SELECT current_setting('TimeZone') AS zone, current_setting('Calendar') AS calendar, now()::VARCHAR AS now_text

-- write every type with DuckDB
COPY (SELECT * FROM (SELECT true AS bool, (-8)::TINYINT AS int8, (-16)::SMALLINT AS int16, (-32)::INTEGER AS int32, (-64)::BIGINT AS int64, 255::UTINYINT AS uint8, 65535::USMALLINT AS uint16, 4294967295::UINTEGER AS uint32, 18446744073709551615::UBIGINT AS uint64, 170141183460469231731687303715884105727::HUGEINT AS int128, 1.5::FLOAT AS "float", 1.5::DOUBLE AS "double", 123.4::DECIMAL(4,1) AS dec_4_1, 12345.6789::DECIMAL(9,4) AS dec_9_4, 12345678901234.5678::DECIMAL(18,4) AS dec_18_4, 1234567890123456789012345678.0123456789::DECIMAL(38,10) AS dec_38_10, DATE '2026-07-01' AS "date", TIME '12:34:56.789012' AS "time", TIMETZ '12:34:56+02' AS timetz, TIMESTAMP_S '2026-07-01 12:00:00' AS ts_s, TIMESTAMP_MS '2026-07-01 12:00:00' AS ts_ms, TIMESTAMP '2026-07-01 12:00:00' AS ts_us, TIMESTAMP_NS '2026-07-01 12:00:00.123456789' AS ts_ns, TIMESTAMPTZ '2026-07-01 12:00:00+00' AS tstz, INTERVAL '1 month 2 days 1 second' AS "interval", 'text' AS string, 'a'::ENUM('a','b') AS "enum", '\x00\x01\xFF'::BLOB AS "blob", '00000000-0000-4000-8000-000000000001'::UUID AS uuid, '{"a":1}'::JSON AS json, [1,2]::INTEGER[] AS list, [1,2]::INTEGER[2] AS arr, {'x':1,'y':'a'} AS struct, MAP {'k':1} AS map, '101'::BIT AS bit)) TO 'duck_types.parquet'

-- DuckDB's file: the types a read gives
SELECT column_name, column_type, "null" FROM (DESCRIBE SELECT * FROM read_parquet('duck_types.parquet'))

-- DuckDB's file: the footer
SELECT name, type, type_length, repetition_type, num_children, converted_type, scale, precision, logical_type, duckdb_type FROM parquet_schema('duck_types.parquet')

-- Arrow's file: the types a read gives
SELECT column_name, column_type, "null" FROM (DESCRIBE SELECT * FROM read_parquet('arrow_types.parquet'))

-- Arrow's file: the footer
SELECT name, type, type_length, repetition_type, num_children, converted_type, scale, precision, logical_type, duckdb_type FROM parquet_schema('arrow_types.parquet')

-- the columns of parquet_schema
SELECT column_name, column_type FROM (DESCRIBE SELECT * FROM parquet_schema('arrow_types.parquet'))

-- Arrow's values, one line a column, as text
UNPIVOT (SELECT COLUMNS(*)::VARCHAR FROM read_parquet('arrow_types.parquet') WHERE required_id = 1) ON COLUMNS(*) INTO NAME col VALUE val

-- bytes as text
SELECT column_name, column_type FROM (DESCRIBE SELECT bytes_unmarked, fixed_unmarked FROM read_parquet('arrow_types.parquet', binary_as_string=true))

-- timestamps in another session zone
SET TimeZone = 'Pacific/Auckland'; SELECT ts_us::VARCHAR AS ts_us, ts_us_utc::VARCHAR AS ts_us_utc, ts_us_utc::TIMESTAMP AS as_plain, epoch_us(ts_us_utc) AS epoch, ts_us_utc::DATE AS as_date, ts_int96::VARCHAR AS ts_int96, time_us_utc::VARCHAR AS time_us_utc, ts_us_utc AT TIME ZONE 'UTC' AS at_utc FROM read_parquet('arrow_types.parquet') WHERE required_id = 1

-- the same as UTC
SET TimeZone = 'UTC'; SELECT ts_us::VARCHAR AS ts_us, ts_us_utc::VARCHAR AS ts_us_utc, ts_us_utc::TIMESTAMP AS as_plain, epoch_us(ts_us_utc) AS epoch, ts_us_utc::DATE AS as_date, ts_int96::VARCHAR AS ts_int96, time_us_utc::VARCHAR AS time_us_utc, ts_us_utc AT TIME ZONE 'UTC' AS at_utc FROM read_parquet('arrow_types.parquet') WHERE required_id = 1

-- does COPY from a NOT NULL table write REQUIRED
CREATE TABLE nn (id INTEGER NOT NULL, name VARCHAR); INSERT INTO nn VALUES (1, 'a'); COPY nn TO 'nn.parquet'; SELECT name, repetition_type FROM parquet_schema('nn.parquet')

-- a BSON column refuses the file
SELECT required_id FROM read_parquet('arrow_bson.parquet')

-- and its footer
SELECT name FROM parquet_schema('arrow_bson.parquet')

-- the same column from DuckDB, with and without a NULL in it: what the footer says
COPY (SELECT 'a' AS name) TO 'full.parquet'; COPY (SELECT NULLIF('a','a') AS name) TO 'holey.parquet'; SELECT file_name, name, repetition_type FROM parquet_schema(['full.parquet','holey.parquet'])

-- cast of what does not fit a decimal: the 50-digit one read as it comes
SELECT typeof(dec_50_2_fixed) AS t, dec_50_2_fixed::VARCHAR AS v, typeof(ts_int96) AS int96, typeof(dec_38_10_fixed) AS d38 FROM read_parquet('arrow_types.parquet') WHERE required_id = 1
