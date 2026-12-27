-- date, timestamp and number formats given, columns read as VARCHAR
SELECT * FROM read_csv('formats.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, dateformat='%d/%m/%Y', timestampformat='%d/%m/%Y %H:%M', decimal_separator=',', thousands='.', columns={'id':'VARCHAR','uk':'VARCHAR','iso':'VARCHAR','stamp':'VARCHAR','amount':'VARCHAR','flag':'VARCHAR'})

-- thousands alone
SELECT amount FROM read_csv('formats.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, thousands='.', decimal_separator=',', columns={'id':'VARCHAR','uk':'VARCHAR','iso':'VARCHAR','stamp':'VARCHAR','amount':'VARCHAR','flag':'VARCHAR'}) LIMIT 1

-- each column converted by its own rule, NULL where it does not fit
SELECT id, try_strptime(uk, '%d/%m/%Y')::DATE AS uk, try_strptime(iso, '%Y-%m-%d')::DATE AS iso, try_strptime(stamp, '%d/%m/%Y %H:%M') AS stamp, TRY_CAST(replace(replace(amount, '.', ''), ',', '.') AS DECIMAL(18,2)) AS amount, CASE flag WHEN 'Y' THEN true WHEN 'N' THEN false END AS flag FROM read_csv('formats.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','uk':'VARCHAR','iso':'VARCHAR','stamp':'VARCHAR','amount':'VARCHAR','flag':'VARCHAR'})

-- strptime on a value that does not fit
SELECT strptime('13/13/2026', '%d/%m/%Y')

-- several formats tried in turn
SELECT try_strptime('3 Jan 2026', ['%d/%m/%Y', '%d %b %Y'])

-- types and sessions: what strptime gives, with and without a zone
SELECT typeof(strptime('03/01/2026', '%d/%m/%Y')) AS plain, typeof(strptime('2026-01-03 10:00 +0100', '%Y-%m-%d %H:%M %z')) AS zoned, typeof(try_strptime('x', '%d')) AS try

-- where a cast is loose: what TRY_CAST accepts
SELECT TRY_CAST(' 12 ' AS INTEGER) AS spaces, TRY_CAST('1.6' AS INTEGER) AS fraction, TRY_CAST('1e3' AS INTEGER) AS exponent, TRY_CAST('1.239' AS DECIMAL(10,2)) AS rounded, TRY_CAST('1_000' AS INTEGER) AS underscore, TRY_CAST('0x10' AS INTEGER) AS hex, TRY_CAST('' AS INTEGER) AS empty, TRY_CAST('t' AS BOOLEAN) AS t, TRY_CAST('yes' AS BOOLEAN) AS yes, TRY_CAST('nan' AS DOUBLE) AS nan, TRY_CAST('2026-01-03 10:00' AS DATE) AS date_with_time, TRY_CAST('2026/1/3' AS DATE) AS slashes, TRY_CAST('infinity' AS DATE) AS infinity

-- a thousands mark in the wrong place passes the replace
SELECT TRY_CAST(replace(replace('1.2.3,5', '.', ''), ',', '.') AS DECIMAL(18,2))

-- dates strptime reads loosely
SELECT try_strptime('3/1/2026', '%d/%m/%Y') AS one_digit, try_strptime('03/01/26', '%d/%m/%Y') AS short_year, try_strptime(' 03/01/2026 ', '%d/%m/%Y') AS spaces, try_strptime('03/01/2026 10:00', '%d/%m/%Y') AS trailing
