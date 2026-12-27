#!/usr/bin/env python3
"""Writes the small CSV files a*.sql read into ./files. Every name and value is made up."""
import os

os.chdir(os.path.dirname(os.path.abspath(__file__)))
os.makedirs("files", exist_ok=True)
H = b"id,name,amount\n"


def w(name, data):
    with open("files/" + name, "wb") as f:
        f.write(data)


w("plain.csv", H + b"1,a,10\n2,b,20\n")
w("reordered.csv", b"amount,id,name\n10,1,a\n20,2,b\n")
w("wider.csv", b"id,name,amount,extra\n1,a,10,x\n2,b,20,y\n")
w("narrower.csv", b"id,name\n1,a\n2,b\n")
w("dupnames.csv", b"id,name,name\n1,a,b\n")
w("quotedheader.csv", b'"id","full, name","two\nlines"," padded "\n1,a,10,x\n')
w("emptyheader.csv", b"id,,amount\n1,a,10\n")
w("headeronly.csv", H)
w("empty.csv", b"")
w("preamble.csv", b"Report title\nMade up, by nobody\n" + H + b"1,a,10\n")
w("bom.csv", b"\xef\xbb\xbf" + H + b"1,a,10\n")
w("bom_quoted.csv", b'\xef\xbb\xbf"id","name","amount"\n"1","a","10"\n')
w("bom_noheader.csv", b"\xef\xbb\xbf1,a,10\n2,b,20\n")
w("crlf.csv", b"id,name,amount\r\n1,a,10\r\n2,b,20\r\n")
w("cr.csv", b"id,name,amount\r1,a,10\r2,b,20\r")
w("mixed_lf_first.csv", b"id,name,amount\n1,a,10\r\n2,b,20\n3,c,30\r\n")
w("mixed_crlf_first.csv", b"id,name,amount\r\n1,a,10\n2,b,20\r\n3,c,30\n")
w("quoted_newline.csv", H + b'1,"two\nlines",10\n2,"three\r\nmore\nlines",20\n3,c,30\n')
w("quoted_newline_crlf.csv", b'id,name,amount\r\n1,"two\nlines",10\r\n2,"two\r\nlines",20\r\n')
w("quoted_delim.csv", H + b'1,"a, b",10\n2,"say ""hi""",20\n')
w("no_final_newline.csv", H + b"1,a,10\n2,b,20")
w("blank_middle.csv", H + b"1,a,10\n\n2,b,20\n")
w("blank_end.csv", H + b"1,a,10\n2,b,20\n\n\n")
w("blank_one_column.csv", b"name\na\n\nb\n\n")
w("blank_spaces.csv", H + b"1,a,10\n   \n2,b,20\n")
# In each of these the offending row starts on line 4 of the file.
w("too_many.csv", H + b"1,a,10\n2,b,20\n3,c,30,99\n4,d,40\n")
w("too_many_empty.csv", H + b"1,a,10\n2,b,20\n3,c,30,\n4,d,40\n")
w("too_few.csv", H + b"1,a,10\n2,b,20\n3,c\n4,d,40\n")
w("unterminated.csv", H + b'1,a,10\n2,b,20\n3,"c,30\n4,d,40\n5,e,50\n')
w("stray_quote.csv", H + b'1,a,10\n2,b,20\n3,"c"x,30\n4,d,40\n')
w("inner_quote.csv", H + b'1,a,10\n2,b,20\n3,5" pipe,30\n4,d,40\n')
w("bad_utf8.csv", H + b"1,a,10\n2,b,20\n3,c\xff,30\n4,d,40\n")
w("nul_byte.csv", H + b"1,a,10\n2,b\x00b,20\n")
# The offending row is the third record and starts on line 5: a quoted break is above it.
w("too_many_after_break.csv", H + b'1,"a\nb",10\n2,b,20\n3,c,30,99\n')
text = "id,name,amount\n1,caf\u00e9,10\n2,\u0142\u00f3d\u017a,20\n"
w("utf16le_bom.csv", b"\xff\xfe" + text.encode("utf-16-le"))
w("utf16le.csv", text.encode("utf-16-le"))
w("utf16be_bom.csv", b"\xfe\xff" + text.encode("utf-16-be"))
w("latin1.csv", "id,name,amount\n1,caf\u00e9,10\n2,na\u00efve,20\n".encode("latin-1"))
w("cp1252.csv", "id,name,amount\n1,\u20ac5 \u201cquoted\u201d,10\n".encode("cp1252"))
w("empties.csv", b'a,b,c\nx,,y\nx,"",y\nx,NA,y\nx,"NA",y\nx, ,y\nx," ",y\n')
w("spaces.csv", b'a,b,c\n x , y ,z \n" x "," y ","z "\nx, "y" ,z\n')
w("formats.csv", b"id,uk,iso,stamp,amount,flag\n"
  b'1,03/01/2026,2026-01-03,03/01/2026 14:05,"1.234,50",Y\n'
  b'2,31/12/2025,2025-12-31,31/12/2025 00:00,"-7,25",N\n'
  b'3,13/13/2026,2026-13-13,nonsense,"12,3x",maybe\n')
w("header_wider.csv", b"id,name,amount,extra\n1,a,10\n2,b,20\n")
w("wider_by_three.csv", H + b"1,a,10,x,y,z\n")
w("two_extra_empty.csv", H + b"1,a,10\n2,b,20,,\n")
w("extra_quoted_empty.csv", H + b'1,a,10\n2,b,20,""\n')
w("bad_after_blank.csv", H + b"1,a,10\n\n\n2,b,20\n3,c,30,99\n")  # the bad row is on line 6
w("bad_after_preamble.csv", b"Report title\nMade up\n" + H + b"1,a,10\n2,b,20,99\n")  # on line 5
w("bad_utf8_after_break.csv", H + b'1,"a\nb",10\n2,b,20\n3,c\xff,30\n')  # on line 5
w("bad_utf8_after_accent.csv", H + b"1,caf\xc3\xa9,10\n2,b\xff,20\n")  # on line 3
w("quote_pairs_off.csv", H + b'1,a,10\n2,"b,20\n3,c",30\n4,d,40\n')
w("quote_reopened.csv", H + b'1,a,10\n2,"b,20\n3,"c",30\n4,d,40\n')  # opened on line 3
w("utf8_accent.csv", H + "1,caf\u00e9,10\n".encode())
w("long_unterminated.csv", H + b'1,"a,10\n' + b"".join(b"%d,name,%d\n" % (i, i) for i in range(2, 400001)))
w("casts.csv", b"k,v\na,1\nb,oops\nc,3\n")
w("cast_fraction.csv", b"k,v\na,1.6\n")
w("cast_empty.csv", b"k,v\na,1\nb,\nc,NA\n")
w("cast_date.csv", b"k,v\na,03/01/2026\n")
w("cast_loose.csv", b"k,v\nspaces, 12 \nexponent,1e3\nunderscore,1_000\nhex,0x10\n")
