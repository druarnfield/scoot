package filesource_test

// A listing that looks in the folders below its prefix, as a file pattern
// with a wildcard for a folder asks for (issue #400).

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/filesource"
)

func linked(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Skipf("this user cannot make a link: %v", err)
	}
}

// A link back to a folder it is in would give the same data files again under
// ever longer names, and their rows with them.
func TestALinkBackToAFolderItIsInIsNotFollowed(t *testing.T) {
	root := share(t, map[string]string{"drop/a.csv": "a\n", "drop/2026/b.csv": "a\n", "other/c.csv": "a\n"})
	linked(t, filepath.Join(root, "drop"), filepath.Join(root, "drop", "2026", "again"))
	linked(t, root, filepath.Join(root, "drop", "top"))
	// A link to a folder beside it is followed: it is not in it.
	linked(t, filepath.Join(root, "other"), filepath.Join(root, "drop", "beside"))
	files, err := filesource.Local(root).List(context.Background(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(files), "drop/2026/b.csv drop/a.csv drop/beside/c.csv other/c.csv"; got != want {
		t.Errorf("the listing is\n  %s\nwant\n  %s", got, want)
	}
}

// A file that is listed and cannot be looked at is not passed over: the run
// would load less than the folder holds and say nothing.
func TestAFolderWhoseFilesCannotBeLookedAtFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a folder's permission bits do not stop this user")
	}
	root := share(t, map[string]string{"drop/a.csv": "a\n", "drop/2026/b.csv": "a\n"})
	folder := filepath.Join(root, "drop", "2026")
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	for _, c := range []struct {
		mode os.FileMode
		want string
	}{
		{0o444, "drop/2026/b.csv cannot be read"}, // its names can be read, and nothing of them
		{0, "cannot be listed"},
	} {
		if err := os.Chmod(folder, c.mode); err != nil {
			t.Fatal(err)
		}
		files, err := filesource.Local(root).List(context.Background(), "drop/", true)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("a folder of mode %o below the prefix: got %s and %v, want an error that says %s", c.mode, names(files), err, c.want)
		}
	}
}

func TestALinkThatLeadsNowhereIsNotAFile(t *testing.T) {
	root := share(t, map[string]string{"a.csv": "a\n"})
	linked(t, filepath.Join(root, "gone.csv"), filepath.Join(root, "b.csv"))
	files, err := filesource.Local(root).List(context.Background(), "", true)
	if err != nil || names(files) != "a.csv" {
		t.Errorf("got %s and %v, want a.csv alone", names(files), err)
	}
}
