package xmla_test

// The live suite (spec #123, Testing Decisions): the XMLA client against real
// SSAS, found through the SCOOT_TEST_SSAS_* variables. A TestShared case
// (shared_test.go) runs against the fake server too, so that a fake that
// drifts from SSAS fails it on one side or the other; a TestLive case needs a
// real server. The runner
// job runs the two by those prefixes (.github/workflows/ssas.yml).

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// live is the real server of a mode, or the test is skipped.
func live(t *testing.T, mode xmlatest.ServerKind) xmlatest.LiveServer {
	t.Helper()
	srv, found, err := xmlatest.Live(mode)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Skipf("no %s server: %s is not set", mode, mode.DatabaseVariable())
	}
	return srv
}

// liveConfig is a Config for a real server, on the database.
func liveConfig(srv xmlatest.LiveServer, database string) xmla.Config {
	return xmla.Config{
		Host:     srv.Host,
		Port:     srv.Port,
		Instance: srv.Instance,
		Database: database,
		User:     srv.User,
		Domain:   srv.Domain,
		Password: srv.Password,
	}
}

func openConfig(t *testing.T, cfg xmla.Config) *xmla.Conn {
	t.Helper()
	conn, err := xmla.Open(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// target is a server a case runs against: the fake, answering as a server of
// the mode did, or a real one.
type target struct {
	mode xmlatest.ServerKind
	cfg  xmla.Config
	// cube is the name of the model's cube.
	cube string
	// noRole is a database the account has no role on, or empty when the
	// server has none.
	noRole string
}

// liveTarget is the real server of a mode, or the test is skipped.
func liveTarget(t *testing.T, mode xmlatest.ServerKind) target {
	t.Helper()
	srv := live(t, mode)
	at := target{mode: mode, cfg: liveConfig(srv, srv.Database), cube: multidimensionalCube, noRole: srv.NoRoleDatabase}
	if mode == xmlatest.Tabular {
		at.cube = tabularCubeOf(t, at.cfg)
	}
	return at
}

// tabularCubeOf asks a Tabular server for the name MDX knows its model by. A
// row with a BASE_CUBE_NAME is a perspective.
func tabularCubeOf(t *testing.T, cfg xmla.Config) string {
	t.Helper()
	rows, err := openConfig(t, cfg).Query(context.Background(), "SELECT [CUBE_NAME], [BASE_CUBE_NAME] FROM $SYSTEM.MDSCHEMA_CUBES")
	if err != nil {
		t.Fatalf("the model's name: %v", err)
	}
	for _, row := range readAll(t, rows) {
		if row[1].Kind == xmla.Null {
			return row[0].Str
		}
	}
	t.Fatal("the database has no model")
	return ""
}

// fakeTarget is a fake that answers as a server of the mode did: with the
// mode's recordings, its frames and records the sizes SSAS was seen to send.
// With an instance name it has a Browser that knows it by that name, and is
// opened by it.
func fakeTarget(t *testing.T, mode xmlatest.ServerKind, instance string) target {
	t.Helper()
	opts := xmlatest.Options{FrameBytes: 7268, RecordBytes: 7288, AbortOnRefusal: true, Databases: []string{"Sales"}}
	if instance != "" {
		opts.Browser = &xmlatest.Browser{Instance: instance}
	}
	srv := xmlatest.Start(t, opts)
	at := target{mode: mode, cfg: config(srv), cube: multidimensionalCube, noRole: "Sales_norole"}
	if mode == xmlatest.Tabular {
		at.cube = tabularCube
	}
	if instance != "" {
		at.cfg = named(srv, instance)
	}
	for file, r := range recordings {
		if r.mode == mode {
			srv.Reply(inCube(r.statement, at.cube), fixture(t, file))
		}
	}
	return at
}

// shared runs a case against the fake as each mode, and against each real
// server there is.
func shared(t *testing.T, run func(t *testing.T, at target)) {
	for _, mode := range xmlatest.ServerKinds {
		t.Run("fake "+string(mode), func(t *testing.T) { run(t, fakeTarget(t, mode, "")) })
	}
	onLive(t, run)
}

// sharedByInstance is shared for the instance lookup: against a fake with a
// Browser, and against the real servers that are named as an instance.
func sharedByInstance(t *testing.T, run func(t *testing.T, at target)) {
	t.Run("fake", func(t *testing.T) {
		// A fake's Browser needs port 2382, which Windows gives to nothing
		// else while the real Browser runs. make test runs this half.
		srv, found, err := xmlatest.Live(xmlatest.Multidimensional)
		if err == nil && found && srv.Instance != "" && srv.Host == "localhost" {
			t.Skip("this machine's own SQL Server Browser holds the port")
		}
		run(t, fakeTarget(t, xmlatest.Multidimensional, "SCOOTMD"))
	})
	onLive(t, func(t *testing.T, at target) {
		if at.cfg.Instance == "" {
			t.Skip("the server is named by its port, not as an instance")
		}
		run(t, at)
	})
}

// onLive runs a case against each real server there is.
func onLive(t *testing.T, run func(t *testing.T, at target)) {
	for _, mode := range xmlatest.ServerKinds {
		t.Run(string(mode), func(t *testing.T) { run(t, liveTarget(t, mode)) })
	}
}

// The statement reads a table of the model the runner job deploys
// (scripts/ssas-runner/model.tmsl.json), so it needs the role's read
// permission, which a ROW of constants may not.
func TestLiveTheAccountReadsTheTabularModel(t *testing.T) {
	srv := live(t, xmlatest.Tabular)
	if srv.Database != "scoot" {
		t.Skip("the database is not the runner job's model")
	}

	rows, err := openConfig(t, liveConfig(srv, srv.Database)).Query(context.Background(), "EVALUATE 't' ORDER BY 't'[id]")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	wantRows(t, readAll(t, rows), [][]xmla.Value{
		{integer(1), text("a"), decimal("1.5"), double(0.25), at(2024, 1, 2, 0, 0, 0, 0), boolean(true)},
		{integer(2), text("b"), decimal("2.25"), double(0.5), at(2024, 3, 4, 5, 6, 7, 0), boolean(false)},
		{integer(3), null, null, null, null, null},
	})
}

// Every database of this mode is Adventure Works. The figure is its
// published total of internet sales, and reading it needs the role's
// permission on the cube. SSAS 2022 declares no type for it, though the
// language is DAX, so what is compared is the cell's printed text.
func TestLiveTheAccountReadsTheMultidimensionalCube(t *testing.T) {
	srv := live(t, xmlatest.Multidimensional)

	rows, err := openConfig(t, liveConfig(srv, srv.Database)).Query(context.Background(),
		`EVALUATE ROW("sales", [Internet Sales Amount])`)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if got, want := rows.Columns(), []xmla.Column{{Name: "[sales]", Type: xmla.None}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Columns: got %+v, want %+v", got, want)
	}
	got := readAll(t, rows)
	if len(got) != 1 || got[0][0].Text != "29358677.2207" {
		t.Errorf("read %+v, want one row holding 29358677.2207", got)
	}
}

// clearLive empties every variable of the live suite for one test.
func clearLive(t *testing.T) {
	for _, name := range []string{
		"HOST", "USER", "PASSWORD", "ADMIN_USER", "ADMIN_PASSWORD", "REQUIRE", "ADOMD", "VM",
		"TABULAR_PORT", "TABULAR_INSTANCE", "TABULAR_DATABASE", "TABULAR_NOROLE_DATABASE",
		"MULTIDIMENSIONAL_PORT", "MULTIDIMENSIONAL_INSTANCE", "MULTIDIMENSIONAL_DATABASE", "MULTIDIMENSIONAL_NOROLE_DATABASE",
	} {
		t.Setenv("SCOOT_TEST_SSAS_"+name, "")
	}
}

func TestWithoutItsVariablesThereIsNoLiveServer(t *testing.T) {
	clearLive(t)
	for _, mode := range xmlatest.ServerKinds {
		if _, found, err := xmlatest.Live(mode); found || err != nil {
			t.Errorf("%s: found %v, error %v; want neither", mode, found, err)
		}
	}
}

func TestTheVariablesNameALiveServer(t *testing.T) {
	clearLive(t)
	t.Setenv("SCOOT_TEST_SSAS_HOST", "localhost")
	t.Setenv("SCOOT_TEST_SSAS_USER", `RUNNER\reader`)
	t.Setenv("SCOOT_TEST_SSAS_PASSWORD", "x")
	t.Setenv("SCOOT_TEST_SSAS_ADMIN_USER", `RUNNER\admin`)
	t.Setenv("SCOOT_TEST_SSAS_ADMIN_PASSWORD", "y")
	t.Setenv("SCOOT_TEST_SSAS_TABULAR_PORT", "2383")
	t.Setenv("SCOOT_TEST_SSAS_TABULAR_DATABASE", "scoot")
	t.Setenv("SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE", "SCOOTMD")
	t.Setenv("SCOOT_TEST_SSAS_MULTIDIMENSIONAL_DATABASE", "awmd")
	t.Setenv("SCOOT_TEST_SSAS_MULTIDIMENSIONAL_NOROLE_DATABASE", "awmd_norole")

	admin := xmlatest.Account{Domain: "RUNNER", User: "admin", Password: "y"}
	for mode, want := range map[xmlatest.ServerKind]xmlatest.LiveServer{
		xmlatest.Tabular: {
			Host: "localhost", Port: 2383, Domain: "RUNNER", User: "reader", Password: "x", Database: "scoot", Admin: admin,
		},
		xmlatest.Multidimensional: {
			Host: "localhost", Instance: "SCOOTMD", Domain: "RUNNER", User: "reader", Password: "x",
			Database: "awmd", NoRoleDatabase: "awmd_norole", Admin: admin,
		},
	} {
		got, found, err := xmlatest.Live(mode)
		if !found || err != nil || got != want {
			t.Errorf("%s: got %+v, found %v, error %v; want %+v", mode, got, found, err, want)
		}
	}
}

// A server that is half named, or that the job says must be there, fails the
// suite: a skip would pass for a run.
func TestALiveServerHalfNamedOrRequiredIsNotSkipped(t *testing.T) {
	for name, c := range map[string]struct {
		set  map[string]string
		want string
	}{
		"required":              {map[string]string{"REQUIRE": "tabular"}, "SCOOT_TEST_SSAS_TABULAR_DATABASE"},
		"no password":           {map[string]string{"TABULAR_DATABASE": "d", "TABULAR_PORT": "1", "HOST": "h", "USER": "u"}, "SCOOT_TEST_SSAS_PASSWORD"},
		"no address":            {map[string]string{"TABULAR_DATABASE": "d", "HOST": "h", "USER": "u", "PASSWORD": "p"}, "SCOOT_TEST_SSAS_TABULAR_INSTANCE"},
		"two":                   {map[string]string{"TABULAR_DATABASE": "d", "TABULAR_PORT": "1", "TABULAR_INSTANCE": "i", "HOST": "h", "USER": "u", "PASSWORD": "p"}, "SCOOT_TEST_SSAS_TABULAR_INSTANCE"},
		"a bad port":            {map[string]string{"TABULAR_DATABASE": "d", "TABULAR_PORT": "x", "HOST": "h", "USER": "u", "PASSWORD": "p"}, "SCOOT_TEST_SSAS_TABULAR_PORT"},
		"half an administrator": {map[string]string{"TABULAR_DATABASE": "d", "TABULAR_PORT": "1", "HOST": "h", "USER": "u", "PASSWORD": "p", "ADMIN_USER": "a"}, "SCOOT_TEST_SSAS_ADMIN_PASSWORD"},
		"unknown mode":          {map[string]string{"REQUIRE": "tabula"}, "SCOOT_TEST_SSAS_REQUIRE"},
	} {
		t.Run(name, func(t *testing.T) {
			clearLive(t)
			for k, v := range c.set {
				t.Setenv("SCOOT_TEST_SSAS_"+k, v)
			}
			_, found, err := xmlatest.Live(xmlatest.Tabular)
			if found || err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("found %v, error %v; want an error naming %s", found, err, c.want)
			}
		})
	}
}
