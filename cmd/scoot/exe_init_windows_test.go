package main_test

// scoot init through scoot.exe (issue #518): the starter project is the one
// Linux writes, valid as written, and under Windows authentication one that
// connects as written.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestExeStartsAProjectThatIsValidAsWritten(t *testing.T) {
	exe(t)
	for name, c := range map[string]struct {
		flags   []string
		login   string
		envFile string
	}{
		"a password login":       {nil, "    user: {env: SCOOT_DEV_USER}\n    password: {env: SCOOT_DEV_PASSWORD}\n", "SCOOT_DEV_USER=\nSCOOT_DEV_PASSWORD=\n"},
		"Windows authentication": {[]string{"--windows-auth"}, "    authentication: windows\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			under := t.TempDir()
			if r := runExe(t, under, nil, append([]string{"init", "Sales DW"}, c.flags...)...); r.code != 0 || r.stderr != "" {
				t.Fatalf("init: exit %d, want 0 and no stderr:\n%s%s", r.code, r.stdout, r.stderr)
			}
			dir := filepath.Join(under, "Sales DW")
			project, err := os.ReadFile(filepath.Join(dir, "scoot_project.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				"\nname: sales_dw\nengine: " + imageVersion() + "\ndefault_environment: dev\n",
				"\nenvironments:\n  dev:\n    host: localhost\n    database: sales_dw\n" + c.login,
			} {
				if !strings.Contains(string(project), want) {
					t.Errorf("the project file does not hold %q:\n%s", want, project)
				}
			}
			ignores, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
			if err != nil || string(ignores) != "scoot.env\ndev.env\n" {
				t.Errorf(".gitignore holds %q (%v)", ignores, err)
			}
			envFile, err := os.ReadFile(filepath.Join(dir, "scoot.env"))
			if string(envFile) != c.envFile || os.IsNotExist(err) != (c.envFile == "") {
				t.Errorf("scoot.env holds %q (%v), want %q", envFile, err, c.envFile)
			}

			if r := runExe(t, dir, nil, "validate"); r.code != 0 {
				t.Errorf("validate: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
			}
			if message := wantExitTwo(t, runExe(t, dir, nil, "init")); !strings.Contains(message, "project_exists") {
				t.Errorf("a second init says %q, want project_exists", message)
			}
		})
	}
}

// The starter project's environment is the SQL Server of this machine at its
// usual port, which the runner has, and its database is named as the project
// is: a project named after a database that is there connects with nothing in
// it changed. The server's certificate is a private CA's, which SSL_CERT_FILE
// names, as an operator would.
func TestExeStartsAProjectThatDoctorConnects(t *testing.T) {
	ca := privateCA(t)
	f := testdb.New(t)
	if host, port := f.Env()[testdb.EnvMSSQLHost], f.Env()[testdb.EnvMSSQLPort]; host != "localhost" || port != "1433" {
		t.Fatalf("the server is at %s:%s, and a starter project connects to localhost:1433", host, port)
	}
	dir := t.TempDir()
	if r := runExe(t, dir, nil, "init", "--windows-auth", "--name", testdb.Database()); r.code != 0 {
		t.Fatalf("init: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
	}

	r := runExe(t, dir, map[string]string{"SSL_CERT_FILE": ca}, "doctor", "--format", "json")
	if r.code != 0 {
		t.Errorf("doctor: exit %d, want 0:\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, c := range doctorDocument(t, r).Checks {
		if c.Check == engine.CheckEnvironmentConnects {
			t.Logf("%s: %s", c.Check, c.Message)
			if !c.OK || !strings.HasSuffix(c.Message, ", database "+testdb.Database()) {
				t.Errorf("%s: ok %t, %s; want it connected to %s", c.Check, c.OK, c.Message, testdb.Database())
			}
			return
		}
	}
	t.Error("doctor did not check the environment's connection")
}
