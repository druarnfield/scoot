-- late_long.csv: a row too long on line 3,000,002
SELECT count(id), count(name), count(amount) FROM read_csv('late_long.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})

-- late_crlf.csv: LF throughout but for one CRLF on line 1,500,001
SELECT count(id), count(name), count(amount) FROM read_csv('late_crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})

-- late_crlf.csv, strict_mode=false: is a carriage return left in a value
SELECT count(id), count(*) FILTER (contains(amount, chr(13))) FROM read_csv('late_crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, strict_mode=false, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})

-- late_utf8.csv: a bad byte on line 3,000,002
SELECT count(id), count(name), count(amount) FROM read_csv('late_utf8.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})

-- late_break.csv: a row too long, line 3,600,002 of the file and record 3,000,001, counting the header 3,000,002
SELECT count(id), count(name), count(amount) FROM read_csv('late_break.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})

-- late_long.csv, count(*) alone
SELECT count(*) FROM read_csv('late_long.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})
