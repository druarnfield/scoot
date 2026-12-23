#!/bin/sh
# Fills the GitHub release of one version: both archives and SHA256SUMS. The
# release workflow runs this last, once the image is published (Go drivers
# spec #209, change R).
#
# Usage: scripts/release-github.sh <version> <directory of the archives> <file naming the GCC of scoot.exe> <commit>
#
# The release is a draft, which only the repository's maintainers see, until
# it holds all three. An asset that is there is never replaced: a rerun adds
# what is missing, and SHA256SUMS is made from what the release holds, not
# from what this run built.
#
# The notes name the commit released. A rerun of another commit (the tag was
# moved after a run that stopped half way) adds nothing.
set -eu

[ $# -eq 4 ] || { echo "usage: release-github.sh <version> <directory> <gcc file> <commit>" >&2; exit 2; }
version=$1
archives=$2
gcc=$3
commit=$4
tag=v$version
linux=scoot-$version-linux-amd64.tar.gz
windows=scoot-$version-windows-amd64.zip
sums=SHA256SUMS

for file in "$archives/$linux" "$archives/$windows" "$gcc"; do
	[ -s "$file" ] || { echo "$file is missing or empty: nothing is released" >&2; exit 1; }
done
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/release"

# The line of the notes that says what compiled scoot.exe: the runner's GCC is
# not pinned (ADR 0013).
# shellcheck disable=SC2016  # the backticks are markdown, not a command substitution
marker='`scoot.exe` is compiled with '
compiled="$marker$(head -n 1 "$gcc" | tr -d '\r')"
# The line of the notes that names the commit released.
from='Built from commit '

if found=$(gh release view "$tag" --json isDraft --jq .isDraft 2>&1); then
	recorded=$(gh release view "$tag" --json body --jq .body | sed -n "s/^$from//p" | head -n 1)
	if [ "$recorded" != "$commit" ]; then
		echo "the GitHub release $tag is of commit \"$recorded\", and this run is of commit $commit: the tag was moved after a release that stopped half way. Nothing is added: delete the draft or release a new version" >&2
		exit 1
	fi
	echo "the GitHub release $tag is there: adding only what it lacks"
else
	case $found in
	*"release not found"*) ;;
	*)
		echo "could not tell whether the GitHub release $tag exists:" >&2
		echo "$found" >&2
		exit 1
		;;
	esac
	printf '%s\n%s\n' "$compiled" "$from$commit" >"$work/notes"
	gh release create "$tag" --draft --verify-tag --title "$tag" --generate-notes --notes-file "$work/notes"
	# GitHub may take a moment to list a release it has just made.
	tries=0
	until gh release view "$tag" --json isDraft --jq .isDraft >/dev/null 2>&1; do
		tries=$((tries + 1))
		[ "$tries" -lt 10 ] || { echo "the draft of $tag was made and cannot be read back" >&2; exit 1; }
		sleep 3
	done
fi

# holds <name> says whether the release has the asset whole. One whose upload
# was cut off is not "uploaded"; GitHub then refuses the name until a person
# deletes it.
gh release view "$tag" --json assets --jq '.assets[] | select(.state == "uploaded") | .name' >"$work/assets"
holds() { grep -Fqx -- "$1" "$work/assets"; }

# $work/release becomes what the release will hold.
for name in "$linux" "$windows"; do
	if holds "$name"; then
		gh release download "$tag" --pattern "$name" --dir "$work/release"
	else
		cp "$archives/$name" "$work/release/$name"
	fi
done
if holds "$sums"; then
	gh release download "$tag" --pattern "$sums" --dir "$work/release"
	if ! (cd "$work/release" && sha256sum --check --strict "$sums") >&2; then
		echo "an archive is not the one the published $sums of $tag names: nothing is added. Release a new version" >&2
		exit 1
	fi
else
	(cd "$work/release" && sha256sum "$linux" "$windows" >"$sums")
fi

for name in "$linux" "$windows" "$sums"; do
	if holds "$name"; then
		echo "$name is already published and is not replaced"
		continue
	fi
	if [ "$name" = "$windows" ]; then
		# An earlier attempt may have named the compiler of a build whose
		# archive was never published.
		gh release view "$tag" --json body --jq .body >"$work/body"
		if ! grep -Fqx -- "$compiled" "$work/body"; then
			{
				printf '%s\n' "$compiled"
				grep -Fv -- "$marker" "$work/body" || true
			} >"$work/notes"
			gh release edit "$tag" --notes-file "$work/notes"
		fi
	fi
	gh release upload "$tag" "$work/release/$name"
	echo "published $name"
done

if [ "$(gh release view "$tag" --json isDraft --jq .isDraft)" = true ]; then
	gh release edit "$tag" --draft=false
fi
echo "the GitHub release $tag is complete"
