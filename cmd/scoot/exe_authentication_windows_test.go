package main_test

// Windows authentication through scoot.exe (issue #506; ADR 0028, amendment
// of 30 December 2026): a whole pipeline whose environment and whose source
// both log in as the account the job runs as, which
// scripts/windows-runner/setup.ps1 gives a login on the server. No password
// reaches the process.

import (
	"fmt"
	"os/user"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// withoutLogin is a project file or a source file of the fixture's with its
// user and its password, each on a line of its own, replaced by other keys.
func withoutLogin(t *testing.T, text string, keys ...string) string {
	t.Helper()
	var out []string
	replaced := false
	for _, line := range strings.SplitAfter(text, "\n") {
		key := strings.TrimLeft(line, " ")
		switch indent := line[:len(line)-len(key)]; {
		case strings.HasPrefix(key, "user:"):
			for _, k := range keys {
				out = append(out, indent+k+"\n")
			}
			replaced = true
		case strings.HasPrefix(key, "password:"):
		default:
			out = append(out, line)
		}
	}
	if !replaced {
		t.Fatalf("the file has no user:\n%s", text)
	}
	return strings.Join(out, "")
}

func TestExeRunsAPipelineUnderWindowsAuthentication(t *testing.T) {
	exe(t)
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	account := current.Username
	t.Logf("the job runs as %s", account)

	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, name nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'één'), (2, NULL)")
	pipelines := map[string]string{
		"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
	}
	// The environment says windows itself. The source takes it from a
	// variable, with a user and a password written whose variables are never
	// set.
	project := withoutLogin(t, strings.Replace(f.ProjectFile(), "engine: 0.0.0", "engine: "+projectEngine(), 1), "authentication: windows")
	source := withoutLogin(t, f.SourceFile(), "authentication: {env: SRC_AUTH}", "user: {env: SRC_USER}", "password: {env: SRC_PASSWORD}")
	dir := imageProject(t, f, pipelines, map[string]string{"scoot_project.yaml": project, "sources/src.yaml": source})

	// The server's host and port, and nothing of its password login.
	vars := map[string]string{
		testdb.EnvMSSQLHost: f.Env()[testdb.EnvMSSQLHost],
		testdb.EnvMSSQLPort: f.Env()[testdb.EnvMSSQLPort],
		"SRC_AUTH":          "windows",
	}

	if r := runExe(t, dir, vars, "validate"); r.code != 0 {
		t.Fatalf("validate: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
	}

	r := runExe(t, dir, vars, "doctor", "--format", "json")
	if r.code != 0 {
		t.Errorf("doctor: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
	}
	said := map[engine.CheckCode]string{}
	for _, c := range doctorDocument(t, r).Checks {
		if c.Check == engine.CheckEnvVarSet && c.Subject != "SRC_AUTH" && !strings.HasPrefix(c.Subject, "SCOOT_TEST_MSSQL_") {
			t.Errorf("doctor checked a variable Windows authentication does not read: %+v", c)
		}
		if c.Check == engine.CheckEnvironmentConnects || c.Check == engine.CheckSourceConnects {
			t.Logf("%s: %s", c.Check, c.Message)
			if !c.OK {
				t.Errorf("%s failed: %s", c.Check, c.Message)
			}
			said[c.Check] = c.Message
		}
	}
	// The account is the server's word for the login, which may differ from
	// Windows' in case alone.
	for check, want := range map[engine.CheckCode]string{
		engine.CheckEnvironmentConnects: " with Windows authentication as " + account + ", database ",
		engine.CheckSourceConnects:      "connected and answered a query; Windows authentication as " + account,
	} {
		if !strings.Contains(strings.ToLower(said[check]), strings.ToLower(want)) {
			t.Errorf("%s says %q, want it to hold %q", check, said[check], want)
		}
	}

	if r := runExe(t, dir, vars, "run"); r.code != 0 {
		t.Fatalf("run: exit %d, want 0:\n%s", r.code, r.stderr)
	} else if lines := logLines(t, r); !strings.HasSuffix(lines[len(lines)-1][2], ": 1 succeeded") {
		t.Errorf("closing line: %v", lines[len(lines)-1])
	}
	if n := count(t, f, "orders"); n != 2 {
		t.Errorf("the target holds %d rows, want 2", n)
	}

	// The variable decides: under `password` the user and the password it
	// never set are needed, and nothing falls back to the account.
	message := wantExitTwo(t, runExe(t, dir, with(vars, "SRC_AUTH", "password"), "run"))
	if !strings.Contains(message, "missing_env_var") || !strings.Contains(message, "SRC_PASSWORD, SRC_USER must be set and not empty") {
		t.Errorf("under password: %s", message)
	}
}

// A connection that fails under Windows authentication names the account
// Windows reports for the process: here the server takes the account and has
// no such database to open for it. No login is refused.
func TestExeNamesTheWindowsAccountWhoseDatabaseIsNotThere(t *testing.T) {
	exe(t)
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	f := testdb.New(t)
	project := withoutLogin(t, strings.Replace(f.ProjectFile(), "engine: 0.0.0", "engine: "+projectEngine(), 1), "authentication: windows")
	nowhere := "no_such_database_" + f.Project
	project = strings.Replace(project, "database: "+testdb.Database()+"\n", "database: "+nowhere+"\n", 1)
	if !strings.Contains(project, nowhere) {
		t.Fatalf("the project file names no database:\n%s", project)
	}
	dir := imageProject(t, f, map[string]string{
		"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + testdb.Database() + "." + f.Table("orders") + "\nstrategy: full\n",
	}, map[string]string{"scoot_project.yaml": project})
	vars := map[string]string{
		testdb.EnvMSSQLHost: f.Env()[testdb.EnvMSSQLHost],
		testdb.EnvMSSQLPort: f.Env()[testdb.EnvMSSQLPort],
		// The source keeps its password login.
		testdb.EnvMSSQLUser:     f.Env()[testdb.EnvMSSQLUser],
		testdb.EnvMSSQLPassword: f.Env()[testdb.EnvMSSQLPassword],
	}
	message := wantExitTwo(t, runExe(t, dir, vars, "run"))
	t.Logf("the message: %s", message)
	want := fmt.Sprintf("the Windows account %s: ", current.Username)
	if !strings.Contains(message, "environment_unreachable") || !strings.Contains(strings.ToLower(message), strings.ToLower(want)) {
		t.Errorf("the message does not hold environment_unreachable and %q: %s", want, message)
	}
}

// Scoot never falls back to the account when a password is refused. It is
// tried here because the account has a login: a scoot that fell back would
// connect. That it does not rests on the driver, which takes a user for
// Windows' or the server's by the user's text.
func TestExeRefusedAPasswordDoesNotLogInAsTheWindowsAccount(t *testing.T) {
	exe(t)
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	f := testdb.New(t)
	if mssql.Null(f.Query("SELECT SUSER_ID(" + sqltext.NString(current.Username) + ")")[0][0]) {
		t.Fatalf("%s has no login on the server to fall back to: scripts/windows-runner/setup.ps1 gives it one", current.Username)
	}
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	dir := imageProject(t, f, map[string]string{
		"orders": "source: src\ntable: " + f.Table("src") + "\ntarget: " + f.Table("orders") + "\nstrategy: full\n",
	}, map[string]string{
		"scoot_project.yaml": strings.Replace(f.ProjectFile("authentication: password"), "engine: 0.0.0", "engine: "+projectEngine(), 1),
	})

	message := wantExitTwo(t, runExe(t, dir, with(f.Env(), testdb.EnvMSSQLPassword, "not-the-password"), "run"))
	t.Logf("the message: %s", message)
	// The server names the login it refused: the project's user.
	want := " refused the login: Login failed for user '" + f.Env()[testdb.EnvMSSQLUser] + "'."
	if !strings.Contains(message, "environment_unreachable") || !strings.Contains(message, want) {
		t.Errorf("the message does not hold environment_unreachable and %q: %s", want, message)
	}
	if strings.Contains(message, "the Windows account") {
		t.Errorf("the message names a Windows account, and the login was a password's: %s", message)
	}
	if !mssql.Null(f.Query("SELECT OBJECT_ID(N'" + f.Table("orders") + "')")[0][0]) {
		t.Error("the run made the target, though its password was refused")
	}
}

// projectEngine is the engine version a project file of these tests names.
func projectEngine() string {
	if v := imageVersion(); v != "dev" {
		return v
	}
	return "0.0.0" // a dev build compares no version
}
