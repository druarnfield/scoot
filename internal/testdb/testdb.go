// Package testdb is the integration harness: it finds the test databases,
// checks they are reachable, and gives each test its own corner of them.
//
// The databases are the containers of compose.yaml (`make databases`), or any
// servers the SCOOT_TEST_* variables point at. Nothing here is compiled into
// the scoot command.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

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
	// EnvMSSQLDatabase names the database the tests work in. The harness
	// creates it when it is missing; scoot itself never creates a database.
	EnvMSSQLDatabase = "SCOOT_TEST_MSSQL_DATABASE"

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

// Database is the database on SQL Server 2019 the tests work in.
func Database() string { return env(EnvMSSQLDatabase, "scoot_test") }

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
// It checks that every test database the variables name is reachable, and
// makes the test database on SQL Server 2019, before any test runs. With no
// database named the integration tests skip themselves, unless
// SCOOT_TEST_REQUIRE_DATABASES=1, which makes all three required.
func Main(m *testing.M) int {
	if err := check(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "the test databases are not ready: %v\n", err)
		return 1
	}
	code := m.Run()
	shared.close()
	if oracleShared.db != nil {
		oracleShared.db.Close()
	}
	shared2017.close()
	return code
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
	names := []string{"mssql"}
	if haveOracle {
		names = append(names, "oracle_scanner")
	}
	db, err := open(ctx, dir, names...)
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
			// Scoot never creates a database, so the harness does.
			_, err = srv.Exec(ctx, fmt.Sprintf("IF DB_ID(%s) IS NULL CREATE DATABASE %s",
				sqltext.NString(Database()), sqltext.Bracket(Database())))
			if err != nil {
				return err
			}
			_, err = srv.Exec(ctx, dropStaleStateSchema(Database()))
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
			// The tests' source objects there need a database too.
			_, err = srv.Exec(ctx, fmt.Sprintf("IF DB_ID(%s) IS NULL CREATE DATABASE %s",
				sqltext.NString(Database()), sqltext.Bracket(Database())))
			return err
		})
		if err != nil {
			return err
		}
	}
	if haveOracle {
		err := waitFor(ctx, "Oracle", func() error {
			_, err := oracle.Connect(ctx, db, "ora", ora)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// dropStaleStateSchema is a batch that drops the state schema's tables from
// a database when they are version 1 as it was before it was released: the
// shape without pipeline_runs.error_code. A test database that outlives a
// checkout can hold that shape, and nothing migrates it, because the
// version did not change. The next run makes the tables again. The test and
// the drop are one transaction under an application lock, so two test
// processes starting together cannot drop tables the other has just made.
func dropStaleStateSchema(database string) string {
	table := func(name string) string { return sqltext.Bracket(database) + "._scoot." + name }
	return fmt.Sprintf(`BEGIN TRANSACTION;
EXEC sp_getapplock @Resource = N'scoot:test:state-shape', @LockMode = N'Exclusive', @LockOwner = N'Transaction', @LockTimeout = 60000;
IF OBJECT_ID(%[1]s) IS NOT NULL AND COL_LENGTH(%[1]s, N'error_code') IS NULL
	DROP TABLE IF EXISTS %[2]s, %[3]s, %[4]s, %[5]s;
COMMIT;`,
		sqltext.NString(table("pipeline_runs")), table("targets"), table("pipeline_runs"), table("runs"), table("schema_version"))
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
}

func (c *connection) get() (*mssql.Server, error) {
	c.once.Do(func() {
		ctx := context.Background()
		dir, _ := ExtensionDir()
		cfg, _ := c.server(Database())
		if c.db, c.err = open(ctx, dir, "mssql"); c.err != nil {
			return
		}
		c.srv, c.err = mssql.Connect(ctx, c.db, "fixtures", cfg)
	})
	return c.srv, c.err
}

func (c *connection) close() {
	if c.db != nil {
		c.db.Close()
	}
}

// Fixture is one test's own corner of the test database: a project name no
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
	srv, err := shared.get()
	if err != nil {
		t.Fatalf("connect to the test database: %v", err)
	}
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	id := hex.EncodeToString(b[:])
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
// connects to it, for a test that cannot share the test database: one that
// needs the state schema missing, or at a version of its choosing. It is
// dropped when the test ends.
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
// tables in. The harness creates it when it is missing.
const OracleSchema = "SCOOT_TEST"

// oracleShared is the one connection the tests of a package use for their
// own Oracle fixture and checking statements.
var oracleShared struct {
	once sync.Once
	db   *duck.DB
	ora  *oracle.Database
	// version is the server's major version.
	version int
	err     error
}

// oracleFixtureName is the name the harness's own connection has in its
// DuckDB.
const oracleFixtureName = "ora_fixtures"

func oracleConnection() (*oracle.Database, error) {
	s := &oracleShared
	s.once.Do(func() {
		ctx := context.Background()
		dir, _ := ExtensionDir()
		cfg, _ := Oracle()
		if s.db, s.err = open(ctx, dir, "oracle_scanner"); s.err != nil {
			return
		}
		if s.ora, s.err = oracle.Connect(ctx, s.db, oracleFixtureName, cfg); s.err != nil {
			return
		}
		rows, err := s.ora.Query(ctx, "SELECT VERSION FROM PRODUCT_COMPONENT_VERSION WHERE PRODUCT LIKE 'Oracle%'")
		if err != nil || len(rows) == 0 {
			s.err = fmt.Errorf("read the Oracle version: %v", err)
			return
		}
		major, _, _ := strings.Cut(fmt.Sprint(rows[0][0]), ".")
		s.version, _ = strconv.Atoi(major)
		// The schema is made once and kept: two packages' tests may race
		// to make it, and the loser finds it there.
		if err := oracleAdmin(ctx, s.db, fmt.Sprintf(`CREATE USER %s NO AUTHENTICATION QUOTA UNLIMITED ON USERS`, OracleSchema)); err != nil &&
			!strings.Contains(err.Error(), "ORA-01920") {
			s.err = err
		}
	})
	return s.ora, s.err
}

// oracleAdmin runs a DDL statement on the Oracle database. Scoot itself
// never writes to a source, so the harness calls the extension directly.
func oracleAdmin(ctx context.Context, db *duck.DB, sql string) error {
	rows, err := db.QueryContext(ctx, fmt.Sprintf("SELECT * FROM oracle_execute_admin('%s', ?)", oracleFixtureName), sql)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
	}
	return rows.Err()
}

// OracleFixture is one test's own tables on the Oracle database: every name
// it gives starts with a prefix no other test has, and what it made is
// dropped when the test ends.
type OracleFixture struct {
	t      *testing.T
	prefix string
	ora    *oracle.Database
	made   []string
}

// NewOracle gives a test its Oracle fixture. The test is skipped when no
// Oracle database is named.
func NewOracle(t *testing.T) *OracleFixture {
	t.Helper()
	_, haveDir := ExtensionDir()
	_, haveOracle := Oracle()
	if !haveDir || !haveOracle {
		t.Skipf("needs the Oracle test database: set %s and %s, or run `make test-integration`", engine.EnvExtensionDir, EnvOraclePassword)
	}
	ora, err := oracleConnection()
	if err != nil {
		t.Fatalf("connect to the Oracle test database: %v", err)
	}
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	o := &OracleFixture{t: t, prefix: "T_" + strings.ToUpper(hex.EncodeToString(b[:])) + "_", ora: ora}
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
	o.DDL("CREATE TABLE " + table + " (" + columns + ")")
	o.made = append(o.made, "TABLE "+table+" PURGE")
	return table
}

// DDL runs a DDL statement. What it makes is the test's to drop: name it to
// Dropping.
func (o *OracleFixture) DDL(sql string) {
	o.t.Helper()
	if err := oracleAdmin(context.Background(), oracleShared.db, sql); err != nil {
		o.t.Fatalf("%s\n%v", sql, err)
	}
}

// Dropping notes an object to drop when the test ends, as DROP writes it:
// "VIEW SCOOT_TEST.X", "USER X CASCADE".
func (o *OracleFixture) Dropping(object string) { o.made = append(o.made, object) }

// Exec runs an INSERT, UPDATE, DELETE or MERGE, which the extension commits.
func (o *OracleFixture) Exec(sql string) {
	o.t.Helper()
	rows, err := oracleShared.db.QueryContext(context.Background(),
		fmt.Sprintf("SELECT * FROM oracle_execute('%s', ?)", oracleFixtureName), sql)
	if err == nil {
		for rows.Next() {
		}
		err = rows.Err()
		rows.Close()
	}
	if err != nil {
		o.t.Fatalf("%s\n%v", sql, err)
	}
}

// Query runs a query in Oracle's SQL and returns its rows.
func (o *OracleFixture) Query(sql string) [][]any {
	o.t.Helper()
	rows, err := o.ora.Query(context.Background(), sql)
	if err != nil {
		o.t.Fatalf("%s\n%v", sql, err)
	}
	return rows
}

// Database is the fixture connection itself, for a test of the access
// package.
func (o *OracleFixture) Database() *oracle.Database { return o.ora }

func (o *OracleFixture) drop() {
	for i := len(o.made) - 1; i >= 0; i-- {
		if err := oracleAdmin(context.Background(), oracleShared.db, "DROP "+o.made[i]); err != nil {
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
