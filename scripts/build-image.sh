#!/bin/sh
# Builds the scoot image for linux/amd64 and labels it with the versions that
# `scoot --version` prints from inside it.
#
# Usage: scripts/build-image.sh <image:tag> <engine version>
#
# The labels cannot be written in the Dockerfile without pinning DuckDB and the
# extensions a second time, so the image is built, asked for its versions, and
# built again with the labels; the second build is answered from the cache.
set -eu

image=$1
version=$2
cd "$(dirname "$0")/.."

build() {
	docker build --platform linux/amd64 --build-arg "VERSION=$version" "$@" --tag "$image" .
}

build

# scoot <engine>, duckdb <version>, then one line per extension.
labels=$(docker run --rm --network none "$image" --version | awk '
	$1 == "scoot"  { print "--label org.opencontainers.image.version=" $2; next }
	$1 == "duckdb" { print "--label scoot.duckdb.version=" $2; next }
	               { print "--label scoot.extension." $1 ".version=" $2 }')
[ -n "$labels" ] || { echo "the image printed no versions" >&2; exit 1; }

# shellcheck disable=SC2086 # one word per flag and value; none holds a space
build $labels
echo "built $image"
