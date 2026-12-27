-- header=false, three columns, first row
SELECT * FROM read_csv('reordered.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'}) LIMIT 1

-- the same on a quoted header, four columns
SELECT * FROM read_csv('quotedheader.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR','c4':'VARCHAR'}) LIMIT 1

-- fewer columns declared than the file has, header=true
SELECT * FROM read_csv('wider.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'})

-- fewer columns declared than the file has, header=false, LIMIT 1
SELECT * FROM read_csv('wider.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'}) LIMIT 1

-- fewer declared, strict_mode=false
SELECT * FROM read_csv('wider.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, strict_mode=false, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'})

-- more columns declared than the file has
SELECT * FROM read_csv('narrower.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'})

-- more declared, header=false
SELECT * FROM read_csv('narrower.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'})

-- more declared, null_padding=true
SELECT * FROM read_csv('narrower.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'})

-- more declared, header=false, null_padding=true, first row
SELECT * FROM read_csv('narrower.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'}) LIMIT 1

-- fewer declared, null_padding=true
SELECT * FROM read_csv('wider.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, null_padding=true, columns={'c1':'VARCHAR','c2':'VARCHAR','c3':'VARCHAR'})

-- all_varchar, no columns, sniffer off, header=true
SELECT * FROM read_csv('plain.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- all_varchar, no columns, sniffer off, header=false
SELECT * FROM read_csv('plain.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, all_varchar=true)

-- neither columns nor all_varchar
SELECT * FROM read_csv('plain.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true)

-- names= without columns, sniffer off
SELECT * FROM read_csv('plain.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, all_varchar=true, names=['x','y','z'])

-- the whole line as one column: a delimiter and a quote that cannot occur
SELECT * FROM read_csv('quotedheader.csv', auto_detect=false, delim=chr(31), quote='', escape='', header=false, columns={'line':'VARCHAR'})

-- the whole line as one column on a wide file, literal control character by E''
SELECT * FROM read_csv('wider.csv', auto_detect=false, delim=E'\x1F', quote='', escape='', header=false, columns={'line':'VARCHAR'}) LIMIT 1

-- sniff_csv with the dialect given
SELECT Delimiter, Quote, Escape, NewLineDelimiter, Comment, SkipRows, HasHeader, Columns, Prompt FROM sniff_csv('reordered.csv', delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- sniff_csv with auto_detect=false
SELECT Columns FROM sniff_csv('reordered.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- sniff_csv on a quoted header
SELECT Columns FROM sniff_csv('quotedheader.csv', delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- sniff_csv on duplicate names
SELECT Columns FROM sniff_csv('dupnames.csv', delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- sniff_csv on an empty name
SELECT Columns FROM sniff_csv('emptyheader.csv', delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- sniff_csv on a header with no rows
SELECT Columns FROM sniff_csv('headeronly.csv', delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- sniff_csv on a file with a row too long at line 4, dialect given
SELECT HasHeader, SkipRows, Columns FROM sniff_csv('too_many.csv', delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- sniff_csv on a file with a short row, dialect given
SELECT HasHeader, SkipRows, Columns FROM sniff_csv('too_few.csv', delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- sniff_csv on preamble, skip=2 given
SELECT HasHeader, SkipRows, Columns FROM sniff_csv('preamble.csv', delim=',', quote='"', escape='"', header=true, skip=2, all_varchar=true)

-- sniff_csv on preamble, skip not given
SELECT HasHeader, SkipRows, Columns FROM sniff_csv('preamble.csv', delim=',', quote='"', escape='"', header=true, all_varchar=true)

-- skip=2 with the sniffer off
SELECT * FROM read_csv('preamble.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, skip=2, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})

-- second step: columns named in the file's own order, picked by name
SELECT id, name, amount FROM read_csv('reordered.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'amount':'VARCHAR','id':'VARCHAR','name':'VARCHAR'})

-- header=true with declared names the header does not have
SELECT * FROM read_csv('reordered.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})

-- two declared columns of one name
SELECT * FROM read_csv('dupnames.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','name':'VARCHAR'})

-- header=false, too few declared, does the error count the header's fields
SELECT * FROM read_csv('wider.csv', auto_detect=false, delim=',', quote='"', escape='"', header=false, columns={'c1':'VARCHAR'}) LIMIT 1

-- several files at once, sniffer off, one has another order
SELECT * FROM read_csv(['plain.csv','reordered.csv'], auto_detect=false, delim=',', quote='"', escape='"', header=true, filename=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})

-- the same with union_by_name
SELECT * FROM read_csv(['plain.csv','reordered.csv'], auto_detect=false, delim=',', quote='"', escape='"', header=true, filename=true, union_by_name=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})
