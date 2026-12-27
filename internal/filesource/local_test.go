package filesource_test

// The driver interface of the file source kinds, for local on a temp folder
// (file sources spec #394, section 13 and Testing Decisions): list the names
// under a prefix, each with its size and modified time.

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/filesource"
)

// share makes a root that holds the files named, each with its content.
func share(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func names(files []filesource.File) string {
	var out []string
	for _, f := range files {
		out = append(out, f.Name)
	}
	return strings.Join(out, " ")
}

func TestALocalRootListsTheNamesUnderAPrefixInNameOrder(t *testing.T) {
	root := share(t, map[string]string{
		"orders.csv": "a\n1\n", "orders.csv.part": "a", "returns.csv": "a\n",
		"2026/orders-11.csv": "a\n1\n2\n", "2026/orders-12.csv": "a\n", "2026/Orders-01.csv": "a\n", "2026/q4/orders-10.csv": "a\n",
	})
	local := filesource.Local(root)
	for _, c := range []struct {
		prefix string
		deep   bool
		want   string
	}{
		{"orders.csv", false, "orders.csv orders.csv.part"},
		{"", false, "orders.csv orders.csv.part returns.csv"},
		{"", true, "2026/Orders-01.csv 2026/orders-11.csv 2026/orders-12.csv 2026/q4/orders-10.csv orders.csv orders.csv.part returns.csv"},
		// Byte by byte, so a capital sorts first; a folder below is not listed
		// unless asked for.
		{"2026/", false, "2026/Orders-01.csv 2026/orders-11.csv 2026/orders-12.csv"},
		{"2026/orders-", false, "2026/orders-11.csv 2026/orders-12.csv"},
		{"2026/", true, "2026/Orders-01.csv 2026/orders-11.csv 2026/orders-12.csv 2026/q4/orders-10.csv"},
		{"2026/q", true, "2026/q4/orders-10.csv"},
		{"missing.csv", false, ""},
		// A folder that is not there holds no name: an S3 prefix says no more.
		{"2027/orders.csv", false, ""},
	} {
		files, err := local.List(context.Background(), c.prefix, c.deep)
		if err != nil {
			t.Errorf("List(%q, %v): %v", c.prefix, c.deep, err)
			continue
		}
		if got := names(files); got != c.want {
			t.Errorf("List(%q, %v) = %s, want %s", c.prefix, c.deep, got, c.want)
		}
	}
}

func TestALocalListingGivesEachFilesSizeAndModifiedTime(t *testing.T) {
	root := share(t, map[string]string{"2026/orders.csv": "a\n1\n2\n"})
	modified := time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(root, "2026", "orders.csv"), modified, modified); err != nil {
		t.Fatal(err)
	}
	files, err := filesource.Local(root).List(context.Background(), "2026/orders.csv", false)
	if err != nil || len(files) != 1 {
		t.Fatalf("List: %v, %v", files, err)
	}
	if f := files[0]; f.Name != "2026/orders.csv" || f.Size != 6 || !f.Modified.Equal(modified) || f.ETag != "" {
		t.Errorf("the listing gives %+v, want 6 bytes modified at %s and no ETag", f, modified)
	}
}

func TestALocalDataFileIsReadWhereItIs(t *testing.T) {
	root := share(t, map[string]string{"2026/orders.csv": "a\n"})
	if got, want := filesource.Local(root).Path("2026/orders.csv"), filepath.Join(root, "2026", "orders.csv"); got != want {
		t.Errorf("Path = %s, want %s", got, want)
	}
}

func TestALocalRootIsCheckedToExistToBeAFolderAndToBeListable(t *testing.T) {
	root := share(t, map[string]string{"orders.csv": "a\n"})
	if err := filesource.Local(root).Check(context.Background()); err != nil {
		t.Errorf("a root that is a folder: %v", err)
	}
	for _, c := range []struct{ name, root, want string }{
		{"a root that is not there", filepath.Join(root, "gone"), "does not exist"},
		{"a root that is a file", filepath.Join(root, "orders.csv"), "is not a folder"},
	} {
		err := filesource.Local(c.root).Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), c.root) {
			t.Errorf("%s: got %v, want an error that names %s and says it %s", c.name, err, c.root, c.want)
		}
		// A listing fails as the check does, and never passes for an empty one.
		if _, err := filesource.Local(c.root).List(context.Background(), "orders.csv", false); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s, listed: got %v, want an error that says it %s", c.name, err, c.want)
		}
	}
}

func TestALocalRootThatCannotBeListedFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a folder's permission bits do not stop this user")
	}
	root := share(t, map[string]string{"orders.csv": "a\n", "2026/orders.csv": "a\n"})
	locked := filepath.Join(root, "2026")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if _, err := filesource.Local(root).List(context.Background(), "2026/orders.csv", false); err == nil || !strings.Contains(err.Error(), "cannot be listed") {
		t.Errorf("a folder that cannot be listed: got %v, want an error that says so", err)
	}
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
	if err := filesource.Local(root).Check(context.Background()); err == nil || !strings.Contains(err.Error(), "cannot be listed") {
		t.Errorf("a root that cannot be listed: got %v, want an error that says so", err)
	}
}

func TestAListingStopsWhenItsContextEnds(t *testing.T) {
	root := share(t, map[string]string{"orders.csv": "a\n"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := filesource.Local(root).List(ctx, "", true); err == nil {
		t.Error("a listing under an ended context gave no error")
	}
}
