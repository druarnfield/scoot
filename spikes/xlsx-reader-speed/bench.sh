#!/bin/bash
# S is a scratch directory holding the built spike as $S/spike and the workbooks in $S/wb.
# runs every reader on every file, twice, one process at a time
cd ${S:-/tmp/xlsx-speed}/wb
for rep in 1 2; do
 for f in r1000 r10000 r100000 narrow1m r300000; do
  for r in excelize xlsxreader own-xml own-tok tealeg; do
   if [ $r = tealeg ] && [ $rep = 2 ] && [ $f = r300000 ]; then continue; fi
   echo "rep=$rep $(timeout 600 ${S:-/tmp/xlsx-speed}/spike read -reader $r $f.xlsx -date-cols 2,3 2>&1)"
  done
 done
done
