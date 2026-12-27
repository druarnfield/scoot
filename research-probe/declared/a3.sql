-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / no option
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'})

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / nullstr='NA'
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, nullstr='NA')

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / nullstr=['NA','']
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, nullstr=['NA',''])

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / nullstr=''
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, nullstr='')

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / allow_quoted_nulls=false
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, allow_quoted_nulls=false)

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / nullstr='', allow_quoted_nulls=false
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, nullstr='', allow_quoted_nulls=false)

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / nullstr='NA', allow_quoted_nulls=false
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, nullstr='NA', allow_quoted_nulls=false)

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / nullstr=['NA',''], allow_quoted_nulls=false
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, nullstr=['NA',''], allow_quoted_nulls=false)

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / force_not_null=['b']
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, force_not_null=['b'])

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / force_not_null=['b'], nullstr='NA'
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, force_not_null=['b'], nullstr='NA')

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / strict_mode=false
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, strict_mode=false)

-- empties.csv: rows are nothing, "", NA, "NA", a space, a quoted space / nullstr='NA', null_padding=true
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, nullstr='NA', null_padding=true)

-- spaces.csv
SELECT * FROM read_csv('spaces.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'})

-- spaces.csv, strict_mode=false
SELECT * FROM read_csv('spaces.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}, strict_mode=false)
