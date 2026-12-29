#!/usr/bin/env bash
# Make the tutorial's data file: the first 500 sales orders of Microsoft's
# Adventure Works, as plain CSV, with Microsoft's licence text beside it.
#
#   scripts/adventure-works-extract.sh [folder]
#
# The folder is the project the files are for; the default is the tutorial's,
# docs/tutorials/first-csv-file. The extract goes to data/sales-orders.csv
# there and the licence to ADVENTURE-WORKS-LICENSE.txt, outside the folder the
# project's source lists. The script is run by hand when the extract is to be
# made again, and its two files are committed.
#
# Microsoft publishes the table SalesOrderHeader as a file of tabs with no
# header. Scoot reads a CSV file by its header, so this writes one, of the
# table's column names in lower case with underscores, and commas for the
# tabs. No value is changed.
set -euo pipefail

# The commit of microsoft/sql-server-samples the file is taken at, and the
# SHA-256 of the file there: another file would give other orders.
commit=b47eadc85277f72843647223cde53aa1b85ffcb8
sha256=cf637c7d58006ebbc13daf0b8ed6cf7f738165d298ae0b5479a59237429c1882
samples=https://raw.githubusercontent.com/microsoft/sql-server-samples/$commit
orders=500

header=sales_order_id,revision_number,order_date,due_date,ship_date,status,online_order_flag
header+=,sales_order_number,purchase_order_number,account_number,customer_id,sales_person_id
header+=,territory_id,bill_to_address_id,ship_to_address_id,ship_method_id,credit_card_id
header+=,credit_card_approval_code,currency_rate_id,sub_total,tax_amt,freight,total_due,comment
header+=,rowguid,modified_date

[[ $# -le 1 ]] || { echo "usage: adventure-works-extract.sh [folder]" >&2; exit 2; }
out=${1:-$(dirname "$0")/../docs/tutorials/first-csv-file}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

curl --fail --silent --show-error --location --output "$work/SalesOrderHeader.csv" \
	"$samples/samples/databases/adventure-works/oltp-install-script/SalesOrderHeader.csv"
curl --fail --silent --show-error --location --output "$work/license.txt" "$samples/license.txt"

got=$(sha256sum "$work/SalesOrderHeader.csv" | cut -d' ' -f1)
[[ $got == "$sha256" ]] || { echo "SalesOrderHeader.csv has the SHA-256 $got, and not $sha256" >&2; exit 1; }

# A value with a comma, a quote or a line break in it is quoted, as CSV has
# it. A record that has not the table's 26 columns stops the script.
head -n "$orders" "$work/SalesOrderHeader.csv" | awk -F'\t' -v header="$header" -v columns=26 '
	BEGIN { OFS = ","; print header }
	NF != columns { printf "record %d has %d fields, and not %d\n", NR, NF, columns > "/dev/stderr"; bad = 1; exit }
	{
		sub(/\r$/, "", $NF)
		for (i = 1; i <= NF; i++) {
			if ($i ~ /[,"\r]/) { gsub(/"/, "\"\"", $i); $i = "\"" $i "\"" }
		}
		$1 = $1
		print
	}
	END { if (bad) exit 1; if (NR != '"$orders"') { printf "%d orders, and not '"$orders"'\n", NR > "/dev/stderr"; exit 1 } }
' > "$work/sales-orders.csv"

mkdir -p "$out/data"
mv "$work/sales-orders.csv" "$out/data/sales-orders.csv"
# The licence as Microsoft publishes it, with its line ends made LF.
tr -d '\r' < "$work/license.txt" > "$out/ADVENTURE-WORKS-LICENSE.txt"
echo "wrote $out/data/sales-orders.csv ($orders orders) and $out/ADVENTURE-WORKS-LICENSE.txt"
