package internal_test

// The tests that no file names a guide that was moved read the files of the
// repository, and only those: a folder git ignores holds what a machine put
// there (an agent's worktree under .claude/worktrees, a cache), and a nested
// checkout is another repository's business.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// naming is one file that names a guide, and the name it uses.
type naming struct{ file, name string }

// filesThatName reads the text files of the checkout at root that git tracks
// or would track (a new file it does not ignore), but for the changed drivers
// and the specs, which give an account of the past, and says which of them
// hold one of the names, in any case of letters, and how many it read. Git is
// asked rather than the folders walked, so that what .gitignore names and a
// checkout nested in this one are not read.
func filesThatName(t *testing.T, root string, names []string) (found []naming, read int) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		t.Skipf("not a git checkout: %v", err)
	}
	seen := map[string]bool{}
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel == "" || seen[rel] || strings.HasPrefix(rel, "third_party/") || strings.HasPrefix(rel, "docs/specs/") {
			continue
		}
		seen[rel] = true
		switch filepath.Ext(rel) {
		case ".md", ".go", ".yaml", ".yml", ".py", ".sh", ".json", ".txt", "":
		default:
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		// A tracked file that is deleted and not yet committed is not there,
		// and a nested checkout is listed as its folder.
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		read++
		text := strings.ToLower(string(data))
		for _, name := range names {
			if strings.Contains(text, name) {
				found = append(found, naming{rel, name})
			}
		}
	}
	return found, read
}

// A made-up checkout: one tracked file and one new file name the guide, and
// so do a file of an ignored folder, a file of a nested checkout and a spec.
// Only the first two are the repository's to answer for.
func TestTheFilesReadForANameAreTheRepositorysOwn(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(rel, text string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const names = "See the Old Guide (old-guide.md).\n"
	write(".gitignore", "/.claude/worktrees/\n/build/\n")
	write("docs/tracked.md", names)
	write("docs/clean.md", "Nothing of the past.\n")
	write("docs/specs/past.md", names)
	write("third_party/driver/README.md", names)
	git(root, "init", "-q")
	git(root, "add", ".")
	write("docs/new.md", names)
	write(".claude/worktrees/agent-1/docs/tracked.md", names)
	write("build/notes.txt", names)
	write("nested/docs/page.md", names)
	git(filepath.Join(root, "nested"), "init", "-q")
	git(filepath.Join(root, "nested"), "add", ".")

	found, read := filesThatName(t, root, []string{"old-guide.md", "old guide"})
	var got []string
	for _, f := range found {
		got = append(got, f.file+": "+f.name)
	}
	slices.Sort(got)
	want := []string{"docs/new.md: old guide", "docs/new.md: old-guide.md", "docs/tracked.md: old guide", "docs/tracked.md: old-guide.md"}
	if !slices.Equal(got, want) {
		t.Errorf("the files that name the guide:\n got %q\nwant %q", got, want)
	}
	// The two pages that name the guide and the one that does not.
	if read != 3 {
		t.Errorf("%d files were read, and the repository's own are 3", read)
	}
}
