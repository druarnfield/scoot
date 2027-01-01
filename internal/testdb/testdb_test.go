//go:debug x509negativeserial=1

package testdb

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/sqltext"
)

// The variables that turn this test binary into the child of
// TestABinaryDropsItsDatabasesWhenItExits: what the child does, and the file
// it writes its database's name to.
const (
	envChild    = "SCOOT_TESTDB_CHILD"
	envChildOut = "SCOOT_TESTDB_CHILD_OUT"
)

func TestMain(m *testing.M) {
	if os.Getenv(envChild) == "no main" {
		// The child of TestAFixtureIsRefusedWithoutTheHarnesssMain: a
		// package whose test main forgot the harness.
		os.Exit(m.Run())
	}
	os.Exit(Main(m))
}

// Nothing would drop the database of a binary whose tests do not run under
// Main, so the first fixture fails and says what to add.
func TestAFixtureIsRefusedWithoutTheHarnesssMain(t *testing.T) {
	t.Parallel()
	if _, have := MSSQL(""); !have {
		t.Skip("needs the test databases")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestChild$", "-test.count=1")
	cmd.Env = append(os.Environ(), envChild+"=no main", envChildOut+"="+filepath.Join(t.TempDir(), "database"))
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "testdb.Main") {
		t.Errorf("a fixture without the harness's main: %v\n%s\nwant a failure that names testdb.Main", err, out)
	}
}

func exists(f *Fixture, database string) bool {
	f.t.Helper()
	return f.Query("SELECT DB_ID(" + sqltext.NString(database) + ")")[0][0] != nil
}

func TestTheDatabaseIsThisBinarysOwn(t *testing.T) {
	t.Parallel()
	f := New(t)
	if !strings.HasPrefix(Database(), DatabasePrefix) || Database() == DatabasePrefix {
		t.Fatalf("the database is %q; want a name of this binary's own that starts %q", Database(), DatabasePrefix)
	}
	if got := fmt.Sprint(f.Query("SELECT DB_NAME()")[0][0]); got != Database() {
		t.Errorf("the fixture works in %q, not in %q", got, Database())
	}
	old := f.SQLServer2017()
	if got := fmt.Sprint(old.Query("SELECT DB_NAME()")[0][0]); got != Database() {
		t.Errorf("the SQL Server 2017 fixture works in %q, not in %q", got, Database())
	}
}

// TestChild is the body of the child process, and does nothing in any other.
func TestChild(t *testing.T) {
	mode := os.Getenv(envChild)
	if mode == "" {
		t.Skip("only runs as the child of TestABinaryDropsItsDatabasesWhenItExits")
	}
	f := New(t)
	if _, have := MSSQL2017(""); have {
		f.SQLServer2017()
	}
	// A database a test made beside the binary's own and did not drop.
	if err := createDatabase(context.Background(), f.db, Database()+"_left", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv(envChildOut), []byte(Database()), 0o600); err != nil {
		t.Fatal(err)
	}
	switch mode {
	case "fail":
		t.Fatal("failing, as the parent asked")
	case "signal":
		time.Sleep(time.Minute)
	}
}

func TestABinaryDropsItsDatabasesWhenItExits(t *testing.T) {
	t.Parallel()
	f := New(t)
	var old *SQLServer2017
	if _, have := MSSQL2017(""); have {
		old = f.SQLServer2017()
	}
	for _, mode := range []string{"pass", "fail", "signal"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "database")
			cmd := exec.Command(os.Args[0], "-test.run=^TestChild$", "-test.count=1")
			cmd.Env = append(os.Environ(), envChild+"="+mode, envChildOut+"="+out)
			output := &strings.Builder{}
			cmd.Stdout, cmd.Stderr = output, output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if mode == "signal" {
				deadline := time.Now().Add(2 * time.Minute)
				for {
					if _, err := os.Stat(out); err == nil {
						break
					}
					if time.Now().After(deadline) {
						_ = cmd.Process.Kill()
						t.Fatalf("the child never made its database\n%s", output)
					}
					time.Sleep(100 * time.Millisecond)
				}
				if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			err := cmd.Wait()
			if (err == nil) != (mode == "pass") {
				t.Fatalf("the child ended with %v\n%s", err, output)
			}
			name, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("the child did not say what its database was: %v\n%s", err, output)
			}
			child := string(name)
			if child == Database() || !strings.HasPrefix(child, DatabasePrefix) {
				t.Fatalf("the child worked in %q; this binary works in %q", child, Database())
			}
			for _, database := range []string{child, child + "_left"} {
				if exists(f, database) {
					t.Errorf("%s is still on SQL Server 2019 after its binary ended\n%s", database, output)
				}
			}
			if old != nil {
				if old.Query("SELECT DB_ID(" + sqltext.NString(child) + ")")[0][0] != nil {
					t.Errorf("%s is still on SQL Server 2017 after its binary ended", child)
				}
			}
		})
	}
}

func TestTheSweepDropsOnlyOldDatabasesOfItsPrefix(t *testing.T) {
	t.Parallel()
	f := New(t)
	ctx := context.Background()
	// A prefix of this test's own stands for the harness's: a sweep of the
	// real one with no age would drop the databases of tests running now.
	prefix := Database() + "_" + f.Schema + "_"
	mine, other := prefix+"a", Database()+"_"+f.Schema+"x"
	for _, database := range []string{mine, other} {
		if err := createDatabase(ctx, f.db, database, ""); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			f.Exec(fmt.Sprintf("IF DB_ID(%s) IS NOT NULL DROP DATABASE %s", sqltext.NString(database), sqltext.Bracket(database)))
		})
	}

	if _, err := execOn(ctx, f.db, dropDatabases(prefix, leftoverAge)); err != nil {
		t.Fatal(err)
	}
	if !exists(f, mine) {
		t.Fatalf("a sweep of databases older than %v dropped one made a moment ago", leftoverAge)
	}

	if _, err := execOn(ctx, f.db, dropDatabases(prefix, 0)); err != nil {
		t.Fatal(err)
	}
	if exists(f, mine) {
		t.Error("the sweep left a database of its prefix that was old enough")
	}
	if !exists(f, other) {
		t.Error("the sweep dropped a database that does not have its prefix")
	}
}

func TestTheOracleSweepDropsOnlyOldObjectsOfItsPrefix(t *testing.T) {
	t.Parallel()
	o := NewOracle(t)
	ctx := context.Background()
	count := func() string {
		return fmt.Sprint(o.Query(fmt.Sprintf(
			"SELECT COUNT(*) FROM ALL_OBJECTS WHERE OWNER = '%s' AND OBJECT_NAME LIKE '%s%%'", OracleSchema, o.prefix))[0][0])
	}
	o.Admin("CREATE TABLE " + o.Table("LEFT") + " (ID NUMBER(10))")
	o.Admin("CREATE VIEW " + o.Table("LEFT_V") + " AS SELECT ID FROM " + o.Table("LEFT"))
	sweep := func(olderThan time.Duration) error {
		return dropOracleObjects(ctx, o.db, o.prefix, olderThan)
	}
	t.Cleanup(func() { _ = sweep(0) })

	if err := sweep(leftoverAge); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != "2" {
		t.Fatalf("a sweep of objects older than %v left %s of the 2 made a moment ago", leftoverAge, got)
	}
	if err := sweep(0); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != "0" {
		t.Errorf("the sweep left %s objects of its prefix that were old enough", got)
	}
}
