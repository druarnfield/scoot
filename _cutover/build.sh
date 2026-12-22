#!/usr/bin/env bash
# build.sh COMMIT IMAGE
#
# Builds the image of a commit, from the commit and not from the working
# tree. Every build is unstamped, so each side reads the same project file.
set -euo pipefail
[ $# -eq 2 ] || { sed -n '2,6p' "$0"; exit 2; }
tree=$(mktemp -d)
trap 'rm -rf "$tree"' EXIT
git archive "$(git rev-parse --verify "$1^{commit}")" | tar -x -C "$tree"
"$tree/scripts/build-image.sh" "$2" dev
