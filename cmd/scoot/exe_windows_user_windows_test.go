package main_test

// A Windows account given as `user` and `password` through scoot.exe (issue
// #519): the driver takes a user with a backslash for a Windows account and
// logs in as it with the password, where any other user is a SQL login. The
// accounts are local ones of the runner, which
// scripts/windows-runner/setup.ps1 adds, and neither is the one the job runs
// as.

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

const (
	// envWindowsUser has a login on the server and envWindowsStranger has
	// none. Both are MACHINE\name, with the one password.
	envWindowsUser     = "SCOOT_TEST_MSSQL_WINDOWS_USER"
	envWindowsStranger = "SCOOT_TEST_MSSQL_WINDOWS_STRANGER"
	envWindowsPassword = "SCOOT_TEST_MSSQL_WINDOWS_PASSWORD"
)

// windowsUser is the account a variable names, and its password. As for the
// server, a job that lost them fails.
func windowsUser(t *testing.T, variable string) (user, password string) {
	t.Helper()
	exe(t)
	user, password = os.Getenv(variable), os.Getenv(envWindowsPassword)
	if !strings.Contains(user, `\`) || password == "" {
		t.Fatalf("%s is set, and %s and %s do not give a Windows account and its password", envExe, variable, envWindowsPassword)
	}
	return user, password
}

// asWindowsUser is a project of one pipeline whose environment and whose
// source each log in with variables of their own, and the variables: the
// environment's are WAREHOUSE_USER and WAREHOUSE_PASSWORD, the source's
// SRC_USER and SRC_PASSWORD, and all four are the tests' own login until a
// test sets them. The pipeline reads who the source's session is logged in
// as, and by which protocol.
func asWindowsUser(t *testing.T, f *testdb.Fixture) (dir string, vars map[string]string) {
	t.Helper()
	project := withoutLogin(t, strings.Replace(f.ProjectFile(), "engine: 0.0.0", "engine: "+projectEngine(), 1), "user: {env: WAREHOUSE_USER}", "password: {env: WAREHOUSE_PASSWORD}")
	source := withoutLogin(t, f.SourceFile(), "user: {env: SRC_USER}", "password: {env: SRC_PASSWORD}")
	dir = imageProject(t, f, map[string]string{
		"logins": "source: src\nquery: SELECT CONVERT(nvarchar(128), SUSER_SNAME()) AS login, CONVERT(nvarchar(40), auth_scheme) AS scheme FROM sys.dm_exec_connections WHERE session_id = @@SPID\n" +
			"target: " + f.Table("logins") + "\nstrategy: full\n",
	}, map[string]string{"scoot_project.yaml": project, "sources/src.yaml": source})
	own := f.Env()
	return dir, map[string]string{
		testdb.EnvMSSQLHost:  own[testdb.EnvMSSQLHost],
		testdb.EnvMSSQLPort:  own[testdb.EnvMSSQLPort],
		"WAREHOUSE_USER":     own[testdb.EnvMSSQLUser],
		"WAREHOUSE_PASSWORD": own[testdb.EnvMSSQLPassword],
		"SRC_USER":           own[testdb.EnvMSSQLUser],
		"SRC_PASSWORD":       own[testdb.EnvMSSQLPassword],
	}
}

// runsWhole is doctor and a run that both pass. It gives doctor's messages,
// who the run's records say ran it, and the login and the protocol of the
// source's session.
func runsWhole(t *testing.T, f *testdb.Fixture, dir string, vars map[string]string) (said map[engine.CheckCode]string, invokedBy, login, scheme string) {
	t.Helper()
	r := runExe(t, dir, vars, "doctor", "--format", "json")
	if r.code != 0 {
		t.Errorf("doctor: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
	}
	said = map[engine.CheckCode]string{}
	for _, c := range doctorDocument(t, r).Checks {
		if c.Check == engine.CheckEnvironmentConnects || c.Check == engine.CheckSourceConnects {
			t.Logf("%s: %s", c.Check, c.Message)
			said[c.Check] = c.Message
		}
	}
	if r := runExe(t, dir, vars, "run"); r.code != 0 {
		t.Fatalf("run: exit %d, want 0:\n%s", r.code, r.stderr)
	}
	records := f.Query("SELECT TOP (1) invoked_by FROM _scoot.runs WHERE project = N'" + f.Project + "' ORDER BY started_at DESC")
	rows := f.Query("SELECT login, scheme FROM " + f.Table("logins"))
	if len(records) != 1 || len(rows) != 1 {
		t.Fatalf("%d runs in the records and %d rows in the target, want 1 of each", len(records), len(rows))
	}
	invokedBy, login, scheme = mssql.String(records[0][0]), mssql.String(rows[0][0]), mssql.String(rows[0][1])
	t.Logf("the run was invoked by %s; the source's session is %s over %s", invokedBy, login, scheme)
	return said, invokedBy, login, scheme
}

func TestExeRunsAPipelineIntoAnEnvironmentAsAWindowsAccountWithItsPassword(t *testing.T) {
	account, password := windowsUser(t, envWindowsUser)
	f := testdb.New(t)
	dir, vars := asWindowsUser(t, f)
	vars["WAREHOUSE_USER"], vars["WAREHOUSE_PASSWORD"] = account, password

	said, invokedBy, login, _ := runsWhole(t, f, dir, vars)
	// The server's word for the login may differ from the project's in case.
	if !strings.HasPrefix(strings.ToLower(invokedBy), strings.ToLower(account)+"@") {
		t.Errorf("the run was invoked by %q, want %s: the environment's login is not the account", invokedBy, account)
	}
	if !strings.EqualFold(login, vars["SRC_USER"]) {
		t.Errorf("the source logged in as %q, want its own %s", login, vars["SRC_USER"])
	}
	if want := " as " + account + ", database "; !strings.Contains(said[engine.CheckEnvironmentConnects], want) {
		t.Errorf("environment_connects says %q, want it to hold %q", said[engine.CheckEnvironmentConnects], want)
	}
	misnamed(t, said[engine.CheckEnvironmentConnects])
}

func TestExeRunsAPipelineFromASourceAsAWindowsAccountWithItsPassword(t *testing.T) {
	account, password := windowsUser(t, envWindowsUser)
	f := testdb.New(t)
	dir, vars := asWindowsUser(t, f)
	vars["SRC_USER"], vars["SRC_PASSWORD"] = account, password

	said, invokedBy, login, scheme := runsWhole(t, f, dir, vars)
	if !strings.EqualFold(login, account) {
		t.Errorf("the source logged in as %q, want %s", login, account)
	}
	// A local account has no Kerberos.
	if scheme != "NTLM" {
		t.Errorf("the source logged in over %q, want NTLM", scheme)
	}
	if !strings.HasPrefix(strings.ToLower(invokedBy), strings.ToLower(vars["WAREHOUSE_USER"])+"@") {
		t.Errorf("the run was invoked by %q, want the environment's own %s", invokedBy, vars["WAREHOUSE_USER"])
	}
	if !strings.HasPrefix(said[engine.CheckSourceConnects], "connected and answered a query") {
		t.Errorf("source_connects says %q", said[engine.CheckSourceConnects])
	}
	misnamed(t, said[engine.CheckSourceConnects])
}

// misnamed fails for a message that calls the login one of SQL Server's own,
// or the account scoot runs as.
func misnamed(t *testing.T, message string) {
	t.Helper()
	for _, wrong := range []string{"SQL login", "SQL Server login", "Windows authentication", "the Windows account"} {
		if strings.Contains(message, wrong) {
			t.Errorf("the message says %q of a Windows account given with its password: %s", wrong, message)
		}
	}
}

// What a login of such an account says when it fails: with a password that is
// wrong, and for an account that has no login on the server.
func TestExeSaysWhyAWindowsAccountWithItsPasswordDidNotLogIn(t *testing.T) {
	account, password := windowsUser(t, envWindowsUser)
	stranger, _ := windowsUser(t, envWindowsStranger)
	for name, c := range map[string]struct{ user, password, says string }{
		"a wrong password": {account, "not-the-password", " refused the login: Login failed. The login is from an untrusted domain and cannot be used with Integrated authentication. (SQL Server error 18452, "},
		"no login":         {stranger, password, "Login failed for user '" + stranger + "'. (SQL Server error 18456, "},
	} {
		t.Run(name, func(t *testing.T) {
			f := testdb.New(t)
			dir, vars := asWindowsUser(t, f)

			env := with(with(vars, "WAREHOUSE_USER", c.user), "WAREHOUSE_PASSWORD", c.password)
			message := wantExitTwo(t, runExe(t, dir, env, "run"))
			t.Logf("the environment: %s", message)
			if !strings.Contains(message, "environment_unreachable") || !strings.Contains(strings.ToLower(message), strings.ToLower(c.says)) {
				t.Errorf("the message does not hold environment_unreachable and %q: %s", c.says, message)
			}
			misnamed(t, message)

			src := with(with(vars, "SRC_USER", c.user), "SRC_PASSWORD", c.password)
			r := runExe(t, dir, src, "doctor", "--format", "json")
			if r.code == 0 {
				t.Errorf("doctor: exit 0, though the source's login failed")
			}
			for _, check := range doctorDocument(t, r).Checks {
				if check.Check != engine.CheckSourceConnects {
					continue
				}
				t.Logf("the source: %s", check.Message)
				if check.OK || !strings.Contains(strings.ToLower(check.Message), strings.ToLower(c.says)) {
					t.Errorf("source_connects: ok %t, want a failure that holds %q: %s", check.OK, c.says, check.Message)
				}
				misnamed(t, check.Message)
			}
		})
	}
}

// Off Windows the driver makes the login itself, with NTLM code of its own
// that it carries on Windows too. That code is asked for here by name, as
// nothing in scoot can, so that a real server has taken the login the Linux
// binary sends. The program is not run: it is the driver alone, given the
// host's name as scoot gives it. With none the server refuses the login, its
// token being invalid (Actions run 53058565503).
func TestExeServerTakesTheNTLMLoginTheDriverMakesOffWindows(t *testing.T) {
	account, password := windowsUser(t, envWindowsUser)
	testdb.New(t)
	cfg, _ := testdb.MSSQL("master")
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	login := func(password string) (as, scheme string, err error) {
		tls, err := msdsn.SetupTLS("", "", true, cfg.Host, "")
		if err != nil {
			t.Fatal(err)
		}
		db := sql.OpenDB(mssqldb.NewConnectorConfig(msdsn.Config{
			Host: cfg.Host, Port: uint64(cfg.Port), Database: cfg.Database, User: account, Password: password, Workstation: host,
			Encryption: msdsn.EncryptionRequired, TLSConfig: tls, TrustServerCertificate: true, Protocols: []string{"tcp"},
			Parameters:  map[string]string{"authenticator": "ntlm"},
			DialTimeout: 15 * time.Second, Encoding: msdsn.EncodeParameters{Timezone: time.UTC},
		}))
		defer db.Close()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		err = db.QueryRowContext(ctx, "SELECT SUSER_SNAME(), auth_scheme FROM sys.dm_exec_connections WHERE session_id = @@SPID").Scan(&as, &scheme)
		return as, scheme, err
	}
	as, scheme, err := login(password)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("logged in as %s over %s", as, scheme)
	if !strings.EqualFold(as, account) || scheme != "NTLM" {
		t.Errorf("logged in as %q over %q, want %s over NTLM", as, scheme, account)
	}
	if _, _, err := login("not-the-password"); err == nil {
		t.Error("a wrong password logged in")
	} else {
		t.Logf("a wrong password: %v", err)
	}
}
