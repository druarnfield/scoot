#!/usr/bin/env bash
# Make the dataset of the how-to guides, Microsoft's Adventure Works, in every
# form the pages read: files on this machine, a database on the SQL Server
# source of the dev servers, and tables in their Oracle source.
#
#   scripts/adventure-works-dataset.sh FOLDER [files] [mssql] [oracle]
#
# With no step named it does all three. FOLDER is outside the repository:
# nothing the script fetches or makes is committed.
#
#   files   fetches the tables of scripts/adventure-works/tables.txt as
#           Microsoft publishes them, each against its SHA-256, and makes in
#           FOLDER: tables/ (each as a CSV file with a header), sales-orders/
#           (the sales orders as one CSV file for each order date), parquet/
#           (each as a Parquet file) and workbooks/ (reports laid out as a
#           person lays one out, one of them encrypted).
#   mssql   restores Microsoft's backup AdventureWorks2022.bak on the server
#           `mssql`, as the database AdventureWorks2022.
#   oracle  makes the tables in the schema ADVENTUREWORKS of the server
#           `oracle` and loads them from FOLDER/tables.
#
# A step that finds its work done does nothing: a second run changes nothing.
# `files` is done when FOLDER/.files-made names this commit of Microsoft's
# repository and these scripts; `mssql` when the database has every sales
# order; `oracle` for each table that has all its rows.
#
# The servers are those of docs/agents/dev-servers.md, and must be running:
# starting one needs the owner's yes. Their addresses and passwords are read
# from ~/dev-servers/connection.env by scripts/dev-servers-sql.sh and
# scripts/dev-servers-harness.sh, and are in nothing this prints, on no
# command line and in no file it makes. They are the only servers it is for:
# `mssql` replaces a database of that name, whatever it holds and whatever
# state it is in, and `oracle` drops a table of the schema that has not all
# its rows. With DEV_SERVERS_ENV set, a step for a server is refused: the
# harness would read the file it names and dev-servers-sql.sh would not, so
# that ssh and SQL*Loader went to one set of servers and sqlcmd and sqlplus to
# another, with the wrong addresses hidden in what is printed.
#
# Needs curl, awk and sha256sum; for `files`, uv (it fetches the Python
# packages scripts/adventure-works/files.py names); for `mssql`, ssh to the
# server with the dev machine's key, and docker; for `oracle`, docker.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
lib=$here/adventure-works
tables=$lib/tables.txt

# The commit of microsoft/sql-server-samples is the one the tutorial's extract
# is taken at, so that both hold the same orders.
commit=$(sed -n 's/^commit=//p' "$here/adventure-works-extract.sh")
[[ $commit =~ ^[0-9a-f]{40}$ ]] || { echo "no commit in scripts/adventure-works-extract.sh" >&2; exit 1; }
samples=https://raw.githubusercontent.com/microsoft/sql-server-samples/$commit
# Microsoft publishes the backup as a file of the release `adventureworks`,
# which no commit pins: its SHA-256 is in tables.txt.
release=https://github.com/microsoft/sql-server-samples/releases/download/adventureworks
database=AdventureWorks2022
schema=ADVENTUREWORKS
oracle_image=container-registry.oracle.com/database/free:latest

usage() { sed -n '5,7p' "$0" | sed 's/^# \{0,3\}//' >&2; exit 2; }
[[ $# -ge 1 && $1 != -* ]] || usage
# The folder may not exist yet: the nearest folder above it that does says
# whether it would be inside a repository.
above=$1
until [[ -d $above ]]; do above=$(dirname "$above"); done
if git -C "$above" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
	echo "$1 is inside a git repository: the dataset is not committed, so give a folder outside one" >&2
	exit 2
fi
mkdir -p "$1"
dir=$(cd "$1" && pwd)
shift
[[ $# -gt 0 ]] || set -- files mssql oracle
for step in "$@"; do
	case $step in files|mssql|oracle) ;; *) usage ;; esac
done
for step in "$@"; do
	if [[ $step != files && -n ${DEV_SERVERS_ENV:-} ]]; then
		echo "DEV_SERVERS_ENV is set: the steps mssql and oracle read ~/dev-servers/connection.env and nothing else, so unset it" >&2
		exit 2
	fi
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The lines of tables.txt that begin `table`, as: FILE NAME SHA-256 ROWS KEY.
table_lines() { awk '$1 == "table" { print $2, $3, $4, $5, $6 }' "$tables"; }
# The columns of one table, comma-separated, as the CSV files name them.
header_of() {
	awk -v name="$1" '
		$1 == "table" { on = ($3 == name); next }
		$1 == "backup" { on = 0; next }
		on && NF >= 2 && $1 !~ /^#/ { line = line (line == "" ? "" : ",") $1 }
		END { print line }' "$tables"
}

# fetch URL FILE SHA-256: FILE is left alone when it already has the hash.
fetch() {
	local url=$1 file=$2 want=$3 got
	if [[ -f $file ]] && [[ $(sha256sum "$file" | cut -d' ' -f1) == "$want" ]]; then return; fi
	curl --fail --silent --show-error --location --output "$file.part" "$url"
	got=$(sha256sum "$file.part" | cut -d' ' -f1)
	[[ $got == "$want" ]] || { rm -f "$file.part"; echo "$(basename "$file") has the SHA-256 $got, and not $want" >&2; exit 1; }
	mv "$file.part" "$file"
}

# What `files` was made from: another commit, table list or script makes them
# again.
files_stamp() {
	{ echo "$commit"; cat "$tables" "$lib/files.py" "${BASH_SOURCE[0]}"; } | sha256sum | cut -d' ' -f1
}

step_files() {
	local stamp file name sha rows header
	stamp=$(files_stamp)
	if [[ -f $dir/.files-made && $(cat "$dir/.files-made") == "$stamp" ]]; then
		echo "files: already made in $dir"
		return
	fi
	rm -f "$dir/.files-made"
	mkdir -p "$dir/microsoft"
	while read -r file name sha rows _; do
		fetch "$samples/samples/databases/adventure-works/oltp-install-script/$file.csv" "$dir/microsoft/$file.csv" "$sha"
	done < <(table_lines)
	curl --fail --silent --show-error --location --output "$work/license.txt" "$samples/license.txt"
	# The licence as Microsoft publishes it, with its line ends made LF.
	tr -d '\r' < "$work/license.txt" > "$dir/ADVENTURE-WORKS-LICENSE.txt"

	# Microsoft publishes each table as a file of tabs with no header. Scoot
	# reads a CSV file by its header, so each gets one, and commas for the tabs.
	# A value with a comma, a quote or a line break in it is quoted, as CSV has
	# it. No value is changed. A record that has not the table's columns, or a
	# file that has not the table's rows, stops the script.
	rm -rf "$work/tables" "$work/sales-orders"
	mkdir -p "$work/tables" "$work/sales-orders"
	while read -r file name sha rows _; do
		header=$(header_of "$name")
		awk -F'\t' -v header="$header" -v rows="$rows" -v name="$name" -v daily="$work/sales-orders" '
			BEGIN {
				OFS = ","; print header
				columns = split(header, names, ",")
				# The sales orders also go to one file for each order date.
				if (name == "sales_order_header") for (i = 1; i <= columns; i++) if (names[i] == "order_date") day_column = i
			}
			NF != columns { printf "%s: record %d has %d fields, and not %d\n", name, NR, NF, columns > "/dev/stderr"; bad = 1; exit }
			{
				sub(/\r$/, "", $NF)
				day = day_column ? substr($day_column, 1, 10) : ""
				for (i = 1; i <= NF; i++) {
					if ($i ~ /[,"\r]/) { gsub(/"/, "\"\"", $i); $i = "\"" $i "\"" }
				}
				$1 = $1
				print
				if (day_column) {
					if (day !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]$/) {
						printf "%s: record %d has the order date %s\n", name, NR, day > "/dev/stderr"; bad = 1; exit
					}
					out = daily "/sales-orders-" day ".csv"
					if (out != open) { if (open != "") close(open); open = out }
					if (!(day in seen)) { seen[day] = 1; print header >> out }
					print >> out
				}
			}
			END {
				if (bad) exit 1
				if (NR != rows) { printf "%s: %d rows, and not %d\n", name, NR, rows > "/dev/stderr"; exit 1 }
			}
		' "$dir/microsoft/$file.csv" > "$work/tables/$name.csv"
	done < <(table_lines)

	rm -rf "$dir/tables" "$dir/sales-orders" "$dir/parquet" "$dir/workbooks"
	mv "$work/tables" "$dir/tables"
	mv "$work/sales-orders" "$dir/sales-orders"
	# The forms the dataset lacks: Parquet files and workbooks.
	uv run --quiet "$lib/files.py" "$tables" "$dir"
	echo "$stamp" > "$dir/.files-made"
	echo "files: made in $dir: tables/ ($(find "$dir/tables" -name '*.csv' | wc -l) CSV files), sales-orders/ ($(find "$dir/sales-orders" -name '*.csv' | wc -l) CSV files), parquet/ ($(find "$dir/parquet" -name '*.parquet' | wc -l) files), workbooks/ ($(find "$dir/workbooks" -name '*.xlsx' | wc -l) files)"
}

# How many sales orders the table list says there are.
orders_wanted() { awk '$1 == "table" && $3 == "sales_order_header" { print $5 }' "$tables"; }

# Runs SQL on a dev server. What comes back goes through the harness, which
# hides an address or a password in it: a failed connection names its host.
sql() { "$here/dev-servers-harness.sh" "$here/dev-servers-sql.sh" "$@"; }
# ask SERVER [FLAG...]: what the server printed, or the script's end with it.
ask() {
	local server=$1 out
	shift
	out=$(sql "$server" "$@") || { printf '%s: the server refused what it was sent, or did not answer:\n%s\n' "$server" "$out" >&2; exit 1; }
	printf '%s\n' "$out" | tr -d '\r'
}

# `absent`, `orders N` or `unreadable`: what the SQL Server source holds of the
# database. `unreadable` is a database of the name whose orders cannot be
# counted: one that is not online, as a restore that was cut off leaves it
# (RESTORING), or one that has no such table. Counting either is an error,
# which would end the step before the restore that replaces it.
mssql_state() {
	ask mssql -h -1 -W <<-SQL | awk '$0 == "absent" || $0 == "unreadable" || /^orders [0-9]+$/ { print; exit }'
		SET NOCOUNT ON;
		IF DB_ID('$database') IS NULL SELECT 'absent'
		ELSE IF (SELECT state_desc FROM sys.databases WHERE name = '$database') <> 'ONLINE' SELECT 'unreadable'
		ELSE IF OBJECT_ID('$database.Sales.SalesOrderHeader', 'U') IS NULL SELECT 'unreadable'
		ELSE EXEC('SELECT ''orders '' + CAST(COUNT(*) AS varchar(20)) FROM $database.Sales.SalesOrderHeader');
	SQL
}

# on_server COMMAND: runs it on the server `mssql` over SSH, through the
# harness, which hides the address and the account in what ssh prints. ssh
# reads both from a named pipe: neither is on a command line or in a file. It
# keeps the host key where the user's ssh keeps its own, under a hash of the
# address. A server built again has a new key, which ssh refuses until the
# line of the old one, which its message names, is taken out of that file.
on_server() {
	# shellcheck disable=SC2016 # the inner shell expands them, from the harness's environment
	"$here/dev-servers-harness.sh" bash -c '
		mkfifo -m 600 "$1" || exit 1
		printf "Host mssql\n  HostName %s\n  User %s\n  BatchMode yes\n  StrictHostKeyChecking accept-new\n  HashKnownHosts yes\n  LogLevel ERROR\n" \
			"$SCOOT_DEV_MSSQL_HOST" "$SCOOT_DEV_SSH_USER" > "$1" &
		ssh -F "$1" mssql "$2"
		status=$?
		# An ssh that did not start has read nothing, and the writer waits still.
		kill $! 2>/dev/null
		rm -f "$1"
		exit $status
	' bash "$work/ssh-config.$BASHPID" "$1"
}

step_mssql() {
	local want state backup_sha restore failed=
	want="orders $(orders_wanted)"
	state=$(mssql_state)
	if [[ $state == "$want" ]]; then
		echo "mssql: the database $database is already there, with its $(orders_wanted) sales orders"
		return
	fi
	backup_sha=$(awk '$1 == "backup" { print $3 }' "$tables")
	mkdir -p "$dir/microsoft"
	fetch "$release/$database.bak" "$dir/microsoft/$database.bak" "$backup_sha"

	# SQL Server restores from a file on its own machine: the backup goes to
	# /tmp there over SSH, and is deleted whether or not the restore succeeded.
	on_server "cat > /tmp/$database.bak && chmod 644 /tmp/$database.bak" < "$dir/microsoft/$database.bak" || {
		on_server "rm -f /tmp/$database.bak" </dev/null >/dev/null 2>&1 || true
		echo "mssql: the backup did not reach the server" >&2
		exit 1
	}
	restore=$(sql mssql <<-SQL
		SET NOCOUNT ON;
		DECLARE @data nvarchar(260) = CAST(SERVERPROPERTY('InstanceDefaultDataPath') AS nvarchar(260));
		DECLARE @log nvarchar(260) = CAST(SERVERPROPERTY('InstanceDefaultLogPath') AS nvarchar(260));
		DECLARE @sql nvarchar(max) = N'RESTORE DATABASE $database FROM DISK = N''/tmp/$database.bak'' WITH REPLACE, '
			+ N'MOVE N''$database'' TO N''' + @data + N'$database.mdf'', '
			+ N'MOVE N''${database}_log'' TO N''' + @log + N'${database}_log.ldf''';
		EXEC (@sql);
	SQL
	) || failed=1
	# The script's standard input is not this call's to read.
	on_server "rm -f /tmp/$database.bak" </dev/null
	if [[ -n $failed ]]; then
		printf 'mssql: the server refused what it was sent, or did not answer:\n%s\n' "$restore" | tr -d '\r' >&2
		exit 1
	fi
	state=$(mssql_state)
	[[ $state == "$want" ]] || { echo "mssql: after the restore the database holds '$state', and not '$want'" >&2; exit 1; }
	echo "mssql: restored the database $database, with its $(orders_wanted) sales orders"
}

# `NAME ROWS` for each table the schema holds.
oracle_state() {
	ask oracle <<-SQL | awk 'NF == 2 && $2 ~ /^[0-9]+$/'
		set serveroutput on feedback off
		declare n number;
		begin
		  for t in (select table_name from all_tables where owner = '$schema' order by table_name) loop
		    execute immediate 'select count(*) from $schema.' || t.table_name into n;
		    dbms_output.put_line(lower(t.table_name) || ' ' || n);
		  end loop;
		end;
		/
	SQL
}

step_oracle() {
	local state todo=() file name sha rows have
	[[ -d $dir/tables ]] || { echo "oracle: no $dir/tables to load from: run the step files first" >&2; exit 1; }
	state=$(oracle_state)
	while read -r file name sha rows _; do
		have=$(awk -v name="$name" '$1 == name { print $2 }' <<<"$state")
		[[ $have == "$rows" ]] || todo+=("$name")
	done < <(table_lines)
	if [[ ${#todo[@]} -eq 0 ]]; then
		echo "oracle: the schema $schema already has every table, with all its rows"
		return
	fi

	# The schema is a user nobody can log in as. A table that has not all its
	# rows is dropped and made again.
	mkdir "$work/control"
	{
		cat <<-SQL
			begin
			  execute immediate 'create user $schema no authentication default tablespace users quota unlimited on users';
			exception when others then if sqlcode != -1920 then raise; end if;
			end;
			/
		SQL
		for name in "${todo[@]}"; do
			cat <<-SQL
				begin
				  execute immediate 'drop table $schema.$name purge';
				exception when others then if sqlcode != -942 then raise; end if;
				end;
				/
			SQL
			awk -v schema="$schema" -v name="$name" -v mode=table -f "$lib/oracle.awk" "$tables"
			awk -v schema="$schema" -v name="$name" -v mode=control -f "$lib/oracle.awk" "$tables" > "$work/control/$name.ctl"
		done
	} | ask oracle >/dev/null
	chmod -R a+rX "$work/control"
	chmod a+x "$work"

	# SQL*Loader comes from Oracle's image of Oracle Free at the tag `latest`,
	# as scripts/dev-servers-sql.sh runs sqlplus: not the digest compose.yaml
	# pins for the code-page database. It reads its login from a file it writes
	# inside the container, which goes with the container: no value is on a
	# command line.
	# shellcheck disable=SC2016
	"$here/dev-servers-harness.sh" docker run --rm -i \
		--env SCOOT_DEV_ORACLE_USER --env SCOOT_DEV_ORACLE_PASSWORD --env SCOOT_DEV_ORACLE_HOST \
		--env SCOOT_DEV_ORACLE_PORT --env SCOOT_DEV_ORACLE_SERVICE_NAME \
		--volume "$work/control:/control:ro" --volume "$dir/tables:/tables:ro" \
		"$oracle_image" bash -c '
			set -eu
			umask 077
			cd /tmp
			printf "userid=%s/\"%s\"@//%s:%s/%s\n" "$SCOOT_DEV_ORACLE_USER" "$SCOOT_DEV_ORACLE_PASSWORD" \
				"$SCOOT_DEV_ORACLE_HOST" "$SCOOT_DEV_ORACLE_PORT" "$SCOOT_DEV_ORACLE_SERVICE_NAME" > login.par
			for name in "$@"; do
				sqlldr parfile=login.par control="/control/$name.ctl" data="/tables/$name.csv" \
					log="$name.log" bad="$name.bad" direct=true silent=all ||
					{ echo "SQL*Loader did not load $name:"; cat "$name.log"; exit 1; }
			done
		' bash "${todo[@]}"

	state=$(oracle_state)
	while read -r file name sha rows _; do
		have=$(awk -v name="$name" '$1 == name { print $2 }' <<<"$state")
		[[ $have == "$rows" ]] || { echo "oracle: $schema.$name has ${have:-no} rows after the load, and not $rows" >&2; exit 1; }
	done < <(table_lines)
	echo "oracle: made and loaded in the schema $schema: ${todo[*]}"
}

for step in "$@"; do "step_$step"; done
