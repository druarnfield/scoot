#!/bin/sh
# PROTOTYPE (#261): writes transcript/ and ui.html from the made-up history.
set -eu
cd "$(dirname "$0")"
out=transcript; tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
mkdir -p "$out"
go build -o "$tmp/status" .
t() { # file, then the arguments
  f=$1; shift
  { echo "\$ scoot status $*"; code=0; "$tmp/status" "$@" 2>&1 || code=$?; echo "exit $code"; } > "$out/$f"
}
t 01-layout-c-what-needs-a-look-first.txt -layout c &
t 02-layout-a-notes-under-each-row.txt -layout a &
t 03-layout-b-a-health-column.txt -layout b &
t 04-recent-runs.txt -runs &
t 05-one-pipeline-failing.txt -pipeline fact_orders &
t 06-one-pipeline-slow.txt -pipeline fact_invoices &
t 07-one-pipeline-loads-nothing-new.txt -pipeline fact_payments &
t 08-one-pipeline-too-little-history.txt -pipeline ref_regions &
t 09-one-pipeline-definition-changed.txt -pipeline fact_visits &
t 10-fresh-enough-yes.txt -check-fresh -select dim_customer,fact_visits,events_web &
t 11-fresh-enough-no.txt -check-fresh -select dim_customer,fact_orders,fact_payments,fact_shipments &
t 12-fresh-enough-no-limit.txt -check-fresh -select dim_customer,dim_product &
t 13-fresh-enough-limit-from-the-caller.txt -check-fresh -fresh-within 4h -select dim_customer,dim_product &
t 20-status.json -format json &
t 21-runs.json -runs -format json &
t 22-pipeline.json -pipeline fact_orders -format json -limit 4 &
GOGC=800 "$tmp/status" -usual > "$out/30-what-is-usual.txt" &
"$tmp/status" -ui-data > "$tmp/data.json" &
for l in a b c; do "$tmp/status" -layout $l > "$tmp/$l"; done
wait
sed -i '1d;$d' "$out"/2*.json
python3 - "$tmp" <<'PY'
import json, sys
t = sys.argv[1]
js = lambda v: json.dumps(v, separators=(",", ":")).replace("<", "\\u003c")
page = open("ui.template.html").read()
page = page.replace("/*DATA*/null", js(json.load(open(t + "/data.json"))))
page = page.replace("/*TEXT*/null", js({l: open(f"{t}/{l}").read() for l in "abc"}))
open("ui.html", "w").write(page)
PY
