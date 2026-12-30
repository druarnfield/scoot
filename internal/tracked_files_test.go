package internal_test

// The tests that read the whole repository read what git tracks: what else a
// machine holds below the root (an agent's worktree under .claude/worktrees, a
// spike nobody has added, a cache) is not the repository's to answer for.

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// trackedFiles lists the files of the checkout at root that git tracks, as
// slash-separated paths below it. One deleted and not yet committed is still
// listed, and so is the folder of a submodule: a caller reads regular files
// that are there. A new file is listed once it is added.
//
// Where git is not to be had (no git on the machine, a copy of the source that
// is not a checkout, a checkout git refuses to read) every folder is walked
// instead, so that what reads the list is still held to something: all but
// .git, .cache, .claude/worktrees and spikes, which are never the
// repository's.
func trackedFiles(t *testing.T, root string) []string {
	t.Helper()
	// An empty list is a copy of the source inside some other checkout.
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached").Output()
	if err == nil && len(out) > 0 {
		files := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
		// A file in a merge conflict is listed once for each side.
		return slices.Compact(files)
	}
	t.Logf("git lists no files of %s (%v): its folders are walked", root, err)
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !d.IsDir() {
			files = append(files, rel)
			return nil
		}
		switch rel {
		case ".git", ".cache", ".claude/worktrees", "spikes":
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// madeUpCheckout is a new checkout holding tracked, and then untracked, which
// is written after the add.
func madeUpCheckout(t *testing.T, tracked, untracked map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	writeFiles(t, root, tracked)
	git("init", "-q")
	git("add", ".")
	writeFiles(t, root, untracked)
	return root
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A made-up checkout: a tracked script names the version a second time, and so
// do a file of an ignored worktree and a spike that git does not track.
func TestASecondDuckDBPinIsLookedForOnlyInWhatGitTracks(t *testing.T) {
	const names = "duckdb 2.0.1\n"
	root := madeUpCheckout(t, map[string]string{
		"go.mod":     "require github.com/duckdb/duckdb-go/v2 v2.20001.0\n",
		".gitignore": "/.claude/worktrees/\n",
		"run.sh":     names,
	}, map[string]string{
		".claude/worktrees/agent-1/run.sh": names,
		"spikes/round-trip/run.sh":         names,
	})

	got := secondDuckDBPins(t, root)
	want := []string{`run.sh:1 names DuckDB 2.0.1 ("duckdb 2.0.1"); the driver line in go.mod is the only pin`}
	if !slices.Equal(got, want) {
		t.Errorf("the second pins:\n got %q\nwant %q", got, want)
	}
}

// A copy of the source that is no checkout, as an image build holds one.
func TestAFolderThatIsNoCheckoutIsWalked(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"run.sh":                         "",
		"scripts/build.sh":               "",
		".cache/tool":                    "",
		".claude/worktrees/agent-1/a.sh": "",
		".claude/settings.json":          "",
		"spikes/round-trip/run.sh":       "",
	})

	got := trackedFiles(t, root)
	want := []string{".claude/settings.json", "run.sh", "scripts/build.sh"}
	if !slices.Equal(got, want) {
		t.Errorf("the files of a folder git knows nothing of:\n got %q\nwant %q", got, want)
	}
}
