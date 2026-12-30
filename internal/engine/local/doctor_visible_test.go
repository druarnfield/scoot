package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// SQL Server shows a login only the objects it has some right on, and gives
// no error for the others. Doctor cannot tell a state schema the login may
// not see from one that is not there, so it says both (#428).
func TestDoctorDoesNotSayThatAStateSchemaTheLoginMayNotSeeIsMissing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	source(f, "src")
	srv, dir := ownDatabase(t, f, map[string]string{
		"kept": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.kept\nstrategy: full\n",
	})
	loadedOnce(t, f, dir, 5)
	execute(t, srv, "CREATE TABLE dbo.scoot_load_long_gone (id int)")

	// A login of the test's own that may create a schema in the environment's
	// database, and has no right on anything there. It is a user of the
	// source's database too, so that the source connects.
	login := "scoot_" + f.Schema
	password := "Pw-" + f.Schema + f.Project + "!9"
	user := sqltext.Bracket(login)
	f.Exec(fmt.Sprintf("CREATE LOGIN %s WITH PASSWORD = %s, CHECK_POLICY = OFF", user, sqltext.NString(password)))
	t.Cleanup(func() { f.Exec("DROP LOGIN " + user) })
	f.Exec(fmt.Sprintf("CREATE USER %[1]s FOR LOGIN %[1]s", user))
	t.Cleanup(func() { f.Exec("DROP USER " + user) })
	execute(t, srv, fmt.Sprintf("CREATE USER %[1]s FOR LOGIN %[1]s", user))
	execute(t, srv, "GRANT CREATE SCHEMA TO "+user)

	examine := func(vars map[string]string) engine.DoctorResult {
		t.Helper()
		result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	// Both are there: the login that made them sees them.
	owner := examine(doctorVars(t, f))
	if c := check(t, owner, engine.CheckStateSchema, "test"); !c.OK || !strings.Contains(c.Message, "current") {
		t.Fatalf("state_schema for the login that ran = %+v; want it current", c)
	}
	if got := warningsOf(owner, engine.DoctorOrphanLoadTable); len(got) != 1 {
		t.Fatalf("orphan_load_table warnings for the login that ran = %+v; want one", got)
	}

	vars := doctorVars(t, f)
	vars[testdb.EnvMSSQLUser], vars[testdb.EnvMSSQLPassword] = login, password
	limited := examine(vars)
	const want = "missing, or not visible to this login; the first run creates it if it is missing"
	if c := check(t, limited, engine.CheckStateSchema, "test"); !c.OK || c.Message != want {
		t.Errorf("state_schema = %+v; want a pass saying %q", c, want)
	}
	// Nothing else in the result tells the operator: no check fails, and the
	// load table is left out with no word. The page of the checks says so.
	if limited.Summary.Failed != 0 {
		t.Errorf("summary = %+v; want no failure:\n%+v", limited.Summary, limited.Checks)
	}
	for _, code := range []engine.DoctorWarningCode{engine.DoctorOrphanLoadTable, engine.DoctorLoadTablesUnread, engine.DoctorTargetsUnread} {
		if got := warningsOf(limited, code); len(got) != 0 {
			t.Errorf("%s warnings = %+v; want none for a login that sees no tables", code, got)
		}
	}
}
