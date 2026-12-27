-- four columns declared, null_padding, header=false, first row of a header with an empty name
SELECT * FROM read_csv('emptyheader.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR'}) LIMIT 1

-- the same with force_not_null: is an empty name told from padding
SELECT * FROM read_csv('emptyheader.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, force_not_null=['c1','c2','c3','c4'], columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR'}) LIMIT 1

-- null_padding over a header with a quoted line break
SELECT * FROM read_csv('quotedheader.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR','c5':'VARCHAR'}) LIMIT 1

-- the same with parallel=false
SELECT * FROM read_csv('quotedheader.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, parallel=false, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR','c5':'VARCHAR'}) LIMIT 1

-- LIMIT 1 on a file whose fourth line is bad
SELECT * FROM read_csv('too_many.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR','c5':'VARCHAR'}) LIMIT 1

-- LIMIT 1 on a file whose fourth line is not UTF-8
SELECT * FROM read_csv('bad_utf8.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR','c5':'VARCHAR'}) LIMIT 1

-- LIMIT 1 on a byte-order mark, header=false
SELECT * FROM read_csv('bom.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR','c5':'VARCHAR'}) LIMIT 1

-- LIMIT 1 on UTF-16
SELECT * FROM read_csv('utf16le_bom.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, encoding='utf-16', columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR','c5':'VARCHAR'}) LIMIT 1

-- skip=2 above the header, header=false, first row
SELECT * FROM read_csv('preamble.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, skip=2, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR','c5':'VARCHAR'}) LIMIT 1

-- the header of an empty file
SELECT * FROM read_csv('empty.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR','c5':'VARCHAR'}) LIMIT 1

-- the first rows of several files in one read
SELECT * FROM (SELECT *, row_number() OVER (PARTITION BY filename) AS n FROM read_csv(['plain.csv','reordered.csv','wider.csv'], auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, filename=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR'})) WHERE n = 1

-- names that differ only in case
SELECT * FROM read_csv('dupnames.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','NAME':'VARCHAR'})

-- a column named with a quote, a space and a brace
SELECT * FROM read_csv('dupnames.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','it''s "x"':'VARCHAR','{ a b }':'VARCHAR'})

-- a column declared with an empty name
SELECT * FROM read_csv('dupnames.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','':'VARCHAR','c':'VARCHAR'})
