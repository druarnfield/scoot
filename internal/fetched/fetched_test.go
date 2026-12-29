package fetched_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/fetched"
)

// holdIn, when set, makes this test binary a process that holds a folder of
// fetched copies under the directory named until it is killed.
const holdIn = "SCOOT_TEST_HOLD_A_FOLDER_IN"

func TestMain(m *testing.M) {
	if under := os.Getenv(holdIn); under != "" {
		folder, err := fetched.NewFolder(under)
		if err != nil {
			_, _ = os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(2)
		}
		if err := os.WriteFile(filepath.Join(folder.Path(), "000001-orders.csv"), []byte("id\n1\n"), 0o600); err != nil {
			_, _ = os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString(folder.Path() + "\n")
		time.Sleep(time.Hour) // until killed: nothing is deleted
		os.Exit(2)
	}
	os.Exit(m.Run())
}

func folders(t *testing.T, under string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(under, "fetched-*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAFolderIsTheProcesssOwnAndKeepsEveryOtherAccountOut(t *testing.T) {
	under := t.TempDir()
	folder, err := fetched.NewFolder(under)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(folder.Path()) != under || !strings.HasPrefix(filepath.Base(folder.Path()), "fetched-") {
		t.Errorf("the folder is %s, want fetched-… in %s", folder.Path(), under)
	}
	info, err := os.Stat(folder.Path())
	if err != nil {
		t.Fatal(err)
	}
	if os.PathSeparator == '/' && info.Mode().Perm() != 0o700 {
		t.Errorf("the folder's mode is %o, want 700", info.Mode().Perm())
	}
	folder.Remove()
	if left := folders(t, under); len(left) != 0 {
		t.Errorf("a removed folder left %v", left)
	}
	folder.Remove() // a second time does nothing
}

func TestASweepLeavesAFolderThisProcessHolds(t *testing.T) {
	under := t.TempDir()
	one, err := fetched.NewFolder(under)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Remove()
	other, err := fetched.NewFolder(under)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Remove()
	if removed := fetched.Sweep(under); removed != 0 {
		t.Errorf("the sweep removed %d folders that are held", removed)
	}
	if left := folders(t, under); len(left) != 2 {
		t.Errorf("the folders after the sweep are %v, want the two that are held", left)
	}
}

func TestASweepRemovesAFolderWithNoLockAndLeavesWhatIsNoFolderOfCopies(t *testing.T) {
	under := t.TempDir()
	// What a scoot from before the lock left, and what a process killed
	// between the folder and its lock leaves.
	leftover := filepath.Join(under, "fetched-123456")
	if err := os.Mkdir(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leftover, "000001-orders.csv"), []byte("id\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// DuckDB's own files are in the same directory.
	spill := filepath.Join(under, "duckdb_temp_storage_DEFAULT-0.tmp")
	if err := os.WriteFile(spill, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	named := filepath.Join(under, "fetched-notes.txt")
	if err := os.WriteFile(named, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if removed := fetched.Sweep(under); removed != 1 {
		t.Errorf("the sweep removed %d folders, want 1", removed)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Errorf("the folder nobody holds is still there: %v", err)
	}
	for _, kept := range []string{spill, named} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("the sweep touched %s: %v", kept, err)
		}
	}
	if removed := fetched.Sweep(filepath.Join(under, "not-there")); removed != 0 {
		t.Errorf("a sweep of a directory that is not there removed %d", removed)
	}
}

// The lock is the system's: it goes when the process that took it ends,
// however it ends, and not before.
func TestAFolderIsRemovedByTheNextSweepOnceItsProcessIsKilledAndNotBefore(t *testing.T) {
	under := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	holder := exec.Command(self)
	holder.Env = append(os.Environ(), holdIn+"="+under)
	holder.Stderr = os.Stderr
	out, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	killed := false
	defer func() {
		if !killed {
			_ = holder.Process.Kill()
			_ = holder.Wait()
		}
	}()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("the process that holds a folder said %q: %v", line, err)
	}
	held := strings.TrimSpace(line)

	if removed := fetched.Sweep(under); removed != 0 {
		t.Errorf("the sweep removed %d folders while another process held one", removed)
	}
	if _, err := os.Stat(filepath.Join(held, "000001-orders.csv")); err != nil {
		t.Fatalf("the copy of a living process is gone: %v", err)
	}

	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = holder.Wait()
	killed = true
	if removed := fetched.Sweep(under); removed != 1 {
		t.Errorf("the sweep after the kill removed %d folders, want 1", removed)
	}
	if left := folders(t, under); len(left) != 0 {
		t.Errorf("the killed process's folder is still there: %v", left)
	}
}

func TestFreeIsTheSpaceLeftUnderADirectory(t *testing.T) {
	free, err := fetched.Free(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if free == 0 {
		t.Error("a temp directory that was just written to has 0 bytes free")
	}
	if _, err := fetched.Free(filepath.Join(t.TempDir(), "not-there")); err == nil {
		t.Error("the free space of a directory that is not there was read")
	}
}
