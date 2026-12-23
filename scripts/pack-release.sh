#!/bin/sh
# Makes the two archives of a release: the Linux one from an image, whose
# binary is the one a release publishes (ADR 0013), and the Windows one from
# what scripts/build-windows.sh left. Scoot's LICENSE and NOTICE, and the SSAS
# client port's licence and attribution, come from this repo (internal/tools/pack).
#
# Usage, with docker and go: scripts/pack-release.sh <image> <version> <windows directory> <output directory>
set -eu

[ $# -eq 4 ] || { echo "usage: pack-release.sh <image> <version> <windows directory> <output directory>" >&2; exit 2; }
image=$1
version=$2
windows=$(cd "$3" && pwd)
mkdir -p "$4"
out=$(cd "$4" && pwd)
cd "$(dirname "$0")/.."

linux=$(mktemp -d)
container=$(docker create "$image")
trap 'docker rm "$container" >/dev/null; rm -rf "$linux"' EXIT
docker cp --quiet "$container:/usr/local/bin/scoot" "$linux/scoot"
docker cp --quiet "$container:/opt/scoot/THIRD_PARTY_LICENCES.txt" "$linux/THIRD_PARTY_LICENCES.txt"

go run ./internal/tools/pack -version "$version" -platform linux-amd64 \
	-binary "$linux/scoot" -licences "$linux/THIRD_PARTY_LICENCES.txt" -o "$out"
go run ./internal/tools/pack -version "$version" -platform windows-amd64 \
	-binary "$windows/scoot.exe" -licences "$windows/THIRD_PARTY_LICENCES.txt" -o "$out"
