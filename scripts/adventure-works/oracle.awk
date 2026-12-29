# Reads tables.txt and prints, for the table `name` in the schema `schema`,
# its CREATE TABLE statement for sqlplus (mode=table) or its SQL*Loader
# control file (mode=control). Run by scripts/adventure-works-dataset.sh.

# The type of tables.txt as Oracle's.
function column_type(type,    n) {
	if (type == "int") return "NUMBER(10)"
	if (type == "smallint") return "NUMBER(5)"
	if (type == "flag") return "NUMBER(1)"
	if (type == "money") return "NUMBER(19,4)"
	if (type == "guid") return "VARCHAR2(36)"
	if (type == "datetime") return "TIMESTAMP(3)"
	if (type ~ /^decimal\([0-9]+,[0-9]+\)$/) { sub(/^decimal/, "NUMBER", type); return type }
	if (type ~ /^text\([0-9]+\)$/) { n = type; gsub(/[^0-9]/, "", n); return "VARCHAR2(" n " CHAR)" }
	printf "tables.txt: no type %s\n", type > "/dev/stderr"
	failed = 1
	exit 1
}

# How SQL*Loader reads a field of that type.
function field_type(type,    n) {
	if (type == "datetime") return " TIMESTAMP \"YYYY-MM-DD HH24:MI:SS.FF3\""
	if (type ~ /^text/) { n = type; gsub(/[^0-9]/, "", n); return " CHAR(" 4 * n ")" }
	return ""
}

$1 == "table" { on = ($3 == name); if (on) { key = $6; found = 1 }; next }
$1 == "backup" { on = 0; next }
on && NF >= 2 && $1 !~ /^#/ {
	columns++
	column[columns] = toupper(NF >= 3 ? $3 : $1)
	type[columns] = $2
	if (NF >= 3) renamed[toupper($1)] = toupper($3)
}

END {
	if (failed) exit 1
	if (!found) { printf "tables.txt: no table %s\n", name > "/dev/stderr"; exit 1 }
	table = schema "." toupper(name)
	if (mode == "table") {
		printf "create table %s (\n", table
		for (i = 1; i <= columns; i++) printf "  %s %s,\n", column[i], column_type(type[i])
		key = toupper(key)
		keys = split(key, part, ",")
		key = ""
		for (i = 1; i <= keys; i++) key = key (i > 1 ? ", " : "") (part[i] in renamed ? renamed[part[i]] : part[i])
		printf "  constraint %s_PK primary key (%s)\n);\n", toupper(name), key
	} else {
		print "OPTIONS (SKIP=1)"
		print "LOAD DATA CHARACTERSET AL32UTF8"
		printf "INTO TABLE %s APPEND\n", table
		print "FIELDS CSV WITHOUT EMBEDDED TRAILING NULLCOLS"
		print "("
		for (i = 1; i <= columns; i++) printf "  %s%s%s\n", column[i], field_type(type[i]), (i < columns ? "," : "")
		print ")"
	}
}
