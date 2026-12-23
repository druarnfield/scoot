package local_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
)

// encrypted is one setting of an Oracle source's encryption keys (ADR 0017)
// and the session it must make against a server at its defaults.
type encrypted struct {
	name string
	// keys are the lines the source file gains.
	keys string
	// session is the loaded protocol, and whether native encryption and
	// data integrity were on: "tcps 0 0".
	session string
}

// overTCPS is the test Oracle's source file at its TCPS address.
func overTCPS(t *testing.T, o *testdb.OracleFixture) string {
	t.Helper()
	cfg := testdb.OracleTCPS(t)
	text := strings.Replace(o.SourceFile(), "host: {env: "+testdb.EnvOracleHost+"}", "host: "+cfg.Host, 1)
	return strings.Replace(text, "port: {env: "+testdb.EnvOraclePort+"}", fmt.Sprintf("port: %d", cfg.Port), 1)
}

// loadEach loads one table through a source of each setting, in one run.
// What it loads beside the rows is what Oracle says of the session that read
// them.
func loadEach(t *testing.T, f *testdb.Fixture, o *testdb.OracleFixture, source string, settings []encrypted) {
	t.Helper()
	table := o.CreateTable("SECRETS", "ID NUMBER(4), V VARCHAR2(40)")
	o.Exec("INSERT INTO " + table + " VALUES (1, 'é one')")
	o.Exec("INSERT INTO " + table + " VALUES (2, 'two')")
	on := func(service string) string {
		return "CAST((SELECT COUNT(*) FROM V$SESSION_CONNECT_INFO WHERE SID = SYS_CONTEXT('USERENV', 'SID') AND NETWORK_SERVICE_BANNER LIKE '%" + service + " service adapter%') AS NUMBER(4))"
	}
	query := "SELECT ID, V, SYS_CONTEXT('USERENV', 'NETWORK_PROTOCOL') AS PROTOCOL, " +
		on("AES256 Encryption") + " AS ENCRYPTED, " + on("Crypto-checksumming") + " AS CHECKED FROM " + table
	sources, pipelines := map[string]string{}, map[string]string{}
	for _, s := range settings {
		sources[s.name] = source + s.keys
		pipelines[s.name] = fmt.Sprintf("source: %s\nquery: |\n  %s\ntarget: %s\nstrategy: full\n", s.name, query, f.Table(s.name))
	}
	dir, vars := oracleProject(t, f, o, pipelines, sources)
	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)
	for _, s := range settings {
		got := fmt.Sprint(f.Query("SELECT CONCAT(ID, ' ', V, ' ', PROTOCOL, ' ', ENCRYPTED, ' ', CHECKED) FROM " + f.Table(s.name) + " ORDER BY ID"))
		if want := fmt.Sprintf("[[1 é one %s] [2 two %[1]s]]", s.session); got != want {
			t.Errorf("%s loaded %s, want %s", s.name, got, want)
		}
	}
}

func levels(encryption, integrity string) string {
	return "native_encryption: " + encryption + "\ndata_integrity: " + integrity + "\n"
}

func TestAnOracleSourceLoadsUnderEachNativeLevelOverTCP(t *testing.T) {
	t.Parallel()
	f, o := testdb.New(t), testdb.NewOracle(t)
	loadEach(t, f, o, o.SourceFile(), []encrypted{
		{"no_key", "", "tcp 0 0"},
		{"tcps_false", "tcps: false\n", "tcp 0 0"},
		{"accepted", levels("accepted", "accepted"), "tcp 0 0"},
		{"rejected", levels("rejected", "rejected"), "tcp 0 0"},
		{"requested", levels("requested", "requested"), "tcp 1 1"},
		{"required", levels("required", "required"), "tcp 1 1"},
		{"encryption_alone", levels("required", "rejected"), "tcp 1 0"},
		{"integrity_alone", levels("rejected", "required"), "tcp 0 1"},
	})
}

func TestAnOracleSourceLoadsUnderEachKeyOverTCPS(t *testing.T) {
	t.Parallel()
	f, o := testdb.New(t), testdb.NewOracle(t)
	trust := "tcps: true\ntrust_server_certificate: true\n"
	loadEach(t, f, o, overTCPS(t, o), []encrypted{
		{"trusted", trust, "tcps 0 0"},
		{"wallet", "tcps: true\nwallet: " + testdb.TCPSFixture("client") + "\n", "tcps 0 0"},
		{"accepted", trust + levels("accepted", "accepted"), "tcps 0 0"},
		{"rejected", trust + levels("rejected", "rejected"), "tcps 0 0"},
		{"requested", trust + levels("requested", "requested"), "tcps 1 1"},
		{"required", trust + levels("required", "required"), "tcps 1 1"},
	})
}

// SSL_CERT_FILE is read once in a process, so the load runs in one of its
// own. That the same source is refused without it is a test of
// internal/oracle.
func TestAnOracleSourceLoadsOverTCPSWithItsCAInSSLCertFile(t *testing.T) {
	t.Parallel()
	f, o := testdb.New(t), testdb.NewOracle(t)
	source := overTCPS(t, o)
	ca := testdb.TCPSFixture("ca.pem")
	if os.Getenv(engine.EnvCAFile) == ca {
		loadEach(t, f, o, source, []encrypted{{"ca_file", "tcps: true\n", "tcps 0 0"}})
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v", "-test.count=1")
	child.Env = append(os.Environ(), engine.EnvCAFile+"="+ca)
	out, err := child.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Errorf("with %s set: %v\n%s", engine.EnvCAFile, err, out)
	}
}

// doctor says which setting is in force where a connection is not fully
// encrypted, as information: the check passes.
func TestDoctorSaysHowAnOracleConnectionIsNotFullyEncrypted(t *testing.T) {
	t.Parallel()
	f, o := testdb.New(t), testdb.NewOracle(t)
	const answered = "connected and answered a query"
	want := map[string]string{
		"ora":      answered + "; tcps is false, so whether it is encrypted is up to the server and the levels in force: native_encryption: accepted, data_integrity: accepted",
		"rejected": answered + "; it is not encrypted: tcps is false and native_encryption is rejected",
		"required": answered,
		"tcps":     answered,
	}
	dir, vars := oracleProject(t, f, o, nil, map[string]string{
		"rejected": o.SourceFile() + "native_encryption: rejected\n",
		"required": o.SourceFile() + "native_encryption: required\n",
		"tcps":     overTCPS(t, o) + "tcps: true\ntrust_server_certificate: true\n",
	})
	vars[engine.EnvTempDir] = filepath.Join(t.TempDir(), "spill")
	result, err := doctor(t, vars, engine.DoctorRequest{ProjectDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	for source, message := range want {
		if c := check(t, result, engine.CheckSourceConnects, source); !c.OK || c.Message != message {
			t.Errorf("source_connects of %s: ok %t\n got %s\nwant %s", source, c.OK, c.Message, message)
		}
	}
}
