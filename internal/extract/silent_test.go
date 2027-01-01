package extract_test

// Every source kind that is read over a connection, put through the same
// faults (issue #236). The readers of the kinds were built apart, and once
// one of them hung for good on a fault the others took: a question asked of
// one kind here is asked of all. The server is reached through a relay that
// stops relaying, since a real one cannot be told to say nothing.

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/s3source/s3test"
	"github.com/druarnfield/scoot/internal/sftpsource/sftptest"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// noConnection are the kinds that are not in overConnection, each with why.
var noConnection = map[string]string{
	project.SourceLocal: "it reads the files of this machine: there is no server to go silent, and nothing is fetched",
}

// overConnection are the kinds read over a connection, each once for every
// sort of connection it has. A kind of project.SourceKinds that is in neither
// table fails the test.
var overConnection = []struct {
	kind, over string
	// find is the kind's server, or skips the test when there is none.
	find func(t *testing.T) server
	// not are the faults it cannot be put through, by name, each with why.
	not map[string]string
}{
	{kind: project.SourceOracle, over: "TCP", find: oracleServer},
	{kind: project.SourceOracle, over: "TCPS", find: oracleTCPSServer},
	{kind: project.SourceSQLServer, over: "TLS", find: sqlServer},
	{kind: project.SourceSSAS, over: "a sealed session", find: ssasServer,
		not: map[string]string{silentBeforeTheRows: "opening its source query sends the statement, and the rows come with the answer: " + silentAtTheOpen + " is this fault"}},
	{kind: project.SourceSFTP, over: "SSH", find: sftpServer, not: filesAreThere},
	{kind: project.SourceFTP, over: "plain FTP", find: ftpServer(project.EncryptDisable), not: filesAreThere},
	{kind: project.SourceFTP, over: "explicit TLS", find: ftpServer(project.EncryptExplicit), not: dataPassesBy},
	{kind: project.SourceFTP, over: "implicit TLS", find: ftpServer(project.EncryptImplicit), not: dataPassesBy},
	{kind: project.SourceS3, over: "HTTP", find: s3Server(s3test.Find), not: filesAreThere},
	{kind: project.SourceS3, over: "HTTPS", find: s3Server(s3test.FindTLS), not: filesAreThere},
}

var (
	filesAreThere = map[string]string{
		atWork: "a data file is there or not: no server works on one before its first byte",
	}
	dataPassesBy = map[string]string{
		atWork:            filesAreThere[atWork],
		silentUnderTheRow: "the port of each transfer is named under TLS, so no relay can be put before it from here: internal/ftpsource/silent_test.go does it from inside the driver",
	}
)

// server is one kind's server, and what is read from it.
type server struct {
	// address is where it listens, and through its declaration as a source
	// that is reached by way of the relay.
	address string
	through func(*testdb.Relay) *project.Source
	// rows is a source query with far more rows than silentAfter bytes hold.
	rows extract.Query
	// goodbye is how long the kind says it waits for the server to answer the
	// end of a session, where that is not well within the bound.
	goodbye time.Duration
	// slow is one the server works on for seconds before its first row.
	slow extract.Query
}

const (
	// bound is how long scoot has to return from a cancel, and to close a
	// connection.
	bound = 5 * time.Second
	// silentAfter is how many bytes the server sends of a read before it goes
	// silent under it: some of the rows of every kind, and all of none.
	silentAfter = 256 << 10
	// limit is how long every kind gives a connect that nobody cancels: its
	// dial and its login together.
	limit = 30 * time.Second
)

// The faults, by name.
const (
	silentAtTheLogin       = "the server is silent from the first byte of the login, and the connect is cancelled"
	silentUnderTheLogin    = "the server goes silent part way through the login, and the connect is cancelled"
	silentAtTheOpen        = "the server goes silent as the source query is opened, and the read is cancelled"
	silentBeforeTheRows    = "the server goes silent before the first row of the extract, and the read is cancelled"
	silentUnderTheRow      = "the server goes silent while rows arrive, and the read is cancelled"
	atWork                 = "the server is at work and has sent no row, and the read is cancelled"
	silentAndNothingAsked  = "the server goes silent with nothing asked of it, and the connection is closed"
	silentAndNobodyCancels = "the server is silent from the first byte of the login, and nobody cancels the connect"
)

// fault is one of them.
type fault struct {
	name string
	run  func(*attempt)
}

// beside are the faults that wait for as long as a kind's limit. Each is run
// beside the kind's other faults and not after them, so that the test is
// seconds longer for it and not minutes.
var beside = map[string]bool{silentAndNobodyCancels: true}

// faults are what each kind is put through. For a kind whose data files are
// fetched, the rows arrive in the fetch: the extract reads them from this
// machine.
var faults = []fault{
	{silentAtTheLogin, func(a *attempt) {
		a.relay.Hold()
		a.connectCancelled()
	}},
	{silentUnderTheLogin, func(a *attempt) {
		// How much the server says in a whole login, of a login through a
		// relay of its own.
		whole := testdb.NewRelay(a.t, a.server.address)
		conn, err := extract.Connect(context.Background(), a.db, a.server.through(whole), noVariables, extract.ConnectOptions{})
		if err != nil {
			a.t.Fatal(err)
		}
		login := whole.Passed()
		conn.Close()
		a.relay.HoldAfter(login / 2)
		a.connectCancelled()
	}},
	{silentAtTheOpen, func(a *attempt) {
		conn := a.connect()
		a.cancelled("Open", a.holdAndAsked(), func(ctx context.Context) error {
			_, err := conn.Open(ctx, a.server.rows, extract.Options{})
			return err
		})
		a.over(conn)
	}},
	{silentBeforeTheRows, func(a *attempt) {
		conn := a.connect()
		query, err := conn.Open(context.Background(), a.server.rows, extract.Options{})
		if err != nil {
			a.t.Fatal(err)
		}
		a.cancelled("Extract", a.holdAndAsked(), func(ctx context.Context) error {
			_, err := query.Extract(ctx, "stage")
			return err
		})
		a.over(conn)
	}},
	{silentUnderTheRow, func(a *attempt) {
		conn := a.connect()
		// Counted from here, because an SSAS server sends its rows from the
		// open on, read or not.
		a.relay.HoldAfter(silentAfter)
		a.cancelled("the read", a.relay.Held(), func(ctx context.Context) error { return read(ctx, conn, a.server.rows) })
		a.over(conn)
	}},
	{atWork, func(a *attempt) {
		conn := a.connect()
		now := make(chan struct{})
		close(now)
		a.cancelled("the read", now, func(ctx context.Context) error { return read(ctx, conn, a.server.slow) })
		a.over(conn)
	}},
	{silentAndNothingAsked, func(a *attempt) {
		// How a cancelled read can leave a connection: the cancel was seen
		// among rows that had already arrived, and the close is the first
		// thing to wait on the server.
		conn := a.connect()
		a.relay.Hold()
		a.over(conn)
	}},
	{silentAndNobodyCancels, func(a *attempt) {
		// A scheduled run has nobody to cancel it (issue #436). It is tried
		// once: a kind that tries again has the limit for each try.
		a.relay.Hold()
		started := time.Now()
		returned := make(chan error, 1)
		go func() {
			conn, err := extract.Connect(context.Background(), a.db, a.server.through(a.relay), noVariables, extract.ConnectOptions{})
			if err == nil {
				conn.Close()
			}
			returned <- err
		}()
		select {
		case err := <-returned:
			a.t.Logf("Connect returned after %s: %v", time.Since(started).Round(time.Millisecond), err)
			if !errors.Is(err, extract.ErrUnreachable) {
				a.t.Errorf("Connect gave %v, want one that is %q", err, extract.ErrUnreachable)
			}
		case <-time.After(limit + bound):
			a.relay.Close() // or the clean-up waits as the connect does
			a.t.Fatalf("Connect had not returned after %s, which is %s past the limit of a connect", limit+bound, bound)
		}
		if made, _ := a.relay.Counts(); made == 0 {
			a.t.Error("the connect ended before it reached the server")
		}
		a.nothingLeft()
	}},
}

func TestEverySourceKindEndsWhenItsServerIsSilentOrItsCallerCancels(t *testing.T) {
	t.Parallel()
	for _, kind := range project.SourceKinds {
		in := 0
		for _, source := range overConnection {
			if source.kind == kind {
				in++
			}
		}
		if _, out := noConnection[kind]; (in > 0) == out {
			t.Errorf("the source kind %s has %d lines in overConnection, and is in noConnection: %v: a kind read over a connection is put through the faults here, and any other says why it is not", kind, in, out)
		}
	}
	for _, source := range overConnection {
		for name := range source.not {
			if !slices.ContainsFunc(faults, func(f fault) bool { return f.name == name }) {
				t.Errorf("%s over %s says why it is not put through %q, which is no fault here", source.kind, source.over, name)
			}
		}
		t.Run(source.kind+" over "+source.over, func(t *testing.T) {
			t.Parallel()
			found := source.find(t)
			run := func(f fault) {
				t.Run(f.name, func(t *testing.T) {
					f.run(&attempt{t: t, server: found, relay: testdb.NewRelay(t, found.address), db: duckDB(t)})
				})
			}
			var long sync.WaitGroup
			defer long.Wait()
			for _, fault := range faults {
				if _, not := source.not[fault.name]; !not && beside[fault.name] {
					long.Go(func() { run(fault) })
				}
			}
			for _, fault := range faults {
				if _, not := source.not[fault.name]; !not && !beside[fault.name] {
					run(fault)
				}
			}
		})
	}
}

// read opens a source query and extracts from it.
func read(ctx context.Context, conn *extract.Connection, q extract.Query) error {
	query, err := conn.Open(ctx, q, extract.Options{})
	if err != nil {
		return err
	}
	_, err = query.Extract(ctx, "stage")
	return err
}

// attempt is one kind put through one fault.
type attempt struct {
	t      *testing.T
	server server
	relay  *testdb.Relay
	db     *duck.DB
}

// connect connects as a run does, before anything is wrong. The connection
// is closed by over.
func (a *attempt) connect() *extract.Connection {
	a.t.Helper()
	conn, err := extract.Connect(context.Background(), a.db, a.server.through(a.relay), noVariables, extract.ConnectOptions{Retry: true})
	if err != nil {
		a.t.Fatal(err)
	}
	return conn
}

func (a *attempt) connectCancelled() {
	a.t.Helper()
	a.cancelled("Connect", a.heldAndReached(), func(ctx context.Context) error {
		conn, err := extract.Connect(ctx, a.db, a.server.through(a.relay), noVariables, extract.ConnectOptions{Retry: true})
		if err == nil {
			conn.Close()
		}
		return err
	})
	if made, _ := a.relay.Counts(); made == 0 {
		a.t.Error("the connect was cancelled before it reached the server")
	}
	a.nothingLeft()
}

// heldAndReached is closed once the relay holds and has taken a connection.
// A relay told to hold before anything is sent holds with no connect made
// yet, and a busy machine may be long in making one.
func (a *attempt) heldAndReached() <-chan struct{} {
	return a.once(func() bool {
		select {
		case <-a.relay.Held():
			made, _ := a.relay.Counts()
			return made > 0
		default:
			return false
		}
	})
}

// holdAndAsked makes the server silent, and is closed once it is asked
// something after that: until then the call to be cancelled waits for no
// server, and a busy machine may be long in making it.
func (a *attempt) holdAndAsked() <-chan struct{} {
	before := a.relay.Sent()
	a.relay.Hold()
	return a.once(func() bool { return a.relay.Sent() > before })
}

// once is closed when something has come to be so, which is asked every few
// milliseconds for as long as the test runs.
func (a *attempt) once(so func() bool) <-chan struct{} {
	is := make(chan struct{})
	ended := a.t.Context().Done()
	go func() {
		for !so() {
			select {
			case <-ended:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
		close(is)
	}()
	return is
}

// cancelled makes a call, cancels it a moment after the fault has begun, and
// fails the test unless it then returns within the bound, saying that it was
// cancelled and nothing else.
func (a *attempt) cancelled(what string, begun <-chan struct{}, call func(context.Context) error) {
	a.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	returned := make(chan error, 1)
	go func() { returned <- call(ctx) }()
	early := func(err error) {
		a.t.Helper()
		a.t.Fatalf("%s returned before it was cancelled: %v", what, err)
	}
	select {
	case <-begun:
	case err := <-returned:
		early(err)
	case <-time.After(time.Minute):
		a.relay.Close() // or the clean-up waits as the call does
		a.t.Fatalf("%s: the fault had not begun after a minute", what)
	}
	select {
	case err := <-returned:
		early(err)
	case <-time.After(300 * time.Millisecond):
	}
	at := time.Now()
	cancel()
	select {
	case err := <-returned:
		a.t.Logf("%s returned %s after the cancel: %v", what, time.Since(at).Round(time.Millisecond), err)
		if !errors.Is(err, context.Canceled) {
			a.t.Errorf("%s gave %v, want one that is context.Canceled", what, err)
		}
		for _, named := range []error{extract.ErrUnreachable, extract.ErrLoginRefused, extract.ErrNoSuchObject, extract.ErrTimeLimit} {
			if errors.Is(err, named) {
				a.t.Errorf("the cancel of %s is named %q", what, named)
			}
		}
	case <-time.After(bound):
		a.relay.Close()
		a.t.Fatalf("%s had not returned %s after it was cancelled", what, bound)
	}
}

// over closes the connection, within the bound, and holds that nothing is
// left of it.
func (a *attempt) over(conn *extract.Connection) {
	a.t.Helper()
	a.noRows()
	started := time.Now()
	closed := make(chan struct{})
	go func() {
		conn.Close()
		close(closed)
	}()
	select {
	case <-closed:
		a.t.Logf("Close returned after %s", time.Since(started).Round(time.Millisecond))
	case <-time.After(a.server.goodbye + bound):
		a.relay.Close()
		a.t.Fatalf("Close had not returned after %s", a.server.goodbye+bound)
	}
	if !conn.Spent() {
		a.t.Error("the connection is offered again")
	}
	a.nothingLeft()
}

// noRows holds that there is no table, and no fetched copy: a read that was
// cancelled leaves neither, before its connection is closed.
func (a *attempt) noRows() {
	a.t.Helper()
	if n := tables(a.t, a.db); n != 0 {
		a.t.Errorf("%d tables are left", n)
	}
	if left := a.fetched("[0-9]*"); len(left) != 0 {
		a.t.Errorf("the fetched copies %v are left", left)
	}
}

// nothingLeft holds that scoot closed each connection it made, which only the
// other end can tell, and left no table and nothing of a fetch.
func (a *attempt) nothingLeft() {
	a.t.Helper()
	if n := a.relay.LeftOpen(bound); n != 0 {
		a.t.Errorf("%d connections to the server are still open", n)
	}
	a.noRows()
	if left := a.fetched(""); len(left) != 0 {
		a.t.Errorf("the folders of fetched copies %v are left", left)
	}
}

// fetched are the folders of fetched copies, or what in them has such a name.
func (a *attempt) fetched(name string) []string {
	a.t.Helper()
	dir, err := a.db.TempDir(context.Background())
	if err != nil {
		a.t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(dir, "fetched-*", name))
	if err != nil {
		a.t.Fatal(err)
	}
	return found
}

// Oracle has rows from the first moment, and none for seconds of a count. It
// must end on its own: a statement left running runs on.
var (
	oracleRows = extract.Query{Statement: "SELECT LEVEL AS ID FROM DUAL CONNECT BY LEVEL <= 50000000"}
	oracleSlow = extract.Query{Statement: `SELECT COUNT(*) AS ID FROM (SELECT 1 FROM DUAL CONNECT BY LEVEL <= 3000) a
CROSS JOIN (SELECT 1 FROM DUAL CONNECT BY LEVEL <= 3000) b
CROSS JOIN (SELECT 1 FROM DUAL CONNECT BY LEVEL <= 15) c`}
)

func oracleServer(t *testing.T) server {
	testdb.NewOracle(t) // skips without the Oracle test database
	cfg, _ := testdb.Oracle()
	return server{address: address(cfg.Host, cfg.Port), rows: oracleRows, slow: oracleSlow, through: func(r *testdb.Relay) *project.Source {
		return &project.Source{Name: "ora", Type: project.SourceOracle, Oracle: &project.OracleSource{
			Host: literal("127.0.0.1"), Port: literal(r.Port()), ServiceName: literal(cfg.ServiceName), User: literal(cfg.User), Password: literal(cfg.Password),
		}}
	}}
}

func oracleTCPSServer(t *testing.T) server {
	cfg := testdb.OracleTCPS(t)
	return server{address: address(cfg.Host, cfg.Port), rows: oracleRows, slow: oracleSlow, through: func(r *testdb.Relay) *project.Source {
		return &project.Source{Name: "ora", Type: project.SourceOracle, Oracle: &project.OracleSource{
			// The certificate names the host.
			Host: literal(cfg.Host), Port: literal(r.Port()), ServiceName: literal(cfg.ServiceName), User: literal(cfg.User), Password: literal(cfg.Password),
			TCPS: yes, Wallet: literal(testdb.TCPSFixture("client")),
		}}
	}}
}

func sqlServer(t *testing.T) server {
	cfg := testdb.Target(t)
	return server{
		address: address(cfg.Host, cfg.Port),
		rows:    extract.Query{Statement: "SELECT a.object_id AS id FROM sys.all_columns a CROSS JOIN sys.all_columns b CROSS JOIN sys.all_columns c"},
		slow:    extract.Query{Statement: "WAITFOR DELAY '00:00:20'; SELECT 1 AS id"},
		through: func(r *testdb.Relay) *project.Source {
			return &project.Source{Name: "erp", Type: project.SourceSQLServer, SQLServer: &project.SQLServerSource{
				Host: literal("127.0.0.1"), Port: literal(r.Port()), Database: literal(cfg.Database), User: literal(cfg.User),
				Password: literal(cfg.Password), TrustServerCertificate: yes,
			}}
		},
	}
}

// ssasServer is the fake in the test's own process: there is no container of
// SSAS.
func ssasServer(t *testing.T) server {
	srv := xmlatest.Start(t, xmlatest.Options{})
	many := make([]int, 200_000)
	for i := range many {
		many[i] = i
	}
	const slow = "EVALUATE Slow"
	srv.Reply(statement, rowset(many...))
	srv.ReplyAfter(slow, rowset(1), bound+2*time.Second) // past the bound, so nothing waited for it
	return server{
		address: address(srv.Host(), srv.Port()), rows: extract.Query{Statement: statement}, slow: extract.Query{Statement: slow},
		goodbye: 5 * time.Second, // for the reply to EndSession, which the protocol asks a client to send
		through: func(r *testdb.Relay) *project.Source {
			src := cube(srv, xmlatest.Password)
			src.SSAS.Host, src.SSAS.Port = literal("127.0.0.1"), literal(r.Port())
			return src
		},
	}
}

// The data file of the file sources, which no buffer between the server and
// the relay holds whole.
const dataFile = "orders.csv"

var (
	largeFile = orders(1_200_000)
	theFile   = extract.Query{Files: &extract.Files{
		Pattern: dataFile, Format: project.FormatCSV, Columns: []extract.FileColumn{{Name: "id", Type: "int", Nullable: true}},
	}}
)

func sftpServer(t *testing.T) server {
	srv := sftptest.Find(t)
	cfg := srv.Config(t, srv.Root(t, sftptest.File{Name: dataFile, Content: largeFile}))
	return server{address: srv.Address(), rows: theFile, through: func(r *testdb.Relay) *project.Source {
		return &project.Source{Name: "drop", Type: project.SourceSFTP, SFTP: &project.SFTPSource{
			Host: literal("127.0.0.1"), Port: literal(r.Port()), User: literal(cfg.User), Root: literal(cfg.Root),
			PrivateKey: literal(cfg.PrivateKey), HostKey: cfg.HostKeys,
		}}
	}}
}

func ftpServer(encrypt string) func(*testing.T) server {
	return func(t *testing.T) server {
		srv := ftptest.Find(t, encrypt)
		cfg := srv.Config(ftptest.Root(t, ftptest.File{Name: dataFile, Content: largeFile}))
		return server{address: srv.Address(), rows: theFile, through: func(r *testdb.Relay) *project.Source {
			if encrypt == project.EncryptDisable {
				r.Rewrite(func(sent []byte) []byte { return dataPortsThrough(r, sent) })
			}
			src := &project.FTPSource{
				Host: literal("127.0.0.1"), Port: literal(r.Port()), User: literal(cfg.User), Password: literal(cfg.Password),
				Root: literal(cfg.Root), Encrypt: literal(encrypt),
			}
			if cfg.Certificate != "" {
				src.Certificate = literal(cfg.Certificate)
			}
			return &project.Source{Name: "drop", Type: project.SourceFTP, FTP: src}
		}}
	}
}

// passivePort is the reply that names the port of the next transfer.
var passivePort = regexp.MustCompile(`(?m)^229 .*\(\|\|\|(\d+)\|\)`)

// dataPortsThrough has the server name a port of the relay's in place of its
// own, so that a transfer is held with the rest.
func dataPortsThrough(r *testdb.Relay, sent []byte) []byte {
	at := passivePort.FindSubmatchIndex(sent)
	if at == nil {
		return sent
	}
	_, port, err := net.SplitHostPort(r.Front(net.JoinHostPort("127.0.0.1", string(sent[at[2]:at[3]]))))
	if err != nil {
		return sent
	}
	return slices.Concat(sent[:at[2]], []byte(port), sent[at[3]:])
}

func s3Server(find func(testing.TB) s3test.Store) func(*testing.T) server {
	return func(t *testing.T) server {
		store := find(t)
		cfg := store.Config(store.Root(t, s3test.File{Name: dataFile, Content: largeFile}))
		return server{address: address(store.Host, store.Port), rows: theFile, through: func(r *testdb.Relay) *project.Source {
			// The store checks a request's signature, which holds the host
			// scoot asked for, and takes the relay's.
			src := &project.S3Source{
				Bucket: literal(cfg.Bucket), Root: literal(cfg.Root), Region: literal(cfg.Region), PathStyle: true,
				Endpoint:    literal("http://" + r.Address()),
				AccessKeyID: literal(cfg.AccessKeyID), SecretAccessKey: literal(cfg.SecretAccessKey),
			}
			if store.CA != "" {
				src.Endpoint, src.Certificate = literal("https://"+r.Address()), literal(store.CA)
			}
			return &project.Source{Name: "archive", Type: project.SourceS3, S3: src}
		}}
	}
}

var yes = project.Value[bool]{Literal: true, Pos: project.Pos{Line: 1}}

func address(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }
