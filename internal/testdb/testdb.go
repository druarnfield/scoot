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
	"encoding/hex"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	go_ora "github.com/sijms/go-ora/v3"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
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

func randomID() string {
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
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

// ExtensionDir is the directory the tests load the extensions from, and
// whether it is set.
func ExtensionDir() (string, bool) {
	dir := os.Getenv(engine.EnvExtensionDir)
	return dir, dir != ""
}

func required() bool { return os.Getenv(EnvRequire) == "1" }

// Main is the body of a TestMain for a package with integration tests:
//
//	func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }
//
// Before any test runs it checks that every test database the variables name
// is reachable, and drops what killed runs left behind there. When the tests
// are done, whether they passed or failed, or when the binary is interrupted
// or terminated, it drops the databases this binary made. With no database
// named the integration tests skip themselves, unless
// SCOOT_TEST_REQUIRE_DATABASES=1, which makes all three required.
//
// A binary that dies without the chance to clean up (a panic, a test
// timeout, SIGKILL) leaves its databases for the next binary's sweep.
func Main(m *testing.M) int {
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
		os.Exit(1)
	}()
	code := m.Run()
	signal.Stop(signals)
	shared.close()
	if oracleShared.db != nil {
		_ = oracleShared.db.Close()
	}
	shared2017.close()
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
	dir, haveDir := ExtensionDir()
	target, haveTarget := MSSQL("master")
	old, haveOld := MSSQL2017("master")
	ora, haveOracle := Oracle()
	if required() {
		switch {
		case !haveDir:
			return fmt.Errorf("%s is not set", engine.EnvExtensionDir)
		case !haveTarget:
			return fmt.Errorf("%s is not set", EnvMSSQLPassword)
		case !haveOld:
			return fmt.Errorf("%s is not set", EnvMSSQL2017Password)
		case !haveOracle:
			return fmt.Errorf("%s is not set", EnvOraclePassword)
		}
	}
	if !haveDir || !(haveTarget || haveOld || haveOracle) {
		return nil
	}
	db, err := open(ctx, dir, "mssql")
	if err != nil {
		return err
	}
	defer db.Close()

	if haveTarget {
		err := waitFor(ctx, "SQL Server 2019", func() error {
			srv, err := mssql.Connect(ctx, db, "target", target)
			if err != nil {
				return err
			}
			defer srv.Close()
			_, err = srv.Exec(ctx, dropDatabases(DatabasePrefix, leftoverAge))
			return err
		})
		if err != nil {
			return err
		}
	}
	if haveOld {
		err := waitFor(ctx, "SQL Server 2017", func() error {
			srv, err := mssql.Connect(ctx, db, "old", old)
			if err != nil {
				return err
			}
			defer srv.Close()
			_, err = srv.Exec(ctx, dropDatabases(DatabasePrefix, leftoverAge))
			return err
		})
		if err != nil {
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

func open(ctx context.Context, dir string, names ...string) (*duck.DB, error) {
	var exts []engine.Extension
	for _, name := range names {
		ext, ok := engine.LockedExtension(name)
		if !ok {
			return nil, fmt.Errorf("%s is not in the lock", name)
		}
		exts = append(exts, ext)
	}
	return duck.Open(ctx, duck.Options{ExtensionDir: dir, Extensions: exts})
}

// shared is the one connection the tests of a package use for their own
// fixture and checking statements on SQL Server 2019, and shared2017 the one
// for SQL Server 2017. The engine under test never uses them.
var (
	shared     = connection{server: MSSQL}
	shared2017 = connection{server: MSSQL2017}
)

type connection struct {
	// server gives the instance's configuration, opening in a database.
	server func(database string) (mssql.Config, bool)
	once   sync.Once
	db     *duck.DB
	srv    *mssql.Server
	err    error
	// mu guards made, which the signal handler reads while a test may be
	// making the database.
	mu sync.Mutex
	// made says this binary's database was asked for on the instance, so
	// there may be one to drop.
	made bool
}

// get makes this binary's database on the instance the first time it is
// called, and connects to it.
func (c *connection) get() (*mssql.Server, error) {
	c.once.Do(func() {
		ctx := context.Background()
		dir, _ := ExtensionDir()
		if c.db, c.err = open(ctx, dir, "mssql"); c.err != nil {
			return
		}
		c.mu.Lock()
		c.made = true
		c.mu.Unlock()
		master, err := c.onMaster(ctx, c.db)
		if err != nil {
			c.err = err
			return
		}
		_, c.err = master.Exec(ctx, "CREATE DATABASE "+sqltext.Bracket(Database()))
		master.Close()
		if c.err != nil {
			return
		}
		cfg, _ := c.server(Database())
		c.srv, c.err = mssql.Connect(ctx, c.db, "fixtures", cfg)
	})
	return c.srv, c.err
}

func (c *connection) close() {
	if c.db != nil {
		c.db.Close()
	}
}

// onMaster connects to the instance's master database in the given DuckDB.
func (c *connection) onMaster(ctx context.Context, db *duck.DB) (*mssql.Server, error) {
	cfg, _ := c.server("master")
	return mssql.Connect(ctx, db, "admin", cfg)
}

// drop removes this binary's database from the instance, and any database a
// test made beside it, when the binary made one there. It uses a DuckDB of
// its own, so it works while tests are still using the shared one.
func (c *connection) drop() error {
	c.mu.Lock()
	made := c.made
	c.mu.Unlock()
	if !made {
		return nil
	}
	ctx := context.Background()
	dir, _ := ExtensionDir()
	db, err := open(ctx, dir, "mssql")
	if err != nil {
		return err
	}
	defer db.Close()
	master, err := c.onMaster(ctx, db)
	if err != nil {
		return err
	}
	defer master.Close()
	if _, err := master.Exec(ctx, dropDatabases(Database(), 0)); err != nil {
		return err
	}
	rows, err := master.Query(ctx, fmt.Sprintf("SELECT name FROM sys.databases WHERE LEFT(name, %d) = %s",
		len([]rune(Database())), sqltext.NString(Database())))
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		cfg, _ := c.server("master")
		return fmt.Errorf("%v could not be dropped from %s:%d", rows, cfg.Host, cfg.Port)
	}
	return nil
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
	srv    *mssql.Server
}

// New gives a test its fixture. The test is skipped when no SQL Server 2019
// is named.
func New(t *testing.T) *Fixture {
	t.Helper()
	_, haveDir := ExtensionDir()
	_, haveTarget := MSSQL("")
	if !haveDir || !haveTarget {
		t.Skipf("needs the test databases: set %s and %s, or run `make test-integration`", engine.EnvExtensionDir, EnvMSSQLPassword)
	}
	if !underMain.Load() {
		t.Fatal("this package has no test main that calls testdb.Main, so nothing would drop its database: add\n\tfunc TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }")
	}
	srv, err := shared.get()
	if err != nil {
		t.Fatalf("connect to the test database: %v", err)
	}
	id := randomID()
	f := &Fixture{t: t, Project: "p_" + id, Schema: "t_" + id, srv: srv}
	f.Exec(fmt.Sprintf("EXEC(N'CREATE SCHEMA %s')", sqltext.Bracket(f.Schema)))
	t.Cleanup(f.drop)
	return f
}

// Exec runs a statement on SQL Server 2019, in the test database.
func (f *Fixture) Exec(tsql string) {
	f.t.Helper()
	if _, err := f.srv.Exec(context.Background(), tsql); err != nil {
		f.t.Fatalf("%s\n%v", tsql, err)
	}
}

// Query runs a statement on SQL Server 2019, in the test database, and
// returns its rows.
func (f *Fixture) Query(tsql string) [][]any {
	f.t.Helper()
	rows, err := f.srv.Query(context.Background(), tsql)
	if err != nil {
		f.t.Fatalf("%s\n%v", tsql, err)
	}
	return rows
}

// Server is the fixture connection itself, for a test of the access
// packages.
func (f *Fixture) Server() *mssql.Server { return f.srv }

// Table is a table of the test's schema, written for a statement or a
// project file.
func (f *Fixture) Table(name string) string { return f.Schema + "." + name }

// dropSchema is the statements that remove a schema with every table and
// view in it.
func dropSchema(name string) []string {
	schema := sqltext.NString(name)
	return []string{
		fmt.Sprintf(`DECLARE @sql nvarchar(max) = N'';
SELECT @sql += N'DROP ' + CASE WHEN o.type = 'V' THEN N'VIEW ' ELSE N'TABLE ' END + QUOTENAME(s.name) + N'.' + QUOTENAME(o.name) + N';'
FROM sys.objects o JOIN sys.schemas s ON s.schema_id = o.schema_id
WHERE s.name = %s AND o.type IN ('U', 'V');
EXEC(@sql);`, schema),
		fmt.Sprintf("IF SCHEMA_ID(%s) IS NOT NULL EXEC(N'DROP SCHEMA %s')", schema, sqltext.Bracket(name)),
	}
}

// drop removes the test's schema with everything in it and the state rows of
// its project.
func (f *Fixture) drop() {
	ctx := context.Background()
	stmts := dropSchema(f.Schema)
	for _, table := range []string{"pipeline_runs", "targets", "runs"} {
		stmts = append(stmts, fmt.Sprintf("IF OBJECT_ID(N'_scoot.%s') IS NOT NULL DELETE FROM _scoot.%s WHERE project = %s",
			table, table, sqltext.NString(f.Project)))
	}
	for _, stmt := range stmts {
		if _, err := f.srv.Exec(ctx, stmt); err != nil {
			f.t.Errorf("clean up: %s\n%v", stmt, err)
		}
	}
}

// Env is the variables a test project's files refer to: where SQL Server
// 2019 is, where SQL Server 2017 is when there is one, and the extension
// directory.
func (f *Fixture) Env() map[string]string {
	cfg, _ := MSSQL(Database())
	dir, _ := ExtensionDir()
	vars := map[string]string{
		engine.EnvExtensionDir: dir,
		EnvMSSQLHost:           cfg.Host,
		EnvMSSQLPort:           strconv.Itoa(cfg.Port),
		EnvMSSQLUser:           cfg.User,
		EnvMSSQLPassword:       cfg.Password,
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
	f   *Fixture
	srv *mssql.Server
}

// SQLServer2017 gives the test its schema on SQL Server 2017. The test is
// skipped when no SQL Server 2017 is named.
func (f *Fixture) SQLServer2017() *SQLServer2017 {
	f.t.Helper()
	if _, have := MSSQL2017(""); !have {
		f.t.Skipf("needs SQL Server 2017: set %s, or run `make test-integration`", EnvMSSQL2017Password)
	}
	srv, err := shared2017.get()
	if err != nil {
		f.t.Fatalf("connect to SQL Server 2017: %v", err)
	}
	old := &SQLServer2017{f: f, srv: srv}
	old.Exec(fmt.Sprintf("EXEC(N'CREATE SCHEMA %s')", sqltext.Bracket(f.Schema)))
	f.t.Cleanup(func() {
		for _, stmt := range dropSchema(f.Schema) {
			if _, err := srv.Exec(context.Background(), stmt); err != nil {
				f.t.Errorf("clean up SQL Server 2017: %s\n%v", stmt, err)
			}
		}
	})
	return old
}

// Exec runs a statement on SQL Server 2017, in the test database.
func (o *SQLServer2017) Exec(tsql string) {
	o.f.t.Helper()
	if _, err := o.srv.Exec(context.Background(), tsql); err != nil {
		o.f.t.Fatalf("%s\n%v", tsql, err)
	}
}

// Query runs a statement on SQL Server 2017, in the test database, and
// returns its rows.
func (o *SQLServer2017) Query(tsql string) [][]any {
	o.f.t.Helper()
	rows, err := o.srv.Query(context.Background(), tsql)
	if err != nil {
		o.f.t.Fatalf("%s\n%v", tsql, err)
	}
	return rows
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

// NewDatabase makes a database of the test's own on SQL Server 2019 and
// connects to it, for a test that cannot share its binary's database with
// the binary's other tests: one that needs the state schema missing, or at a
// version of its choosing. Its name starts with the binary's database's, and
// it is dropped when the test ends.
func NewDatabase(t *testing.T) *mssql.Server {
	t.Helper()
	f := New(t)
	ctx := context.Background()
	name := Database() + "_" + f.Schema
	f.Exec("CREATE DATABASE " + sqltext.Bracket(name))
	cfg, _ := MSSQL(name)
	srv, err := mssql.Connect(ctx, shared.db, "db_"+f.Schema, cfg)
	t.Cleanup(func() {
		if srv != nil {
			srv.Close()
		}
		f.Exec(fmt.Sprintf("ALTER DATABASE %[1]s SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE %[1]s", sqltext.Bracket(name)))
	})
	if err != nil {
		t.Fatalf("connect to %s: %v", name, err)
	}
	return srv
}

// OracleSchema is the schema on the Oracle database the tests keep their
// tables in. The harness creates it when it is missing, and it is shared by
// every test binary: Oracle is a source only, so nothing of scoot's own
// lives there whose shape one checkout could change under another, and each
// test's objects have a prefix of its own. Never keep anything else in it:
// the sweep drops what is old there.
const OracleSchema = "SCOOT_TEST"

// oraclePrefix starts the name of everything a test makes on Oracle; ten
// hexadecimal digits of the test's own and an underscore follow it.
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
		object("TABLE", " CASCADE CONSTRAINTS PURGE"),
		object("TYPE", " FORCE"),
		fmt.Sprintf(`SELECT 'USER "' || USERNAME || '" CASCADE' FROM ALL_USERS WHERE REGEXP_LIKE(USERNAME, '^%s[0-9A-F]{10}_') AND `,
			oraclePrefix) + fmt.Sprintf(named, "USERNAME"),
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
	db := sql.OpenDB(utcConnector{go_ora.NewConnector(go_ora.BuildUrl(cfg.Host, cfg.Port, cfg.ServiceName, cfg.User, cfg.Password,
		map[string]string{"FAST LOGIN": "FALSE"}))})
	db.SetMaxOpenConns(oracleSessions)
	db.SetMaxIdleConns(oracleSessions)
	return db
}

// utcConnector sets each session it opens to +00:00. go-ora sets the time
// zone of the machine it runs on, and a fixture statement that names no
// time zone must mean the same on every one.
type utcConnector struct{ driver.Connector }

func (c utcConnector) Connect(ctx context.Context) (driver.Conn, error) {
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
// Oracle database is named, or no extension directory: the fixture itself
// needs no extension, but scoot reads Oracle through one.
func NewOracle(t *testing.T) *OracleFixture {
	t.Helper()
	_, haveDir := ExtensionDir()
	_, haveOracle := Oracle()
	if !haveDir || !haveOracle {
		t.Skipf("needs the Oracle test database: set %s and %s, or run `make test-integration`", engine.EnvExtensionDir, EnvOraclePassword)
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
