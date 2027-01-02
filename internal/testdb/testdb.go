// Package testdb is the integration harness: it finds the test databases,
// checks they are reachable, gives each test binary a database of its own on
// them, and gives each test its own corner of that.
//
// The databases are the containers of compose.yaml (`make databases`), or any
// servers the SCOOT_TEST_* variables point at. Nothing here is compiled into
// the scoot command.
package testdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/pem"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// The variables that say where the test databases are. A password that is
// unset means that server is not there. The defaults of the others are the
// values compose.yaml publishes.
const (
	// EnvRequire, when set to 1, makes a missing or unreachable test
	// database a failure, not a skip. CI sets it.
	EnvRequire = "SCOOT_TEST_REQUIRE_DATABASES"

	// SQL Server 2019: the target, and a source.
	EnvMSSQLHost     = "SCOOT_TEST_MSSQL_HOST"
	EnvMSSQLPort     = "SCOOT_TEST_MSSQL_PORT"
	EnvMSSQLUser     = "SCOOT_TEST_MSSQL_USER"
	EnvMSSQLPassword = "SCOOT_TEST_MSSQL_PASSWORD"

	// SQL Server 2017: a source only.
	EnvMSSQL2017Host     = "SCOOT_TEST_MSSQL2017_HOST"
	EnvMSSQL2017Port     = "SCOOT_TEST_MSSQL2017_PORT"
	EnvMSSQL2017User     = "SCOOT_TEST_MSSQL2017_USER"
	EnvMSSQL2017Password = "SCOOT_TEST_MSSQL2017_PASSWORD"

	// Oracle: a source only.
	EnvOracleHost     = "SCOOT_TEST_ORACLE_HOST"
	EnvOraclePort     = "SCOOT_TEST_ORACLE_PORT"
	EnvOracleService  = "SCOOT_TEST_ORACLE_SERVICE"
	EnvOracleUser     = "SCOOT_TEST_ORACLE_USER"
	EnvOraclePassword = "SCOOT_TEST_ORACLE_PASSWORD"

	// The same Oracle's TCPS port, on localhost: its certificate names that
	// host. Unset means it has none, and the tests that need it skip.
	EnvOracleTCPSPort = "SCOOT_TEST_ORACLE_TCPS_PORT"

	// The SFTP server: a file source. An unset port means it is not there,
	// and the tests that need it skip; its user is drop, whose keys are
	// fixtures (SFTPFixture).
	EnvSFTPHost     = "SCOOT_TEST_SFTP_HOST"
	EnvSFTPPort     = "SCOOT_TEST_SFTP_PORT"
	EnvSFTPPassword = "SCOOT_TEST_SFTP_PASSWORD"

	// The FTP servers: file sources, one for each value of encrypt. An unset
	// port means that one is not there, and the tests that need it skip; the
	// user of each is drop. The MLSD server is opt-in: another product, whose
	// listings are MLSD's, where the other three have LIST alone.
	EnvFTPHost         = "SCOOT_TEST_FTP_HOST"
	EnvFTPPort         = "SCOOT_TEST_FTP_PORT"
	EnvFTPImplicitPort = "SCOOT_TEST_FTP_IMPLICIT_PORT"
	EnvFTPPlainPort    = "SCOOT_TEST_FTP_PLAIN_PORT"
	EnvFTPMLSDPort     = "SCOOT_TEST_FTP_MLSD_PORT"
	EnvFTPPassword     = "SCOOT_TEST_FTP_PASSWORD"
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func envInt(name string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return fallback
}

// DatabasePrefix starts the name of every database the harness makes, on
// SQL Server 2019 and 2017, and of no other: the sweep at start-up drops any
// database of this prefix that is older than leftoverAge. Never give a
// database you want to keep a name that starts with it.
const DatabasePrefix = "scoot_testrun_"

// leftoverAge is how old a database of the harness's prefix must be before
// the sweep takes it for what a killed run left and drops it. No test binary
// runs for anything near as long.
const leftoverAge = 3 * time.Hour

// database is this test binary's own database: no other binary, of this
// checkout or any other, has the name.
var database = DatabasePrefix + randomID()

// idLetters are the letters of randomID. They have no digit and no vowel: a
// name is in the messages the tests read, and one of hexadecimal digits once
// had a test's key, b1, in it.
const idLetters = "bcdfghjklmnpqrst"

// randomID is ten of idLetters: what makes a name in the tests nobody else's.
func randomID() string {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = idLetters[int(b[i])%len(idLetters)]
	}
	return string(b)
}

// Database is the database the tests of this binary work in, on SQL Server
// 2019 and, under the same name, on SQL Server 2017. It is this binary's
// alone: the harness creates it when a test first asks for a fixture and
// drops it when the binary exits. Scoot itself never creates a database.
//
// One binary's tests share it, and so share its state schema, each with its
// own project name and its own schema for its tables.
func Database() string { return database }

// MSSQL is the SQL Server 2019 instance, opening in the given database, and
// whether the variables name one.
func MSSQL(database string) (mssql.Config, bool) {
	return mssql.Config{
		Host: env(EnvMSSQLHost, "127.0.0.1"), Port: envInt(EnvMSSQLPort, 11433),
		Database: database, User: env(EnvMSSQLUser, "sa"), Password: os.Getenv(EnvMSSQLPassword),
		// The containers present SQL Server's self-signed certificate.
		TrustServerCertificate: true,
	}, os.Getenv(EnvMSSQLPassword) != ""
}

// Target is the SQL Server 2019 instance opening in this binary's database,
// which it makes when no test has asked for it yet. A test that logs in to the
// database itself takes its settings here: with MSSQL(Database()) alone there
// may be no such database, and the server refuses it with error 4063. The test
// is skipped when no SQL Server 2019 is named.
func Target(t testing.TB) mssql.Config {
	t.Helper()
	if _, have := MSSQL(""); !have {
		t.Skipf("needs the test databases: set %s, or run `make test-integration`", EnvMSSQLPassword)
	}
	if !underMain.Load() {
		t.Fatal(noMain)
	}
	if _, err := shared.get(); err != nil {
		t.Fatalf("connect to the test database: %v", err)
	}
	cfg, _ := MSSQL(Database())
	return cfg
}

// noMain is what a test is told in a package that would leave its database.
const noMain = "this package has no test main that calls testdb.Main, so nothing would drop its database: add\n\tfunc TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }"

// MSSQL2017 is the SQL Server 2017 instance and whether the variables name
// one.
func MSSQL2017(database string) (mssql.Config, bool) {
	return mssql.Config{
		Host: env(EnvMSSQL2017Host, "127.0.0.1"), Port: envInt(EnvMSSQL2017Port, 11434),
		Database: database, User: env(EnvMSSQL2017User, "sa"), Password: os.Getenv(EnvMSSQL2017Password),
		TrustServerCertificate: true,
	}, os.Getenv(EnvMSSQL2017Password) != ""
}

// Oracle is the Oracle database and whether the variables name one.
func Oracle() (oracle.Config, bool) {
	return oracle.Config{
		Host: env(EnvOracleHost, "127.0.0.1"), Port: envInt(EnvOraclePort, 11521),
		ServiceName: env(EnvOracleService, "XEPDB1"), User: env(EnvOracleUser, "system"),
		Password: os.Getenv(EnvOraclePassword),
	}, os.Getenv(EnvOraclePassword) != ""
}

// OracleTCPS is the Oracle database over TCPS, by the host its certificate
// names. The test is skipped when the Oracle has no TCPS port. Nothing here
// says why the certificate is trusted: the CA is in a file of TCPSFixture.
func OracleTCPS(t *testing.T) oracle.Config {
	t.Helper()
	cfg, ok := Oracle()
	port := envInt(EnvOracleTCPSPort, 0)
	if !ok || port == 0 {
		t.Skipf("needs the Oracle test database's TCPS port: set %s, or run `make test-integration`", EnvOracleTCPSPort)
	}
	cfg.Host, cfg.Port, cfg.TCPS = "localhost", port, true
	return cfg
}

// TCPSFixture is the path of a fixture of the TCPS listener: ca.pem, the CA
// of its certificate, or a directory that holds a wallet: client (trusts
// that CA), other (trusts another) and empty (holds no certificate).
func TCPSFixture(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", "oracle-tcps", name)
}

// SQLServerTLSFixture is the path of a fixture of the SQL Server 2017
// container's certificate, which names localhost, 127.0.0.1 and ::1: ca.pem
// and ca.der, the CA that signed it; other-ca.pem, one that did not;
// empty.pem, which holds no certificate; and server/server.pem, the
// certificate itself.
func SQLServerTLSFixture(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", "mssql-tls", filepath.FromSlash(name))
}

// SFTPFixture is the path of a fixture of the SFTP container (testdata/sftp,
// whose make.sh says what each is): the server's host keys and the keys its
// user logs in with.
func SFTPFixture(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", "sftp", filepath.FromSlash(name))
}

// SFTPServer is where the SFTP container listens, and the password of its
// user, drop. It skips the test when no variable names the server's port,
// as for Oracle's TCPS port: the dev servers and the Windows runner have no
// SFTP server, and require their databases all the same. `make` names the
// port on every run against the containers of compose.yaml, where a server
// that does not answer fails the test that asked for it.
func SFTPServer(t testing.TB) (host string, port int, password string) {
	t.Helper()
	port = envInt(EnvSFTPPort, 0)
	if port == 0 {
		t.Skipf("%s is not set: no SFTP server to test against (make databases starts one)", EnvSFTPPort)
	}
	return env(EnvSFTPHost, "127.0.0.1"), port, env(EnvSFTPPassword, "Scoot-test-0nly")
}

// FTPServer is where one of the FTP containers listens, by the variable that
// names its port, and the password of its user, drop. It skips the test when
// the variable names none, as SFTPServer does and for the same reasons.
func FTPServer(t testing.TB, portVariable string) (host string, port int, password string) {
	t.Helper()
	port = envInt(portVariable, 0)
	if port == 0 {
		t.Skipf("%s is not set: no FTP server to test against (docs/maintainers/testing.md says how one is started)", portVariable)
	}
	return env(EnvFTPHost, "127.0.0.1"), port, env(EnvFTPPassword, "Scoot-test-0nly")
}

// FTPFiles is the folder of this machine that every FTP container mounts as
// files/ of its user's own folder: what a test writes here, the servers have.
// It is under the directory `make databases` puts the fixtures in, by the
// same variable and the same default.
func FTPFiles(t testing.TB) string {
	t.Helper()
	fixtures := os.Getenv("SCOOT_TEST_FIXTURES")
	if fixtures == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		fixtures = filepath.Join(home, ".cache", "scoot-test")
	}
	return filepath.Join(fixtures, "ftp", "files")
}

// PresentedCertificate writes the certificate an instance presents to a file
// and gives its path: the containers' SQL Server 2019 makes itself another
// each time it starts. It is read over a connection that trusts it.
func PresentedCertificate(t *testing.T, cfg mssql.Config) string {
	t.Helper()
	der, err := presentedCertificate(cfg)
	if err != nil {
		t.Fatalf("read the certificate %s:%d presents: %v", cfg.Host, cfg.Port, err)
	}
	path := filepath.Join(t.TempDir(), "presented.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func required() bool { return os.Getenv(EnvRequire) == "1" }

// Main is the body of a TestMain for a package with integration tests:
//
//	func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }
//
// Before any test runs it checks that every test database the variables name
// is reachable, and drops what killed runs left behind there. When the tests
// are done, whether they passed or failed, or when the binary is interrupted
// or terminated, it drops the databases this binary made and removes its
// temporary directory, which every test of it works in. With no database
// named the integration tests skip themselves, unless
// SCOOT_TEST_REQUIRE_DATABASES=1, which makes all three required.
//
// A binary that dies without the chance to clean up (a panic, a test
// timeout, SIGKILL) leaves both for the next binary's sweep.
func Main(m *testing.M) int {
	if err := acceptsServerCertificates(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	removeTemp, err := ownTemp()
	if err != nil {
		fmt.Fprintf(os.Stderr, "make the temporary directory of this binary: %v\n", err)
		return 1
	}
	defer removeTemp()
	if err := check(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "the test databases are not ready: %v\n", err)
		return 1
	}
	underMain.Store(true)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-signals
		fmt.Fprintf(os.Stderr, "%v: dropping the test databases of this binary\n", sig)
		dropOwn()
		removeTemp()
		os.Exit(1)
	}()
	code := m.Run()
	signal.Stop(signals)
	shared.close()
	if oracleShared.db != nil {
		_ = oracleShared.db.Close()
	}
	shared2017.close()
	closeProduct()
	if !dropOwn() && code == 0 {
		code = 1
	}
	return code
}

// underMain says the tests are running under Main, which is what drops the
// binary's databases when they are done.
var underMain atomic.Bool

// dropOwn drops the databases this binary made, on each server it made one
// on, and says whether that worked.
func dropOwn() bool {
	ok := true
	for _, c := range []*connection{&shared, &shared2017} {
		if err := c.drop(); err != nil {
			fmt.Fprintf(os.Stderr, "drop the test databases of this binary: %v\n", err)
			ok = false
		}
	}
	return ok
}

// reachWithin is how long a database that is still starting is waited for.
const reachWithin = 90 * time.Second

func check(ctx context.Context) error {
	_, haveTarget := MSSQL("master")
	_, haveOld := MSSQL2017("master")
	ora, haveOracle := Oracle()
	if required() {
		switch {
		case !haveTarget:
			return fmt.Errorf("%s is not set", EnvMSSQLPassword)
		case !haveOld:
			return fmt.Errorf("%s is not set", EnvMSSQL2017Password)
		case !haveOracle:
			return fmt.Errorf("%s is not set", EnvOraclePassword)
		}
	}
	if !(haveTarget || haveOld || haveOracle) {
		return nil
	}
	if haveTarget {
		if err := waitFor(ctx, "SQL Server 2019", func() error { return shared.sweep(ctx) }); err != nil {
			return err
		}
	}
	if haveOld {
		if err := waitFor(ctx, "SQL Server 2017", func() error { return shared2017.sweep(ctx) }); err != nil {
			return err
		}
	}
	if haveOracle {
		err := waitFor(ctx, "Oracle", func() error {
			db := openOracle(ora)
			defer db.Close()
			return db.PingContext(ctx)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// dropDatabases is a batch that drops every database whose name starts with
// the prefix and that was created at least so long ago. It is the sweep of
// what killed runs left (the harness's prefix, leftoverAge) and how a binary
// drops its own (its database's name, no age), which takes with it any
// database a test made beside it and did not drop.
//
// A database that cannot be dropped is passed over: another binary starting
// at the same moment may be dropping it too.
func dropDatabases(prefix string, olderThan time.Duration) string {
	return fmt.Sprintf(`DECLARE @name sysname, @sql nvarchar(max);
DECLARE leftover CURSOR LOCAL STATIC FOR
	SELECT name FROM sys.databases
	WHERE LEFT(name, %d) = %s AND create_date <= DATEADD(second, -%d, GETDATE());
OPEN leftover;
FETCH NEXT FROM leftover INTO @name;
WHILE @@FETCH_STATUS = 0
BEGIN
	SET @sql = N'ALTER DATABASE ' + QUOTENAME(@name) + N' SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE ' + QUOTENAME(@name);
	BEGIN TRY EXEC(@sql); END TRY BEGIN CATCH END CATCH;
	FETCH NEXT FROM leftover INTO @name;
END`, len([]rune(prefix)), sqltext.NString(prefix), int(olderThan/time.Second))
}

func waitFor(ctx context.Context, what string, try func() error) error {
	deadline := time.Now().Add(reachWithin)
	for {
		err := try()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s is not reachable: %w", what, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// Fixture is one test's own corner of its binary's database: a project name no
// other test has, which gives it its own state rows, and a randomly named
// schema for its targets and its source objects. Everything in it is dropped
// when the test ends.
type Fixture struct {
	t *testing.T
	// Project is the test's project name.
	Project string
	// Schema is the test's schema in the test database.
	Schema string
	db     *sql.DB
}

// New gives a test its fixture. The test is skipped when no SQL Server 2019
// is named.
func New(t *testing.T) *Fixture {
	t.Helper()
	if _, haveTarget := MSSQL(""); !haveTarget {
		t.Skipf("needs the test databases: set %s, or run `make test-integration`", EnvMSSQLPassword)
	}
	if !underMain.Load() {
		t.Fatal(noMain)
	}
	db, err := shared.get()
	if err != nil {
		t.Fatalf("connect to the test database: %v", err)
	}
	id := randomID()
	f := &Fixture{t: t, Project: "p_" + id, Schema: "t_" + id, db: db}
	f.Exec(fmt.Sprintf("EXEC(N'CREATE SCHEMA %s')", sqltext.Bracket(f.Schema)))
	t.Cleanup(f.drop)
	return f
}

// Exec runs a statement on SQL Server 2019, in the test database.
func (f *Fixture) Exec(tsql string) {
	f.t.Helper()
	if _, err := execOn(context.Background(), f.db, tsql); err != nil {
		f.t.Fatalf("%s\n%v", tsql, err)
	}
}

// Query runs a statement on SQL Server 2019, in the test database, and
// returns its rows.
func (f *Fixture) Query(tsql string) [][]any {
	f.t.Helper()
	rows, err := queryOn(context.Background(), f.db, tsql)
	if err != nil {
		f.t.Fatalf("%s\n%v", tsql, err)
	}
	return rows
}

// Table is a table of the test's schema, written for a statement or a
// project file.
func (f *Fixture) Table(name string) string { return f.Schema + "." + name }

// emptySchema is the statement that drops every table and view of a schema.
// The schema itself stays until the binary's database is dropped. It was
// left there because DROP SCHEMA deadlocked with a schema list the mssql
// extension read inside a load's transaction; nothing reads one now, and no
// run has yet shown the tests whole with the drop put back.
//
// The list is read with no locks, so it waits for no session that is changing
// another test's tables: with them the two can deadlock, and the list is the
// one to give way (#361). The test is over, so nothing changes in its own
// schema while the list is read; IF EXISTS is for what a run that was killed
// had begun to make or to drop.
func emptySchema(name string) string {
	return fmt.Sprintf(`DECLARE @sql nvarchar(max) = N'';
SELECT @sql += N'DROP ' + CASE WHEN o.type = 'V' THEN N'VIEW ' ELSE N'TABLE ' END + N'IF EXISTS ' + QUOTENAME(s.name) + N'.' + QUOTENAME(o.name) + N';'
FROM sys.objects o WITH (NOLOCK) JOIN sys.schemas s WITH (NOLOCK) ON s.schema_id = o.schema_id
WHERE s.name = %s AND o.type IN ('U', 'V');
EXEC(@sql);`, sqltext.NString(name))
}

// drop removes everything in the test's schema and the state rows of its
// project.
func (f *Fixture) drop() {
	ctx := context.Background()
	stmts := []string{emptySchema(f.Schema)}
	// The pipeline runs go before the runs, which hold their project.
	project := sqltext.NString(f.Project)
	for _, rows := range []struct{ table, where string }{
		{"pipeline_runs", "run_id IN (SELECT run_id FROM _scoot.runs WHERE project = " + project + ")"},
		{"targets", "project = " + project},
		{"definition_history", "project = " + project},
		{"load_state", "project = " + project},
		{"loaded_files", "project = " + project},
		{"runs", "project = " + project},
	} {
		stmts = append(stmts, fmt.Sprintf("IF OBJECT_ID(N'_scoot.%s') IS NOT NULL DELETE FROM _scoot.%s WHERE %s", rows.table, rows.table, rows.where))
	}
	for _, stmt := range stmts {
		if _, err := execOn(ctx, f.db, stmt); err != nil {
			f.t.Errorf("clean up: %s\n%v", stmt, err)
		}
	}
}

// Env is the variables a test project's files refer to: where SQL Server
// 2019 is, and where SQL Server 2017 is when there is one.
func (f *Fixture) Env() map[string]string { return serverEnv() }

func serverEnv() map[string]string {
	cfg, _ := MSSQL(Database())
	vars := map[string]string{
		EnvMSSQLHost:     cfg.Host,
		EnvMSSQLPort:     strconv.Itoa(cfg.Port),
		EnvMSSQLUser:     cfg.User,
		EnvMSSQLPassword: cfg.Password,
	}
	if old, have := MSSQL2017(Database()); have {
		vars[EnvMSSQL2017Host] = old.Host
		vars[EnvMSSQL2017Port] = strconv.Itoa(old.Port)
		vars[EnvMSSQL2017User] = old.User
		vars[EnvMSSQL2017Password] = old.Password
	}
	return vars
}

// SQLServer2017 is a test's corner of SQL Server 2017, which is a source
// only: a schema of the fixture's name in the test database there, dropped
// when the test ends.
type SQLServer2017 struct {
	f  *Fixture
	db *sql.DB
}

// SQLServer2017 gives the test its schema on SQL Server 2017. The test is
// skipped when no SQL Server 2017 is named.
func (f *Fixture) SQLServer2017() *SQLServer2017 {
	f.t.Helper()
	if _, have := MSSQL2017(""); !have {
		f.t.Skipf("needs SQL Server 2017: set %s, or run `make test-integration`", EnvMSSQL2017Password)
	}
	db, err := shared2017.get()
	if err != nil {
		f.t.Fatalf("connect to SQL Server 2017: %v", err)
	}
	old := &SQLServer2017{f: f, db: db}
	old.Exec(fmt.Sprintf("EXEC(N'CREATE SCHEMA %s')", sqltext.Bracket(f.Schema)))
	f.t.Cleanup(func() {
		if _, err := execOn(context.Background(), db, emptySchema(f.Schema)); err != nil {
			f.t.Errorf("clean up SQL Server 2017: %v", err)
		}
	})
	return old
}

// Exec runs a statement on SQL Server 2017, in the test database.
func (o *SQLServer2017) Exec(tsql string) {
	o.f.t.Helper()
	if _, err := execOn(context.Background(), o.db, tsql); err != nil {
		o.f.t.Fatalf("%s\n%v", tsql, err)
	}
}

// Query runs a statement on SQL Server 2017, in the test database, and
// returns its rows.
func (o *SQLServer2017) Query(tsql string) [][]any {
	o.f.t.Helper()
	rows, err := queryOn(context.Background(), o.db, tsql)
	if err != nil {
		o.f.t.Fatalf("%s\n%v", tsql, err)
	}
	return rows
}

// Conn is a connection of the test's own to SQL Server 2017, in the test
// database, for a test of go-mssqldb itself or of what scoot reads through
// it. It is closed when the test ends, and no other test is given it.
func (o *SQLServer2017) Conn() *sql.Conn {
	o.f.t.Helper()
	conn, err := o.db.Conn(context.Background())
	if err != nil {
		o.f.t.Fatalf("connect to SQL Server 2017: %v", err)
	}
	o.f.t.Cleanup(func() { discard(conn) })
	return conn
}

// SourceFile is a source file for SQL Server 2017 and the test database
// there, every connection value a reference to a variable of Env.
func (o *SQLServer2017) SourceFile() string {
	return fmt.Sprintf(`type: sqlserver
host: {env: %s}
port: {env: %s}
database: %s
user: {env: %s}
password: {env: %s}
trust_server_certificate: true
`, EnvMSSQL2017Host, EnvMSSQL2017Port, Database(), EnvMSSQL2017User, EnvMSSQL2017Password)
}

// ProjectFile is a project file for the test's project with one environment,
// `test`: SQL Server 2019 and the test database, every connection value a
// reference to a variable of Env. The extra lines are added to the
// environment.
func (f *Fixture) ProjectFile(extra ...string) string {
	text := fmt.Sprintf(`name: %s
engine: 0.0.0
default_environment: test
environments:
  test:
    host: {env: %s}
    port: {env: %s}
    database: %s
    user: {env: %s}
    password: {env: %s}
    trust_server_certificate: true
`, f.Project, EnvMSSQLHost, EnvMSSQLPort, Database(), EnvMSSQLUser, EnvMSSQLPassword)
	for _, line := range extra {
		text += "    " + line + "\n"
	}
	return text
}

// SourceFile is a source file for SQL Server 2019 and the test database.
func (f *Fixture) SourceFile() string {
	return fmt.Sprintf(`type: sqlserver
host: {env: %s}
port: {env: %s}
database: %s
user: {env: %s}
password: {env: %s}
trust_server_certificate: true
`, EnvMSSQLHost, EnvMSSQLPort, Database(), EnvMSSQLUser, EnvMSSQLPassword)
}

// OracleSchema is the schema on the Oracle database the tests keep their
// tables in. The harness creates it when it is missing, and it is shared by
// every test binary: Oracle is a source only, so nothing of scoot's own
// lives there whose shape one checkout could change under another, and each
// test's objects have a prefix of its own. Never keep anything else in it:
// the sweep drops what is old there.
const OracleSchema = "SCOOT_TEST"

// oraclePrefix starts the name of everything a test makes on Oracle; ten
// letters of the test's own (randomID) and an underscore follow it.
const oraclePrefix = "T_"

// dropOracleObjects drops the tables, views and types of the tests' schema
// whose names start with the prefix and that were created at least so long
// ago, and the users a test made under such a name. It is the sweep of what
// killed runs left. What cannot be dropped is passed over: another binary
// starting at the same moment may be dropping it too.
func dropOracleObjects(ctx context.Context, db *sql.DB, prefix string, olderThan time.Duration) error {
	named := fmt.Sprintf("SUBSTR(%%s, 1, %d) = %s AND CREATED <= SYSDATE - %d / 86400",
		len(prefix), sqltext.String(prefix), int(olderThan/time.Second))
	object := func(kind, suffix string) string {
		return fmt.Sprintf(`SELECT '%s ' || OWNER || '."' || OBJECT_NAME || '"%s' FROM ALL_OBJECTS WHERE OWNER = '%s' AND OBJECT_TYPE = '%s' AND `,
			kind, suffix, OracleSchema, kind) + fmt.Sprintf(named, "OBJECT_NAME")
	}
	for _, query := range []string{
		object("VIEW", ""),
		object("FUNCTION", ""),
		object("TABLE", " CASCADE CONSTRAINTS PURGE"),
		object("TYPE", " FORCE"),
		fmt.Sprintf(`SELECT 'USER "' || USERNAME || '" CASCADE' FROM ALL_USERS WHERE REGEXP_LIKE(USERNAME, '^%s[%s]{10}_') AND `,
			oraclePrefix, strings.ToUpper(idLetters)) + fmt.Sprintf(named, "USERNAME"),
	} {
		rows, err := oracleQuery(ctx, db, query)
		if err != nil {
			return err
		}
		for _, row := range rows {
			_, _ = db.ExecContext(ctx, "DROP "+fmt.Sprint(row[0]))
		}
	}
	return nil
}

// oracleShared is the one pool of connections the tests of a package use for
// their own Oracle fixture and checking statements.
var oracleShared struct {
	once sync.Once
	db   *sql.DB
	// version is the server's major version.
	version int
	err     error
}

// oracleSessions is how many connections a test binary keeps to the Oracle
// database at most. Every package's binary has its own, and the server's
// sessions are few.
const oracleSessions = 4

// openOracle opens the harness's own way to an Oracle database, through
// go-ora, whatever scoot reads the database with: what checks a load is not
// what made it. It connects at the first statement.
func openOracle(cfg oracle.Config) *sql.DB {
	// A release 23 server does not answer go-ora without FAST LOGIN=FALSE.
	db := sql.OpenDB(utcSessions{go_ora.NewConnector(go_ora.BuildUrl(cfg.Host, cfg.Port, cfg.ServiceName, cfg.User, cfg.Password,
		map[string]string{"FAST LOGIN": "FALSE"}))})
	db.SetMaxOpenConns(oracleSessions)
	db.SetMaxIdleConns(oracleSessions)
	return db
}

// utcSessions sets each session it opens to +00:00. go-ora sets the time
// zone of the machine it runs on, and a fixture statement that names no
// time zone must mean the same on every one.
type utcSessions struct{ driver.Connector }

func (c utcSessions) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.(driver.ExecerContext).ExecContext(ctx, "ALTER SESSION SET TIME_ZONE = '+00:00'", nil); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func oracleConnection() (*sql.DB, error) {
	s := &oracleShared
	s.once.Do(func() {
		ctx := context.Background()
		cfg, _ := Oracle()
		s.db = openOracle(cfg)
		rows, err := oracleQuery(ctx, s.db, "SELECT VERSION FROM PRODUCT_COMPONENT_VERSION WHERE PRODUCT LIKE 'Oracle%'")
		if err != nil || len(rows) == 0 {
			s.err = fmt.Errorf("read the Oracle version: %v", err)
			return
		}
		major, _, _ := strings.Cut(fmt.Sprint(rows[0][0]), ".")
		s.version, _ = strconv.Atoi(major)
		// The schema is made once and kept: two packages' tests may race
		// to make it, and the loser finds it there.
		if _, err := s.db.ExecContext(ctx, fmt.Sprintf(`CREATE USER %s NO AUTHENTICATION QUOTA UNLIMITED ON USERS`, OracleSchema)); err != nil &&
			!strings.Contains(err.Error(), "ORA-01920") {
			s.err = err
			return
		}
		s.err = dropOracleObjects(ctx, s.db, oraclePrefix, leftoverAge)
	})
	return s.db, s.err
}

// oracleQuery runs a query in Oracle's SQL and returns its rows.
func oracleQuery(ctx context.Context, db *sql.DB, query string) ([][]any, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := [][]any{}
	for rows.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		out = append(out, vals)
	}
	return out, rows.Err()
}

// OracleFixture is one test's own tables on the Oracle database: every name
// it gives starts with a prefix no other test has, and what it made is
// dropped when the test ends.
type OracleFixture struct {
	t      *testing.T
	prefix string
	db     *sql.DB
	made   []string
}

// NewOracle gives a test its Oracle fixture. The test is skipped when no
// Oracle database is named.
func NewOracle(t *testing.T) *OracleFixture {
	t.Helper()
	if _, haveOracle := Oracle(); !haveOracle {
		t.Skipf("needs the Oracle test database: set %s, or run `make test-integration`", EnvOraclePassword)
	}
	db, err := oracleConnection()
	if err != nil {
		t.Fatalf("connect to the Oracle test database: %v", err)
	}
	o := &OracleFixture{t: t, prefix: oraclePrefix + strings.ToUpper(randomID()) + "_", db: db}
	t.Cleanup(o.drop)
	return o
}

// Version is the Oracle server's major version: 21 for XE 21c.
func (o *OracleFixture) Version() int { return oracleShared.version }

// Name is a name of the test's own, for a table or anything else it makes.
func (o *OracleFixture) Name(name string) string { return o.prefix + name }

// Table is a table of the test's own, written SCHEMA.TABLE for a statement
// or a pipeline file.
func (o *OracleFixture) Table(name string) string { return OracleSchema + "." + o.Name(name) }

// CreateTable creates a table of the test's own from its column list, and
// returns its name as Table gives it.
func (o *OracleFixture) CreateTable(name, columns string) string {
	o.t.Helper()
	table := o.Table(name)
	o.Admin("CREATE TABLE " + table + " (" + columns + ")")
	o.made = append(o.made, "TABLE "+table+" PURGE")
	return table
}

// Admin runs a statement that defines or grants something: a CREATE, an
// ALTER, a GRANT. What it makes is the test's to drop: name it to Dropping.
func (o *OracleFixture) Admin(sql string) {
	o.t.Helper()
	o.run(sql)
}

// Dropping notes an object to drop when the test ends, as DROP writes it:
// "VIEW SCOOT_TEST.X", "USER X CASCADE".
func (o *OracleFixture) Dropping(object string) { o.made = append(o.made, object) }

// Exec runs an INSERT, UPDATE, DELETE or MERGE, and commits it.
func (o *OracleFixture) Exec(sql string) {
	o.t.Helper()
	o.run(sql)
}

// ExecOpen runs an INSERT, UPDATE, DELETE or MERGE in a transaction of its own
// and leaves that open, as a slow writer does. The function returned commits
// it; one that is still open when the test ends is rolled back.
func (o *OracleFixture) ExecOpen(sql string) (commit func()) {
	o.t.Helper()
	tx, err := o.db.BeginTx(context.Background(), nil)
	if err != nil {
		o.t.Fatalf("begin a transaction: %v", err)
	}
	o.t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := tx.ExecContext(context.Background(), sql); err != nil {
		o.t.Fatalf("%s\n%v", sql, err)
	}
	return func() {
		o.t.Helper()
		if err := tx.Commit(); err != nil {
			o.t.Fatalf("commit: %s\n%v", sql, err)
		}
	}
}

func (o *OracleFixture) run(sql string) {
	o.t.Helper()
	if _, err := o.db.ExecContext(context.Background(), sql); err != nil {
		o.t.Fatalf("%s\n%v", sql, err)
	}
}

// Query runs a query in Oracle's SQL and returns its rows.
func (o *OracleFixture) Query(sql string) [][]any {
	o.t.Helper()
	rows, err := oracleQuery(context.Background(), o.db, sql)
	if err != nil {
		o.t.Fatalf("%s\n%v", sql, err)
	}
	return rows
}

func (o *OracleFixture) drop() {
	for i := len(o.made) - 1; i >= 0; i-- {
		if _, err := o.db.ExecContext(context.Background(), "DROP "+o.made[i]); err != nil {
			o.t.Errorf("clean up: DROP %s\n%v", o.made[i], err)
		}
	}
}

// Env is the variables SourceFile refers to: where the Oracle database is.
func (o *OracleFixture) Env() map[string]string {
	cfg, _ := Oracle()
	return map[string]string{
		EnvOracleHost:     cfg.Host,
		EnvOraclePort:     strconv.Itoa(cfg.Port),
		EnvOracleService:  cfg.ServiceName,
		EnvOracleUser:     cfg.User,
		EnvOraclePassword: cfg.Password,
	}
}

// SourceFile is a source file for the Oracle database, every connection
// value a reference to a variable of Env.
func (o *OracleFixture) SourceFile() string {
	return fmt.Sprintf(`type: oracle
host: {env: %s}
port: {env: %s}
service_name: {env: %s}
user: {env: %s}
password: {env: %s}
`, EnvOracleHost, EnvOraclePort, EnvOracleService, EnvOracleUser, EnvOraclePassword)
}
