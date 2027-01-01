package testdb

import (
	"context"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
)

// negativeSerial is a certificate whose serial number is negative, as about
// half of those are that a SQL Server 2017 makes for itself when it starts.
const negativeSerial = `-----BEGIN CERTIFICATE-----
MIIBizCCATCgAwIBAgIB+zAKBggqhkjOPQQDAjAjMSEwHwYDVQQDDBhTU0xfU2Vs
Zl9TaWduZWRfRmFsbGJhY2swIBcNMjYxMjIyMTIyMjM5WhgPMjEyNjExMjgxMjIy
MzlaMCMxITAfBgNVBAMMGFNTTF9TZWxmX1NpZ25lZF9GYWxsYmFjazBZMBMGByqG
SM49AgEGCCqGSM49AwEHA0IABG0YOWVT9i2gIF6RZXAJUC3rXm6uWP9y8mFgzDCF
14OOlpOBPevxyU7cuzt5tklylnaQYZkYFCeSOmmGAT4LFaajUzBRMB0GA1UdDgQW
BBRhU3Z061WtAwGBGI3yJNRxciTN5TAfBgNVHSMEGDAWgBRhU3Z061WtAwGBGI3y
JNRxciTN5TAPBgNVHRMBAf8EBTADAQH/MAoGCCqGSM49BAMCA0kAMEYCIQCQ5/Mk
ZrN/x0DI2/zQBkGL03csIA3p7niSoK/tF4+ccQIhAKiN1jz9EClsOb8ty+fF8qgP
JoOnm+wDVm3nKhacDykz
-----END CERTIFICATE-----`

// acceptsServerCertificates says whether this binary can read every
// certificate a test server may present. Go refuses one with a negative
// serial number while parsing it, trusted or not, unless the binary is built
// with x509negativeserial=1. That is set by a line in each test binary and
// not in the environment, which the scoot processes that tests start would
// inherit: whether scoot itself takes such a certificate is scoot's to say,
// and go.mod says it for scoot.
func acceptsServerCertificates() error {
	block, _ := pem.Decode([]byte(negativeSerial))
	if _, err := x509.ParseCertificate(block.Bytes); err != nil {
		return fmt.Errorf("this test binary refuses the certificate some SQL Server 2017 servers make for themselves (%w): "+
			"put the line\n\t//go:debug x509negativeserial=1\nabove the package clause of the file with its TestMain", err)
	}
	return nil
}

// openSQLServer gives connections to an instance through go-mssqldb, which
// is how every fixture and checking statement reaches SQL Server. The engine
// under test never uses them. Nothing is dialled yet.
func openSQLServer(cfg mssql.Config) (*sql.DB, error) {
	c, err := settings(cfg)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(mssqldb.NewConnectorConfig(c)), nil
}

// presentedCertificate connects and gives the certificate the server
// presented, in DER.
func presentedCertificate(cfg mssql.Config) ([]byte, error) {
	c, err := settings(cfg)
	if err != nil {
		return nil, err
	}
	var der []byte
	c.TLSConfig.VerifyPeerCertificate = func(raw [][]byte, _ [][]*x509.Certificate) error {
		der = raw[0]
		return nil
	}
	db := sql.OpenDB(mssqldb.NewConnectorConfig(c))
	defer db.Close()
	if err := db.Ping(); err != nil {
		return nil, err
	}
	if der == nil {
		return nil, errors.New("no certificate was presented")
	}
	return der, nil
}

// settings is what the driver is given, as a value: no connection URL holds
// the password.
func settings(cfg mssql.Config) (msdsn.Config, error) {
	host := cfg.Host
	if cfg.HostNameInCertificate != "" {
		host = cfg.HostNameInCertificate
	}
	tls, err := msdsn.SetupTLS("", "", cfg.TrustServerCertificate, host, "")
	if err != nil {
		return msdsn.Config{}, err
	}
	return msdsn.Config{
		Host: cfg.Host, Port: uint64(cfg.Port), Database: cfg.Database, User: cfg.User, Password: cfg.Password,
		Encryption: msdsn.EncryptionRequired, TLSConfig: tls, TrustServerCertificate: cfg.TrustServerCertificate,
		HostInCertificateProvided: cfg.HostNameInCertificate != "",
		AppName:                   "scoot testdb",
		Protocols:                 []string{"tcp"},
		DialTimeout:               15 * time.Second,
		KeepAlive:                 30 * time.Second,
		Encoding:                  msdsn.EncodeParameters{Timezone: time.UTC},
	}, nil
}

// statements is what a pool of connections and a transaction share.
type statements interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func execOn(ctx context.Context, r statements, tsql string) (int64, error) {
	result, err := r.ExecContext(ctx, tsql)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// queryOn runs a batch and returns the rows of its first result. The rest of
// the reply is read too: a batch can fail after its first rows.
func queryOn(ctx context.Context, r statements, tsql string) ([][]any, error) {
	rows, err := r.QueryContext(ctx, tsql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	out := [][]any{}
	for rows.Next() {
		row := make([]any, len(types))
		into := make([]any, len(types))
		for i := range row {
			into[i] = &row[i]
		}
		if err := rows.Scan(into...); err != nil {
			return nil, err
		}
		for i, t := range types {
			if row[i], err = readable(t.DatabaseTypeName(), row[i]); err != nil {
				return nil, err
			}
		}
		out = append(out, row)
	}
	for rows.NextResultSet() {
		for rows.Next() {
		}
	}
	return out, rows.Err()
}

// readable gives the types the driver hands over as bare bytes as the text
// SQL Server writes for them. Every other value stays as it came: the
// readers of internal/mssql read them.
func readable(typ string, v any) (any, error) {
	b, isBytes := v.([]byte)
	if !isBytes {
		return v, nil
	}
	switch typ {
	case "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY":
		return string(b), nil
	case "UNIQUEIDENTIFIER":
		var id mssqldb.UniqueIdentifier
		if err := id.Scan(b); err != nil {
			return nil, err
		}
		return id.String(), nil
	}
	return v, nil
}

// shared is the connections the tests of a package use for their own fixture
// and checking statements on SQL Server 2019, and shared2017 those for SQL
// Server 2017. The engine under test never uses them.
var (
	shared     = connection{server: MSSQL}
	shared2017 = connection{server: MSSQL2017}
)

type connection struct {
	// server gives the instance's configuration, opening in a database.
	server func(database string) (mssql.Config, bool)
	once   sync.Once
	db     *sql.DB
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
func (c *connection) get() (*sql.DB, error) {
	c.once.Do(func() {
		c.mu.Lock()
		c.made = true
		c.mu.Unlock()
		c.err = c.onMaster(func(master *sql.DB) error {
			return createDatabase(context.Background(), master, Database(), "")
		})
		if c.err != nil {
			return
		}
		cfg, _ := c.server(Database())
		c.db, c.err = openSQLServer(cfg)
	})
	return c.db, c.err
}

// createTries is how often a database is asked for in all while SQL Server
// answers that it could not lock model.
const createTries = 5

// createDatabase makes a database on the server, of the collation given, or of
// the server's own when that is empty. CREATE DATABASE holds the
// database model to itself, so of several test binaries that make databases
// at once each waits for those before it, and SQL Server refuses the one that
// has waited about 20 seconds: error 1807, "Retry the operation later" (#512).
// That refusal alone is tried again, and at once: the wait has been the
// server's. Any other is returned as it came.
func createDatabase(ctx context.Context, on statements, name, collation string) error {
	tsql := "CREATE DATABASE " + sqltext.Bracket(name)
	if collation != "" {
		tsql += " COLLATE " + collation
	}
	for try := 1; ; try++ {
		_, err := on.ExecContext(ctx, tsql)
		if err == nil || try == createTries || !toldToRetry(err) {
			return err
		}
	}
}

// toldToRetry says whether the server's reply holds error 1807. The error the
// driver names is the reply's last, 1802, which says only that the database
// was not made.
func toldToRetry(err error) bool {
	const number = 1807
	var server mssqldb.Error
	if !errors.As(err, &server) {
		return false
	}
	return server.Number == number ||
		slices.ContainsFunc(server.All, func(one mssqldb.Error) bool { return one.Number == number })
}

func (c *connection) close() {
	if c.db != nil {
		c.db.Close()
	}
}

// onMaster gives a function connections to the instance's master database.
func (c *connection) onMaster(do func(master *sql.DB) error) error {
	cfg, _ := c.server("master")
	master, err := openSQLServer(cfg)
	if err != nil {
		return err
	}
	defer master.Close()
	return do(master)
}

// sweep drops what killed runs left on the instance.
func (c *connection) sweep(ctx context.Context) error {
	return c.onMaster(func(master *sql.DB) error {
		_, err := execOn(ctx, master, dropDatabases(DatabasePrefix, leftoverAge))
		return err
	})
}

// drop removes this binary's database from the instance, and any database a
// test made beside it, when the binary made one there. Its connections are
// its own, so it works while tests are still using the shared ones.
func (c *connection) drop() error {
	c.mu.Lock()
	made := c.made
	c.mu.Unlock()
	if !made {
		return nil
	}
	ctx := context.Background()
	return c.onMaster(func(master *sql.DB) error {
		if _, err := execOn(ctx, master, dropDatabases(Database(), 0)); err != nil {
			return err
		}
		rows, err := queryOn(ctx, master, fmt.Sprintf("SELECT name FROM sys.databases WHERE LEFT(name, %d) = %s",
			len([]rune(Database())), sqltext.NString(Database())))
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			cfg, _ := c.server("master")
			return fmt.Errorf("%v could not be dropped from %s:%d", rows, cfg.Host, cfg.Port)
		}
		return nil
	})
}

// product is scoot's own way to SQL Server, opened when a test first asks
// for it as the thing it tests. No fixture and no check goes through it.
var product struct {
	once sync.Once
	srv  *mssql.Server
	err  error
}

func productServer() (*mssql.Server, error) {
	p := &product
	p.once.Do(func() {
		cfg, _ := MSSQL(Database())
		p.srv, p.err = mssql.Connect(context.Background(), cfg)
	})
	return p.srv, p.err
}

func closeProduct() {
	if product.srv != nil {
		product.srv.Close()
	}
}

// Server is scoot's own access to the test database, for a test of the
// access packages, which it is the subject of. A fixture or a check uses
// Exec, Query and Begin.
func (f *Fixture) Server() *mssql.Server {
	f.t.Helper()
	srv, err := productServer()
	if err != nil {
		f.t.Fatalf("connect scoot to the test database: %v", err)
	}
	return srv
}

// Begin opens a session of its own on SQL Server 2019, in the test database
// and in a transaction: another run, or another user of the table, for a
// test of what the engine does beside one.
func (f *Fixture) Begin(ctx context.Context) (*Session, error) { return begin(ctx, f.db) }

// Conn is a connection of the test's own to SQL Server 2019, in the test
// database, for a test of go-mssqldb itself: of the changes scoot makes to it.
// It is closed when the test ends, and no other test is given it.
func (f *Fixture) Conn() *sql.Conn {
	f.t.Helper()
	conn, err := f.db.Conn(context.Background())
	if err != nil {
		f.t.Fatalf("connect to the test database: %v", err)
	}
	f.t.Cleanup(func() { discard(conn) })
	return conn
}

// discard closes a test's own connection, which Close alone would give back to
// the pool. A test of the driver may have broken it, and the driver does not
// always know: a raw read whose sink refuses the rows closes the socket and
// leaves the connection called good.
func discard(conn *sql.Conn) {
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	_ = conn.Close()
}

// Session is one transaction on a connection of its own. Roll it back when
// the test is done with it.
type Session struct{ tx *sql.Tx }

func begin(ctx context.Context, db *sql.DB) (*Session, error) {
	// The transaction lives until it is rolled back, whatever becomes of the
	// context it was begun in.
	tx, err := db.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return nil, err
	}
	return &Session{tx: tx}, nil
}

// Exec runs a statement in the session's transaction.
func (s *Session) Exec(ctx context.Context, tsql string) (int64, error) {
	return execOn(ctx, s.tx, tsql)
}

// Query runs a statement in the session's transaction and returns its rows.
func (s *Session) Query(ctx context.Context, tsql string) ([][]any, error) {
	return queryOn(ctx, s.tx, tsql)
}

// Lock takes an exclusive application lock that lasts as long as the
// transaction, as a run of scoot does, and says whether it was granted
// within the wait.
func (s *Session) Lock(ctx context.Context, resource string, wait time.Duration) (bool, error) {
	rows, err := s.Query(ctx, fmt.Sprintf(
		"DECLARE @r int; EXEC @r = sp_getapplock @Resource = %s, @LockMode = 'Exclusive', @LockOwner = 'Transaction', @LockTimeout = %d; SELECT @r AS rc",
		sqltext.NString(resource), wait.Milliseconds()))
	if err != nil {
		return false, err
	}
	if len(rows) != 1 {
		return false, errors.New("the lock request returned no result")
	}
	switch rc := mssql.Int(rows[0][0]); {
	case rc >= 0:
		return true, nil
	case rc == -1:
		return false, nil
	default:
		return false, fmt.Errorf("sp_getapplock returned %d", rc)
	}
}

// Commit commits what the session did, and ends it.
func (s *Session) Commit() error { return s.tx.Commit() }

// Rollback ends the session and lets go of everything it holds. It is safe
// to call twice, so it can be deferred.
func (s *Session) Rollback() { _ = s.tx.Rollback() }

// OwnDatabase is a database of one test's own, on SQL Server 2019 or 2017.
type OwnDatabase struct {
	t    *testing.T
	name string
	cfg  mssql.Config
	db   *sql.DB
	srv  *mssql.Server
	// file is what a source file for its server says.
	file string
}

// NewDatabase makes a database of the test's own on SQL Server 2019 and
// connects to it, for a test that cannot share its binary's database with
// the binary's other tests: one that needs the state schema missing, or at a
// version of its choosing. Its name starts with the binary's database's, and
// it is dropped when the test ends.
func NewDatabase(t *testing.T) *OwnDatabase {
	t.Helper()
	f := New(t)
	return newDatabase(t, f.Schema, MSSQL, f.db, f.SourceFile())
}

// NewDatabase2017 is the same on SQL Server 2017: a source on another server
// than the target.
func NewDatabase2017(t *testing.T) *OwnDatabase {
	t.Helper()
	f := New(t)
	old := f.SQLServer2017()
	return newDatabase(t, f.Schema, MSSQL2017, old.db, old.SourceFile())
}

func newDatabase(t *testing.T, id string, server func(database string) (mssql.Config, bool), on *sql.DB, file string) *OwnDatabase {
	t.Helper()
	d := &OwnDatabase{t: t, name: Database() + "_" + id, file: file}
	if err := createDatabase(context.Background(), on, d.name, ""); err != nil {
		t.Fatalf("create %s: %v", d.name, err)
	}
	d.cfg, _ = server(d.name)
	t.Cleanup(func() {
		if d.srv != nil {
			d.srv.Close()
		}
		if d.db != nil {
			d.db.Close()
		}
		dropDatabase(t, on, d.name)
	})
	var err error
	if d.db, err = openSQLServer(d.cfg); err == nil {
		// Connected now and not at the first statement: a test that kills a
		// run's sessions tells them from this one by its being older.
		err = d.db.Ping()
	}
	if err != nil {
		t.Fatalf("connect to %s: %v", d.name, err)
	}
	return d
}

// dropDatabase drops a database a test made, whoever is still connected to it.
func dropDatabase(t testing.TB, on *sql.DB, name string) {
	t.Helper()
	drop := fmt.Sprintf("ALTER DATABASE %[1]s SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE %[1]s", sqltext.Bracket(name))
	if _, err := execOn(context.Background(), on, drop); err != nil {
		t.Fatalf("%s\n%v", drop, err)
	}
}

// CollatedDatabase makes a database on SQL Server 2019 whose default collation
// is the one given, and gives its name. A test has one: it is reached through
// the fixture's own connections, by its name, and is dropped when the test
// ends.
func (f *Fixture) CollatedDatabase(collation string) string {
	f.t.Helper()
	name := Database() + "_" + f.Schema + "_c"
	if err := createDatabase(context.Background(), f.db, name, collation); err != nil {
		f.t.Fatalf("create %s with the collation %s: %v", name, collation, err)
	}
	f.t.Cleanup(func() { dropDatabase(f.t, f.db, name) })
	return name
}

// SourceFile is a source file for the database, every connection value a
// reference to a variable of the fixture's Env.
func (d *OwnDatabase) SourceFile() string {
	return strings.Replace(d.file, "database: "+Database()+"\n", "database: "+d.name+"\n", 1)
}

// Database is the database's name.
func (d *OwnDatabase) Database() string { return d.name }

// Exec runs a statement in the database.
func (d *OwnDatabase) Exec(ctx context.Context, tsql string) (int64, error) {
	return execOn(ctx, d.db, tsql)
}

// Query runs a statement in the database and returns its rows.
func (d *OwnDatabase) Query(ctx context.Context, tsql string) ([][]any, error) {
	return queryOn(ctx, d.db, tsql)
}

// Begin opens a session of its own in the database, as Fixture.Begin does.
func (d *OwnDatabase) Begin(ctx context.Context) (*Session, error) { return begin(ctx, d.db) }

// Server is scoot's own access to the database, for the package a test
// tests. It is opened at the first call, which must come from the test's own
// goroutine.
func (d *OwnDatabase) Server() *mssql.Server {
	d.t.Helper()
	if d.srv != nil {
		return d.srv
	}
	var err error
	if d.srv, err = mssql.Connect(context.Background(), d.cfg); err != nil {
		d.t.Fatalf("connect scoot to %s: %v", d.name, err)
	}
	return d.srv
}
