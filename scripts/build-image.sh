#!/bin/sh
# Builds the scoot image for linux/amd64 and labels it with the versions that
# `scoot --version` prints from inside it, and with the commit checked out,
# which a release checks against the commit it releases (scripts/release.sh).
#
# Usage: scripts/build-image.sh <image:tag> <engine version>
#
# The labels cannot be written in the Dockerfile without pinning DuckDB a second
# time, so the image is built, asked for its versions, and built again with the
# labels; the second build is answered from the cache.
set -eu

image=$1
version=$2
cd "$(dirname "$0")/.."

build() {
	docker build --platform linux/amd64 --build-arg "VERSION=$version" "$@" --tag "$image" .
}

build

# scoot <engine>, then duckdb <version>.
labels=$(docker run --rm --network none "$image" --version | awk '
	$1 == "scoot"  { print "--label org.opencontainers.image.version=" $2 }
	$1 == "duckdb" { print "--label scoot.duckdb.version=" $2 }')
[ -n "$labels" ] || { echo "the image printed no versions" >&2; exit 1; }
# Outside a git checkout there is no commit to name, and the label is left off.
if revision=$(git rev-parse HEAD 2>/dev/null); then
	labels="$labels --label org.opencontainers.image.revision=$revision"
fi

# shellcheck disable=SC2086 # one word per flag and value; none holds a space
build $labels
echo "built $image"
