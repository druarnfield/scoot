#!/usr/bin/env bash
# set-version.sh X.Y.Z
#
# Sets a release's version in every page that holds it
# (docs/maintainers/releasing.md, "The version"), from the version the
# tutorial's project file has. It reads the pages of docs/ for users,
# README.md, infra/airflow/ and the one test that carries the version, and
# nothing of history: not what-is-tested.md, the maintainers' pages, the
# specs or the saved records.
#
# A version is set only where it stands in one of the forms below, so the
# version a page moves from stays. When a page holds the old version in any
# other form, the script names the file and the line, writes nothing and
# exits 1: add the form here, or reword the page.
set -euo pipefail

new=${1-}
if [ $# -ne 1 ] || ! [[ $new =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "usage: set-version.sh X.Y.Z" >&2
  exit 2
fi
cd "$(git rev-parse --show-toplevel)"

project=docs/tutorials/first-csv-file/scoot_project.yaml
old=$(sed -nE 's/^engine: ([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' "$project")
[ -n "$old" ] || { echo "set-version.sh: $project has no engine: X.Y.Z line to move from" >&2; exit 1; }

o=${old//./\\.}
# What may follow a version: the end of the line, a character no version or
# image tag holds, or the full stop of a sentence.
end='($|[^0-9A-Za-z_.+-]|\.($|[^0-9A-Za-z]))'
# Where the new version goes, until what is left of the old one is looked at.
mark=$'\001'

known=(
  # image tags, and the dev machine's image of infra/airflow
  -e "s#(ghcr\.io/druarnfield/scoot:)$o$end#\1$mark\2#g"
  -e "s#(scoot:)$o(-dev-servers)#\1$mark\2#g"
  -e "s#(build-image\.sh scoot:$mark-dev-servers )$o$end#\1$mark\2#g"
  # the engine key of a project file
  -e "s#^(engine: )$o([[:space:]]*(\#.*)?)\$#\1$mark\2#"
  # the names of the archives and of the saved image
  -e "s#(scoot-)$o(\.tar|-linux-amd64|-windows-amd64)#\1$mark\2#g"
  # what scoot --version and doctor print
  -e "s#^( *scoot )$o\$#\1$mark#"
  -e "s#(engine )$o(, DuckDB )#\1$mark\2#g"
  # links to the files and the page of a release
  -e "s#(github\.com/druarnfield/scoot/blob/v)$o(/)#\1$mark\2#g"
  -e "s#(github\.com/druarnfield/scoot/releases/tag/v)$o$end#\1$mark\2#g"
  # the messages and the text of the install and upgrade pages
  -e "s#(this engine \()$o(\))#\1$mark\2#g"
  -e "s#((this is|written for) engine )$o$end#\1$mark\3#g"
  -e "s#(Release )$o(, as an image)#\1$mark\2#g"
  -e "s#(from [0-9]+\.[0-9]+\.[0-9]+ to )$o$end#\1$mark\2#g"
  -e "s#(which is )$o( on this page)#\1$mark\2#g"
)

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Tracked files and new ones: a page not committed yet is a page too.
git ls-files -z --cached --others --exclude-standard -- \
  README.md docs/README.md docs/tutorials docs/how-to docs/reference docs/explanation \
  infra/airflow internal/user_docs_install_upgrade_airflow_test.go \
  ':!docs/reference/what-is-tested.md' >"$tmp/pages"

changed=()
unknown=0
while IFS= read -r -d '' file; do
  { [ -f "$file" ] && grep -qIF -- "$old" "$file"; } || continue
  mkdir -p "$tmp/new/$(dirname "$file")"
  sed -E "${known[@]}" "$file" >"$tmp/new/$file"
  # The old version still there, and not as a part of a longer number.
  while IFS=: read -r line _; do
    printf '%s:%s: %s\n' "$file" "$line" "$(sed -n "${line}p" "$file")" >&2
    unknown=$((unknown + 1))
  done < <(grep -nE "(^|[^0-9.]|[^0-9]\.)$o($|[^0-9.]|\.($|[^0-9]))" "$tmp/new/$file" || true)
  sed -i "s#$mark#$new#g" "$tmp/new/$file"
  cmp -s "$file" "$tmp/new/$file" || changed+=("$file")
done <"$tmp/pages"

if [ "$unknown" -gt 0 ]; then
  echo "set-version.sh: the lines above hold $old in a form it does not know: nothing is written" >&2
  exit 1
fi
for file in "${changed[@]}"; do
  # Written into the file that is there, which keeps its mode.
  cat "$tmp/new/$file" >"$file"
  echo "$file: set to $new"
done
