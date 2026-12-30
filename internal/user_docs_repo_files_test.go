package internal_test

// The tests that no file names a guide that was moved read the files of the
// repository, and only those (trackedFiles).

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// naming is one file that names a guide, and the name it uses.
type naming struct{ file, name string }

// filesThatName reads the text files of the checkout at root that git tracks,
// but for the changed drivers and the specs, which give an account of the past,
// and says which of them hold one of the names, in any case of letters, and how
// many it read.
func filesThatName(t *testing.T, root string, names []string) (found []naming, read int) {
	t.Helper()
	for _, rel := range trackedFiles(t, root) {
		if strings.HasPrefix(rel, "third_party/") || strings.HasPrefix(rel, "docs/specs/") {
			continue
		}
		switch filepath.Ext(rel) {
		case ".md", ".go", ".yaml", ".yml", ".py", ".sh", ".json", ".txt", "":
		default:
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		// A tracked file that is deleted and not yet committed is not there,
		// and a submodule is listed as its folder.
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

// A made-up checkout: a tracked file names the guide, and so do a new file
// that is not added, a spike, a file of an ignored folder, a spec and a changed
// driver. Only the first is the repository's to answer for.
func TestTheFilesReadForANameAreTheRepositorysOwn(t *testing.T) {
	const names = "See the Old Guide (old-guide.md).\n"
	root := madeUpCheckout(t, map[string]string{
		".gitignore":                   "/.claude/worktrees/\n",
		"docs/tracked.md":              names,
		"docs/clean.md":                "Nothing of the past.\n",
		"docs/specs/past.md":           names,
		"third_party/driver/README.md": names,
	}, map[string]string{
		"docs/new.md": names,
		".claude/worktrees/agent-1/docs/tracked.md": names,
		"spikes/round-trip/notes.txt":               names,
	})

	found, read := filesThatName(t, root, []string{"old-guide.md", "old guide"})
	var got []string
	for _, f := range found {
		got = append(got, f.file+": "+f.name)
	}
	slices.Sort(got)
	want := []string{"docs/tracked.md: old guide", "docs/tracked.md: old-guide.md"}
	if !slices.Equal(got, want) {
		t.Errorf("the files that name the guide:\n got %q\nwant %q", got, want)
	}
	// The page that names the guide and the one that does not.
	if read != 2 {
		t.Errorf("%d files were read, and the repository's own are 2", read)
	}
}
