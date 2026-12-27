
-- euro thousands and decimal
SELECT * FROM read_csv('euro.csv', delim=';', decimal_separator=',', thousands='.', types={'amount':'DECIMAL(10,2)'})
-- signature setting
SELECT current_setting('allow_unsigned_extensions')
-- strptime per column after varchar read
SELECT strptime("when", '%d/%m/%Y')::DATE FROM read_csv('semi.csv', delim=';', all_varchar=true)
-- strptime failure wording
SELECT strptime(name, '%d/%m/%Y') FROM read_csv('semi.csv', delim=';', all_varchar=true)
