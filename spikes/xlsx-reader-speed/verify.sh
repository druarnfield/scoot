#!/bin/bash
# S is a scratch directory holding the built spike as $S/spike and the workbooks in $S/wb.
cd ${S:-/tmp/xlsx-speed}/wb
for f in r1000 r10000 r100000 narrow1m r300000; do
 for r in excelize xlsxreader own-xml own-tok tealeg; do
  if [ $r = tealeg ] && [ $f = r300000 ]; then continue; fi
  ${S:-/tmp/xlsx-speed}/spike read -reader $r -dump ${S:-/tmp/xlsx-speed}/dump/$f.$r.tsv $f.xlsx >/dev/null || echo "$f $r FAILED"
 done
 for r in xlsxreader own-xml own-tok tealeg; do
  [ -f ${S:-/tmp/xlsx-speed}/dump/$f.$r.tsv ] || continue
  echo "$f $r: $(paste ${S:-/tmp/xlsx-speed}/dump/$f.excelize.tsv ${S:-/tmp/xlsx-speed}/dump/$f.$r.tsv | awk -F'\t' '{ if ($1==$4 && $2==$5 && $3==$6) same++; else { diff++; c[$2]++; if ($1!=$4||$2!=$5) pos++ } } END { printf "lines %d same %d differ %d (position %d)", NR, same, diff, pos; for (k in c) printf " col%s=%d", k, c[k] }') lines_excelize=$(wc -l < ${S:-/tmp/xlsx-speed}/dump/$f.excelize.tsv) lines_reader=$(wc -l < ${S:-/tmp/xlsx-speed}/dump/$f.$r.tsv)"
 done
done
for rep in 1 2; do for m in excelize-meta; do echo "rep=$rep $(${S:-/tmp/xlsx-speed}/spike read -reader $m r300000.xlsx)"; done; done
echo "tables(100k): $(timeout 600 ${S:-/tmp/xlsx-speed}/spike read -reader excelize-meta-tables r100000.xlsx)"
