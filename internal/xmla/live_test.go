package xmla_test

// The live suite (spec #123, Testing Decisions): the XMLA client against real
// SSAS, found through the SCOOT_TEST_SSAS_* variables. A TestShared case runs
// against the fake server too, so that a fake that drifts from SSAS fails it
// on one side or the other; a TestLive case needs a real server. The runner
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

// shared runs a case against the fake, primed with the replies, and against
// each real server there is.
func shared(t *testing.T, replies map[string]string, run func(t *testing.T, cfg xmla.Config)) {
	t.Run("fake", func(t *testing.T) {
		srv := xmlatest.Start(t, xmlatest.Options{})
		for statement, document := range replies {
			srv.Reply(statement, document)
		}
		run(t, config(srv))
	})
	for _, mode := range xmlatest.ServerKinds {
		t.Run(string(mode), func(t *testing.T) {
			srv := live(t, mode)
			run(t, liveConfig(srv, srv.Database))
		})
	}
}

// typedRow is the statement whose reply was recorded as dax-typed-row.xml: a
// value of every type DAX has, and nothing of any model's.
const typedRow = `EVALUATE ROW(
  "i", 42,
  "big", 9007199254740993,
  "neg", -7,
  "dbl", 0.1,
  "third", DIVIDE(1, 3),
  "huge", 1.5e300,
  "cur", CURRENCY(1234.5678),
  "s", "héllo <&> ""wörld"" 日本",
  "empty", "",
  "dt", DATE(2024, 2, 29) + TIME(13, 14, 15),
  "d", DATE(1899, 12, 31),
  "b", TRUE(),
  "blank", BLANK()
)`

// Every message after the login is sealed, so a statement answered is the
// seal working in both directions.
func TestSharedLoginAndATypedDAXRowset(t *testing.T) {
	replies := map[string]string{typedRow: fixture(t, "dax-typed-row.xml")}
	shared(t, replies, func(t *testing.T, cfg xmla.Config) {
		rows, err := openConfig(t, cfg).Query(context.Background(), typedRow)
		if err != nil {
			t.Fatalf("Query: %v", err)
		}

		want := []xmla.Column{
			{Name: "[i]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "[big]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "[neg]", Type: xmla.Int, XSDType: "xsd:long"},
			{Name: "[dbl]", Type: xmla.Float, XSDType: "xsd:double"},
			{Name: "[third]", Type: xmla.Float, XSDType: "xsd:double"},
			{Name: "[huge]", Type: xmla.Float, XSDType: "xsd:double"},
			{Name: "[cur]", Type: xmla.Decimal, XSDType: "xsd:decimal"},
			{Name: "[s]", Type: xmla.String, XSDType: "xsd:string"},
			{Name: "[empty]", Type: xmla.String, XSDType: "xsd:string"},
			{Name: "[dt]", Type: xmla.Time, XSDType: "xsd:dateTime"},
			{Name: "[d]", Type: xmla.Time, XSDType: "xsd:dateTime"},
			{Name: "[b]", Type: xmla.Bool, XSDType: "xsd:boolean"},
			{Name: "[blank]", Type: xmla.Int, XSDType: "xsd:long"},
		}
		if got := rows.Columns(); !reflect.DeepEqual(got, want) {
			t.Errorf("Columns:\n got %+v\nwant %+v", got, want)
		}
		wantRows(t, readAll(t, rows), [][]xmla.Value{{
			integer(42), integer(9007199254740993), integer(-7),
			double(0.1), double(1.0 / 3), double(1.5e300),
			decimal("1234.5678"),
			text(`héllo <&> "wörld" 日本`), text(""),
			at(2024, 2, 29, 13, 14, 15, 0), at(1899, 12, 31, 0, 0, 0, 0),
			boolean(true),
			null,
		}})
	})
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

// Each server holds a second copy of its database that the account has no
// role on. The login succeeds and the first statement is refused.
func TestLiveADatabaseTheAccountHasNoRoleOnIsRefused(t *testing.T) {
	for _, mode := range xmlatest.ServerKinds {
		t.Run(string(mode), func(t *testing.T) {
			srv := live(t, mode)
			if srv.NoRoleDatabase == "" {
				t.Skip("no database without a role is named")
			}

			rows, err := openConfig(t, liveConfig(srv, srv.NoRoleDatabase)).Query(context.Background(), `EVALUATE ROW("ok", 1)`)
			if err == nil {
				_ = rows.Close()
				t.Fatal("the account read a database it has no role on")
			}
			wantKind(t, err, xmla.Statement)
		})
	}
}

// clearLive empties every variable of the live suite for one test.
func clearLive(t *testing.T) {
	for _, name := range []string{
		"HOST", "USER", "PASSWORD", "REQUIRE", "ADOMD",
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
	t.Setenv("SCOOT_TEST_SSAS_TABULAR_PORT", "2383")
	t.Setenv("SCOOT_TEST_SSAS_TABULAR_DATABASE", "scoot")
	t.Setenv("SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE", "SCOOTMD")
	t.Setenv("SCOOT_TEST_SSAS_MULTIDIMENSIONAL_DATABASE", "awmd")
	t.Setenv("SCOOT_TEST_SSAS_MULTIDIMENSIONAL_NOROLE_DATABASE", "awmd_norole")

	for mode, want := range map[xmlatest.ServerKind]xmlatest.LiveServer{
		xmlatest.Tabular: {
			Host: "localhost", Port: 2383, Domain: "RUNNER", User: "reader", Password: "x", Database: "scoot",
		},
		xmlatest.Multidimensional: {
			Host: "localhost", Instance: "SCOOTMD", Domain: "RUNNER", User: "reader", Password: "x",
			Database: "awmd", NoRoleDatabase: "awmd_norole",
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
		"required":     {map[string]string{"REQUIRE": "tabular"}, "SCOOT_TEST_SSAS_TABULAR_DATABASE"},
		"no password":  {map[string]string{"TABULAR_DATABASE": "d", "TABULAR_PORT": "1", "HOST": "h", "USER": "u"}, "SCOOT_TEST_SSAS_PASSWORD"},
		"no address":   {map[string]string{"TABULAR_DATABASE": "d", "HOST": "h", "USER": "u", "PASSWORD": "p"}, "SCOOT_TEST_SSAS_TABULAR_INSTANCE"},
		"two":          {map[string]string{"TABULAR_DATABASE": "d", "TABULAR_PORT": "1", "TABULAR_INSTANCE": "i", "HOST": "h", "USER": "u", "PASSWORD": "p"}, "SCOOT_TEST_SSAS_TABULAR_INSTANCE"},
		"a bad port":   {map[string]string{"TABULAR_DATABASE": "d", "TABULAR_PORT": "x", "HOST": "h", "USER": "u", "PASSWORD": "p"}, "SCOOT_TEST_SSAS_TABULAR_PORT"},
		"unknown mode": {map[string]string{"REQUIRE": "tabula"}, "SCOOT_TEST_SSAS_REQUIRE"},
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
