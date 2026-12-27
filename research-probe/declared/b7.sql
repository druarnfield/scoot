-- write the files
COPY (SELECT 1::INTEGER AS id, 'a' AS name, 10::DECIMAL(10,2) AS amount) TO 'p_base.parquet'; COPY (SELECT 2.5::DECIMAL(10,2) AS amount, 2::INTEGER AS id, 'b' AS name) TO 'p_order.parquet'; COPY (SELECT 3::INTEGER AS id, 'c' AS name) TO 'p_missing.parquet'; COPY (SELECT 5000000000::BIGINT AS id, 'd' AS name, 10::DECIMAL(10,2) AS amount) TO 'p_int64.parquet'; COPY (SELECT 'five' AS id, 'e' AS name, 10::DECIMAL(10,2) AS amount) TO 'p_string.parquet'; COPY (SELECT 6::INTEGER AS id, 'f' AS name, 12345678.1234::DECIMAL(12,4) AS amount) TO 'p_dec124.parquet'; COPY (SELECT 1::INTEGER AS id, 12345678.12::DECIMAL(10,2) AS amount) TO 'p_dec102.parquet'; COPY (SELECT 1 AS id, TIMESTAMP '2026-07-01 12:00:00' AS at) TO 'p_ts.parquet'; COPY (SELECT 2 AS id, TIMESTAMPTZ '2026-07-01 12:00:00+00' AS at) TO 'p_tstz.parquet'; COPY (SELECT 7::INTEGER AS ID, 'g' AS Name, 1::DECIMAL(10,2) AS amount) TO 'p_case.parquet'; COPY (SELECT 8::INTEGER AS id, 'h' AS name, 1::DECIMAL(10,2) AS amount, 'x' AS extra) TO 'p_extra.parquet'; COPY (SELECT 'nine' AS id, 'i' AS name, 1::DECIMAL(10,2) AS amount) TO 'p_string2.parquet'

-- same names, another order: rows
SELECT * FROM read_parquet(['p_base.parquet','p_order.parquet'], filename=true)

-- same names, another order: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_order.parquet'], filename=false))

-- same names, another order / union_by_name: rows
SELECT * FROM read_parquet(['p_base.parquet','p_order.parquet'], union_by_name=true, filename=true)

-- same names, another order / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_order.parquet'], union_by_name=true, filename=false))

-- a column missing from the second: rows
SELECT * FROM read_parquet(['p_base.parquet','p_missing.parquet'], filename=true)

-- a column missing from the second: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_missing.parquet'], filename=false))

-- a column missing from the second / union_by_name: rows
SELECT * FROM read_parquet(['p_base.parquet','p_missing.parquet'], union_by_name=true, filename=true)

-- a column missing from the second / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_missing.parquet'], union_by_name=true, filename=false))

-- a column missing from the first: rows
SELECT * FROM read_parquet(['p_missing.parquet','p_base.parquet'], filename=true)

-- a column missing from the first: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_missing.parquet','p_base.parquet'], filename=false))

-- a column missing from the first / union_by_name: rows
SELECT * FROM read_parquet(['p_missing.parquet','p_base.parquet'], union_by_name=true, filename=true)

-- a column missing from the first / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_missing.parquet','p_base.parquet'], union_by_name=true, filename=false))

-- a column more in the second: rows
SELECT * FROM read_parquet(['p_base.parquet','p_extra.parquet'], filename=true)

-- a column more in the second: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_extra.parquet'], filename=false))

-- a column more in the second / union_by_name: rows
SELECT * FROM read_parquet(['p_base.parquet','p_extra.parquet'], union_by_name=true, filename=true)

-- a column more in the second / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_extra.parquet'], union_by_name=true, filename=false))

-- int32 then int64: rows
SELECT * FROM read_parquet(['p_base.parquet','p_int64.parquet'], filename=true)

-- int32 then int64: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_int64.parquet'], filename=false))

-- int32 then int64 / union_by_name: rows
SELECT * FROM read_parquet(['p_base.parquet','p_int64.parquet'], union_by_name=true, filename=true)

-- int32 then int64 / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_int64.parquet'], union_by_name=true, filename=false))

-- int64 then int32: rows
SELECT * FROM read_parquet(['p_int64.parquet','p_base.parquet'], filename=true)

-- int64 then int32: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_int64.parquet','p_base.parquet'], filename=false))

-- int64 then int32 / union_by_name: rows
SELECT * FROM read_parquet(['p_int64.parquet','p_base.parquet'], union_by_name=true, filename=true)

-- int64 then int32 / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_int64.parquet','p_base.parquet'], union_by_name=true, filename=false))

-- int then string: rows
SELECT * FROM read_parquet(['p_base.parquet','p_string.parquet'], filename=true)

-- int then string: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_string.parquet'], filename=false))

-- int then string / union_by_name: rows
SELECT * FROM read_parquet(['p_base.parquet','p_string.parquet'], union_by_name=true, filename=true)

-- int then string / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_string.parquet'], union_by_name=true, filename=false))

-- string then int: rows
SELECT * FROM read_parquet(['p_string.parquet','p_base.parquet'], filename=true)

-- string then int: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_string.parquet','p_base.parquet'], filename=false))

-- string then int / union_by_name: rows
SELECT * FROM read_parquet(['p_string.parquet','p_base.parquet'], union_by_name=true, filename=true)

-- string then int / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_string.parquet','p_base.parquet'], union_by_name=true, filename=false))

-- decimal(10,2) then decimal(12,4): rows
SELECT * FROM read_parquet(['p_dec102.parquet','p_dec124.parquet'], filename=true)

-- decimal(10,2) then decimal(12,4): types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_dec102.parquet','p_dec124.parquet'], filename=false))

-- decimal(10,2) then decimal(12,4) / union_by_name: rows
SELECT * FROM read_parquet(['p_dec102.parquet','p_dec124.parquet'], union_by_name=true, filename=true)

-- decimal(10,2) then decimal(12,4) / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_dec102.parquet','p_dec124.parquet'], union_by_name=true, filename=false))

-- decimal(12,4) then decimal(10,2): rows
SELECT * FROM read_parquet(['p_dec124.parquet','p_dec102.parquet'], filename=true)

-- decimal(12,4) then decimal(10,2): types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_dec124.parquet','p_dec102.parquet'], filename=false))

-- decimal(12,4) then decimal(10,2) / union_by_name: rows
SELECT * FROM read_parquet(['p_dec124.parquet','p_dec102.parquet'], union_by_name=true, filename=true)

-- decimal(12,4) then decimal(10,2) / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_dec124.parquet','p_dec102.parquet'], union_by_name=true, filename=false))

-- timestamp then timestamptz: rows
SELECT * FROM read_parquet(['p_ts.parquet','p_tstz.parquet'], filename=true)

-- timestamp then timestamptz: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_ts.parquet','p_tstz.parquet'], filename=false))

-- timestamp then timestamptz / union_by_name: rows
SELECT * FROM read_parquet(['p_ts.parquet','p_tstz.parquet'], union_by_name=true, filename=true)

-- timestamp then timestamptz / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_ts.parquet','p_tstz.parquet'], union_by_name=true, filename=false))

-- timestamptz then timestamp: rows
SELECT * FROM read_parquet(['p_tstz.parquet','p_ts.parquet'], filename=true)

-- timestamptz then timestamp: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_tstz.parquet','p_ts.parquet'], filename=false))

-- timestamptz then timestamp / union_by_name: rows
SELECT * FROM read_parquet(['p_tstz.parquet','p_ts.parquet'], union_by_name=true, filename=true)

-- timestamptz then timestamp / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_tstz.parquet','p_ts.parquet'], union_by_name=true, filename=false))

-- names in another case: rows
SELECT * FROM read_parquet(['p_base.parquet','p_case.parquet'], filename=true)

-- names in another case: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_case.parquet'], filename=false))

-- names in another case / union_by_name: rows
SELECT * FROM read_parquet(['p_base.parquet','p_case.parquet'], union_by_name=true, filename=true)

-- names in another case / union_by_name: types
SELECT string_agg(column_name || ' ' || column_type, ', ') AS types FROM (DESCRIBE SELECT * FROM read_parquet(['p_base.parquet','p_case.parquet'], union_by_name=true, filename=false))

-- every file's columns and types from the footers
SELECT file_name, string_agg(name || ' ' || duckdb_type, ', ' ORDER BY column_id) AS types FROM parquet_schema('p_*.parquet') WHERE column_id > 0 GROUP BY file_name ORDER BY file_name

-- column_id of nested columns, to pick top-level ones
SELECT name, num_children, duckdb_type, column_id FROM parquet_schema('duck_types.parquet') WHERE column_id > 28

-- a cast that fails in one of three files
SELECT id::INTEGER AS id, name FROM read_parquet(['p_base.parquet','p_string.parquet','p_string2.parquet'], union_by_name=true)

-- the same cast on one file
SELECT id::INTEGER AS id, name FROM read_parquet('p_string.parquet')

-- finding it
COPY (SELECT CASE WHEN i IN (150000, 299999) THEN 'oops' ELSE i::VARCHAR END AS id, 'n' || i AS name FROM range(300000) r(i)) TO 'p_late.parquet' (ROW_GROUP_SIZE 50000); SELECT filename, file_row_number, id FROM read_parquet(['p_base.parquet','p_string.parquet','p_late.parquet'], union_by_name=true, filename=true, file_row_number=true) WHERE TRY_CAST(id AS INTEGER) IS NULL AND id IS NOT NULL LIMIT 5

-- the cast error on the late file
SELECT max(id::INTEGER) FROM read_parquet('p_late.parquet')

-- file_row_number without asking, as a virtual column
SELECT filename, file_row_number, id FROM read_parquet('p_string.parquet')

-- a file that is not Parquet in a list: does parquet_schema name it
SELECT count(*) FROM parquet_schema(['p_base.parquet','plain.csv'])

-- an int64 value too big for a declared INTEGER
SELECT id::INTEGER FROM read_parquet('p_int64.parquet')

-- a double and a decimal rounded in a cast, without a word
SELECT dec_18_4_int64::DECIMAL(18,2) AS rounded, 1.6::DOUBLE::INTEGER AS whole, ts_ns::TIMESTAMP AS micros, ts_us::DATE AS day FROM read_parquet('arrow_types.parquet') WHERE required_id = 1

-- TIMESTAMP and TIMESTAMP_NS and unsigned targets across files
SELECT typeof(x) FROM (SELECT ts_ns AS x FROM read_parquet('arrow_types.parquet') UNION ALL SELECT ts_us FROM read_parquet('arrow_types.parquet')) LIMIT 1
