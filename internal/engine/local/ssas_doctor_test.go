package local_test

import (
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// fixedStatement is the one statement `doctor` sends an SSAS source.
const fixedStatement = `EVALUATE ROW("ok", 1)`

// serveFixed makes the fake answer doctor's statement, and only that one: a
// pipeline's own statement is answered with a fault.
func (c *cube) serveFixed() {
	ok := []xmlatest.Field{{Name: "[ok]", Type: "xsd:long"}}
	c.srv.Reply(fixedStatement, cubeRowset(ok, []string{"1"}))
}

// connects is doctor's source_connects check of the cube.
func (c *cube) connects(t *testing.T) engine.Check {
	t.Helper()
	result, err := doctor(t, c.vars, engine.DoctorRequest{ProjectDir: c.dir})
	if err != nil {
		t.Fatal(err)
	}
	return check(t, result, engine.CheckSourceConnects, "cube")
}

// SSAS spec #123, section 12: source_connects resolves the instance, logs in
// and runs one fixed statement, once, and never a pipeline's own.
func TestDoctorConnectsToAnSSASSource(t *testing.T) {
	t.Parallel()
	for name, at := range map[string]struct {
		opts     xmlatest.Options
		instance string
	}{
		"a pinned port": {},
		"an instance":   {xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}}, "Finance"},
		// Only states 1 and 4 have been seen, so the state decides nothing.
		"an instance the Browser calls stopped": {xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", State: 1}}, "FINANCE"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCubeOn(t, at.opts, at.instance, "strategy: full\n")
			c.serveFixed()
			if got := c.connects(t); !got.OK {
				t.Errorf("source_connects: %+v", got)
			}
			c.srv.AwaitDisconnect(t)
			if s := c.srv.Stats(); s.Connections != 1 || s.Statements != 1 || s.SessionsEnded != 1 {
				t.Errorf("the server saw %+v; want one connection, one statement and its session ended", s)
			}
		})
	}
}

// No extension is loaded for an SSAS source, so it is checked when none
// loads.
func TestDoctorChecksAnSSASSourceWithoutAnyExtension(t *testing.T) {
	t.Parallel()
	c := newCube(t, "strategy: full\n")
	c.serveFixed()
	c.vars[engine.EnvExtensionDir] = t.TempDir()
	if got := c.connects(t); !got.OK {
		t.Errorf("source_connects: %+v", got)
	}
}

// Each step that can fail has its own message, word for word the spec's, and
// a run that fails at the step says the same. Neither tries again.
func TestEachStepOfReachingAnSSASSourceFailsInItsOwnWords(t *testing.T) {
	t.Parallel()
	const account = xmlatest.Domain + `\` + xmlatest.User
	refusal := xmlatest.Error{Code: 0xC1180001, Description: "Either the user does not have access, or the database does not exist."}
	busy := xmlatest.Error{Code: 0xC11C000A, Description: "The operation was cancelled <by> an administrator."}
	for name, step := range map[string]struct {
		opts     xmlatest.Options
		instance string
		arrange  func(*cube)
		block    engine.PipelineErrorCode
		// want is the message, with HOST, PORT and ADDR for the fake's.
		want string
		// connections and statements are what each command makes the fake see.
		connections, statements int
	}{
		"the Browser is unreachable": {
			opts: xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", Reply: xmlatest.BrowserNotRunning}}, instance: "FINANCE",
			block: engine.BlockSourceUnreachable,
			want:  "cannot reach the SQL Server Browser on HOST:2382 to look up instance FINANCE: connection refused. The Browser service may be stopped or disabled (setup leaves it disabled), or the port may be blocked. Start it, or give the source a port in place of an instance.",
		},
		"the instance is unknown": {
			opts: xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE"}}, instance: "SALES",
			block: engine.BlockSourceUnreachable,
			want:  "the SQL Server Browser on HOST knows no Analysis Services instance named SALES. Check the name; upper and lower case do not matter.",
		},
		"the instance is stopped": {
			opts: xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", Stopped: true}}, instance: "FINANCE",
			block: engine.BlockSourceUnreachable,
			want:  "instance FINANCE on HOST is known to the SQL Server Browser but refused the connection on port PORT: connection refused. The Browser reports it as stopped. Start the Analysis Services service for that instance.",
		},
		"the instance refuses and is not reported as stopped": {
			opts: xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", Stopped: true, State: 4}}, instance: "FINANCE",
			block: engine.BlockSourceUnreachable,
			want:  "instance FINANCE on HOST is known to the SQL Server Browser but refused the connection on port PORT: connection refused. Start the Analysis Services service for that instance.",
		},
		"a pinned port refuses": {
			opts:  xmlatest.Options{Browser: &xmlatest.Browser{Instance: "FINANCE", Stopped: true}},
			block: engine.BlockSourceUnreachable,
			want:  "could not connect to ADDR: connection refused",
		},
		"the login is refused": {
			arrange:     func(c *cube) { c.vars["CUBE_PASSWORD"] = "not-the-password" },
			block:       engine.BlockSourceUnreachable,
			want:        "ADDR closed the connection during login as " + account + ". The server gives no reason. Check the account and its password, and that the account may connect to this server.",
			connections: 1,
		},
		"the login is refused with a reset": {
			opts: xmlatest.Options{AbortOnRefusal: true, Browser: &xmlatest.Browser{Instance: "FINANCE"}}, instance: "FINANCE",
			arrange:     func(c *cube) { c.vars["CUBE_PASSWORD"] = "not-the-password" },
			block:       engine.BlockSourceUnreachable,
			want:        "ADDR closed the connection during login as " + account + ". The server gives no reason. Check the account and its password, and that the account may connect to this server.",
			connections: 1,
		},
		"the database cannot be opened": {
			arrange: func(c *cube) {
				c.srv.Reply(fixedStatement, xmlatest.Fault(refusal))
				c.srv.Reply(cubeStatement, xmlatest.Fault(refusal))
			},
			block:       engine.BlockSourceMetadataFailed,
			want:        "logged in to ADDR as " + account + ", but database Sales could not be opened: 0xC1180001 " + refusal.Description + " The database does not exist, or the account has no role on it; the server gives the same code for both.",
			connections: 1, statements: 1,
		},
		"another fault": {
			arrange: func(c *cube) {
				c.srv.Reply(fixedStatement, xmlatest.Fault(busy))
				c.srv.Reply(cubeStatement, xmlatest.Fault(busy))
			},
			block:       engine.BlockSourceMetadataFailed,
			want:        "xmla: the server refused the statement: 0xC11C000A " + busy.Description,
			connections: 1, statements: 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCubeOn(t, step.opts, step.instance, "strategy: full\n")
			if step.arrange != nil {
				step.arrange(c)
			}
			port := strconv.Itoa(c.srv.Port())
			want := strings.NewReplacer("ADDR", net.JoinHostPort(c.srv.Host(), port), "HOST", c.srv.Host(), "PORT", port).Replace(step.want)

			got := c.connects(t)
			if got.OK || got.Message != want {
				t.Errorf("source_connects: ok %t\n got %s\nwant %s", got.OK, got.Message, want)
			}
			seen := c.srv.Stats()
			if seen.Connections != step.connections || seen.Statements != step.statements {
				t.Errorf("doctor made %d connections and %d statements, want %d and %d", seen.Connections, seen.Statements, step.connections, step.statements)
			}
			if step.instance != "" && step.opts.Browser.Reply != xmlatest.BrowserNotRunning && seen.Lookups != 1 {
				t.Errorf("doctor looked the instance up %d times, want once", seen.Lookups)
			}

			result, err := c.run(t)
			message := failedPipeline(t, result, err, step.block).Error.Message
			says(t, message, want)
			if strings.Contains(message, ".;") {
				t.Errorf("the run adds to a message that ends in advice of its own: %s", message)
			}
		})
	}
}
