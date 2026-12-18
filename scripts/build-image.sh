#!/bin/sh
# Builds the scoot image for linux/amd64 and labels it with the versions that
# `scoot --version` prints from inside it.
#
# Usage: scripts/build-image.sh <image:tag> <engine version>
#
# The labels cannot be written in the Dockerfile without pinning DuckDB and the
# extensions a second time, so the image is built, asked for its versions, and
# built again with the labels; the second build is answered from the cache.
#
# With SCOOT_EXTENSION_ARCHIVE set to a release's extension archive, the
# extensions are restored from it and not installed from the community
# repository. They are checked against the lock either way.
set -eu

image=$1
version=$2
case ${SCOOT_EXTENSION_ARCHIVE:-} in
"" | /*) ;;
*) SCOOT_EXTENSION_ARCHIVE=$PWD/$SCOOT_EXTENSION_ARCHIVE ;;
esac
cd "$(dirname "$0")/.."

archive=${SCOOT_EXTENSION_ARCHIVE:-}
if [ -n "$archive" ]; then
	[ -f "$archive" ] || { echo "no extension archive at $archive" >&2; exit 1; }
	# The build context for the archive: a directory holding only it, under
	# the name the Dockerfile expects.
	restore=$(mktemp -d)
	trap 'rm -rf "$restore"' EXIT
	cp "$archive" "$restore/extensions.tar.gz"
	set -- --build-arg EXTENSIONS=restore --build-context "extension-archive=$restore"
else
	set --
fi

build() {
	docker build --platform linux/amd64 --build-arg "VERSION=$version" "$@" --tag "$image" .
}

build "$@"

# scoot <engine>, duckdb <version>, then one line per extension.
labels=$(docker run --rm --network none "$image" --version | awk '
	$1 == "scoot"  { print "--label org.opencontainers.image.version=" $2; next }
	$1 == "duckdb" { print "--label scoot.duckdb.version=" $2; next }
	               { print "--label scoot.extension." $1 ".version=" $2 }')
[ -n "$labels" ] || { echo "the image printed no versions" >&2; exit 1; }

# shellcheck disable=SC2086 # one word per flag and value; none holds a space
build "$@" $labels
echo "built $image"
