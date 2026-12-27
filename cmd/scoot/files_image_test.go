package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// What an operator does about a broken data file, through the image's CLI:
// the run fails on it, files accept records it, the next run loads the rest,
// files list shows both, and files forget has the file loaded once it is
// whole.
func TestImageFiles(t *testing.T) {
	img := image(t)
	t.Parallel()
	f := testdb.New(t)
	const header = "Order No,Units\n"
	drop := projectDir(t, map[string]string{"in/orders-1.csv": header + "A-0001\n", "in/orders-2.csv": header + "A-0002,3\n"})
	dir := imageProject(t, f, map[string]string{
		"orders": "source: share\nfiles: in/orders-*.csv\nformat: csv\ntarget: " + f.Table("orders") + "\nstrategy: append\ncolumns:\n  order_no: nvarchar(20)\n  units: int\n",
	}, map[string]string{"sources/share.yaml": "type: local\nroot: /drop\n"})
	scoot := func(command string, args ...string) result {
		t.Helper()
		cmd, stdout, stderr := scootContainer(t, img, dir, f.Env(), []string{"--volume", drop + ":/drop:ro"}, command, args...)
		if err := cmd.Run(); err != nil {
			if _, exited := err.(*exec.ExitError); !exited {
				t.Fatalf("docker run: %v", err)
			}
		}
		return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
	}
	held := func() string {
		t.Helper()
		return mssql.String(f.Query("SELECT STRING_AGG(order_no, N' ') WITHIN GROUP (ORDER BY order_no) FROM " + f.Table("orders"))[0][0])
	}

	if r := scoot("run"); r.code != 1 || !strings.Contains(r.stderr, "in/orders-1.csv") {
		t.Fatalf("the run that meets the broken file: exit %d\n%s", r.code, r.stderr)
	}
	if r := scoot("files", "accept", "orders", "--file", "in/orders-9.csv"); r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "files_refused") {
		t.Errorf("files accept of a file that is not there: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := scoot("files", "accept", "orders", "--file", "in/orders-1.csv", "--dry-run"); r.code != 0 || !strings.Contains(r.stdout, "would accept in/orders-1.csv") {
		t.Errorf("files accept --dry-run: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := scoot("files", "accept", "orders", "--file", "in/orders-1.csv"); r.code != 0 || !strings.Contains(r.stdout, "accepted in/orders-1.csv") {
		t.Fatalf("files accept: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := scoot("run"); r.code != 0 || held() != "A-0002" {
		t.Fatalf("the run after it: exit %d, the target holds %s\n%s", r.code, held(), r.stderr)
	}
	if r := scoot("files", "list", "orders"); r.code != 0 || !strings.Contains(r.stdout, "2 loaded files, 1 accepted") {
		t.Errorf("files list: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := scoot("files", "list", "orders", "--file", "in/*-1.csv", "--format", "json"); r.code != 0 || !strings.Contains(r.stdout, `"file_name":"in/orders-1.csv"`) ||
		!strings.Contains(r.stdout, `"accepted":true`) || strings.Contains(r.stdout, "orders-2.csv") {
		t.Errorf("files list --format json: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}

	// The file arrives again, whole.
	if err := os.WriteFile(filepath.Join(drop, "in", "orders-1.csv"), []byte(header+"A-0001,5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := scoot("run"); r.code != 1 || !strings.Contains(r.stderr, "changed_file") {
		t.Errorf("the run that meets the changed file: exit %d\n%s", r.code, r.stderr)
	}
	if r := scoot("files", "forget", "orders", "--file", "in/orders-1.csv"); r.code != 0 || !strings.Contains(r.stdout, "forgot in/orders-1.csv") {
		t.Fatalf("files forget: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := scoot("run"); r.code != 0 || held() != "A-0001 A-0002" {
		t.Errorf("the last run: exit %d, the target holds %s, want A-0001 A-0002\n%s", r.code, held(), r.stderr)
	}
}
