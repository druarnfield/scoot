// PROTOTYPE, throwaway. Ticket #203: go-mssqldb v1.12.0's encryption settings
// that nobody had run, against SQL Servers given on the command line. Never
// merged. Correctness only: nothing here is a timing.
//
//	go run . -target 2019=127.0.0.1:11433 -groups shipped
//
// Every case prints the settings sent, whether the connection was made, what
// the server says of the session (sys.dm_exec_connections), the TLS version
// agreed where there was a handshake, and the exact error text when refused.
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
)

var (
	password = envOr("SCOOT_TEST_DB_PASSWORD", "Scoot-test-0nly")
	workDir  string
)

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func say(format string, a ...any) { fmt.Printf(format+"\n", a...) }

type target struct {
	name, host, port string
}

// kv is an ordered list of connection settings, in the driver's own spelling.
type kv [][2]string

func (s kv) String() string {
	var parts []string
	for _, p := range s {
		parts = append(parts, p[0]+"="+strings.ReplaceAll(p[1], workDir+"/", ""))
	}
	if len(parts) == 0 {
		return "(no encryption key at all)"
	}
	return strings.Join(parts, " ")
}

// config builds the driver's settings as a value, never a URL (ADR 0018),
// from the same parameter names a connection string would carry.
func config(t target, host string, s kv, packet bool) (msdsn.Config, error) {
	if host == "" {
		host = t.host
	}
	dsn := fmt.Sprintf("server=%s;port=%s;user id=sa;password=%s;database=tempdb;app name=scoot-proto203;dial timeout=10;connection timeout=30", host, t.port, password)
	if packet {
		dsn += ";packet size=16383"
	}
	for _, p := range s {
		dsn += ";" + p[0] + "=" + p[1]
	}
	return msdsn.Parse(dsn)
}

type outcome struct {
	err      error
	encrypt  string // sys.dm_exec_connections.encrypt_option
	tds      string // protocol_version, hex
	packet   int
	tls      string // agreed TLS version, from a second connection with a hook
	cipher   string
	peerCert []byte
}

func tlsName(v uint16) string {
	switch v {
	case tls.VersionTLS10:
		return "TLS 1.0"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	}
	return fmt.Sprintf("0x%04x", v)
}

// connect makes one connection as scoot would (no hook), reads the server's
// view of it, then, if that worked and there is a TLS config, connects again
// with a VerifyConnection hook only to read the agreed TLS version. The hook
// runs after the driver's own checks and calls on to the driver's own hook,
// so it cannot turn a refusal into a connection.
func connect(t target, host string, s kv, packet bool) outcome {
	var o outcome
	cfg, err := config(t, host, s, packet)
	if err != nil {
		o.err = fmt.Errorf("[parse] %w", err)
		return o
	}
	db := sql.OpenDB(mssql.NewConnectorConfig(cfg))
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var enc string
	var tds int64
	o.err = db.QueryRowContext(ctx, "SELECT CAST(encrypt_option AS varchar(10)), protocol_version, net_packet_size FROM sys.dm_exec_connections WHERE session_id = @@SPID").Scan(&enc, &tds, &o.packet)
	if o.err != nil {
		return o
	}
	o.encrypt, o.tds = enc, fmt.Sprintf("0x%08X", uint32(tds))

	cfg2, _ := config(t, host, s, packet)
	if cfg2.TLSConfig != nil {
		prev := cfg2.TLSConfig.VerifyConnection
		cfg2.TLSConfig.VerifyConnection = func(cs tls.ConnectionState) error {
			o.tls, o.cipher = tlsName(cs.Version), tls.CipherSuiteName(cs.CipherSuite)
			if len(cs.PeerCertificates) > 0 {
				o.peerCert = cs.PeerCertificates[0].Raw
			}
			if prev != nil {
				return prev(cs)
			}
			return nil
		}
		db2 := sql.OpenDB(mssql.NewConnectorConfig(cfg2))
		defer db2.Close()
		if err := db2.PingContext(ctx); err != nil {
			o.tls = "hooked connection failed: " + err.Error()
		}
	} else {
		o.tls = "no TLS config"
	}
	return o
}

func chain(err error) string {
	var types []string
	for e := err; e != nil; e = errors.Unwrap(e) {
		types = append(types, fmt.Sprintf("%T", e))
	}
	var me mssql.Error
	if errors.As(err, &me) {
		types = append(types, fmt.Sprintf("mssql.Error number %d state %d class %d", me.Number, me.State, me.Class))
	}
	for _, probe := range []struct {
		name string
		is   bool
	}{
		{"x509.UnknownAuthorityError", errors.As(err, new(x509.UnknownAuthorityError))},
		{"x509.HostnameError", errors.As(err, new(x509.HostnameError))},
		{"x509.CertificateInvalidError", errors.As(err, new(x509.CertificateInvalidError))},
		{"*tls.CertificateVerificationError", errors.As(err, new(*tls.CertificateVerificationError))},
		{"*net.OpError", errors.As(err, new(*net.OpError))},
	} {
		if probe.is {
			types = append(types, "errors.As finds "+probe.name)
		}
	}
	return strings.Join(types, " <- ")
}

func run(t target, host, label string, s kv) outcome {
	start := time.Now()
	o := connect(t, host, s, false)
	h := host
	if h == "" {
		h = t.host
	}
	say("--- [%s] %s", t.name, label)
	say("    host as written: %s    settings: %s", h, s)
	if o.err != nil {
		say("    REFUSED after %s", time.Since(start).Round(100*time.Millisecond))
		say("    error text: %s", o.err.Error())
		say("    error types: %s", chain(o.err))
		return o
	}
	say("    CONNECTED  encrypt_option=%s  tds=%s  packet=%d  handshake: %s %s", o.encrypt, o.tds, o.packet, o.tls, o.cipher)
	return o
}

// ---- certificates made here ----

func writePEM(path string, der []byte) {
	must(os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644))
}

// selfSigned makes a CA-capable self-signed certificate that has signed
// nothing a server presents: "a CA that did not sign" and "a different
// certificate".
func selfSigned(cn string) []byte {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(err)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	must(err)
	return der
}

func describe(der []byte) string {
	c, err := x509.ParseCertificate(der)
	if err != nil {
		return "unparseable: " + err.Error()
	}
	var ips []string
	for _, ip := range c.IPAddresses {
		ips = append(ips, ip.String())
	}
	return fmt.Sprintf("subject=%q issuer=%q self-signed=%v DNS names=%v IP names=%v key=%s sig=%s not after %s sha256=%x",
		c.Subject.String(), c.Issuer.String(), c.Subject.String() == c.Issuer.String(), c.DNSNames, ips,
		c.PublicKeyAlgorithm, c.SignatureAlgorithm, c.NotAfter.Format("2006-01-02"), sha256.Sum256(der))
}

// serverCert fetches what the server presents, with every check off.
func serverCert(t target) []byte {
	o := connect(t, "", kv{{"encrypt", "true"}, {"trustservercertificate", "true"}}, false)
	if o.err != nil || o.peerCert == nil {
		say("!!! [%s] could not fetch the server's certificate: err=%v tls=%s", t.name, o.err, o.tls)
		return nil
	}
	return o.peerCert
}

// ---- groups ----

// shipped: what can be shown on a server whose TLS settings nobody has
// touched (the compose servers: a self-signed certificate with no names).
func modes(t target) {
	say("=== [%s] MODES: disable, optional, mandatory; with and without trust", t.name)
	run(t, "", "disable", kv{{"encrypt", "disable"}})
	run(t, "", "disable with trust (trust should not matter)", kv{{"encrypt", "disable"}, {"trustservercertificate", "true"}})
	run(t, "", "optional, trust not set", kv{{"encrypt", "optional"}})
	run(t, "", "optional, trust false", kv{{"encrypt", "optional"}, {"trustservercertificate", "false"}})
	run(t, "", "optional, trust true", kv{{"encrypt", "optional"}, {"trustservercertificate", "true"}})
	run(t, "", "false (the older spelling of optional), trust true", kv{{"encrypt", "false"}, {"trustservercertificate", "true"}})
	run(t, "", "no encrypt key and no trust key (the driver's own default, not scoot's)", kv{})
	run(t, "", "mandatory, trust not set (scoot's default)", kv{{"encrypt", "mandatory"}})
	run(t, "localhost", "mandatory, trust not set, host written as a name", kv{{"encrypt", "mandatory"}})
	run(t, "", "mandatory, trust true", kv{{"encrypt", "mandatory"}, {"trustservercertificate", "true"}})
}

func strict(t target, ca string) {
	say("=== [%s] STRICT", t.name)
	run(t, "", "strict, trust not set", kv{{"encrypt", "strict"}})
	run(t, "localhost", "strict, host written as a name", kv{{"encrypt", "strict"}})
	run(t, "", "strict with trust true (the driver reads trust as ignored under strict)", kv{{"encrypt", "strict"}, {"trustservercertificate", "true"}})
	if ca != "" {
		run(t, "", "strict with certificate = the CA that signed", kv{{"encrypt", "strict"}, {"certificate", ca}})
		run(t, "localhost", "strict with certificate = the CA that signed, host as a name", kv{{"encrypt", "strict"}, {"certificate", ca}})
		run(t, "", "strict with the CA and trust true", kv{{"encrypt", "strict"}, {"certificate", ca}, {"trustservercertificate", "true"}})
		run(t, "", "strict with the CA and tlsmin 1.3", kv{{"encrypt", "strict"}, {"certificate", ca}, {"tlsmin", "1.3"}})
	}
}

func tlsMin(t target) {
	say("=== [%s] TLS MINIMUM (mandatory, trust true, so only the version is in question)", t.name)
	for _, v := range []string{"", "1.0", "1.1", "1.2", "1.3", "1.4", "tls1.2"} {
		s := kv{{"encrypt", "mandatory"}, {"trustservercertificate", "true"}}
		label := "tlsmin not set"
		if v != "" {
			s = append(s, [2]string{"tlsmin", v})
			label = "tlsmin " + v
		}
		run(t, "", label, s)
	}
	run(t, "", "tlsmin 1.3 with optional and trust (login-only encryption)", kv{{"encrypt", "optional"}, {"trustservercertificate", "true"}, {"tlsmin", "1.3"}})
	run(t, "", "tlsmin 1.3 with disable (a key with no effect)", kv{{"encrypt", "disable"}, {"tlsmin", "1.3"}})
}

// certs: the certificate and server_certificate keys. ca is the CA that
// signed the server's certificate, or "" when the server's is self-signed
// (then the server's own certificate is tried as the CA file).
func certs(t target, ca string) {
	say("=== [%s] CERTIFICATE FILES", t.name)
	der := serverCert(t)
	if der == nil {
		return
	}
	say("    the server presents: %s", describe(der))
	own := filepath.Join(workDir, t.name+"-server.pem")
	ownDER := filepath.Join(workDir, t.name+"-server.der")
	ownCRT := filepath.Join(workDir, t.name+"-server.crt")
	writePEM(own, der)
	must(os.WriteFile(ownDER, der, 0o644))
	writePEM(ownCRT, der)
	other := filepath.Join(workDir, "other.pem")
	otherDER := filepath.Join(workDir, "other.der")
	o := selfSigned("scoot-proto203 a certificate that signed nothing")
	writePEM(other, o)
	must(os.WriteFile(otherDER, o, 0o644))
	garbage := filepath.Join(workDir, "garbage.pem")
	must(os.WriteFile(garbage, []byte("this is not a certificate\n"), 0o644))
	missing := filepath.Join(workDir, "no-such-file.pem")
	m := [2]string{"encrypt", "mandatory"}

	say("  -- certificate (a CA file)")
	signer := ca
	if signer == "" {
		signer = own
		say("    (no CA given: the server's own self-signed certificate stands in as the CA that signed)")
	}
	run(t, "", "certificate = the CA that signed, PEM", kv{m, {"certificate", signer}})
	run(t, "localhost", "certificate = the CA that signed, PEM, host as a name", kv{m, {"certificate", signer}})
	if ca != "" {
		caDER := filepath.Join(workDir, "ca-copy.der")
		raw, err := os.ReadFile(ca)
		must(err)
		b, _ := pem.Decode(raw)
		must(os.WriteFile(caDER, b.Bytes, 0o644))
		run(t, "", "certificate = the CA that signed, DER", kv{m, {"certificate", caDER}})
		caCRT := filepath.Join(workDir, "ca-copy.crt")
		must(os.WriteFile(caCRT, raw, 0o644))
		run(t, "", "certificate = the CA that signed, PEM in a file named .crt", kv{m, {"certificate", caCRT}})
		run(t, "", "certificate = the CA that signed, with optional", kv{{"encrypt", "optional"}, {"certificate", ca}})
		run(t, "", "certificate = the CA that signed, with hostnameincertificate a name the certificate lacks", kv{m, {"certificate", ca}, {"hostnameincertificate", "not-the-server.example"}})
		run(t, "", "certificate = the CA that signed, with hostnameincertificate localhost", kv{m, {"certificate", ca}, {"hostnameincertificate", "localhost"}})
		run(t, "", "no certificate key: the system CAs (the unknown-issuer case)", kv{m})
		run(t, "localhost", "no certificate key, host as a name (the unknown-issuer case)", kv{m})
		run(t, "", "no certificate key, optional (the unknown-issuer case under optional)", kv{{"encrypt", "optional"}})
		must(os.Setenv("SSL_CERT_FILE", ca))
		say("    (SSL_CERT_FILE now names the CA that signed; Go reads it once a process, so the next cases are the first use of the system CAs only if run alone: see -groups sslcertfile)")
		must(os.Unsetenv("SSL_CERT_FILE"))
	} else {
		run(t, "", "certificate = the server's own, DER", kv{m, {"certificate", ownDER}})
		run(t, "", "certificate = the server's own, PEM in a file named .crt", kv{m, {"certificate", ownCRT}})
	}
	run(t, "", "certificate = a CA that did not sign, PEM", kv{m, {"certificate", other}})
	run(t, "localhost", "certificate = a CA that did not sign, PEM, host as a name", kv{m, {"certificate", other}})
	run(t, "", "certificate = a CA that did not sign, DER", kv{m, {"certificate", otherDER}})
	run(t, "", "certificate = a missing file", kv{m, {"certificate", missing}})
	run(t, "", "certificate = a file that is not a certificate", kv{m, {"certificate", garbage}})
	run(t, "", "certificate = a CA that did not sign, with trust true (validate is to refuse this pair)", kv{m, {"certificate", other}, {"trustservercertificate", "true"}})
	run(t, "", "certificate = a missing file, with disable (validate is to refuse this pair)", kv{{"encrypt", "disable"}, {"certificate", missing}})

	say("  -- servercertificate (one pinned certificate)")
	run(t, "", "servercertificate = the server's own, PEM", kv{m, {"servercertificate", own}})
	run(t, "localhost", "servercertificate = the server's own, PEM, host as a name", kv{m, {"servercertificate", own}})
	run(t, "", "servercertificate = the server's own, DER", kv{m, {"servercertificate", ownDER}})
	run(t, "", "servercertificate = the server's own, PEM in a file named .crt", kv{m, {"servercertificate", ownCRT}})
	run(t, "", "servercertificate = the server's own, with optional", kv{{"encrypt", "optional"}, {"servercertificate", own}})
	run(t, "", "servercertificate = a different certificate, PEM", kv{m, {"servercertificate", other}})
	run(t, "", "servercertificate = a different certificate, with optional", kv{{"encrypt", "optional"}, {"servercertificate", other}})
	run(t, "", "servercertificate = a missing file", kv{m, {"servercertificate", missing}})
	run(t, "", "servercertificate = a file that is not a certificate", kv{m, {"servercertificate", garbage}})
	run(t, "", "servercertificate = a different certificate, with trust true (validate is to refuse this pair)", kv{m, {"servercertificate", other}, {"trustservercertificate", "true"}})
	run(t, "", "servercertificate with certificate (the driver refuses the pair)", kv{m, {"servercertificate", own}, {"certificate", other}})
	run(t, "", "servercertificate with hostnameincertificate (the driver refuses the pair)", kv{m, {"servercertificate", own}, {"hostnameincertificate", "localhost"}})
	if ca != "" {
		run(t, "", "servercertificate = the CA that signed (not the server's own)", kv{m, {"servercertificate", ca}})
		run(t, "", "strict with servercertificate = the server's own", kv{{"encrypt", "strict"}, {"servercertificate", own}})
		run(t, "", "strict with servercertificate = a different certificate", kv{{"encrypt", "strict"}, {"servercertificate", other}})
	}

	say("  -- hostnameincertificate, for reference beside the above")
	run(t, "", "hostnameincertificate = localhost", kv{m, {"hostnameincertificate", "localhost"}})
	if c, err := x509.ParseCertificate(der); err == nil {
		run(t, "", "hostnameincertificate = the certificate's common name", kv{m, {"hostnameincertificate", c.Subject.CommonName}})
	}
}

// sslCertFile is run in a process of its own with SSL_CERT_FILE naming the
// CA that signed: the system CAs then accept the server, and the question is
// whether the certificate key puts them aside.
func sslCertFile(t target) {
	say("=== [%s] SSL_CERT_FILE=%s in this process", t.name, filepath.Base(os.Getenv("SSL_CERT_FILE")))
	other := filepath.Join(workDir, "other.pem")
	writePEM(other, selfSigned("scoot-proto203 a certificate that signed nothing"))
	m := [2]string{"encrypt", "mandatory"}
	run(t, "", "no certificate key (the system CAs, which SSL_CERT_FILE replaces)", kv{m})
	run(t, "", "certificate = a CA that did not sign (are the system CAs put aside?)", kv{m, {"certificate", other}})
}

// work: scoot's packet size, a control transaction and its cancel under a
// setting. The bulk load through the vector encoder is run by the encoder's
// own harness (see README.md).
func work(t target, label string, s kv) {
	say("--- [%s] control transaction at 16 K packets under: %s (%s)", t.name, label, s)
	cfg, err := config(t, "", s, true)
	if err != nil {
		say("    parse failed: %v", err)
		return
	}
	db := sql.OpenDB(mssql.NewConnectorConfig(cfg))
	defer db.Close()
	ctx := context.Background()
	a, err := db.Conn(ctx)
	if err != nil {
		say("    REFUSED: %v", err)
		return
	}
	defer a.Close()
	b, err := db.Conn(ctx)
	must(err)
	defer b.Close()
	var enc string
	var packet int
	must(a.QueryRowContext(ctx, "SELECT CAST(encrypt_option AS varchar(10)), net_packet_size FROM sys.dm_exec_connections WHERE session_id = @@SPID").Scan(&enc, &packet))
	say("    session: encrypt_option=%s net_packet_size=%d", enc, packet)

	tbl := fmt.Sprintf("tempdb.dbo.proto203_%d", time.Now().UnixNano())
	_, err = a.ExecContext(ctx, "CREATE TABLE "+tbl+" (id int NOT NULL, v nvarchar(4000) NULL); CREATE TABLE "+tbl+"_new (id int NOT NULL, v nvarchar(4000) NULL)")
	must(err)
	defer db.ExecContext(ctx, "DROP TABLE IF EXISTS "+tbl+"; DROP TABLE IF EXISTS "+tbl+"_new")
	// rows wider than a packet, so statements and results span packets
	_, err = a.ExecContext(ctx, "INSERT INTO "+tbl+"_new SELECT TOP (500) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), REPLICATE(N'é', 4000) FROM sys.all_objects", nil)
	if err != nil {
		_, err = a.ExecContext(ctx, "INSERT INTO "+tbl+"_new SELECT TOP (500) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), REPLICATE(N'é', 4000) FROM sys.all_objects")
	}
	must(err)

	lock := func(ctx context.Context, tx *sql.Tx, timeout int) (int, error) {
		var rs mssql.ReturnStatus
		_, err := tx.ExecContext(ctx, "sp_getapplock", sql.Named("Resource", tbl), sql.Named("LockMode", "Exclusive"),
			sql.Named("LockOwner", "Transaction"), sql.Named("LockTimeout", timeout), &rs)
		return int(rs), err
	}
	txA, err := a.BeginTx(ctx, nil)
	must(err)
	_, err = txA.ExecContext(ctx, "SET XACT_ABORT ON")
	must(err)
	rs, err := lock(ctx, txA, 0)
	say("    holder: SET XACT_ABORT ON, then sp_getapplock -> status %d err=%v", rs, err)
	txB, err := b.BeginTx(ctx, nil)
	must(err)
	_, err = txB.ExecContext(ctx, "SET XACT_ABORT ON")
	must(err)
	rs, err = lock(ctx, txB, 0)
	say("    contender, timeout 0 -> status %d err=%v", rs, err)
	cctx, cancel := context.WithCancel(ctx)
	go func() { time.Sleep(2 * time.Second); cancel() }()
	start := time.Now()
	rs, err = lock(cctx, txB, -1)
	say("    contender, waiting without limit, cancelled after 2 s -> err=%v, returned %s after the cancel", err, (time.Since(start) - 2*time.Second).Round(10*time.Millisecond))
	say("    contender Rollback -> %v", txB.Rollback())
	var one int
	say("    contender's connection afterwards: SELECT 1 -> err=%v", b.QueryRowContext(ctx, "SELECT 1").Scan(&one))

	_, err = txA.ExecContext(ctx, "TRUNCATE TABLE "+tbl)
	must(err)
	_, err = txA.ExecContext(ctx, "ALTER TABLE "+tbl+"_new SWITCH TO "+tbl)
	say("    holder: TRUNCATE and ALTER TABLE ... SWITCH in the transaction -> err=%v", err)
	say("    holder Commit -> %v", txA.Commit())
	var n int
	var sum int64
	must(db.QueryRowContext(ctx, "SELECT COUNT(*), SUM(CAST(LEN(v) AS bigint)) FROM "+tbl).Scan(&n, &sum))
	say("    after the swap: %d rows, %d characters read back (500 and 2000000 expected)", n, sum)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "FATAL:", err)
		os.Exit(1)
	}
}

func main() {
	tflag := flag.String("target", "", "name=host:port, comma separated")
	groups := flag.String("groups", "", "comma separated: modes,strict,tlsmin,certs,sslcertfile,work")
	ca := flag.String("ca", "", "PEM file of the CA that signed the target's certificate, if it is not self-signed")
	flag.Parse()
	var err error
	workDir, err = os.MkdirTemp("", "proto203-")
	must(err)
	defer os.RemoveAll(workDir)
	if *ca != "" {
		abs, err := filepath.Abs(*ca)
		must(err)
		// a copy inside workDir so printed paths are short
		raw, err := os.ReadFile(abs)
		must(err)
		*ca = filepath.Join(workDir, "ca.pem")
		must(os.WriteFile(*ca, raw, 0o644))
	}
	var targets []target
	for _, part := range strings.Split(*tflag, ",") {
		name, addr, ok := strings.Cut(part, "=")
		host, port, err := net.SplitHostPort(addr)
		if !ok || err != nil {
			must(fmt.Errorf("bad -target %q", part))
		}
		targets = append(targets, target{name, host, port})
	}
	want := map[string]bool{}
	for _, g := range strings.Split(*groups, ",") {
		want[g] = true
	}
	var names []string
	for g := range want {
		names = append(names, g)
	}
	sort.Strings(names)
	say("go-mssqldb v1.12.0 (unpatched), %s, groups %v", time.Now().Format("2 January 2006"), names)
	for _, t := range targets {
		var version string
		db := sql.OpenDB(mssql.NewConnectorConfig(func() msdsn.Config {
			c, err := config(t, "", kv{{"encrypt", "true"}, {"trustservercertificate", "true"}}, false)
			must(err)
			return c
		}()))
		must(db.QueryRow("SELECT CAST(SERVERPROPERTY('ProductVersion') AS varchar(40)) + ' ' + CAST(SERVERPROPERTY('Edition') AS varchar(60))").Scan(&version))
		db.Close()
		say("")
		say("##### target %s: SQL Server %s", t.name, version)
		if want["modes"] {
			modes(t)
		}
		if want["strict"] {
			strict(t, *ca)
		}
		if want["tlsmin"] {
			tlsMin(t)
		}
		if want["certs"] {
			certs(t, *ca)
		}
		if want["sslcertfile"] {
			sslCertFile(t)
		}
		if want["work"] {
			say("=== [%s] WORK UNDER A SETTING", t.name)
			work(t, "disable", kv{{"encrypt", "disable"}})
			work(t, "optional", kv{{"encrypt", "optional"}, {"trustservercertificate", "true"}})
			work(t, "mandatory, for comparison", kv{{"encrypt", "mandatory"}, {"trustservercertificate", "true"}})
			if *ca != "" {
				work(t, "strict", kv{{"encrypt", "strict"}, {"certificate", *ca}})
			}
		}
	}
}
