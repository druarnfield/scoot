#!/usr/bin/env python3
"""Writes a2.sql: every odd file read under four modes with the sniffer off."""
C3 = "columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}"
D = "auto_detect=false, delim=',', quote='\"', escape='\"', " + C3
modes = [("header=true", "header=true"),
         ("header=true, strict_mode=false", "header=true, strict_mode=false"),
         ("header=false", "header=false")]
files = """bom bom_quoted bom_noheader crlf cr mixed_lf_first mixed_crlf_first quoted_newline
quoted_newline_crlf quoted_delim no_final_newline blank_middle blank_end blank_spaces too_many
too_many_empty too_few unterminated stray_quote inner_quote bad_utf8 nul_byte too_many_after_break
headeronly empty""".split()
out = []
for f in files:
    for title, m in modes:
        out.append(f"-- {f} / {title}\nSELECT * FROM read_csv('{f}.csv', {D}, {m})\n")
    if f in ("crlf", "mixed_lf_first", "mixed_crlf_first", "cr"):
        for nl in (r"\n", r"\r\n", r"\r"):
            out.append(f"-- {f} / header=true, new_line='{nl}'\nSELECT * FROM read_csv('{f}.csv', {D}, header=true, new_line='{nl}')\n")
for f, e in (("utf16le_bom", "utf-16"), ("utf16le", "utf-16"), ("utf16be_bom", "utf-16"), ("latin1", "latin-1"),
             ("cp1252", "latin-1"), ("cp1252", "utf-8"), ("utf16le_bom", "utf-8"), ("latin1", "utf-8"), ("plain", "utf-16")):
    out.append(f"-- {f} / encoding='{e}'\nSELECT * FROM read_csv('{f}.csv', {D}, header=true, encoding='{e}')\n")
for m in ("header=true", "header=true, strict_mode=false", "header=false"):
    out.append(f"-- blank_one_column / {m}\nSELECT * FROM read_csv('blank_one_column.csv', auto_detect=false, delim=',', quote='\"', escape='\"', columns={{'name':'VARCHAR'}}, {m})\n")
open("a2.sql", "w").write("\n".join(out))
