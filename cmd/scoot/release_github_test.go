package main_test

// The GitHub release (Go drivers spec #209, change R): the script that fills
// it, driven against a stand-in for `gh`, since the real one publishes. The
// stand-in keeps a release as a directory and answers only what the script
// asks; that the real gh answers so is seen on a real release.

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const standInForGH = `#!/bin/sh
# $GH_RELEASE/<tag>/ holds title, notes, draft and assets/.
set -eu
[ "$1" = release ] || exit 64
verb=$2 tag=$3 r=$GH_RELEASE/$3
shift 3
echo "$verb $*" >>"$GH_RELEASE/log"
if [ -e "$GH_RELEASE/down" ]; then echo "error connecting to api.github.com" >&2; exit 1; fi
if [ "$verb" != create ] && [ ! -d "$r" ]; then echo "release not found" >&2; exit 1; fi
case $verb in
view)
	case "$*" in
	*"--json isDraft"*) cat "$r/draft" ;;
	*"--json body"*) cat "$r/notes" ;;
	*"--json assets"*) ls "$r/assets" ;;
	*) exit 64 ;;
	esac ;;
create)
	[ ! -d "$r" ] || { echo "a release with the same tag name already exists" >&2; exit 1; }
	draft=false notes=
	while [ $# -gt 0 ]; do
		case $1 in
		--draft) draft=true ;;
		--verify-tag | --generate-notes) ;;
		--title) shift ;;
		--notes-file) notes=$2; shift ;;
		*) exit 64 ;;
		esac
		shift
	done
	mkdir -p "$r/assets"
	echo "$draft" >"$r/draft"
	cat "$notes" >"$r/notes"
	echo "generated notes" >>"$r/notes" ;;
download)
	[ "$1" = --pattern ] && [ "$3" = --dir ] || exit 64
	cp "$r/assets/$2" "$4/" ;;
upload)
	for file in "$@"; do
		name=$(basename "$file")
		[ ! -e "$r/assets/$name" ] || { echo "asset under the same name already exists: $name" >&2; exit 1; }
		if [ "$name" = "${GH_FAILS_ON:-}" ]; then echo "upload failed" >&2; exit 1; fi
		cp "$file" "$r/assets/$name"
	done ;;
edit)
	case $1 in
	--draft=false) echo false >"$r/draft" ;;
	--notes-file) cat "$2" >"$r/notes" ;;
	*) exit 64 ;;
	esac ;;
*) exit 64 ;;
esac
`

// gitHub is a stand-in GitHub, and what one release run has to publish.
type gitHub struct {
	dir, archives string
	env           []string
}

const (
	linuxArchive   = "scoot-1.2.3-linux-amd64.tar.gz"
	windowsArchive = "scoot-1.2.3-windows-amd64.zip"
)

func newGitHub(t *testing.T) *gitHub {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("release-github.sh is a shell script: its tests run on Linux")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(standInForGH), 0o755); err != nil {
		t.Fatal(err)
	}
	g := &gitHub{dir: t.TempDir()}
	g.env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GH_RELEASE=" + g.dir}
	g.built(t, "first", "gcc 15.2.0")
	return g
}

// built puts the archives of one build, and the compiler of scoot.exe, where
// the script is told to look.
func (g *gitHub) built(t *testing.T, which, gcc string) {
	t.Helper()
	g.archives = t.TempDir()
	for name, text := range map[string]string{linuxArchive: which + " linux", windowsArchive: which + " windows", "gcc.txt": gcc + "\n"} {
		if err := os.WriteFile(filepath.Join(g.archives, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func (g *gitHub) publish(t *testing.T, env ...string) result {
	t.Helper()
	return g.publishOf(t, builtFrom, env...)
}

// publishOf is a release run of a commit.
func (g *gitHub) publishOf(t *testing.T, commit string, env ...string) result {
	t.Helper()
	return script(t, append(slices.Clone(g.env), env...), "release-github.sh", "1.2.3", g.archives, filepath.Join(g.archives, "gcc.txt"), commit)
}

// read is a file of the release; empty when it is not there.
func (g *gitHub) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(g.dir, "v1.2.3", name))
	return string(b)
}

func (g *gitHub) assets() map[string]string {
	found := map[string]string{}
	entries, _ := os.ReadDir(filepath.Join(g.dir, "v1.2.3", "assets"))
	for _, e := range entries {
		found[e.Name()] = g.read("assets/" + e.Name())
	}
	return found
}

// wantRelease checks a complete, visible release holding these two archives.
func (g *gitHub) wantRelease(t *testing.T, r result, linux, windows string) {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("release-github.sh: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	want := map[string]string{
		linuxArchive: linux, windowsArchive: windows,
		"SHA256SUMS": fmt.Sprintf("%x  %s\n%x  %s\n", sha256.Sum256([]byte(linux)), linuxArchive, sha256.Sum256([]byte(windows)), windowsArchive),
	}
	if got := g.assets(); !maps.Equal(got, want) {
		t.Errorf("the release holds %q, want %q", got, want)
	}
	if draft := strings.TrimSpace(g.read("draft")); draft != "false" {
		t.Errorf("draft = %q: a complete release is visible", draft)
	}
}

func TestReleaseOnGitHubHoldsBothArchivesAndTheirSums(t *testing.T) {
	g := newGitHub(t)
	g.wantRelease(t, g.publish(t), "first linux", "first windows")
	notes := g.read("notes")
	if !strings.Contains(notes, "gcc 15.2.0") || !strings.Contains(notes, "generated notes") || !strings.Contains(notes, builtFrom) {
		t.Errorf("the notes do not hold the compiler of scoot.exe, the commit and the generated notes:\n%s", notes)
	}
}

// The tag was moved to another commit after a release that stopped half
// way: the run of the new commit adds nothing, so no release holds the
// archives of two commits.
func TestAReleaseOnGitHubOfAnotherCommitThanItsDraftAddsNothing(t *testing.T) {
	g := newGitHub(t)
	if r := g.publish(t, "GH_FAILS_ON="+windowsArchive); r.code == 0 {
		t.Fatal("a failed upload did not fail the script")
	}
	before := g.assets()
	g.built(t, "second", "gcc 15.3.0")
	r := g.publishOf(t, movedTo)
	if r.code == 0 || !strings.Contains(r.stderr, builtFrom) || !strings.Contains(r.stderr, movedTo) {
		t.Errorf("exit %d, stderr %q; want a refusal naming both commits", r.code, r.stderr)
	}
	if got := g.assets(); !maps.Equal(got, before) {
		t.Errorf("the release now holds %q, want it as it was, %q", got, before)
	}
	if draft := strings.TrimSpace(g.read("draft")); draft != "true" {
		t.Errorf("draft = %q: the half-made release is still not visible", draft)
	}
}

func TestAReleaseHalfMadeOnGitHubIsNotVisibleAndARerunFillsItIn(t *testing.T) {
	for _, stopped := range []string{linuxArchive, windowsArchive, "SHA256SUMS"} {
		t.Run("stopped at "+stopped, func(t *testing.T) {
			g := newGitHub(t)
			if r := g.publish(t, "GH_FAILS_ON="+stopped); r.code == 0 {
				t.Fatal("a failed upload did not fail the script")
			}
			if draft := strings.TrimSpace(g.read("draft")); draft != "true" {
				t.Errorf("draft = %q: a half-made release is not visible", draft)
			}
			linux, windows, gcc := "second linux", "second windows", "gcc 15.3.0"
			if _, there := g.assets()[linuxArchive]; there {
				linux = "first linux"
			}
			if _, there := g.assets()[windowsArchive]; there {
				windows, gcc = "first windows", "gcc 15.2.0"
			}
			// The rerun builds other bytes, with another compiler.
			g.built(t, "second", "gcc 15.3.0")
			g.wantRelease(t, g.publish(t), linux, windows)
			if notes := g.read("notes"); strings.Count(notes, "gcc 15.") != 1 || !strings.Contains(notes, gcc) || !strings.Contains(notes, "generated notes") {
				t.Errorf("the notes do not name %s alone beside the generated notes:\n%s", gcc, notes)
			}
		})
	}
}

func TestARerunOfAWholeReleaseChangesNothingOnGitHub(t *testing.T) {
	g := newGitHub(t)
	g.wantRelease(t, g.publish(t), "first linux", "first windows")
	notes := g.read("notes")
	if err := os.Remove(filepath.Join(g.dir, "log")); err != nil {
		t.Fatal(err)
	}
	g.built(t, "second", "gcc 15.3.0")
	g.wantRelease(t, g.publish(t), "first linux", "first windows")
	if g.read("notes") != notes {
		t.Errorf("the notes changed:\n%s", g.read("notes"))
	}
	log, _ := os.ReadFile(filepath.Join(g.dir, "log"))
	for _, line := range strings.Split(strings.TrimSpace(string(log)), "\n") {
		if !strings.HasPrefix(line, "view ") && !strings.HasPrefix(line, "download ") {
			t.Errorf("the rerun ran gh release %s", line)
		}
	}
}

// Someone took an archive off a whole release: another build's cannot stand
// in for it, since the published sums name the first one's bytes.
func TestAnArchiveThePublishedSumsDoNotNameIsRefused(t *testing.T) {
	g := newGitHub(t)
	g.wantRelease(t, g.publish(t), "first linux", "first windows")
	if err := os.Remove(filepath.Join(g.dir, "v1.2.3", "assets", windowsArchive)); err != nil {
		t.Fatal(err)
	}
	before := g.assets()
	g.built(t, "second", "gcc 15.3.0")
	r := g.publish(t)
	if r.code == 0 || !strings.Contains(r.stderr, windowsArchive) || !strings.Contains(r.stderr, "SHA256SUMS") {
		t.Errorf("exit %d, stderr %q; want a refusal naming the archive and SHA256SUMS", r.code, r.stderr)
	}
	if got := g.assets(); !maps.Equal(got, before) {
		t.Errorf("the release now holds %q, want it as it was, %q", got, before)
	}
}

// Only GitHub saying there is no release lets one be made.
func TestAGitHubThatDoesNotAnswerIsNotAMissingRelease(t *testing.T) {
	g := newGitHub(t)
	if err := os.WriteFile(filepath.Join(g.dir, "down"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := g.publish(t)
	if r.code == 0 || !strings.Contains(r.stderr, "error connecting") {
		t.Errorf("exit %d, stderr %q; want gh's own error", r.code, r.stderr)
	}
	log, _ := os.ReadFile(filepath.Join(g.dir, "log"))
	if strings.Contains(string(log), "create ") {
		t.Error("it went on to create a release")
	}
}

func TestARunWithAnArchiveMissingPublishesNothingOnGitHub(t *testing.T) {
	g := newGitHub(t)
	if err := os.Remove(filepath.Join(g.archives, windowsArchive)); err != nil {
		t.Fatal(err)
	}
	if r := g.publish(t); r.code == 0 || !strings.Contains(r.stderr, windowsArchive) {
		t.Errorf("exit %d, stderr %q; want a refusal naming %s", r.code, r.stderr, windowsArchive)
	}
	if len(g.assets()) != 0 || g.read("draft") != "" {
		t.Errorf("a release was made, holding %q", g.assets())
	}
}
