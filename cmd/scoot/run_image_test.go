package main_test

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }

// scootRun runs the image's `run` on the host's network, where the test
// databases listen on loopback, with the given variables. They are passed by
// name, so no value is on a command line.
func scootRun(t *testing.T, img, dir string, vars map[string]string, args ...string) result {
	t.Helper()
	return scootCommand(t, img, dir, vars, "run", args...)
}

// scootCommand runs one of the image's commands as scootRun runs `run`.
func scootCommand(t *testing.T, img, dir string, vars map[string]string, command string, args ...string) result {
	t.Helper()
	run := []string{"run", "--rm", "--network", "host", "--volume", dir + ":/project:ro"}
	// Only the given variables reach the container, whatever the test
	// process itself was started with.
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SCOOT_") {
			env = append(env, kv)
		}
	}
	for name, value := range vars {
		// The image's extension directory is its own.
		if name == engine.EnvExtensionDir {
			continue
		}
		run = append(run, "--env", name)
		env = append(env, name+"="+value)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("docker", append(append(run, img, command), args...)...)
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("docker run: %v", err)
	}
	return result{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
}

// A text log line: UTC timestamp to the second, level, pipeline or "-",
// message.
var logLine = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ (INFO|WARN|ERROR) (\S+) (.+)$`)

// logLines is stderr as log lines; anything else on it fails the test.
func logLines(t *testing.T, r result) [][]string {
	t.Helper()
	if r.stdout != "" {
		t.Errorf("stdout = %q; run prints only log lines, on stderr", r.stdout)
	}
	var lines [][]string
	for _, line := range strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n") {
		m := logLine.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("stderr holds a line that is not a log line: %q\nall of it:\n%s", line, r.stderr)
		}
		lines = append(lines, m[1:])
	}
	return lines
}

func imageProject(t *testing.T, f *testdb.Fixture, pipelines map[string]string, more ...map[string]string) string {
	t.Helper()
	engineVersion := imageVersion()
	if engineVersion == "dev" {
		// A dev build compares no version.
		engineVersion = "0.0.0"
	}
	files := map[string]string{
		"scoot_project.yaml": strings.Replace(f.ProjectFile(), "engine: 0.0.0", "engine: "+engineVersion, 1),
		"sources/src.yaml":   f.SourceFile(),
	}
	for name, text := range pipelines {
		files["pipelines/"+name+".yaml"] = text
	}
	// Any other file, by its path in the project.
	for _, extra := range more {
		maps.Copy(files, extra)
	}
	return projectDir(t, files)
}

func TestImageRun(t *testing.T) {
	img := image(t)

	t.Run("a first run loads the target and exits 0", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'één'), (2, NULL)")
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})

		r := scootRun(t, img, dir, f.Env())
		if r.code != 0 {
			t.Fatalf("exit %d, want 0:\n%s", r.code, r.stderr)
		}
		lines := logLines(t, r)
		// One line per finished stage with rows and duration, one outcome
		// line for the pipeline, and the closing line last.
		var stages []string
		for _, line := range lines {
			if m := regexp.MustCompile(`^(extract|check|load|apply) finished: 2 rows in \d`).FindStringSubmatch(line[2]); m != nil && line[1] == "orders" {
				stages = append(stages, m[1])
			}
		}
		if strings.Join(stages, " ") != "extract check load apply" {
			t.Errorf("stage lines: %v\n%s", stages, r.stderr)
		}
		outcome := lines[len(lines)-2]
		if outcome[1] != "orders" || !strings.HasPrefix(outcome[2], "succeeded") {
			t.Errorf("outcome line: %v", outcome)
		}
		closing := lines[len(lines)-1]
		if !regexp.MustCompile(`^run [0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12} succeeded in \d.*: 1 succeeded$`).MatchString(closing[2]) || closing[1] != "-" {
			t.Errorf("closing line: %v", closing)
		}
		rows := f.Query("SELECT id, name FROM " + f.Table("orders") + " ORDER BY id")
		if len(rows) != 2 || mssql.String(rows[0][1]) != "één" || !mssql.Null(rows[1][1]) {
			t.Errorf("target rows: %v", rows)
		}
	})

	t.Run("a failed pipeline run exits 1", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("no_such_table") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})
		r := scootRun(t, img, dir, f.Env())
		if r.code != 1 {
			t.Fatalf("exit %d, want 1:\n%s", r.code, r.stderr)
		}
		lines := logLines(t, r)
		closing := lines[len(lines)-1]
		if closing[0] != "ERROR" || !strings.HasSuffix(closing[2], ": 0 succeeded, 1 failed") {
			t.Errorf("closing line: %v", closing)
		}
		if outcome := lines[len(lines)-2]; outcome[0] != "ERROR" || !strings.Contains(outcome[2], "source_metadata_failed") {
			t.Errorf("outcome line: %v", outcome)
		}
	})

	t.Run("an unset variable exits 2 before connecting", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})
		vars := f.Env()
		delete(vars, testdb.EnvMSSQLPassword)
		r := scootRun(t, img, dir, vars)
		msg := wantExitTwo(t, r)
		if !strings.Contains(msg, "missing_env_var") || !strings.Contains(msg, testdb.EnvMSSQLPassword) {
			t.Errorf("message: %s", msg)
		}
	})

	t.Run("the environment is chosen by flag, then variable", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		dir := imageProject(t, f, map[string]string{
			"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
		})
		vars := f.Env()
		vars["SCOOT_ENVIRONMENT"] = "from_the_variable"
		if msg := wantExitTwo(t, scootRun(t, img, dir, vars)); !strings.Contains(msg, "unknown_environment") || !strings.Contains(msg, "from_the_variable") {
			t.Errorf("by variable: %s", msg)
		}
		if msg := wantExitTwo(t, scootRun(t, img, dir, vars, "--environment", "from_the_flag")); !strings.Contains(msg, "from_the_flag") {
			t.Errorf("by flag: %s", msg)
		}
	})
}
