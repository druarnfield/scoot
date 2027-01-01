package main_test

// The login doctor names in what it says of the right to create a schema,
// under Windows authentication (issues #429 and #506), where the project
// gives no user.

import (
	"os/user"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Both messages name the account the server says is logged in, as
// environment_connects does: the one that says the right is there, and the one
// that says it was not asked for in a database that is missing.
func TestExeDoctorNamesTheWindowsAccountThatMayCreateASchema(t *testing.T) {
	exe(t)
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL)")
	missing := "no_such_database_" + f.Project
	pipeline := func(target string) string {
		return "source: src\ntable: " + f.Table("src") + "\ntarget: " + target + "\nstrategy: full\n"
	}
	dir := imageProject(t, f, map[string]string{
		"here":  pipeline(f.Table("here")),
		"there": pipeline(missing + ".dbo.there"),
	}, map[string]string{
		"scoot_project.yaml": withoutLogin(t, strings.Replace(f.ProjectFile(), "engine: 0.0.0", "engine: "+projectEngine(), 1), "authentication: windows"),
	})

	// The source keeps its password login, whose user is not to be named.
	r := runExe(t, dir, f.Env(), "doctor", "--format", "json")
	if r.code != 1 {
		t.Errorf("doctor: exit %d, want 1 for the missing database:\n%s%s", r.code, r.stdout, r.stderr)
	}
	said := map[string]engine.Check{}
	for _, c := range doctorDocument(t, r).Checks {
		said[string(c.Check)+" of "+c.Subject] = c
	}
	for of, want := range map[string]engine.Check{
		string(engine.CheckCreateSchemaRight) + " of test": {OK: true,
			Message: "the login " + current.Username + " may create a schema in " + testdb.Database()},
		string(engine.CheckDatabaseExists) + " of " + missing: {OK: false,
			Message: "does not exist on the instance, so doctor did not ask whether the login " + current.Username + " may create a schema in it; scoot never creates a database"},
	} {
		got, there := said[of]
		t.Logf("%s: %s", of, got.Message)
		// The server may write the account in another case than Windows.
		if !there || got.OK != want.OK || !strings.EqualFold(got.Message, want.Message) {
			t.Errorf("%s: there %t, %+v; want ok %t and %q", of, there, got, want.OK, want.Message)
		}
	}
}
