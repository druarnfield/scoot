#!/usr/bin/env bash
# Makes the big files in the directory given and times the reads over them,
# each way of reading in a process of its own so that peak memory is its own.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); dir=$1; mkdir -p "$dir"
(cd "$here" && python3 gen_big.py)
go build -C "$here" -o "$dir/declared" .
[ -f "$dir/breaks.csv.gz" ] || "$dir/declared" -time "$here/big.sql" "$dir"
if [ ! -f "$dir/late_break.csv" ]; then
  (cat "$dir/rn.csv"; printf '3000001,x,1,1\n3000002,y,1\n') > "$dir/late_long.csv"
  (cat "$dir/rn.csv"; printf '3000001,x\xff,1\n3000002,y,1\n') > "$dir/late_utf8.csv"
  (head -n 1500000 "$dir/rn.csv"; printf '1500000,x,1\r\n'; tail -n +1500002 "$dir/rn.csv") > "$dir/late_crlf.csv"
  (cat "$dir/breaks.csv"; printf '3000001,x,1,1\n') > "$dir/late_break.csv"
fi
"$dir/declared" "$here/a2c.sql" "$dir"
"$dir/declared" -time "$here/a1c.sql" "$dir"
uptime
for f in wide.csv wide_bad.csv; do for way in typed inline staged reread; do
  "$dir/declared" -time -only "$way $f" "$here/a4.sql" "$dir"
done; done
for part in "text only" "text and row_number" "text and a seq" "text and a file" "typed and row" "text, then rowid"; do
  "$dir/declared" -time -only "part $part" "$here/a4.sql" "$dir"
done
uptime
for i in 1 2 3; do "$dir/declared" -time "$here/a5.sql" "$dir"; done
uptime
