package main_test

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A signalled run stops "within about 5 seconds"; docker needs a moment more
// to deliver the signal and to notice the container is gone.
const (
	stopBound   = 5 * time.Second
	dockerSlack = 3 * time.Second
)

// growingSource makes a source `big` of 1,000 rows times the number in its
// `scale` table, which starts at 1, and an append pipeline `big` over it.
func growingSource(t *testing.T, f *testdb.Fixture) string {
	t.Helper()
	f.Exec("CREATE TABLE " + f.Table("k") + " (id int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("k") + " SELECT TOP 2000 ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) FROM sys.all_columns a CROSS JOIN sys.all_columns b")
	f.Exec("CREATE TABLE " + f.Table("scale") + " (n int NOT NULL)")
	f.Exec("INSERT INTO " + f.Table("scale") + " VALUES (1)")
	f.Exec(fmt.Sprintf(`CREATE VIEW %s AS
SELECT a.id * 1000 + b.id AS id, REPLICATE(N'x', 60) AS filler
FROM %s a CROSS JOIN %s b
WHERE b.id <= 1000 AND a.id <= (SELECT n FROM %s)`, f.Table("big"), f.Table("k"), f.Table("k"), f.Table("scale")))
	return imageProject(t, f, map[string]string{
		"big": "source: src\ntable: " + f.Table("big") + "\ntarget: " + f.Table("big_dst") + "\nstrategy: append\n",
	})
}

// untilItsLoadBegins waits until the load table of growingSource's pipeline
// exists. A run that ends before, or that never gets there, fails the test,
// the latter once it is killed.
func untilItsLoadBegins(t *testing.T, f *testdb.Fixture, exited <-chan error, stderr fmt.Stringer, kill func()) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for mssql.Null(f.Query("SELECT OBJECT_ID(N'" + f.Table("scoot_load_big_dst") + "')")[0][0]) {
		select {
		case err := <-exited:
			t.Fatalf("the run ended before its load began: %v\n%s", err, stderr)
		default:
		}
		if time.Now().After(deadline) {
			kill()
			t.Fatalf("the load never began:\n%s", stderr)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// signalDuringLoad starts a run of 2,000,000 rows in a container, sends it
// the signal once its load table exists, and returns how it ended and how
// long after the signal.
func signalDuringLoad(t *testing.T, img, dir string, f *testdb.Fixture, signal string) (result, time.Duration) {
	t.Helper()
	f.Exec("UPDATE " + f.Table("scale") + " SET n = 2000")
	name := "scoot-test-" + f.Project
	cmd, stdout, stderr := scootContainer(t, img, dir, f.Env(), []string{"--name", name}, "run")
	if err := cmd.Start(); err != nil {
		t.Fatalf("docker run: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	untilItsLoadBegins(t, f, exited, stderr, func() { _ = exec.Command("docker", "kill", name).Run() })
	if out, err := exec.Command("docker", "kill", "--signal", signal, name).CombinedOutput(); err != nil {
		t.Fatalf("docker kill --signal %s: %v\n%s", signal, err, out)
	}
	sent := time.Now()
	var err error
	select {
	case err = <-exited:
	case <-time.After(time.Minute):
		_ = exec.Command("docker", "kill", name).Run()
		t.Fatalf("the container did not end within a minute of %s:\n%s", signal, stderr)
	}
	took := time.Since(sent)
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("docker run: %v", err)
	}
	return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}, took
}

// lastRun is the outcome of the project's latest run and of its pipeline
// run.
func lastRun(t *testing.T, f *testdb.Fixture) (run, pipelineRun string) {
	t.Helper()
	rows := f.Query(`SELECT TOP 1 r.outcome AS run_outcome, pr.outcome AS pipeline_outcome FROM _scoot.runs r
LEFT JOIN _scoot.pipeline_runs pr ON pr.run_id = r.run_id
WHERE r.project = N'` + f.Project + `' ORDER BY r.run_id DESC`)
	if len(rows) != 1 {
		t.Fatalf("%d runs rows for the project", len(rows))
	}
	return mssql.String(rows[0][0]), mssql.String(rows[0][1])
}

func count(t *testing.T, f *testdb.Fixture, table string) int64 {
	t.Helper()
	return mssql.Int(f.Query("SELECT COUNT_BIG(*) FROM " + f.Table(table))[0][0])
}

func TestImageInterruption(t *testing.T) {
	img := image(t)

	t.Run("SIGTERM during a load stops the run in time with the target untouched", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		dir := growingSource(t, f)
		if r := scootRun(t, img, dir, f.Env()); r.code != 0 {
			t.Fatalf("the first run: exit %d\n%s", r.code, r.stderr)
		}

		r, took := signalDuringLoad(t, img, dir, f, "TERM")
		if r.code != 143 {
			t.Errorf("exit %d, want 143:\n%s", r.code, r.stderr)
		}
		if took > stopBound+dockerSlack {
			t.Errorf("the container ended %s after SIGTERM, want within %s", took, stopBound+dockerSlack)
		}
		// A WARN line names the signal, and the closing line is last.
		lines := logLines(t, r)
		var named bool
		for _, line := range lines {
			if line[0] == "WARN" && strings.Contains(line[2], "received SIGTERM") {
				named = true
			}
		}
		if !named {
			t.Errorf("no WARN line names the signal:\n%s", r.stderr)
		}
		closing := lines[len(lines)-1]
		if !strings.Contains(closing[2], " interrupted in ") || !strings.HasSuffix(closing[2], ": 0 succeeded, 1 interrupted") {
			t.Errorf("closing line: %v", closing)
		}
		// The target is as the first run left it, and the rows say what
		// happened.
		if n := count(t, f, "big_dst"); n != 1000 {
			t.Errorf("the target holds %d rows, want the first run's 1,000", n)
		}
		if run, pipelineRun := lastRun(t, f); run != "interrupted" || pipelineRun != "interrupted" {
			t.Errorf("the run is recorded as %s and its pipeline run as %s, want both interrupted", run, pipelineRun)
		}

		// Nothing is held: the next run appends, and leaves no load table.
		f.Exec("UPDATE " + f.Table("scale") + " SET n = 1")
		if r := scootRun(t, img, dir, f.Env()); r.code != 0 {
			t.Fatalf("the next run: exit %d\n%s", r.code, r.stderr)
		}
		if n := count(t, f, "big_dst"); n != 2000 {
			t.Errorf("the target holds %d rows after the next run, want 2,000", n)
		}
		if !mssql.Null(f.Query("SELECT OBJECT_ID(N'" + f.Table("scoot_load_big_dst") + "')")[0][0]) {
			t.Error("a load table is left after the next run")
		}
	})

	t.Run("a killed run holds no lock, and the next run marks its rows interrupted and removes its load table", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		dir := growingSource(t, f)
		if r := scootRun(t, img, dir, f.Env()); r.code != 0 {
			t.Fatalf("the first run: exit %d\n%s", r.code, r.stderr)
		}

		r, _ := signalDuringLoad(t, img, dir, f, "KILL")
		if r.code != 137 {
			t.Errorf("exit %d, want 137:\n%s", r.code, r.stderr)
		}
		// The process recorded nothing, and the target is untouched.
		if run, pipelineRun := lastRun(t, f); run != "running" || pipelineRun != "running" {
			t.Errorf("the killed run is recorded as %s and its pipeline run as %s, want both still running", run, pipelineRun)
		}
		if n := count(t, f, "big_dst"); n != 1000 {
			t.Errorf("the target holds %d rows, want the first run's 1,000", n)
		}
		killed := mssql.String(f.Query("SELECT TOP 1 run_id FROM _scoot.runs WHERE project = N'" + f.Project + "' ORDER BY run_id DESC")[0][0])

		// The next run takes the target's lock, marks the dead run's rows
		// and drops what it left.
		f.Exec("UPDATE " + f.Table("scale") + " SET n = 1")
		next := scootRun(t, img, dir, f.Env())
		if next.code != 0 {
			t.Fatalf("the next run: exit %d\n%s", next.code, next.stderr)
		}
		if !strings.Contains(next.stderr, "marked 1 earlier run and 1 pipeline run as interrupted") {
			t.Errorf("the next run does not say it marked the dead run:\n%s", next.stderr)
		}
		rows := f.Query("SELECT r.outcome AS run_outcome, pr.outcome AS pipeline_outcome FROM _scoot.runs r JOIN _scoot.pipeline_runs pr ON pr.run_id = r.run_id WHERE r.run_id = N'" + killed + "'")
		if len(rows) != 1 || mssql.String(rows[0][0]) != "interrupted" || mssql.String(rows[0][1]) != "interrupted" {
			t.Errorf("the killed run's rows after the next run: %v, want both interrupted", rows)
		}
		if n := count(t, f, "big_dst"); n != 2000 {
			t.Errorf("the target holds %d rows after the next run, want 2,000", n)
		}
		if !mssql.Null(f.Query("SELECT OBJECT_ID(N'" + f.Table("scoot_load_big_dst") + "')")[0][0]) {
			t.Error("a load table is left after the next run")
		}
	})
}
