#!/bin/sh
# Writes the extension directory of a built scoot image as a gzipped tar: the
# archive CI attaches to the GitHub release (step 1 spec, section 16).
#
# Usage: scripts/extension-archive.sh <image:tag> <archive.tar.gz>
#
# The archive holds one top-level directory, extensions/, exactly as it sits at
# /opt/scoot/extensions in the image, with the .info files DuckDB's INSTALL
# wrote beside each extension. DuckDB refuses a community extension without
# them, which is why the directory is kept and not just the two files.
# `make image EXTENSION_ARCHIVE=<archive>` rebuilds from it.
set -eu

image=$1
archive=$2

container=$(docker create "$image")
trap 'docker rm --force "$container" >/dev/null' EXIT
docker cp "$container:/opt/scoot/extensions" - | gzip -n >"$archive"
echo "wrote $archive"
