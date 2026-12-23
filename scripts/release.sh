#!/bin/sh
# Publishes one version of the scoot image: the one the release workflow built
# and tested. The workflow runs this on a version tag push (step 1 spec,
# section 16, "Publishing" and "Versions").
#
# Usage: scripts/release.sh <repository> <version> <image> <commit>
#   e.g. scripts/release.sh ghcr.io/druarnfield/scoot 1.2.3 scoot:1.2.3 "$GITHUB_SHA"
#
# The image is pushed under exactly one tag, the version: there is no `latest`.
# A tag is never pushed twice: if the registry already holds the version,
# nothing is pushed, so a release that stopped half way can be run again.
# Either way <repository>:<version> is then the published image on this
# machine too, and the archive's Linux binary is taken from it.
#
# A release is of one commit, the one the tag names: the image's revision
# label is the commit it was built from. An image of another commit is
# never pushed, and a version already published from another commit (the
# tag was moved after a release that stopped half way) stops the release.
set -eu

[ $# -eq 4 ] || { echo "usage: release.sh <repository> <version> <image> <commit>" >&2; exit 2; }
repository=$1
version=$2
image=$3
commit=$4

# The engine version is semver, and the git tag is it with a "v" in front.
if ! printf '%s\n' "$version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$'; then
	echo "\"$version\" is not a semantic version (1.2.3, with no \"v\")" >&2
	exit 2
fi
ref=$repository:$version

# revision <image> is the commit the image says it was built from.
revision() {
	docker image inspect --format '{{ index .Config.Labels "org.opencontainers.image.revision" }}' "$1"
}

if found=$(docker pull --quiet "$ref" 2>&1); then
	published=$(revision "$ref")
	if [ "$published" != "$commit" ]; then
		echo "$ref is already published, built from commit \"$published\", and this release is of commit $commit: the tag was moved after the version was published. Nothing is pushed: release a new version" >&2
		exit 1
	fi
	echo "$ref is already published and a tag is never pushed twice: nothing pushed"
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
	stamped=$(docker image inspect --format '{{ index .Config.Labels "org.opencontainers.image.version" }}' "$image")
	if [ "$stamped" != "$version" ]; then
		echo "$image is version \"$stamped\", not $version" >&2
		exit 1
	fi
	built=$(revision "$image")
	if [ "$built" != "$commit" ]; then
		echo "$image was built from commit \"$built\", not $commit, the commit released: nothing is pushed" >&2
		exit 1
	fi
	docker tag "$image" "$ref"
	docker push --quiet "$ref"
	echo "published $ref"
fi
