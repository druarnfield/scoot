#!/usr/bin/env bash
# Tests set-version.sh against a throwaway repository with made-up pages: each
# form it sets, what it leaves alone, and that it writes nothing when a page
# holds the old version in a form it does not know. Then it sets a version in a
# copy of this repository's own pages, which must all be in a form it knows.
# Needs git. Run: scripts/set-version_test.sh
set -uo pipefail
script=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/set-version.sh
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fails=0
ran=0
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT

check() { # DESCRIPTION GOT WANT
  ran=$((ran+1))
  if [ "$2" = "$3" ]; then echo "ok   $1"
  else echo "FAIL $1: got '$2', want '$3'"; fails=$((fails+1)); fi
}
page() { mkdir -p "$(dirname "$1")"; cat >"$1"; }

git init -q -b main "$T/repo"
cd "$T/repo" || exit 1
git config user.name test
git config user.email test@example.com

page docs/tutorials/first-csv-file/scoot_project.yaml <<'P'
# scoot_project.yaml
engine: 1.2.3
P
page docs/how-to/install.md <<'P'
the version your `engine` key names, which is 1.2.3 on this page;
docker pull ghcr.io/druarnfield/scoot:1.2.3
docker run --rm ghcr.io/druarnfield/scoot:1.2.3 doctor
   ok       engine_version engine: engine 1.2.3, DuckDB v9.9.9
docker save ghcr.io/druarnfield/scoot:1.2.3 -o scoot-1.2.3.tar
Copy `scoot-1.2.3.tar` to the server.
Download `scoot-1.2.3-linux-amd64.tar.gz`.
   .\scoot-1.2.3-windows-amd64\scoot.exe --version
   scoot 1.2.3
scoot() { docker run ghcr.io/druarnfield/scoot:1.2.3 "$@"; }
engine: 1.2.3
P
page docs/how-to/upgrade.md <<'P'
This page moves the project from 0.1.0 to 1.2.3. An upgrade never asks.
$ docker run ghcr.io/druarnfield/scoot:0.1.0 status
this engine (1.2.3) needs version 5
the project is written for engine 0.1.0 and this is engine 1.2.3; they must be equal.
the project is written for engine 1.2.3 and this is engine 0.1.0. Release 1.2.3, as an image, is at https://github.com/druarnfield/scoot/releases/tag/v1.2.3
P
page docs/reference/scoot-init.md <<'P'
# Every key: https://github.com/druarnfield/scoot/blob/v1.2.3/docs/reference/project-file.md
engine: 1.2.3                   # must equal the engine's version exactly
      "message": "engine 1.2.3, DuckDB v9.9.9"
an address 10.1.2.3 and a build 1.2.30 and 1.2.3.4 are other numbers
P
page infra/airflow/README.md <<'P'
  `scoot:1.2.3-dev-servers` unless the file says otherwise.
  `scripts/build-image.sh scoot:1.2.3-dev-servers 1.2.3`.
P
page infra/airflow/write-env.sh <<'P'
	echo "IMAGE=$(kept IMAGE echo scoot:1.2.3-dev-servers)"
P
page internal/user_docs_install_upgrade_airflow_test.go <<'P'
	`IMAGE = "ghcr.io/druarnfield/scoot:1.2.3"`, `IMAGE = os.environ["X"]`,
P
# History: none of these is a page that moves.
page docs/reference/what-is-tested.md <<'P'
Walked with an image stamped 1.2.3.
P
page docs/maintainers/releasing.md <<'P'
Release 1.2.3 is the first that has it.
P
page internal/testdb/testdata/records/1.2.3/scoot_project.yaml <<'P'
engine: 1.2.3
P
git add . && git commit -q -m base

# Every line that moves holds 1.2.3 and becomes 1.2.4; the history does not.
want=$(for f in $(git ls-files); do
  case "$f" in
    docs/reference/what-is-tested.md|docs/maintainers/*|internal/testdb/*) sed "s|^|$f:|" "$f" ;;
    *) sed -e '/other numbers$/!s/1\.2\.3/1.2.4/g' -e "s|^|$f:|" "$f" ;;
  esac
done)
pages() { for f in $(git ls-files); do sed "s|^|$f:|" "$f"; done; }

out=$("$script" 1.2.4 2>&1); status=$?
check "every known form is set: exit" "$status" 0
check "every known form is set, and history is left alone" "$(pages)" "$want"
check "each file it changed is named" "$(grep -c ': set to 1\.2\.4$' <<<"$out")" 7

# A form it does not know, on a page nobody has listed, not yet committed.
git checkout -q .
printf 'fine line\nSince scoot 1.2.3 this page is new.\n' >docs/how-to/new-page.md
printf 'ghcr.io/druarnfield/scoot:1.2.3-rc1\n' >docs/reference/other.md
before=$(pages)
out=$("$script" 1.2.4 2>&1); status=$?
check "an unknown form fails" "$status" 1
check "the place is named" "$(grep -c '^docs/how-to/new-page\.md:2: Since scoot 1\.2\.3 this page is new\.$' <<<"$out")" 1
check "every such place is named" "$(grep -c '^docs/reference/other\.md:1: ' <<<"$out")" 1
check "and nothing is written" "$(pages)" "$before"
check "nor the new page" "$(cat docs/how-to/new-page.md)" "$(printf 'fine line\nSince scoot 1.2.3 this page is new.')"
rm docs/how-to/new-page.md docs/reference/other.md

# What is refused before anything is read.
for bad in '' v1.2.4 1.2 1.2.4-rc1 '1.2.4 '; do
  "$script" "$bad" >/dev/null 2>&1
  check "a version '$bad' is refused" "$?" 2
done
"$script" >/dev/null 2>&1
check "no version is refused" "$?" 2
check "and nothing is written by a refusal" "$(git status --porcelain)" ""

# The same version again changes nothing.
out=$("$script" 1.2.3 2>&1); status=$?
check "the version the pages have: exit" "$status" 0
check "the version the pages have changes nothing" "$(git status --porcelain)" ""

# From another directory of the repository.
(cd docs/how-to && "$script" 1.2.4 >/dev/null 2>&1)
check "run from a folder of the repository" "$(grep -c '^engine: 1\.2\.4$' docs/how-to/install.md)" 1
git checkout -q .

printf '# scoot_project.yaml\n' >docs/tutorials/first-csv-file/scoot_project.yaml
out=$("$script" 1.2.4 2>&1); status=$?
check "no version to move from: exit" "$status" 1

# The repository's own pages, in a throwaway copy, the ones not committed yet
# among them: the next release's version can be set in them as they are. A page
# that holds the current version in a form the script does not know fails here,
# and not on the day of the release.
mkdir "$T/pages"
(cd "$root" && git ls-files -z --cached --others --exclude-standard -- README.md docs infra/airflow internal/user_docs_install_upgrade_airflow_test.go |
  while IFS= read -r -d '' f; do [ -f "$f" ] && printf '%s\0' "$f"; done |
  tar --null -T - -cf -) | tar -xf - -C "$T/pages"
cd "$T/pages" || exit 1
git init -q -b main . && git add .
out=$("$script" 999.0.0 2>&1); status=$?
check "the repository's own pages take the next version" "$status" 0
[ "$status" -eq 0 ] || echo "$out"
check "the tutorial's project file among them" "$(grep -c '^engine: 999\.0\.0$' docs/tutorials/first-csv-file/scoot_project.yaml)" 1

echo "$ran checks, $fails failed"
[ "$fails" -eq 0 ] && [ "$ran" -gt 0 ]
