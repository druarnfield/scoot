package local_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

// withKeys is a project file's or a source file's text with other encryption
// keys in place of the fixture's trust_server_certificate.
func withKeys(t *testing.T, text string, keys ...string) string {
	t.Helper()
	const trust = "trust_server_certificate: true\n"
	before, after, found := strings.Cut(text, trust)
	if !found {
		t.Fatalf("the fixture does not trust the certificate:\n%s", text)
	}
	indent := before[strings.LastIndex(before, "\n")+1:]
	before = strings.TrimSuffix(before, indent)
	for _, key := range keys {
		before += indent + key + "\n"
	}
	return before + after
}

// A run loads under each encryption setting, set on the environment and on
// the source alike. Beside the rows it loads what SQL Server says of the
// session that read them; that the loading session is encrypted as set is a
// test of internal/mssql.
func TestALoadUnderEachSQLServerEncryptionSetting(t *testing.T) {
	t.Parallel()
	testdb.New(t) // makes the database
	cfg, _ := testdb.MSSQL(testdb.Database())
	presented := testdb.PresentedCertificate(t, cfg)
	const trust = "trust_server_certificate: true"
	for name, c := range map[string]struct {
		keys []string
		// encrypted is encrypt_option, as SQL Server writes it.
		encrypted string
	}{
		"no_key":             {[]string{trust}, "TRUE"},
		"disable":            {[]string{"encrypt: disable"}, "FALSE"},
		"optional":           {[]string{"encrypt: optional", trust}, "FALSE"},
		"tls_min":            {[]string{"tls_min: 1.2", trust}, "TRUE"},
		"server_certificate": {[]string{"server_certificate: '" + presented + "'"}, "TRUE"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, v nvarchar(max) NULL)")
			f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'één'), (2, REPLICATE(CAST(N'é' AS nvarchar(max)), 40000)), (3, NULL)")
			query := "SELECT id, v, CAST((SELECT encrypt_option FROM sys.dm_exec_connections WHERE session_id = @@SPID) AS nvarchar(10)) AS encrypted FROM " + f.Table("src")
			dir := writeProject(t, map[string]string{
				"scoot_project.yaml": withKeys(t, f.ProjectFile(), c.keys...),
				"sources/src.yaml":   withKeys(t, f.SourceFile(), c.keys...),
				"pipelines/p.yaml":   fmt.Sprintf("source: src\nquery: |\n  %s\ntarget: %s\nstrategy: full\n", query, f.Table("loaded")),
			})
			result, _, err := runIn(t, f, dir)
			everySucceeded(t, result, err)
			got := fmt.Sprint(f.Query("SELECT id, LEN(v), LEFT(v, 3), encrypted FROM " + f.Table("loaded") + " ORDER BY id"))
			want := fmt.Sprintf("[[1 3 één %s] [2 40000 ééé %[1]s] [3 <nil> <nil> %[1]s]]", c.encrypted)
			if got != want {
				t.Errorf("loaded %s, want %s", got, want)
			}
		})
	}
}

// certificate is a CA file: SQL Server 2017 presents a certificate with
// names, signed by the fixtures' CA. It is a source only, so it is the
// source that is read under it.
func TestALoadFromASourceCheckedAgainstACertificateFile(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	old := f.SQLServer2017()
	old.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, v nvarchar(20) NULL)")
	old.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'één'), (2, NULL)")
	files := map[string]string{"scoot_project.yaml": f.ProjectFile()}
	sources := map[string][]string{
		"pem":  {"certificate: '" + testdb.SQLServerTLSFixture("ca.pem") + "'"},
		"der":  {"certificate: '" + testdb.SQLServerTLSFixture("ca.der") + "'", "encrypt: mandatory"},
		"name": {"certificate: '" + testdb.SQLServerTLSFixture("ca.pem") + "'", "host_name_in_certificate: localhost"},
	}
	for name, keys := range sources {
		files["sources/"+name+".yaml"] = withKeys(t, old.SourceFile(), keys...)
		files["pipelines/"+name+".yaml"] = fmt.Sprintf("source: %s\ntable: %s\ntarget: %s\nstrategy: full\n", name, f.Table("src"), f.Table(name))
	}
	result, _, err := runIn(t, f, writeProject(t, files))
	everySucceeded(t, result, err)
	for name := range sources {
		if got := fmt.Sprint(f.Query("SELECT id, v FROM " + f.Table(name) + " ORDER BY id")); got != "[[1 één] [2 <nil>]]" {
			t.Errorf("%s loaded %s", name, got)
		}
	}
}

// doctor says which setting is in force where a connection is not fully
// encrypted, as information: the check passes.
func TestDoctorSaysHowASQLServerConnectionIsNotFullyEncrypted(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	const (
		trust       = "trust_server_certificate: true"
		isDisabled  = "; it is not encrypted: encrypt is disable"
		loginsAlone = "; encrypt is optional, so only the login is encrypted unless the server forces more"
	)
	for name, c := range map[string]struct {
		keys []string
		note string
	}{
		"none":     {[]string{trust}, ""},
		"disable":  {[]string{"encrypt: disable"}, isDisabled},
		"optional": {[]string{"encrypt: optional", trust}, loginsAlone},
	} {
		dir := writeProject(t, map[string]string{
			"scoot_project.yaml": withKeys(t, f.ProjectFile(), c.keys...),
			"sources/src.yaml":   withKeys(t, f.SourceFile(), c.keys...),
		})
		result, err := doctor(t, doctorVars(t, f), engine.DoctorRequest{ProjectDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		cfg, _ := testdb.MSSQL(testdb.Database())
		connected := fmt.Sprintf("connected to %s:%d as %s, database %s", cfg.Host, cfg.Port, cfg.User, cfg.Database)
		if got := check(t, result, engine.CheckEnvironmentConnects, "test"); !got.OK || got.Message != connected+c.note {
			t.Errorf("%s: environment_connects: ok %t\n got %s\nwant %s", name, got.OK, got.Message, connected+c.note)
		}
		if got := check(t, result, engine.CheckSourceConnects, "src"); !got.OK || got.Message != "connected and answered a query"+c.note {
			t.Errorf("%s: source_connects: ok %t\n got %s\nwant it to end %q", name, got.OK, got.Message, c.note)
		}
		if result.Summary.Failed != 0 {
			t.Errorf("%s: %d checks failed", name, result.Summary.Failed)
		}
	}
}

// The environment's keys reach its connection: a file that is not there is
// could not connect, and says whose key it is.
func TestAnEnvironmentsCertificateFileIsLookedForWhenConnecting(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	missing := filepath.Join(t.TempDir(), "missing.pem")
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": withKeys(t, f.ProjectFile(), "certificate: '"+missing+"'"),
		"sources/src.yaml":   f.SourceFile(),
		"pipelines/p.yaml":   fullPipeline(f, "src", "p"),
	})
	_, err := local.New(engine.Options{LookupEnv: env(f.Env())}).Run(context.Background(), engine.RunRequest{ProjectDir: dir})
	if err == nil || !strings.Contains(err.Error(), "certificate: ") || !strings.Contains(err.Error(), "missing.pem") {
		t.Errorf("run: %v; want could not connect, naming the certificate key and the file", err)
	}
}
