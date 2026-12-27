
-- declared dialect bad2 strict
SELECT * FROM read_csv('bad2.csv', delim=',', quote='"', escape='"', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- declared dialect bad2 strict all varchar
SELECT * FROM read_csv('bad2.csv', delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})
-- declared dialect bad2 store_rejects
SELECT * FROM read_csv('bad2.csv', delim=',', quote='"', escape='"', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'}, store_rejects=true)
-- reject errors bad2
SELECT line, column_idx, column_name, error_type, csv_line, error_message FROM reject_errors ORDER BY line
-- cast count star vs column
SELECT (SELECT count(*) FROM read_csv('cast.csv', delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})) AS star
-- cast count column
SELECT count(amount) FROM read_csv('cast.csv', delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- cast select id only
SELECT id FROM read_csv('cast.csv', delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- create table as
CREATE TABLE t AS SELECT * FROM read_csv('cast.csv', delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- declared columns over a reordered header are positional
SELECT * FROM read_csv('reordered.csv', delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- types by name over reordered header
SELECT * FROM read_csv('reordered.csv', delim=',', header=true, types={'id':'INTEGER','amount':'INTEGER'})
-- whitespace trimmed?
SELECT '[' || name || ']' FROM read_csv('reordered.csv', delim=',', header=true, all_varchar=true)
-- auto_detect false requires columns
SELECT * FROM read_csv('m1.csv', auto_detect=false, delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- auto_detect false names mismatch
SELECT * FROM read_csv('reordered.csv', auto_detect=false, delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- auto_detect false bad2
SELECT * FROM read_csv('bad2.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- auto_detect false bad2 varchar
SELECT * FROM read_csv('bad2.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})
-- read_csv_auto bad semi header names
SELECT * FROM read_csv('m*.csv', union_by_name=true, auto_detect=false, delim=',', header=true, columns={'id':'INTEGER','name':'VARCHAR','amount':'INTEGER'})
-- hive partitioning and filename
SELECT * FROM read_csv(['m1.csv','m2.csv'], filename='source_file') LIMIT 1
