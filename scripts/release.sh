#!/bin/sh
# Publishes one version of the scoot image and writes its extension archive.
# The release workflow runs this on a version tag push (step 1 spec,
# section 16, "Publishing" and "Versions").
#
# Usage: scripts/release.sh <repository> <version> <archive.tar.gz>
#   e.g. scripts/release.sh ghcr.io/druarnfield/scoot 1.2.3 scoot-extensions-1.2.3.tar.gz
#
# The image is pushed under exactly one tag, the version: there is no `latest`.
# A tag is never pushed twice: if the registry already holds the version,
# nothing is built or pushed, and the archive is taken from the published
# image, so a release that stopped half way can be run again.
#
# SCOOT_EXTENSION_ARCHIVE, if set, is passed on to build-image.sh: the
# extensions are restored from that archive and not installed.
set -eu

[ $# -eq 3 ] || { echo "usage: release.sh <repository> <version> <archive.tar.gz>" >&2; exit 2; }
repository=$1
version=$2
archive=$3
scripts=$(cd "$(dirname "$0")" && pwd)

# The engine version is semver, and the git tag is it with a "v" in front.
if ! printf '%s\n' "$version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$'; then
	echo "\"$version\" is not a semantic version (1.2.3, with no \"v\")" >&2
	exit 2
fi
ref=$repository:$version

if found=$(docker pull --quiet "$ref" 2>&1); then
	echo "$ref is already published and a tag is never pushed twice: nothing built, nothing pushed"
else
	# Only a registry saying the tag is not there lets the release go on. Any
	# other failure might hide a published tag, which a push would replace.
	#
	# "denied" counts as not there because it is what GHCR answers for a
	# package that does not exist yet, which is what the first release of
	# all meets. It is also what a login without rights gets for a tag that
	# does exist; the push below then needs the same rights and is denied
	# too, so nothing is replaced.
	case $found in
	*"manifest unknown"* | *"not found"* | *"name unknown"* | *denied*) ;;
	*)
		echo "could not tell whether $ref is already published:" >&2
		echo "$found" >&2
		exit 1
		;;
	esac
	"$scripts/build-image.sh" "$ref" "$version"
	docker push --quiet "$ref"
	echo "published $ref"
fi

"$scripts/extension-archive.sh" "$ref" "$archive"
