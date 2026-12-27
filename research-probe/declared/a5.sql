-- built in: file_row_number
SELECT * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, file_row_number=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}) LIMIT 3

-- table rn.csv threads=1 parallel=true
SET threads = 1; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence rn.csv threads=1 parallel=true
SET threads = 1; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table rn.csv threads=1 parallel=false
SET threads = 1; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table rn.csv threads=4 parallel=true
SET threads = 4; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence rn.csv threads=4 parallel=true
SET threads = 4; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table rn.csv threads=4 parallel=false
SET threads = 4; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table rn.csv threads=default parallel=true
RESET threads; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence rn.csv threads=default parallel=true
RESET threads; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table rn.csv threads=default parallel=false
RESET threads; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table rn.csv.gz threads=1 parallel=true
SET threads = 1; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence rn.csv.gz threads=1 parallel=true
SET threads = 1; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table rn.csv.gz threads=1 parallel=false
SET threads = 1; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table rn.csv.gz threads=4 parallel=true
SET threads = 4; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence rn.csv.gz threads=4 parallel=true
SET threads = 4; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table rn.csv.gz threads=4 parallel=false
SET threads = 4; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table rn.csv.gz threads=default parallel=true
RESET threads; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence rn.csv.gz threads=default parallel=true
RESET threads; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table rn.csv.gz threads=default parallel=false
RESET threads; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table breaks.csv threads=1 parallel=true
SET threads = 1; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence breaks.csv threads=1 parallel=true
SET threads = 1; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table breaks.csv threads=1 parallel=false
SET threads = 1; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table breaks.csv threads=4 parallel=true
SET threads = 4; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence breaks.csv threads=4 parallel=true
SET threads = 4; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table breaks.csv threads=4 parallel=false
SET threads = 4; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table breaks.csv threads=default parallel=true
RESET threads; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence breaks.csv threads=default parallel=true
RESET threads; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table breaks.csv threads=default parallel=false
RESET threads; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table breaks.csv.gz threads=1 parallel=true
SET threads = 1; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence breaks.csv.gz threads=1 parallel=true
SET threads = 1; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table breaks.csv.gz threads=1 parallel=false
SET threads = 1; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table breaks.csv.gz threads=4 parallel=true
SET threads = 4; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence breaks.csv.gz threads=4 parallel=true
SET threads = 4; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table breaks.csv.gz threads=4 parallel=false
SET threads = 4; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- table breaks.csv.gz threads=default parallel=true
RESET threads; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- sequence breaks.csv.gz threads=default parallel=true
RESET threads; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u

-- table breaks.csv.gz threads=default parallel=false
RESET threads; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, parallel=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t

-- order not kept, rn.csv
RESET threads; SET preserve_insertion_order = false; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM t

-- rowid rn.csv threads=1
SET threads = 1; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid rn.csv threads=4
SET threads = 4; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid rn.csv threads=default
RESET threads; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('rn.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid rn.csv.gz threads=1
SET threads = 1; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid rn.csv.gz threads=4
SET threads = 4; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid rn.csv.gz threads=default
RESET threads; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('rn.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid breaks.csv threads=1
SET threads = 1; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid breaks.csv threads=4
SET threads = 4; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid breaks.csv threads=default
RESET threads; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('breaks.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid breaks.csv.gz threads=1
SET threads = 1; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid breaks.csv.gz threads=4
SET threads = 4; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid breaks.csv.gz threads=default
RESET threads; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('breaks.csv.gz', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid wide.csv threads=1
SET threads = 1; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('wide.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR', 'qty':'VARCHAR', 'code':'VARCHAR', 'big':'VARCHAR', 'price':'VARCHAR', 'cost':'VARCHAR', 'rate':'VARCHAR', 'day':'VARCHAR', 'due':'VARCHAR', 'seen':'VARCHAR', 'sent':'VARCHAR', 'active':'VARCHAR', 't1':'VARCHAR', 't2':'VARCHAR', 't3':'VARCHAR', 't4':'VARCHAR', 't5':'VARCHAR', 't6':'VARCHAR', 't7':'VARCHAR', 't8':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid wide.csv threads=4
SET threads = 4; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('wide.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR', 'qty':'VARCHAR', 'code':'VARCHAR', 'big':'VARCHAR', 'price':'VARCHAR', 'cost':'VARCHAR', 'rate':'VARCHAR', 'day':'VARCHAR', 'due':'VARCHAR', 'seen':'VARCHAR', 'sent':'VARCHAR', 'active':'VARCHAR', 't1':'VARCHAR', 't2':'VARCHAR', 't3':'VARCHAR', 't4':'VARCHAR', 't5':'VARCHAR', 't6':'VARCHAR', 't7':'VARCHAR', 't8':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid wide.csv threads=default
RESET threads; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('wide.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR', 'qty':'VARCHAR', 'code':'VARCHAR', 'big':'VARCHAR', 'price':'VARCHAR', 'cost':'VARCHAR', 'rate':'VARCHAR', 'day':'VARCHAR', 'due':'VARCHAR', 'seen':'VARCHAR', 'sent':'VARCHAR', 'active':'VARCHAR', 't1':'VARCHAR', 't2':'VARCHAR', 't3':'VARCHAR', 't4':'VARCHAR', 't5':'VARCHAR', 't6':'VARCHAR', 't7':'VARCHAR', 't8':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v

-- rowid, order not kept, wide.csv
RESET threads; SET preserve_insertion_order = false; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('wide.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR', 'qty':'VARCHAR', 'code':'VARCHAR', 'big':'VARCHAR', 'price':'VARCHAR', 'cost':'VARCHAR', 'rate':'VARCHAR', 'day':'VARCHAR', 'due':'VARCHAR', 'seen':'VARCHAR', 'sent':'VARCHAR', 'active':'VARCHAR', 't1':'VARCHAR', 't2':'VARCHAR', 't3':'VARCHAR', 't4':'VARCHAR', 't5':'VARCHAR', 't6':'VARCHAR', 't7':'VARCHAR', 't8':'VARCHAR'}); SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v
