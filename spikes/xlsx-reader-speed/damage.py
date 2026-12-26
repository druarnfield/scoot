# Makes the three damaged copies of r10000.xlsx read in the findings:
# flipped.xlsx (64 bytes inverted inside the compressed sheet), cutxml.xlsx
# (a whole zip whose sheet XML stops halfway, mid-tag) and cutrow.xlsx (the
# sheet XML stops just after a </row>). Run in the directory holding
# r10000.xlsx: python3 damage.py
import os, zipfile
os.makedirs('dmg', exist_ok=True)
b = bytearray(open('r10000.xlsx', 'rb').read())
for i in range(1000000, 1000064):
    b[i] ^= 0xFF
open('dmg/flipped.xlsx', 'wb').write(b)
for name, cut in (('cutxml', lambda d: d[:len(d)//2]),
                  ('cutrow', lambda d: d[:d.find(b'</row>', len(d)//2)+6])):
    zi = zipfile.ZipFile('r10000.xlsx')
    zo = zipfile.ZipFile(f'dmg/{name}.xlsx', 'w', zipfile.ZIP_DEFLATED)
    for i in zi.infolist():
        d = zi.read(i.filename)
        if i.filename == 'xl/worksheets/sheet1.xml':
            d = cut(d)
        zo.writestr(i.filename, d)
    zo.close()
