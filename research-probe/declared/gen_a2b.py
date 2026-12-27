#!/usr/bin/env python3
"""Writes a2b.sql: the follow-ups to a2.sql, on line numbers and on what is accepted in silence."""
C3 = "columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}"
D = "auto_detect=false, delim=',', quote='\"', escape='\"', " + C3
q = lambda t, f, o, s="*": f"-- {t}\nSELECT {s} FROM read_csv('{f}.csv', {D}, {o})\n"
out = [q(f"{f} / {o}", f, o) for f, o in [
    ("crlf", r"header=false, new_line='\n'"), ("mixed_lf_first", r"header=false, new_line='\r\n'"),
    ("mixed_crlf_first", r"header=false, new_line='\n'"),
    ("utf16be_bom", "header=false, encoding='utf-16'"), ("utf8_accent", "header=true, encoding='latin-1'"),
    ("header_wider", "header=true"), ("wider_by_three", "header=true"), ("two_extra_empty", "header=true"),
    ("extra_quoted_empty", "header=true"), ("bad_after_blank", "header=true"), ("bad_after_preamble", "header=true, skip=2"),
    ("bad_utf8_after_break", "header=true"), ("bad_utf8_after_accent", "header=true"), ("quote_pairs_off", "header=true"),
    ("quote_reopened", "header=true"), ("quote_reopened", "header=true, strict_mode=false")]]
out += [q("long_unterminated / header=true", "long_unterminated", "header=true", "count(*), max(length(name))"),
        q("long_unterminated / header=true, strict_mode=false", "long_unterminated", "header=true, strict_mode=false", "count(*), max(length(name))")]
b = "auto_detect=false, delim=',', quote='\"', escape='\"', columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}"
for o in ["header=true, force_not_null=['a','b','c']", "header=true, null_padding=true, force_not_null=['b']", "header=false, force_not_null=['b']"]:
    out.append(f"-- empties / {o}\nSELECT * FROM read_csv('empties.csv', {b}, {o})\n")
cols = ",".join(f"'c{i}':'VARCHAR'" for i in range(1, 2001))
out.append("-- header read with 2,000 columns declared and padded\nSELECT c1, c2, c3, c4, c2000 FROM read_csv('quotedheader.csv', auto_detect=false, delim=',', quote='\"', escape='\"', header=false, null_padding=true, parallel=false, columns={" + cols + "}) LIMIT 1\n")
out.append("-- files with a different line ending in one read\nSELECT * FROM read_csv(['plain.csv','crlf.csv'], " + D + ", header=true, filename=true)\n")
open("a2b.sql", "w").write("\n".join(out))
