
-- list of files
SELECT * FROM read_csv(['m1.csv','m2.csv'], filename=true)
-- glob
SELECT * FROM read_csv('m*.csv', filename=true) ORDER BY id
-- glob differing columns no union
SELECT * FROM read_csv(['m1.csv','m3.csv'])
-- glob differing columns union_by_name
SELECT * FROM read_csv('m*.csv', union_by_name=true, filename=true) ORDER BY id
-- glob that matches nothing
SELECT * FROM read_csv('nomatch*.csv')
-- missing file
SELECT * FROM read_csv('missing.csv')
-- glob function
SELECT * FROM glob('*.csv') ORDER BY 1
-- bad rows default
SELECT * FROM read_csv('bad.csv')
-- bad rows declared types
SELECT * FROM read_csv('bad.csv', columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'}, header=true)
-- bad rows declared types first cast error only
SELECT * FROM read_csv('m1.csv', columns={'id':'INTEGER','name':'INTEGER','amount':'INTEGER'}, header=true)
-- bad rows ignore_errors
SELECT * FROM read_csv('bad.csv', columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'}, header=true, ignore_errors=true)
-- store rejects
SELECT * FROM read_csv('bad.csv', columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'}, header=true, store_rejects=true)
-- reject scans
SELECT * FROM reject_scans
-- reject errors
SELECT scan_id, file_id, line, line_byte_position, byte_position, column_idx, column_name, error_type, csv_line, error_message FROM reject_errors
-- strict_mode off
SELECT * FROM read_csv('bad.csv', columns={'id':'INTEGER','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)
-- null_padding
SELECT * FROM read_csv('m1.csv', columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER','x':'VARCHAR'}, header=true, null_padding=true)
-- column count mismatch declared too many
SELECT * FROM read_csv('m1.csv', columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER','x':'VARCHAR'}, header=true)
-- declared names do not match header
SELECT * FROM read_csv('m1.csv', columns={'a':'INTEGER','b':'VARCHAR','c':'INTEGER'}, header=true)
-- names option
SELECT * FROM read_csv('m1.csv', names=['x','y','z'])
-- column_types by name not present
SELECT * FROM read_csv('m1.csv', types={'nosuch':'INTEGER'})
-- date format mismatch
SELECT * FROM read_csv('semi.csv', delim=';', columns={'id':'INTEGER','name':'VARCHAR','amount':'VARCHAR','when':'DATE'}, dateformat='%Y-%m-%d', header=true)
-- timestampformat
SELECT * FROM read_csv('skip.csv', skip=2, header=true, types={'day':'TIMESTAMP'}, timestampformat='%Y-%m-%d')
-- sample_size whole file
DESCRIBE SELECT * FROM read_csv('bad.csv', sample_size=-1, strict_mode=false)
-- comment and quote options
SELECT * FROM read_csv('semi.csv', delim=';', quote='"', escape='"', comment='#', header=true, all_varchar=true)
-- max line size option exists
SELECT * FROM read_csv('m1.csv', max_line_size=100)
-- rejects_limit
SELECT count(*) FROM read_csv('bad.csv', columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'}, header=true, store_rejects=true, rejects_limit=1)
