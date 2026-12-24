#!/usr/bin/env bash
# Saves the records of a published release, for the tests that load on from
# them with a later engine (docs/maintainers/releasing.md, "Saving a
# release's records"). It downloads the release's Linux archive, checks it
# against the release's SHA256SUMS, and has the scoot in it run a small
# project against the test SQL Server, in databases it makes and drops.
#
#   make save-records RELEASE=<version>
#
# The Makefile gives this script the variables of the test databases. It
# writes internal/testdb/testdata/records/<version>/records.sql and the
# release's lines in SHA256SUMS beside it, and never writes over a release
# that is saved. The project of the release must be there first.
set -euo pipefail
[ $# -eq 1 ] || { echo "usage: save-records.sh <version>" >&2; exit 2; }
version=$1
cd "$(dirname "${BASH_SOURCE[0]}")/.."
project=internal/testdb/testdata/records/$version/project
[ -f "$project/scoot_project.yaml" ] || {
  echo "$project is not there: copy the last release's and change its engine key to $version" >&2
  exit 1
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
name=scoot-$version-linux-amd64
gh release download "v$version" --repo druarnfield/scoot --dir "$work" \
  --pattern "$name.tar.gz" --pattern SHA256SUMS
(cd "$work" && grep -F "  $name.tar.gz" SHA256SUMS | sha256sum --check --strict -)
mkdir "$work/release"
tar -xzf "$work/$name.tar.gz" -C "$work/release"

SCOOT_SAVE_RECORDS=$version SCOOT_SAVE_RECORDS_BINARY=$work/release/$name/scoot \
  go test -count=1 -v -run '^TestSaveRecords$' ./internal/testdb
