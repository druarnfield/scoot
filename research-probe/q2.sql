
-- csv sniffed semi
SELECT * FROM read_csv('semi.csv')
-- csv describe semi sniffed
DESCRIBE SELECT * FROM read_csv('semi.csv')
-- sniff_csv semi
SELECT Delimiter, Quote, Escape, NewLineDelimiter, SkipRows, HasHeader, Columns, DateFormat, TimestampFormat FROM sniff_csv('semi.csv')
-- csv declared semi
SELECT * FROM read_csv('semi.csv', delim=';', quote='"', header=true, decimal_separator=',', nullstr='NA', dateformat='%d/%m/%Y', columns={'id':'INTEGER','name':'VARCHAR','amount':'DECIMAL(10,2)','when':'DATE'})
-- csv declared all_varchar
SELECT * FROM read_csv('semi.csv', delim=';', all_varchar=true)
-- csv types override one column
DESCRIBE SELECT * FROM read_csv('semi.csv', delim=';', types={'id':'BIGINT'})
-- csv skip rows
SELECT * FROM read_csv('skip.csv', skip=2, header=true, nullstr=['-','NA'])
-- csv skip sniffed
SELECT * FROM read_csv('skip.csv')
-- csv sniffed skip
SELECT SkipRows, HasHeader, Columns FROM sniff_csv('skip.csv')
-- csv nullstr list
DESCRIBE SELECT * FROM read_csv('skip.csv', skip=2, nullstr=['-','NA'])
-- tsv
SELECT * FROM read_csv('tab.tsv')
-- gzip by extension
SELECT * FROM read_csv('gz.csv.gz')
-- gzip no extension auto
SELECT * FROM read_csv('noext_gz')
-- gzip no extension declared
SELECT * FROM read_csv('noext_gz', compression='gzip')
-- zstd by extension
SELECT * FROM read_csv('zs.csv.zst')
-- txt extension
SELECT * FROM read_csv('plain.txt')
-- bare from file csv
SELECT * FROM 'm1.csv'
-- latin1 default
SELECT * FROM read_csv('latin1.csv')
-- latin1 declared
SELECT * FROM read_csv('latin1.csv', encoding='latin-1')
-- utf16 declared
SELECT * FROM read_csv('utf16.csv', encoding='utf-16')
-- encoding needing extension
SELECT * FROM read_csv('latin1.csv', encoding='windows-1252')
-- encoding shift_jis
SELECT * FROM read_csv('latin1.csv', encoding='shift_jis')
-- bad utf8
SELECT * FROM read_csv('badutf8.csv')
-- bad utf8 ignore_errors
SELECT * FROM read_csv('badutf8.csv', ignore_errors=true)
