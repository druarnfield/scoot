
-- store rejects auto_detect false bad2
SELECT * FROM read_csv('bad2.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'}, store_rejects=true)
-- reject errors bad2
SELECT line, column_idx, column_name, error_type, csv_line, error_message FROM reject_errors ORDER BY line
-- null_padding short rows
SELECT * FROM read_csv('bad2.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, null_padding=true, ignore_errors=true)
-- union_by_name with types by name
SELECT * FROM read_csv('m*.csv', union_by_name=true, types={'id':'INTEGER','amount':'INTEGER'}, filename=true) ORDER BY id
-- big file late bad value sniffed
SELECT count(amount) FROM read_csv('big.csv')
-- big describe sniffed
DESCRIBE SELECT * FROM read_csv('big.csv')
-- big file late bad value declared
SELECT count(amount) FROM read_csv('big.csv', auto_detect=false, delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- big file declared via sniffer on
SELECT count(amount) FROM read_csv('big.csv', delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- copy to parquet
COPY (SELECT * FROM read_csv('m1.csv')) TO 'p1.parquet' (FORMAT parquet)
-- copy to parquet 2
COPY (SELECT 3::INTEGER AS id, 'c' AS name, 30 AS amount) TO 'p2.parquet' (FORMAT parquet, COMPRESSION zstd)
-- copy to parquet 3 differing
COPY (SELECT 5::BIGINT AS id, 50.5::DOUBLE AS amount, 'x' AS extra) TO 'p3.parquet' (FORMAT parquet, COMPRESSION gzip)
-- copy big parquet with row groups
COPY (SELECT range AS id, 'n' || range AS name, range % 1000 AS amount FROM range(1000000)) TO 'big.parquet' (FORMAT parquet, ROW_GROUP_SIZE 100000)
-- parquet codecs available
COPY (SELECT 1 AS a) TO 'snappy.parquet' (FORMAT parquet, COMPRESSION snappy)
-- parquet lz4 brotli
COPY (SELECT 1 AS a) TO 'brotli.parquet' (FORMAT parquet, COMPRESSION brotli)
-- parquet lz4
COPY (SELECT 1 AS a) TO 'lz4.parquet' (FORMAT parquet, COMPRESSION lz4)
-- read codecs
SELECT * FROM read_parquet(['snappy.parquet','brotli.parquet','lz4.parquet'], filename=true)
-- parquet list
SELECT * FROM read_parquet(['p1.parquet','p2.parquet'], filename=true)
-- parquet differing no union
SELECT * FROM read_parquet(['p1.parquet','p3.parquet'])
-- parquet differing union
SELECT * FROM read_parquet('p*.parquet', union_by_name=true, filename=true) ORDER BY id
-- parquet describe union types
DESCRIBE SELECT * FROM read_parquet('p*.parquet', union_by_name=true)
-- parquet type mismatch int vs bigint no union
DESCRIBE SELECT * FROM read_parquet(['p1.parquet','p2.parquet'])
-- parquet metadata
SELECT row_group_id, row_group_num_rows, path_in_schema, compression, stats_min, stats_max FROM parquet_metadata('big.parquet') WHERE path_in_schema='id' LIMIT 3
-- parquet schema
SELECT name, type, converted_type, logical_type FROM parquet_schema('p1.parquet')
-- parquet file metadata
SELECT num_rows, num_row_groups, created_by FROM parquet_file_metadata('big.parquet')
-- parquet bare
SELECT count(*) FROM 'big.parquet'
-- parquet explain filter pushdown
EXPLAIN ANALYZE SELECT count(*) FROM read_parquet('big.parquet') WHERE id BETWEEN 100 AND 200
-- not a parquet file
SELECT * FROM read_parquet('m1.csv')
-- truncated parquet
SELECT * FROM read_parquet('trunc.parquet')
-- parquet schema option declared
SELECT * FROM read_parquet('p3.parquet', schema=map{1: {name: 'id', type: 'BIGINT', default_value: NULL}, 2: {name: 'amount', type: 'DOUBLE', default_value: NULL}})
-- parquet cast in select
SELECT CAST(id AS INTEGER) id, CAST(amount AS INTEGER) amount FROM read_parquet('p3.parquet')
-- parquet binary_as_string
SELECT * FROM read_parquet('p1.parquet', binary_as_string=true)
-- parquet hive
SELECT * FROM read_parquet('p1.parquet', hive_partitioning=false, file_row_number=true)
