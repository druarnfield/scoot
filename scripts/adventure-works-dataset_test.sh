#!/usr/bin/env bash
# Tests scripts/adventure-works-dataset.sh with made-up tables and made-up
# servers: what it makes of Microsoft's files, that a second run changes
# nothing, what it sends to each server from nothing and when the server is
# loaded already, and that no address or password is printed or put on a
# command line. curl, uv, docker and ssh are stand-ins here, so it needs no
# network and no server: files.py, the restore and the loads themselves are
# proved by running the script (docs/maintainers/the-dataset.md).
# Run: scripts/adventure-works-dataset_test.sh
set -uo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fails=0
check() { # check DESCRIPTION GOT WANT
  if [ "$2" = "$3" ]; then echo "ok   $1"; else printf 'FAIL %s\n got: %s\nwant: %s\n' "$1" "$2" "$3"; fails=$((fails+1)); fi
}
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT

# The scripts, with a table list of two made-up tables in Microsoft's form.
mkdir -p "$T/scripts" "$T/served" "$T/bin" "$T/home/dev-servers"
cp "$root/scripts/adventure-works-dataset.sh" "$root/scripts/adventure-works-extract.sh" \
  "$root/scripts/dev-servers-sql.sh" "$root/scripts/dev-servers-harness.sh" "$T/scripts/"
cp -R "$root/scripts/adventure-works" "$T/scripts/"
printf '1\t2026-01-05 00:00:00.000\t\t2026-01-12 00:00:00.000\n2\t2026-01-05 00:00:00.000\tSaid "soon", twice\t2026-01-12 00:00:00.000\n3\t2026-01-06 00:00:00.000\t\t2026-01-13 09:30:00.500\n' >"$T/served/SalesOrderHeader.csv"
printf '7\tFrame, red\t.0000\n' >"$T/served/Product.csv"
printf 'the licence\r\n' >"$T/served/license.txt"
printf 'a backup' >"$T/served/AdventureWorks2022.bak"
sha() { sha256sum "$1" | cut -d' ' -f1; }
tables() { # tables SHA-OF-THE-ORDERS
  cat >"$T/scripts/adventure-works/tables.txt" <<E
table SalesOrderHeader sales_order_header $1 3 sales_order_id
  sales_order_id int
  order_date datetime
  comment text(128) order_comment
  modified_date datetime

table Product product $(sha "$T/served/Product.csv") 1 product_id
  product_id int
  name text(50)
  list_price money

backup AdventureWorks2022.bak $(sha "$T/served/AdventureWorks2022.bak")
E
}
tables "$(sha "$T/served/SalesOrderHeader.csv")"

cat >"$T/home/dev-servers/connection.env" <<'E'
SCOOT_DEV_SSH_USER=made-up-admin
SCOOT_DEV_TARGET_HOST=192.0.2.1
SCOOT_DEV_TARGET_PORT=1433
SCOOT_DEV_TARGET_USER=sa
SCOOT_DEV_TARGET_PASSWORD=target-secret
SCOOT_DEV_MSSQL_HOST=192.0.2.12
SCOOT_DEV_MSSQL_PORT=1433
SCOOT_DEV_MSSQL_USER=sa
SCOOT_DEV_MSSQL_PASSWORD=mssql-secret
SCOOT_DEV_ORACLE_HOST=192.0.2.3
SCOOT_DEV_ORACLE_PORT=1521
SCOOT_DEV_ORACLE_SERVICE_NAME=FREEPDB1
SCOOT_DEV_ORACLE_USER=system
SCOOT_DEV_ORACLE_PASSWORD=oracle-secret
E

# The stand-ins. Each writes its arguments to $T/calls, one line a call.
# curl serves the files of $T/served by the last part of the address.
cat >"$T/bin/curl" <<'E'
#!/usr/bin/env bash
echo "curl $*" >>"$T/calls"
while [ $# -gt 1 ]; do [ "$1" = --output ] && out=$2; shift; done
cp "$T/served/$(basename "$1")" "$out"
E
# uv stands for files.py: it makes one file in each folder.
cat >"$T/bin/uv" <<'E'
#!/usr/bin/env bash
echo "uv $*" >>"$T/calls"
for folder; do :; done
mkdir "$folder/parquet" "$folder/workbooks" && touch "$folder/parquet/product.parquet" "$folder/workbooks/report.xlsx"
E
# docker is the servers. sqlcmd answers with $T/mssql, and a restore leaves
# the database with three sales orders. sqlplus answers with $T/oracle, and
# SQL*Loader leaves each table it is given with all its rows. What is sent
# on standard input goes to $T/sent.
cat >"$T/bin/docker" <<'E'
#!/usr/bin/env bash
echo "docker $*" >>"$T/calls"
case "$*" in
  *sqlcmd*)
    echo "a line the image prints first" >&2
    sent=$(cat); printf '%s\n' "$sent" >>"$T/sent"
    case $sent in *RESTORE*) echo "orders 3" >"$T/mssql" ;; *) cat "$T/mssql" ;; esac ;;
  *sqlplus*)
    sent=$(cat); printf '%s\n' "$sent" | grep -v '^connect ' >>"$T/sent"
    [ -e "$T/oracle-down" ] && { echo "ORA-12514: no service at host 192.0.2.3"; exit 1; }
    case $sent in *count*) cat "$T/oracle" ;; esac ;;
  *sqlldr*)
    for name; do
      case $name in sales_order_header) echo "sales_order_header 3" >>"$T/oracle" ;; product) echo "product 1" >>"$T/oracle" ;; esac
    done ;;
esac
E
cat >"$T/bin/ssh" <<'E'
#!/usr/bin/env bash
echo "ssh $*" >>"$T/calls"
while [ $# -gt 0 ]; do [ "$1" = -F ] && cp "$2" "$T/ssh_config"; shift; done
cat >/dev/null
E
chmod +x "$T"/bin/*
export T
run() { HOME="$T/home" PATH="$T/bin:$PATH" "$T/scripts/adventure-works-dataset.sh" "$@"; }
calls() { grep -c "^$1" "$T/calls" 2>/dev/null || true; }

# --- files
out=$(run "$T/data" files 2>&1); check "files: the step succeeds" $? 0
check "a table is a CSV file with a header, commas for the tabs and a value with a comma or a quote quoted" \
  "$(cat "$T/data/tables/sales_order_header.csv")" \
  'sales_order_id,order_date,comment,modified_date
1,2026-01-05 00:00:00.000,,2026-01-12 00:00:00.000
2,2026-01-05 00:00:00.000,"Said ""soon"", twice",2026-01-12 00:00:00.000
3,2026-01-06 00:00:00.000,,2026-01-13 09:30:00.500'
check "every table has its file" "$(cat "$T/data/tables/product.csv")" 'product_id,name,list_price
7,"Frame, red",.0000'
check "the sales orders also go to one file for each order date" "$(cd "$T/data/sales-orders" && echo *)" \
  "sales-orders-2026-01-05.csv sales-orders-2026-01-06.csv"
check "each of those has the header and that day's orders" "$(cat "$T/data/sales-orders/sales-orders-2026-01-06.csv")" \
  'sales_order_id,order_date,comment,modified_date
3,2026-01-06 00:00:00.000,,2026-01-13 09:30:00.500'
check "the first day's file has both its orders" "$(wc -l <"$T/data/sales-orders/sales-orders-2026-01-05.csv")" 3
check "Microsoft's licence is beside them, with LF line ends" "$(od -c "$T/data/ADVENTURE-WORKS-LICENSE.txt" | head -1)" \
  "$(printf 'the licence\n' | od -c | head -1)"
check "files.py is given the table list and the folder" "$(grep '^uv' "$T/calls")" \
  "uv run --quiet $T/scripts/adventure-works/files.py $T/scripts/adventure-works/tables.txt $T/data"
check "the step says what it made" "$out" \
  "files: made in $T/data: tables/ (2 CSV files), sales-orders/ (2 CSV files), parquet/ (1 files), workbooks/ (1 files)"
check "the files step asks no server anything" "$(calls docker)$(calls ssh)" "00"

before=$(cd "$T/data" && find . -type f -printf '%p %T@\n' | sort; cat "$T/calls")
out=$(run "$T/data" files 2>&1)
check "a second run says the files are made" "$out" "files: already made in $T/data"
check "and fetches nothing and changes no file" "$(cd "$T/data" && find . -type f -printf '%p %T@\n' | sort; cat "$T/calls")" "$before"

tables 0000000000000000000000000000000000000000000000000000000000000000
out=$(run "$T/other" files 2>&1); check "a file that has not its SHA-256 stops the script" $? 1
check "naming the file and both hashes" "$out" \
  "SalesOrderHeader.csv has the SHA-256 $(sha "$T/served/SalesOrderHeader.csv"), and not 0000000000000000000000000000000000000000000000000000000000000000"
check "and nothing is made of it" "$(ls "$T/other")" "microsoft"
tables "$(sha "$T/served/SalesOrderHeader.csv")"

out=$(run "$root/a-dataset-here" files 2>&1); check "a folder inside a git repository is refused" $? 2
check "in these words" "$out" "$root/a-dataset-here is inside a git repository: the dataset is not committed, so give a folder outside one"
check "and is not made" "$([ -e "$root/a-dataset-here" ] && echo there || echo absent)" absent
run "$T/data" target >/dev/null 2>&1; check "a step that is not one of the three is a usage error" $? 2

# --- mssql
: >"$T/calls"; : >"$T/sent"
echo absent >"$T/mssql"
out=$(run "$T/data" mssql 2>&1); check "mssql from nothing: the step succeeds" $? 0
check "it says what it restored" "$out" "mssql: restored the database AdventureWorks2022, with its 3 sales orders"
check "the backup is fetched against its SHA-256" "$(cat "$T/data/microsoft/AdventureWorks2022.bak")" "a backup"
check "it goes to the server over ssh, and is deleted there after the restore" "$(grep '^ssh' "$T/calls" | sed 's|-F [^ ]*|-F FILE|')" \
  'ssh -F FILE mssql cat > /tmp/AdventureWorks2022.bak && chmod 644 /tmp/AdventureWorks2022.bak
ssh -F FILE mssql rm -f /tmp/AdventureWorks2022.bak'
check "ssh reads the address and the account from a file" "$(sed -n '1,3p' "$T/ssh_config")" 'Host mssql
  HostName 192.0.2.12
  User made-up-admin'
check "the server is told to restore it" "$(grep -c "RESTORE DATABASE AdventureWorks2022 FROM DISK = N''/tmp/AdventureWorks2022.bak''" "$T/sent")" 1

: >"$T/calls"; : >"$T/sent"
out=$(run "$T/data" mssql 2>&1)
check "a second run says the database is there" "$out" "mssql: the database AdventureWorks2022 is already there, with its 3 sales orders"
check "and fetches, sends and restores nothing" "$(calls curl)$(calls ssh)$(grep -c RESTORE "$T/sent")" "000"

# --- oracle
: >"$T/calls"; : >"$T/sent"
echo "product 1" >"$T/oracle"
out=$(run "$T/data" oracle 2>&1); check "oracle with one table of two: the step succeeds" $? 0
check "it makes and loads the table that has not its rows, and says so" "$out" \
  "oracle: made and loaded in the schema ADVENTUREWORKS: sales_order_header"
check "the table is made with Oracle's types, a reserved word renamed, and its key" \
  "$(sed -n '/^create table/,/^);/p' "$T/sent")" \
  'create table ADVENTUREWORKS.SALES_ORDER_HEADER (
  SALES_ORDER_ID NUMBER(10),
  ORDER_DATE TIMESTAMP(3),
  ORDER_COMMENT VARCHAR2(128 CHAR),
  MODIFIED_DATE TIMESTAMP(3),
  constraint SALES_ORDER_HEADER_PK primary key (SALES_ORDER_ID)
);'
check "the table that has its rows is left alone" "$(grep -c -i 'PRODUCT (' "$T/sent")" 0
check "SQL*Loader is given that table alone, and the files read-only" \
  "$(tr '\n' ' ' <"$T/calls" | grep -c -- "--volume $T/data/tables:/tables:ro .* bash sales_order_header docker ")" 1

: >"$T/calls"; : >"$T/sent"
out=$(run "$T/data" oracle 2>&1)
check "a second run says every table is there" "$out" "oracle: the schema ADVENTUREWORKS already has every table, with all its rows"
check "and makes and loads nothing" "$(grep -c -i 'create \|drop ' "$T/sent")$(grep -c sqlldr "$T/calls")" "00"

touch "$T/oracle-down"
out=$(run "$T/data" oracle 2>&1); check "a server that does not answer stops the script" $? 1
check "and its address is not in what is printed" "$out" 'oracle: the server refused what it was sent, or did not answer:
ORA-12514: no service at host oracle'
rm "$T/oracle-down"

# --- nothing of the servers is printed or on a command line
: >"$T/calls"; : >"$T/sent"
echo absent >"$T/mssql"; : >"$T/oracle"
out=$(run "$T/data" 2>&1); check "all three steps, with no step named" $? 0
secrets='192\.0\.2\.\|made-up-admin\|secret'
check "no address, account or password is printed" "$(grep -c "$secrets" <<<"$out")" 0
check "none is on a command line" "$(grep -c "$secrets" "$T/calls")" 0
check "none is in the SQL sent" "$(grep -c "$secrets" "$T/sent")" 0

[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
