// PROTOTYPE, throwaway. Ticket #184: the six control-transaction checks on
// go-mssqldb, run against the compose SQL Servers. Not production code.
//
//	go run . checks -server 2019      checks 1 to 5
//	go run . hold -server 2019 -minutes 60   check 6
package main

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

type server struct {
	name string
	port string
}

var servers = map[string]server{
	"2019": {"mssql2019", envOr("SCOOT_TEST_MSSQL_PORT", "11433")},
	"2017": {"mssql2017", envOr("SCOOT_TEST_MSSQL2017_PORT", "11434")},
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

const scratch = "proto184_ctltx" // PROTOTYPE database, wipe me

func say(format string, a ...any) {
	fmt.Printf(time.Now().Format("15:04:05.000")+"  "+format+"\n", a...)
}

func dsn(s server, database string, trust string) string {
	q := url.Values{}
	q.Set("database", database)
	q.Set("app name", "proto-184")
	if trust != "" {
		q.Set("encrypt", "true")
		q.Set("trustservercertificate", trust)
	}
	u := url.URL{Scheme: "sqlserver",
		User:     url.UserPassword("sa", envOr("SCOOT_TEST_DB_PASSWORD", "Scoot-test-0nly")),
		Host:     net.JoinHostPort("127.0.0.1", s.port),
		RawQuery: q.Encode()}
	return u.String()
}

func open(s server, database string) *sql.DB {
	c, err := mssql.NewConnector(dsn(s, database, "true"))
	must(err)
	return sql.OpenDB(c)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// desc prints an error's type chain and, for a server error, its fields.
func desc(err error) string {
	if err == nil {
		return "nil"
	}
	var b strings.Builder
	for e := err; e != nil; e = errors.Unwrap(e) {
		fmt.Fprintf(&b, "[%T] ", e)
	}
	fmt.Fprintf(&b, "%q", err.Error())
	var me mssql.Error
	if errors.As(err, &me) {
		var all []string
		for _, a := range me.All {
			all = append(all, strconv.Itoa(int(a.Number)))
		}
		fmt.Fprintf(&b, " Number=%d Class=%d State=%d Line=%d All=[%s]", me.Number, me.Class, me.State, me.LineNo, strings.Join(all, ","))
	}
	if errors.Is(err, context.Canceled) {
		b.WriteString(" is(context.Canceled)")
	}
	return b.String()
}

// bounded runs fn and gives up waiting after d. hung means fn had not returned.
func bounded(d time.Duration, fn func() error) (err error, hung bool, took time.Duration) {
	ch := make(chan error, 1)
	t0 := time.Now()
	go func() { ch <- fn() }()
	select {
	case err = <-ch:
		return err, false, time.Since(t0)
	case <-time.After(d):
		return nil, true, time.Since(t0)
	}
}

func res(err error, hung bool, took time.Duration) string {
	if hung {
		return fmt.Sprintf("HUNG (no return in %s)", took.Round(time.Millisecond))
	}
	return fmt.Sprintf("%s in %s", desc(err), took.Round(time.Millisecond))
}

type sess struct {
	conn *sql.Conn
	tx   *sql.Tx
	spid int
}

func newSess(db *sql.DB) *sess {
	c, err := db.Conn(context.Background())
	must(err)
	s := &sess{conn: c}
	must(c.QueryRowContext(context.Background(), "SELECT @@SPID").Scan(&s.spid))
	return s
}

func (s *sess) begin() {
	tx, err := s.conn.BeginTx(context.Background(), nil)
	must(err)
	s.tx = tx
}

const unfilled = -12345

func (s *sess) lock(ctx context.Context, resource string, timeoutMs int) (int, error) {
	rs := mssql.ReturnStatus(unfilled)
	_, err := s.tx.ExecContext(ctx, "sp_getapplock",
		sql.Named("Resource", resource), sql.Named("LockMode", "Exclusive"),
		sql.Named("LockOwner", "Transaction"), sql.Named("LockTimeout", timeoutMs), &rs)
	return int(rs), err
}

func (s *sess) txState() string {
	var tc, xs int
	err, hung, took := bounded(15*time.Second, func() error {
		return s.tx.QueryRowContext(context.Background(), "SELECT @@TRANCOUNT, XACT_STATE()").Scan(&tc, &xs)
	})
	if hung || err != nil {
		return res(err, hung, took)
	}
	return fmt.Sprintf("@@TRANCOUNT=%d XACT_STATE()=%d", tc, xs)
}

func (s *sess) connState() string {
	var spid, tc, lt, xa int
	err, hung, took := bounded(15*time.Second, func() error {
		return s.conn.QueryRowContext(context.Background(),
			"SELECT @@SPID, @@TRANCOUNT, @@LOCK_TIMEOUT, CASE WHEN @@OPTIONS & 16384 = 16384 THEN 1 ELSE 0 END").Scan(&spid, &tc, &lt, &xa)
	})
	if hung || err != nil {
		return res(err, hung, took)
	}
	return fmt.Sprintf("usable: spid=%d (was %d) @@TRANCOUNT=%d @@LOCK_TIMEOUT=%d XACT_ABORT=%d", spid, s.spid, tc, lt, xa)
}

// observe reads, from another connection, what the server holds for a session.
func observe(obs *sql.DB, spid int) string {
	var open sql.NullInt64
	err := obs.QueryRow("SELECT open_transaction_count FROM sys.dm_exec_sessions WHERE session_id = @p1", spid).Scan(&open)
	if err == sql.ErrNoRows {
		return "session gone"
	}
	must(err)
	var locks int
	must(obs.QueryRow("SELECT COUNT(*) FROM sys.dm_tran_locks WHERE request_session_id = @p1 AND resource_type = 'APPLICATION' AND request_status = 'GRANT'", spid).Scan(&locks))
	return fmt.Sprintf("server says: open_transaction_count=%d applocks_granted=%d", open.Int64, locks)
}

// free reports whether a fresh session can take the resource at once.
func free(db *sql.DB, resource string) string {
	s := newSess(db)
	defer s.conn.Close()
	s.begin()
	rs, err := s.lock(context.Background(), resource, 0)
	s.tx.Rollback()
	return fmt.Sprintf("fresh session asking for %s: status=%d err=%s", resource, rs, desc(err))
}

func setup(s server) {
	m := open(s, "master")
	defer m.Close()
	var v string
	must(m.QueryRow("SELECT CAST(SERVERPROPERTY('ProductVersion') AS nvarchar(40))").Scan(&v))
	say("server %s version %s", s.name, v)
	m.Exec("IF DB_ID('" + scratch + "') IS NOT NULL BEGIN ALTER DATABASE " + scratch + " SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE " + scratch + " END")
	_, err := m.Exec("CREATE DATABASE " + scratch)
	must(err)
	db := open(s, scratch)
	defer db.Close()
	for _, q := range []string{
		"CREATE TABLE dbo.t (id int NOT NULL PRIMARY KEY, v varchar(10) NULL)",
		"INSERT dbo.t VALUES (1,'a'),(2,'b'),(3,'c')",
		"CREATE TABLE dbo.t_load (id int NOT NULL PRIMARY KEY, v varchar(10) NULL)",
		"INSERT dbo.t_load VALUES (7,'x')",
		"CREATE TABLE dbo.t_target (id int NOT NULL PRIMARY KEY, v varchar(10) NULL)",
	} {
		_, err := db.Exec(q)
		must(err)
	}
}

func teardown(s server) {
	m := open(s, "master")
	defer m.Close()
	_, err := m.Exec("ALTER DATABASE " + scratch + " SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE " + scratch)
	say("dropped scratch database: %s", desc(err))
}

func check1(s server) {
	say("=== CHECK 1: sp_getapplock by RPC with ReturnStatus inside BeginTx on a pinned sql.Conn")
	db := open(s, scratch)
	defer db.Close()
	for _, order := range []string{"lock before XACT_ABORT", "lock after XACT_ABORT"} {
		say("--- %s", order)
		resource := "c1 " + order
		a, b := newSess(db), newSess(db)
		ctx := context.Background()
		for _, x := range []*sess{a, b} {
			x.begin()
			if order == "lock after XACT_ABORT" {
				_, err := x.tx.ExecContext(ctx, "SET XACT_ABORT ON")
				must(err)
			}
		}
		rs, err := a.lock(ctx, resource, 0)
		say("holder (spid %d) asks, timeout 0: status=%d err=%s", a.spid, rs, desc(err))
		if order == "lock before XACT_ABORT" {
			_, err := a.tx.ExecContext(ctx, "SET XACT_ABORT ON")
			say("holder SET XACT_ABORT ON after the lock: err=%s", desc(err))
		}
		var mode string
		err = a.tx.QueryRowContext(ctx, "SELECT APPLOCK_MODE('public', @r, 'Transaction')", sql.Named("r", resource)).Scan(&mode)
		say("holder's next statement in the transaction: APPLOCK_MODE=%s err=%s; %s", mode, desc(err), a.txState())
		rs, err = b.lock(ctx, resource, 0)
		say("contender (spid %d) asks, timeout 0: status=%d err=%s", b.spid, rs, desc(err))
		t0 := time.Now()
		rs, err = b.lock(ctx, resource, 700)
		say("contender asks, timeout 700 ms: status=%d err=%s after %s", rs, desc(err), time.Since(t0).Round(time.Millisecond))
		say("contender's transaction after two refusals: %s", b.txState())
		go func() { time.Sleep(time.Second); a.tx.Commit() }()
		t0 = time.Now()
		rs, err = b.lock(ctx, resource, 10000)
		say("contender asks, timeout 10 s, holder commits after 1 s: status=%d err=%s after %s", rs, desc(err), time.Since(t0).Round(time.Millisecond))
		say("contender Commit: %s; %s", desc(b.tx.Commit()), b.connState())
		a.conn.Close()
		b.conn.Close()
	}
}

func check2(s server) {
	say("=== CHECK 2: cancel a blocked statement in the control transaction (context cancelled after 2 s)")
	for _, kind := range []string{"sp_getapplock wait", "TRUNCATE", "SWITCH"} {
		for _, xa := range []bool{true, false} {
			for _, end := range []string{"Commit", "Rollback"} {
				check2case(s, kind, xa, end)
			}
		}
	}
}

func check2case(s server, kind string, xactAbort bool, end string) {
	onoff := map[bool]string{true: "ON", false: "OFF"}[xactAbort]
	say("--- blocked %s, XACT_ABORT %s, ended with %s", kind, onoff, end)
	db, obs := open(s, scratch), open(s, scratch)
	defer db.Close()
	defer obs.Close()
	bg := context.Background()
	a, b := newSess(db), newSess(db)
	a.begin()
	defer a.conn.Close()
	defer a.tx.Rollback()
	switch kind {
	case "sp_getapplock wait":
		rs, err := a.lock(bg, "c2 blocker", 0)
		if rs != 0 || err != nil {
			panic(fmt.Sprint("blocker lock ", rs, err))
		}
	case "TRUNCATE":
		_, err := a.tx.ExecContext(bg, "SELECT COUNT(*) FROM dbo.t WITH (TABLOCKX, HOLDLOCK)")
		must(err)
	case "SWITCH":
		_, err := a.tx.ExecContext(bg, "SELECT COUNT(*) FROM dbo.t_target WITH (TABLOCKX, HOLDLOCK)")
		must(err)
	}
	b.begin()
	rs, err := b.lock(bg, "c2 own", 0)
	if rs != 0 || err != nil {
		panic(fmt.Sprint("own lock ", rs, err))
	}
	if xactAbort {
		_, err := b.tx.ExecContext(bg, "SET XACT_ABORT ON")
		must(err)
	}
	say("before: spid %d holds its own applock; %s", b.spid, observe(obs, b.spid))
	ctx, cancel := context.WithCancel(bg)
	var cancelled time.Time
	time.AfterFunc(2*time.Second, func() { cancelled = time.Now(); cancel() })
	rs = unfilled
	err, hung, _ := bounded(30*time.Second, func() error {
		var e error
		switch kind {
		case "sp_getapplock wait":
			rs, e = b.lock(ctx, "c2 blocker", -1)
		case "TRUNCATE":
			_, e = b.tx.ExecContext(ctx, "TRUNCATE TABLE dbo.t")
		case "SWITCH":
			_, e = b.tx.ExecContext(ctx, "ALTER TABLE dbo.t_load SWITCH TO dbo.t_target")
		}
		return e
	})
	if hung {
		say("cancelled statement: HUNG, no return 28 s after the cancel")
	} else {
		say("cancelled statement returned %s after the cancel: err=%s (return status %d; %d means not filled)", time.Since(cancelled).Round(time.Millisecond), desc(err), rs, unfilled)
	}
	say("after cancel: %s", observe(obs, b.spid))
	say("after cancel, next statement in the transaction: %s", b.txState())
	var e2 error
	var took time.Duration
	if end == "Commit" {
		e2, hung, took = bounded(15*time.Second, b.tx.Commit)
	} else {
		e2, hung, took = bounded(15*time.Second, b.tx.Rollback)
	}
	say("%s: %s", end, res(e2, hung, took))
	say("after %s: connection %s", end, b.connState())
	say("after %s: %s", end, observe(obs, b.spid))
	say("after %s: %s", end, free(obs, "c2 own"))
	// Reuse the same pinned connection for a new transaction.
	err, hung, took = bounded(15*time.Second, func() error {
		tx, err := b.conn.BeginTx(bg, nil)
		if err != nil {
			return err
		}
		b.tx = tx
		if rs, err := b.lock(bg, "c2 own", 0); err != nil || rs != 0 {
			return fmt.Errorf("lock status %d err %v", rs, err)
		}
		return tx.Commit()
	})
	say("new transaction on the same connection (begin, lock, commit): %s", res(err, hung, took))
	var n1, n2, n3 int
	must(obs.QueryRow("SELECT (SELECT COUNT(*) FROM dbo.t WITH (NOLOCK)), (SELECT COUNT(*) FROM dbo.t_load WITH (NOLOCK)), (SELECT COUNT(*) FROM dbo.t_target WITH (NOLOCK))").Scan(&n1, &n2, &n3))
	say("tables untouched: t=%d (want 3) t_load=%d (want 1) t_target=%d (want 0)", n1, n2, n3)
	b.conn.Close()
}

func check3(s server) {
	say("=== CHECK 3: error 1222 inside the control transaction, then the next call and Rollback (driver issue #407)")
	for _, kind := range []string{"Exec TRUNCATE", "Query one SELECT", "Query SELECT; SELECT batch", "Query one SELECT with a parameter", "Query SELECT then 40 large result sets"} {
		for _, xa := range []bool{true, false} {
			check3case(s, kind, xa)
		}
	}
}

func check3case(s server, kind string, xactAbort bool) {
	onoff := map[bool]string{true: "ON", false: "OFF"}[xactAbort]
	say("--- %s, XACT_ABORT %s, LOCK_TIMEOUT 500", kind, onoff)
	db, obs := open(s, scratch), open(s, scratch)
	defer db.Close()
	defer obs.Close()
	bg := context.Background()
	// b's connections come through a dialer that keeps the sockets, so a
	// hung connection can be cut from outside database/sql.
	bc, err0 := mssql.NewConnector(dsn(s, scratch, "true"))
	must(err0)
	keep := &keepDialer{}
	bc.Dialer = keep
	bdb := sql.OpenDB(bc)
	a, b := newSess(db), newSess(bdb)
	a.begin()
	defer a.conn.Close()
	defer a.tx.Rollback()
	_, err := a.tx.ExecContext(bg, "SELECT COUNT(*) FROM dbo.t WITH (TABLOCKX, HOLDLOCK)")
	must(err)
	b.begin()
	if rs, err := b.lock(bg, "c3 own", 0); rs != 0 || err != nil {
		panic(fmt.Sprint("own lock ", rs, err))
	}
	if xactAbort {
		_, err := b.tx.ExecContext(bg, "SET XACT_ABORT ON")
		must(err)
	}
	_, err = b.tx.ExecContext(bg, "SET LOCK_TIMEOUT 500")
	must(err)
	query := func(q string, args ...any) error {
		rows, err := b.tx.QueryContext(bg, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for {
			for rows.Next() {
			}
			if !rows.NextResultSet() {
				break
			}
		}
		return rows.Err()
	}
	err, hung, took := bounded(20*time.Second, func() error {
		switch kind {
		case "Exec TRUNCATE":
			_, e := b.tx.ExecContext(bg, "TRUNCATE TABLE dbo.t")
			return e
		case "Query one SELECT":
			return query("SELECT id FROM dbo.t")
		case "Query SELECT; SELECT batch":
			return query("SELECT id FROM dbo.t; SELECT 1 AS after_error;")
		case "Query SELECT then 40 large result sets":
			return query("SELECT id FROM dbo.t; " + strings.Repeat("SELECT * FROM sys.all_objects; ", 40))
		default:
			return query("SELECT id FROM dbo.t WHERE id > @p1", 0)
		}
	})
	say("blocked statement: %s", res(err, hung, took))
	say("server after the error: %s", observe(obs, b.spid))
	say("next call in the transaction: %s", b.txState())
	err, hung, took = bounded(15*time.Second, b.tx.Rollback)
	say("Rollback: %s", res(err, hung, took))
	say("after Rollback: connection %s", b.connState())
	say("after Rollback: %s; %s", observe(obs, b.spid), free(obs, "c3 own"))
	anyHung := hung
	err, hung, took = bounded(10*time.Second, b.conn.Close)
	say("Conn.Close: %s", res(err, hung, took))
	if anyHung || hung {
		say("a call hung: closing the connection's socket from outside (%d socket kept by the dialer)", len(keep.conns))
		for _, c := range keep.conns {
			c.Close()
		}
		time.Sleep(3 * time.Second)
		say("3 s after closing the socket: %s; %s", observe(obs, b.spid), free(obs, "c3 own"))
		err, hung, took = bounded(10*time.Second, b.conn.Close)
		say("Conn.Close again: %s", res(err, hung, took))
		return // leave bdb unclosed: DB.Close would wait on the hung call
	}
	bdb.Close()
}

type keepDialer struct{ conns []net.Conn }

func (k *keepDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	c, err := (&net.Dialer{KeepAlive: 30 * time.Second}).DialContext(ctx, network, addr)
	if err == nil {
		k.conns = append(k.conns, c)
	}
	return c, err
}

func check4(s server) {
	say("=== CHECK 4: SET LOCK_TIMEOUT (and XACT_ABORT) as a batch with no parameters; pool reuse")
	db := open(s, scratch)
	defer db.Close()
	db.SetMaxOpenConns(1) // so the reuse below is the same server session
	bg := context.Background()
	b := newSess(db)
	say("fresh connection: %s", b.connState())
	b.begin()
	_, err := b.tx.ExecContext(bg, "SET LOCK_TIMEOUT 777; SELECT @x", sql.Named("x", 1))
	say("SET LOCK_TIMEOUT 777 sent WITH a parameter (goes inside sp_executesql): err=%s", desc(err))
	_, err = b.tx.ExecContext(bg, "SET XACT_ABORT ON; SELECT @x", sql.Named("x", 1))
	say("SET XACT_ABORT ON sent WITH a parameter: err=%s", desc(err))
	say("  then: %s", b.connState())
	_, err = b.tx.ExecContext(bg, "SET LOCK_TIMEOUT 1234")
	say("SET LOCK_TIMEOUT 1234 as a batch with no parameters: err=%s", desc(err))
	_, err = b.tx.ExecContext(bg, "SET XACT_ABORT ON")
	say("SET XACT_ABORT ON as a batch with no parameters: err=%s", desc(err))
	say("  then: %s", b.connState())
	var n int
	must(b.tx.QueryRowContext(bg, "SELECT COUNT(*) FROM dbo.t WHERE id > @p1", 0).Scan(&n))
	rs, err := b.lock(bg, "c4", 0)
	say("  after a parameterised SELECT and an sp_getapplock RPC (status %d, err %s): %s", rs, desc(err), b.connState())
	say("Commit: %s", desc(b.tx.Commit()))
	say("  same pinned connection after Commit: %s", b.connState())
	must(b.conn.Close())
	say("connection returned to the pool (Conn.Close)")
	c := newSess(db)
	say("taken from the pool again: %s", c.connState())
	c.conn.Close()
}

func check5(s server) {
	say("=== CHECK 5: the server's self-signed certificate without trust_server_certificate")
	try := func(label, d string) {
		c, err := mssql.NewConnector(d)
		must(err)
		db := sql.OpenDB(c)
		defer db.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var enc string
		err = db.QueryRowContext(ctx, "SELECT CAST(encrypt_option AS varchar(10)) FROM sys.dm_exec_connections WHERE session_id = @@SPID").Scan(&enc)
		say("%s: err=%s; whole session encrypted=%q", label, desc(err), enc)
		if err != nil {
			var ua x509.UnknownAuthorityError
			var hn x509.HostnameError
			var ci x509.CertificateInvalidError
			say("  errors.As: UnknownAuthorityError=%t HostnameError=%t CertificateInvalidError=%t; text contains \"x509:\"=%t, \"TLS Handshake failed\"=%t, \"certificate\"=%t",
				errors.As(err, &ua), errors.As(err, &hn), errors.As(err, &ci),
				strings.Contains(err.Error(), "x509:"), strings.Contains(err.Error(), "TLS Handshake failed"), strings.Contains(err.Error(), "certificate"))
		}
	}
	try("encrypt=true, trustservercertificate=false", dsn(s, "master", "false"))
	try("encrypt=true, trustservercertificate=true", dsn(s, "master", "true"))
	try("neither key written (the driver's defaults)", dsn(s, "master", ""))
	lh := func(d string) string { return strings.Replace(d, "127.0.0.1", "localhost", 1) }
	try("host written as localhost, trustservercertificate=false", lh(dsn(s, "master", "false")))
	try("host localhost, trustservercertificate=false, hostnameincertificate=some.other.name", lh(dsn(s, "master", "false"))+"&hostnameincertificate=some.other.name")
	bad := strings.Replace(dsn(s, "master", "false"), "Scoot-test-0nly", "wrong-password", 1)
	try("encrypt=true, trustservercertificate=false, wrong password", bad)
}

func hold(s server, minutes int) {
	say("=== CHECK 6: hold a transaction applock for %d minutes with no statement on that connection (%s, loopback)", minutes, s.name)
	db, obs := open(s, "tempdb"), open(s, "tempdb")
	bg := context.Background()
	a := newSess(db)
	a.begin()
	rs, err := a.lock(bg, "c6 hold", 0)
	say("lock: status=%d err=%s spid=%d", rs, desc(err), a.spid)
	_, err = a.tx.ExecContext(bg, "SET XACT_ABORT ON")
	must(err)
	var local, lastReq string
	q := "SELECT CAST(c.client_tcp_port AS varchar(10)), CONVERT(varchar(30), s.last_request_end_time, 126) FROM sys.dm_exec_connections c JOIN sys.dm_exec_sessions s ON s.session_id = c.session_id WHERE c.session_id = @p1"
	must(obs.QueryRow(q, a.spid).Scan(&local, &lastReq))
	say("server sees client port %s; last request on the holding session ended %s (server clock)", local, lastReq)
	end := time.Now().Add(time.Duration(minutes) * time.Minute)
	for time.Now().Before(end) {
		time.Sleep(min(5*time.Minute, time.Until(end)))
		var lr string
		err := obs.QueryRow(q, a.spid).Scan(&local, &lr)
		say("observer: %s; last request on holding session %s; err=%s", observe(obs, a.spid), lr, desc(err))
	}
	say("hold over; first statement on the holding connection since the lock:")
	var mode string
	var spid int
	err, hung, took := bounded(60*time.Second, func() error {
		return a.tx.QueryRowContext(bg, "SELECT @@SPID, APPLOCK_MODE('public', 'c6 hold', 'Transaction')").Scan(&spid, &mode)
	})
	say("  spid=%d (was %d) APPLOCK_MODE=%s: %s", spid, a.spid, mode, res(err, hung, took))
	say("  before commit: %s", free(obs, "c6 hold"))
	err, hung, took = bounded(60*time.Second, a.tx.Commit)
	say("  Commit: %s", res(err, hung, took))
	say("  after commit: %s", free(obs, "c6 hold"))
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: checks|hold -server 2019|2017")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	which := fs.String("server", "2019", "2019 or 2017")
	minutes := fs.Int("minutes", 60, "hold length")
	only := fs.String("only", "12345", "which checks")
	fs.Parse(os.Args[2:])
	s, ok := servers[*which]
	if !ok {
		panic("unknown server")
	}
	switch os.Args[1] {
	case "checks":
		setup(s)
		for _, c := range *only {
			map[rune]func(server){'1': check1, '2': check2, '3': check3, '4': check4, '5': check5}[c](s)
		}
		teardown(s)
	case "hold":
		hold(s, *minutes)
	}
}
