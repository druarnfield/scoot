#!/usr/bin/env python3
"""Writes a3.sql: empty values, null words and spaces, read as text with the sniffer off."""
base = "auto_detect=false, delim=',', quote='\"', escape='\"', header=true, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'}"
opts = ["", "nullstr='NA'", "nullstr=['NA','']", "nullstr=''", "allow_quoted_nulls=false", "nullstr='', allow_quoted_nulls=false",
        "nullstr='NA', allow_quoted_nulls=false", "nullstr=['NA',''], allow_quoted_nulls=false", "force_not_null=['b']",
        "force_not_null=['b'], nullstr='NA'", "strict_mode=false", "nullstr='NA', null_padding=true"]
out = [f"-- empties.csv: rows are nothing, \"\", NA, \"NA\", a space, a quoted space / {o or 'no option'}\n"
       f"SELECT b FROM read_csv('empties.csv', {base}{', ' if o else ''}{o})\n" for o in opts]
for o in ["", ", strict_mode=false"]:
    out.append(f"-- spaces.csv{o}\nSELECT * FROM read_csv('spaces.csv', {base}{o})\n")
open("a3.sql", "w").write("\n".join(out))
