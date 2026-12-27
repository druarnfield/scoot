
-- truncated parquet
SELECT count(*) FROM read_parquet('trunc.parquet')
-- half written csv declared
SELECT count(*), max(id) FROM read_csv('half.csv', auto_detect=false, delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- half written csv tail
SELECT * FROM read_csv('half.csv', auto_detect=false, delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'}) ORDER BY id DESC LIMIT 2
-- zstd declared on no extension
SELECT * FROM read_csv('zs.csv.zst', compression='zstd')
-- euro decimal with thousands
SELECT * FROM read_csv('euro.csv', delim=';', decimal_separator=',', types={'amount':'DECIMAL(10,2)'})
-- thousands option
SELECT * FROM read_csv('thou.csv', thousands=',', types={'amount':'INTEGER'})
-- parquet union mixed types
COPY (SELECT 9 AS id, 'nine' AS amount) TO 'p4.parquet' (FORMAT parquet)
-- union with string amount
DESCRIBE SELECT * FROM read_parquet(['p1.parquet','p4.parquet'], union_by_name=true)
-- no union mixed types
SELECT * FROM read_parquet(['p1.parquet','p4.parquet'])
-- parquet cast error wording
SELECT CAST(amount AS INTEGER) FROM read_parquet('p4.parquet')
-- try_cast
SELECT TRY_CAST(amount AS INTEGER) FROM read_parquet('p4.parquet')
-- csv gz glob
SELECT count(*) FROM read_csv(['gz.csv.gz','zs.csv.zst','m1.csv'], filename=true)
-- csv dateformat one per read
SELECT * FROM read_csv('skip.csv', skip=2, header=true, nullstr='-', dateformat='%Y-%m-%d', types={'day':'DATE'})
-- rejects named tables
SELECT * FROM read_csv('cast.csv', delim=',', auto_detect=false, header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'}, rejects_table='my_errors', rejects_scan='my_scans')
-- named rejects
SELECT line, column_name, error_type FROM my_errors
-- httpfs read without extension
SELECT * FROM read_parquet('https://example.invalid/x.parquet')
-- s3 read without extension
SELECT * FROM read_csv('s3://bucket/x.csv')
-- load httpfs refused
LOAD httpfs
-- excel read without extension
SELECT * FROM read_xlsx('x.xlsx')
-- extensions loaded after all this
SELECT extension_name FROM duckdb_extensions() WHERE loaded ORDER BY 1
