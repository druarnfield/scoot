package local_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Where doctor could not learn whether a database is there, it asks nothing
// about the right to create a schema in it, and does not say that the login
// has it (#429). The default database is always there once the connection is
// made, which names it, so what is left is a list of databases that this
// login may not read.
func TestDoctorDoesNotPassTheRightToCreateASchemaWhenNoDatabaseCouldBeAsked(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	srv, dir := ownDatabase(t, f, map[string]string{
		"kept": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.kept\nstrategy: full\n",
	})
	vars := doctorVars(t, f)
	login := "scoot_" + f.Schema
	password := "Pw-" + f.Schema + f.Project + "!9"
	user := sqltext.Bracket(login)
	inMaster := func(tsql string) { f.Exec("EXEC master.sys.sp_executesql " + sqltext.NString(tsql)) }
	f.Exec(fmt.Sprintf("CREATE LOGIN %s WITH PASSWORD = %s, CHECK_POLICY = OFF", user, sqltext.NString(password)))
	t.Cleanup(func() { f.Exec("DROP LOGIN " + user) })
	inMaster(fmt.Sprintf("CREATE USER %[1]s FOR LOGIN %[1]s; DENY SELECT ON sys.databases TO %[1]s", user))
	t.Cleanup(func() { inMaster("DROP USER " + user) })
	execute(t, srv, fmt.Sprintf("CREATE USER %[1]s FOR LOGIN %[1]s", user))
	// A user of the source's database too, so that the source connects.
	f.Exec(fmt.Sprintf("CREATE USER %[1]s FOR LOGIN %[1]s", user))
	t.Cleanup(func() { f.Exec("DROP USER " + user) })
	vars[testdb.EnvMSSQLUser], vars[testdb.EnvMSSQLPassword] = login, password

	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	absent(t, result, engine.CheckCreateSchemaRight)
	// The check of the database says what was not asked, and why.
	c := check(t, result, engine.CheckDatabaseExists, srv.Database())
	says := "whether it exists could not be read, so doctor did not ask whether the login " + login + " may create a schema in it: "
	if c.OK || !strings.HasPrefix(c.Message, says) || !strings.Contains(c.Message, "SELECT permission was denied") {
		t.Errorf("database_exists = %+v; want a failure that starts %q and gives SQL Server's reason", c, says)
	}
	if result.Summary.Failed != 1 {
		t.Errorf("summary = %+v; want the one fault as one failure:\n%s", result.Summary, strings.Join(checksOf(result), "\n"))
	}
}

// A default database that is not there fails the connection, which names it,
// and everything read over the connection is left out.
func TestDoctorFailsTheConnectionWhenTheDefaultDatabaseIsMissing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	missing := "no_such_db_" + f.Schema
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml":  strings.Replace(f.ProjectFile(), "database: "+testdb.Database()+"\n", "database: "+missing+"\n", 1),
		"sources/src.yaml":    f.SourceFile(),
		"pipelines/kept.yaml": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.kept\nstrategy: full\n",
	})

	result, err := doctor(t, doctorVars(t, f), engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c := check(t, result, engine.CheckEnvironmentConnects, "test"); c.OK || !strings.Contains(c.Message, missing) {
		t.Errorf("environment_connects = %+v; want a failure naming the database", c)
	}
	absent(t, result, engine.CheckDatabaseExists)
	absent(t, result, engine.CheckCreateSchemaRight)
}

// With one database there and one missing, the right is reported for the one
// that was asked, by name, and the missing one says that it was not asked.
func TestDoctorNamesTheDatabasesItAskedForTheRightToCreateASchema(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	missing := "no_such_db_" + f.Schema
	pipeline := func(target string) string {
		return "source: src\ntable: " + f.Table("src") + "\ntarget: " + target + "\nstrategy: full\n"
	}
	pipelines := map[string]string{
		"here":   pipeline("dbo.here"),
		"system": pipeline("tempdb.dbo.scoot_doctor_" + f.Schema),
		"there":  pipeline(missing + ".dbo.there"),
	}
	srv, dir := ownDatabase(t, f, pipelines)
	vars := doctorVars(t, f)
	login := vars[testdb.EnvMSSQLUser]
	examine := func(dir string) engine.DoctorResult {
		t.Helper()
		result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		if result.Summary.Failed != 1 {
			t.Errorf("summary = %+v; want the missing database as the one failure:\n%s", result.Summary, strings.Join(checksOf(result), "\n"))
		}
		return result
	}
	expect := func(result engine.DoctorResult, code engine.CheckCode, subject string, ok bool, message string) {
		t.Helper()
		if c := check(t, result, code, subject); c.OK != ok || c.Message != message {
			t.Errorf("%s of %s = %+v; want ok %t and %q", code, subject, c, ok, message)
		}
	}

	result := examine(dir)
	expect(result, engine.CheckCreateSchemaRight, "test", true,
		"the login "+login+" may create a schema in "+srv.Database()+", tempdb")
	expect(result, engine.CheckDatabaseExists, missing, false,
		"does not exist on the instance, so doctor did not ask whether the login "+login+" may create a schema in it; scoot never creates a database")

	// With create_schemas false the right is needed in the default database
	// alone, for the state schema, so nothing was left unasked of the others.
	projectFile := filepath.Join(dir, "scoot_project.yaml")
	text, err := os.ReadFile(projectFile)
	if err != nil {
		t.Fatal(err)
	}
	without := strings.Replace(string(text), "    database: ", "    create_schemas: false\n    database: ", 1)
	if without == string(text) {
		t.Fatalf("no environment to set create_schemas in:\n%s", text)
	}
	if err := os.WriteFile(projectFile, []byte(without), 0o644); err != nil {
		t.Fatal(err)
	}
	result = examine(dir)
	expect(result, engine.CheckCreateSchemaRight, "test", true, "the login "+login+" may create a schema in "+srv.Database())
	expect(result, engine.CheckDatabaseExists, missing, false, "does not exist on the instance; scoot never creates a database")
}
