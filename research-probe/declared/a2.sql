-- bom / header=true
SELECT * FROM read_csv('bom.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- bom / header=true, strict_mode=false
SELECT * FROM read_csv('bom.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- bom / header=false
SELECT * FROM read_csv('bom.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- bom_quoted / header=true
SELECT * FROM read_csv('bom_quoted.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- bom_quoted / header=true, strict_mode=false
SELECT * FROM read_csv('bom_quoted.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- bom_quoted / header=false
SELECT * FROM read_csv('bom_quoted.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- bom_noheader / header=true
SELECT * FROM read_csv('bom_noheader.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- bom_noheader / header=true, strict_mode=false
SELECT * FROM read_csv('bom_noheader.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- bom_noheader / header=false
SELECT * FROM read_csv('bom_noheader.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- crlf / header=true
SELECT * FROM read_csv('crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- crlf / header=true, strict_mode=false
SELECT * FROM read_csv('crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- crlf / header=false
SELECT * FROM read_csv('crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- crlf / header=true, new_line='\n'
SELECT * FROM read_csv('crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\n')

-- crlf / header=true, new_line='\r\n'
SELECT * FROM read_csv('crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\r\n')

-- crlf / header=true, new_line='\r'
SELECT * FROM read_csv('crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\r')

-- cr / header=true
SELECT * FROM read_csv('cr.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- cr / header=true, strict_mode=false
SELECT * FROM read_csv('cr.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- cr / header=false
SELECT * FROM read_csv('cr.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- cr / header=true, new_line='\n'
SELECT * FROM read_csv('cr.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\n')

-- cr / header=true, new_line='\r\n'
SELECT * FROM read_csv('cr.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\r\n')

-- cr / header=true, new_line='\r'
SELECT * FROM read_csv('cr.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\r')

-- mixed_lf_first / header=true
SELECT * FROM read_csv('mixed_lf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- mixed_lf_first / header=true, strict_mode=false
SELECT * FROM read_csv('mixed_lf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- mixed_lf_first / header=false
SELECT * FROM read_csv('mixed_lf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- mixed_lf_first / header=true, new_line='\n'
SELECT * FROM read_csv('mixed_lf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\n')

-- mixed_lf_first / header=true, new_line='\r\n'
SELECT * FROM read_csv('mixed_lf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\r\n')

-- mixed_lf_first / header=true, new_line='\r'
SELECT * FROM read_csv('mixed_lf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\r')

-- mixed_crlf_first / header=true
SELECT * FROM read_csv('mixed_crlf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- mixed_crlf_first / header=true, strict_mode=false
SELECT * FROM read_csv('mixed_crlf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- mixed_crlf_first / header=false
SELECT * FROM read_csv('mixed_crlf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- mixed_crlf_first / header=true, new_line='\n'
SELECT * FROM read_csv('mixed_crlf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\n')

-- mixed_crlf_first / header=true, new_line='\r\n'
SELECT * FROM read_csv('mixed_crlf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\r\n')

-- mixed_crlf_first / header=true, new_line='\r'
SELECT * FROM read_csv('mixed_crlf_first.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, new_line='\r')

-- quoted_newline / header=true
SELECT * FROM read_csv('quoted_newline.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- quoted_newline / header=true, strict_mode=false
SELECT * FROM read_csv('quoted_newline.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- quoted_newline / header=false
SELECT * FROM read_csv('quoted_newline.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- quoted_newline_crlf / header=true
SELECT * FROM read_csv('quoted_newline_crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- quoted_newline_crlf / header=true, strict_mode=false
SELECT * FROM read_csv('quoted_newline_crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- quoted_newline_crlf / header=false
SELECT * FROM read_csv('quoted_newline_crlf.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- quoted_delim / header=true
SELECT * FROM read_csv('quoted_delim.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- quoted_delim / header=true, strict_mode=false
SELECT * FROM read_csv('quoted_delim.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- quoted_delim / header=false
SELECT * FROM read_csv('quoted_delim.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- no_final_newline / header=true
SELECT * FROM read_csv('no_final_newline.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- no_final_newline / header=true, strict_mode=false
SELECT * FROM read_csv('no_final_newline.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- no_final_newline / header=false
SELECT * FROM read_csv('no_final_newline.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- blank_middle / header=true
SELECT * FROM read_csv('blank_middle.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- blank_middle / header=true, strict_mode=false
SELECT * FROM read_csv('blank_middle.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- blank_middle / header=false
SELECT * FROM read_csv('blank_middle.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- blank_end / header=true
SELECT * FROM read_csv('blank_end.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- blank_end / header=true, strict_mode=false
SELECT * FROM read_csv('blank_end.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- blank_end / header=false
SELECT * FROM read_csv('blank_end.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- blank_spaces / header=true
SELECT * FROM read_csv('blank_spaces.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- blank_spaces / header=true, strict_mode=false
SELECT * FROM read_csv('blank_spaces.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- blank_spaces / header=false
SELECT * FROM read_csv('blank_spaces.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- too_many / header=true
SELECT * FROM read_csv('too_many.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- too_many / header=true, strict_mode=false
SELECT * FROM read_csv('too_many.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- too_many / header=false
SELECT * FROM read_csv('too_many.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- too_many_empty / header=true
SELECT * FROM read_csv('too_many_empty.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- too_many_empty / header=true, strict_mode=false
SELECT * FROM read_csv('too_many_empty.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- too_many_empty / header=false
SELECT * FROM read_csv('too_many_empty.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- too_few / header=true
SELECT * FROM read_csv('too_few.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- too_few / header=true, strict_mode=false
SELECT * FROM read_csv('too_few.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- too_few / header=false
SELECT * FROM read_csv('too_few.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- unterminated / header=true
SELECT * FROM read_csv('unterminated.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- unterminated / header=true, strict_mode=false
SELECT * FROM read_csv('unterminated.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- unterminated / header=false
SELECT * FROM read_csv('unterminated.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- stray_quote / header=true
SELECT * FROM read_csv('stray_quote.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- stray_quote / header=true, strict_mode=false
SELECT * FROM read_csv('stray_quote.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- stray_quote / header=false
SELECT * FROM read_csv('stray_quote.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- inner_quote / header=true
SELECT * FROM read_csv('inner_quote.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- inner_quote / header=true, strict_mode=false
SELECT * FROM read_csv('inner_quote.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- inner_quote / header=false
SELECT * FROM read_csv('inner_quote.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- bad_utf8 / header=true
SELECT * FROM read_csv('bad_utf8.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- bad_utf8 / header=true, strict_mode=false
SELECT * FROM read_csv('bad_utf8.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- bad_utf8 / header=false
SELECT * FROM read_csv('bad_utf8.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- nul_byte / header=true
SELECT * FROM read_csv('nul_byte.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- nul_byte / header=true, strict_mode=false
SELECT * FROM read_csv('nul_byte.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- nul_byte / header=false
SELECT * FROM read_csv('nul_byte.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- too_many_after_break / header=true
SELECT * FROM read_csv('too_many_after_break.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- too_many_after_break / header=true, strict_mode=false
SELECT * FROM read_csv('too_many_after_break.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- too_many_after_break / header=false
SELECT * FROM read_csv('too_many_after_break.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- headeronly / header=true
SELECT * FROM read_csv('headeronly.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- headeronly / header=true, strict_mode=false
SELECT * FROM read_csv('headeronly.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- headeronly / header=false
SELECT * FROM read_csv('headeronly.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- empty / header=true
SELECT * FROM read_csv('empty.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true)

-- empty / header=true, strict_mode=false
SELECT * FROM read_csv('empty.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, strict_mode=false)

-- empty / header=false
SELECT * FROM read_csv('empty.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=false)

-- utf16le_bom / encoding='utf-16'
SELECT * FROM read_csv('utf16le_bom.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='utf-16')

-- utf16le / encoding='utf-16'
SELECT * FROM read_csv('utf16le.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='utf-16')

-- utf16be_bom / encoding='utf-16'
SELECT * FROM read_csv('utf16be_bom.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='utf-16')

-- latin1 / encoding='latin-1'
SELECT * FROM read_csv('latin1.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='latin-1')

-- cp1252 / encoding='latin-1'
SELECT * FROM read_csv('cp1252.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='latin-1')

-- cp1252 / encoding='utf-8'
SELECT * FROM read_csv('cp1252.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='utf-8')

-- utf16le_bom / encoding='utf-8'
SELECT * FROM read_csv('utf16le_bom.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='utf-8')

-- latin1 / encoding='utf-8'
SELECT * FROM read_csv('latin1.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='utf-8')

-- plain / encoding='utf-16'
SELECT * FROM read_csv('plain.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}, header=true, encoding='utf-16')

-- blank_one_column / header=true
SELECT * FROM read_csv('blank_one_column.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'name':'VARCHAR'}, header=true)

-- blank_one_column / header=true, strict_mode=false
SELECT * FROM read_csv('blank_one_column.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'name':'VARCHAR'}, header=true, strict_mode=false)

-- blank_one_column / header=false
SELECT * FROM read_csv('blank_one_column.csv', auto_detect=false, delim=',', quote='"', escape='"', columns={'name':'VARCHAR'}, header=false)
