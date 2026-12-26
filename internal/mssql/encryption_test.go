package mssql_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// ways are the two ways scoot connects to a SQL Server: as an environment
// and as a source. Each gives whether the server says the session is
// encrypted.
func ways(t *testing.T) map[string]func(mssql.Config) (encrypted string, err error) {
	t.Helper()
	db := openDuck(t)
	const asked = "SELECT encrypt_option FROM sys.dm_exec_connections WHERE session_id = @@SPID"
	return map[string]func(mssql.Config) (string, error){
		"environment": func(cfg mssql.Config) (string, error) {
			s, err := mssql.Connect(context.Background(), cfg)
			if err != nil {
				return "", err
			}
			defer s.Close()
			rows, err := s.Query(context.Background(), asked)
			if err != nil {
				return "", err
			}
			return mssql.String(rows[0][0]), nil
		},
		"source": func(cfg mssql.Config) (string, error) {
			s, err := mssql.OpenSession(context.Background(), db, cfg)
			if err != nil {
				return "", err
			}
			defer s.Close()
			rows, err := s.Query(context.Background(), asked)
			if err != nil {
				return "", err
			}
			return mssql.String(rows[0][0]), nil
		},
	}
}

// named is SQL Server 2017, whose certificate names localhost and its
// addresses and is signed by the fixtures' CA, with trust off.
func named(t *testing.T) mssql.Config {
	t.Helper()
	cfg, have := testdb.MSSQL2017("master")
	if !have {
		t.Skipf("needs SQL Server 2017: set %s, or run `make test-integration`", testdb.EnvMSSQL2017Password)
	}
	cfg.TrustServerCertificate = false
	return cfg
}

// Each setting connects as an environment and as a source, and the server
// says whether the session is encrypted: a key that did nothing would show.
func TestEachEncryptionSettingConnects(t *testing.T) {
	t.Parallel()
	testdb.New(t) // makes the database the settings open in
	nameless := environment(t)
	verified := nameless
	verified.TrustServerCertificate = false
	with := func(cfg mssql.Config, change func(*mssql.Config)) mssql.Config {
		change(&cfg)
		return cfg
	}
	presented := testdb.PresentedCertificate(t, nameless)
	ca := testdb.SQLServerTLSFixture("ca.pem")
	connects := ways(t)
	for name, c := range map[string]struct {
		cfg  mssql.Config
		want string
	}{
		"no key":                       {nameless, "TRUE"},
		"mandatory":                    {with(nameless, func(c *mssql.Config) { c.Encrypt = "mandatory" }), "TRUE"},
		"optional":                     {with(nameless, func(c *mssql.Config) { c.Encrypt = "optional" }), "FALSE"},
		"disable":                      {with(verified, func(c *mssql.Config) { c.Encrypt = "disable" }), "FALSE"},
		"tls_min 1.0":                  {with(nameless, func(c *mssql.Config) { c.TLSMin = "1.0" }), "TRUE"},
		"tls_min 1.2":                  {with(nameless, func(c *mssql.Config) { c.TLSMin = "1.2" }), "TRUE"},
		"server_certificate":           {with(verified, func(c *mssql.Config) { c.ServerCertificate = presented }), "TRUE"},
		"server_certificate, optional": {with(verified, func(c *mssql.Config) { c.ServerCertificate, c.Encrypt = presented, "optional" }), "FALSE"},
		"certificate, PEM":             {with(named(t), func(c *mssql.Config) { c.Certificate = ca }), "TRUE"},
		"certificate, DER":             {with(named(t), func(c *mssql.Config) { c.Certificate = testdb.SQLServerTLSFixture("ca.der") }), "TRUE"},
		"certificate, optional":        {with(named(t), func(c *mssql.Config) { c.Certificate, c.Encrypt = ca, "optional" }), "FALSE"},
		"certificate and a host name":  {with(named(t), func(c *mssql.Config) { c.Certificate, c.HostNameInCertificate = ca, "localhost" }), "TRUE"},
		// The driver has another check for a name with a colon, which takes
		// no CA from the file.
		"certificate and an IPv6 address": {with(named(t), func(c *mssql.Config) { c.Certificate, c.HostNameInCertificate = ca, "::1" }), "TRUE"},
	} {
		for way, connect := range connects {
			t.Run(name+", "+way, func(t *testing.T) {
				if got, err := connect(c.cfg); err != nil || got != c.want {
					t.Errorf("encrypt_option %q, error %v; want %s", got, err, c.want)
				}
			})
		}
	}
}

// The connections of a load are encrypted as the setting says. A trigger on
// the table notes what the server says of the session that loads: a load
// fires triggers.
func TestALoadIsEncryptedAsTheSettingSays(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	for name, c := range map[string]struct {
		change func(*mssql.Config)
		want   string
	}{
		"no_key":   {func(*mssql.Config) {}, "TRUE"},
		"optional": {func(c *mssql.Config) { c.Encrypt = "optional" }, "FALSE"},
		"disable":  {func(c *mssql.Config) { c.Encrypt, c.TrustServerCertificate = "disable", false }, "FALSE"},
	} {
		t.Run(name, func(t *testing.T) {
			f.Exec("CREATE TABLE " + f.Table(name) + " (id bigint NOT NULL, v nvarchar(100) NULL)")
			f.Exec("CREATE TABLE " + f.Table(name+"_by") + " (encrypted nvarchar(10) NOT NULL)")
			f.Exec("CREATE TRIGGER " + f.Table(name+"_noted") + " ON " + f.Table(name) + " AFTER INSERT AS INSERT INTO " + f.Table(name+"_by") +
				" SELECT encrypt_option FROM sys.dm_exec_connections WHERE session_id = @@SPID")
			srv, err := mssql.Connect(context.Background(), environment(t, c.change))
			if err != nil {
				t.Fatal(err)
			}
			defer srv.Close()
			const rows = 20000
			n, err := srv.Load(context.Background(), openDuck(t), mssql.Load{Database: testdb.Database(), Schema: f.Schema, Table: name,
				Columns: []string{"id", "v"}, Rows: rows, Connections: 1, Query: "SELECT range AS id, repeat('é', 100) AS v FROM range(20000)"})
			if err != nil || n != rows {
				t.Fatalf("Load: %d rows, %v; want %d", n, err, rows)
			}
			got := fmt.Sprint(f.Query("SELECT COUNT(*), SUM(id), MIN(LEN(v)) FROM "+f.Table(name)), f.Query("SELECT DISTINCT encrypted FROM "+f.Table(name+"_by")))
			if want := "[[20000 199990000 100]] [[" + c.want + "]]"; got != want {
				t.Errorf("the table and its trigger's note hold %s, want %s", got, want)
			}
		})
	}
}

// refusal is a connection that must be refused: what the error holds, and
// what it must not.
type refusal struct {
	cfg   mssql.Config
	holds []string
	not   []string
}

func refused(t *testing.T, cases map[string]refusal) {
	t.Helper()
	for way, connect := range ways(t) {
		for name, c := range cases {
			t.Run(name+", "+way, func(t *testing.T) {
				_, err := connect(c.cfg)
				if err == nil {
					t.Fatal("connected")
				}
				_ = sqlError(t, err)
				for _, want := range append(c.holds, "could not connect to the SQL Server at ") {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("the error does not hold %q: %v", want, err)
					}
				}
				for _, not := range c.not {
					if strings.Contains(err.Error(), not) {
						t.Errorf("the error holds %q: %v", not, err)
					}
				}
			})
		}
	}
}

// A refusal's advice names only what can help under the setting in force.
func TestARefusedCertificateIsAdvisedByTheSettingInForce(t *testing.T) {
	t.Parallel()
	nameless := environment(t, func(c *mssql.Config) { c.TrustServerCertificate = false })
	with := func(cfg mssql.Config, change func(*mssql.Config)) mssql.Config {
		change(&cfg)
		return cfg
	}
	fixture := testdb.SQLServerTLSFixture
	refused(t, map[string]refusal{
		"no usable name": {nameless,
			[]string{"x509:", "server_certificate", "reissued", "trust_server_certificate: true"}, []string{"SSL_CERT_FILE"}},
		"no usable name, with the CA given": {with(nameless, func(c *mssql.Config) { c.Certificate = fixture("ca.pem") }),
			[]string{"x509:", "in place of certificate, set server_certificate", "trust_server_certificate: true"}, []string{"SSL_CERT_FILE"}},
		"unknown issuer": {named(t),
			[]string{"signed by unknown authority", "SSL_CERT_FILE", "or in certificate", "trust_server_certificate: true"}, []string{"host_name_in_certificate"}},
		"unknown issuer, optional": {with(named(t), func(c *mssql.Config) { c.Encrypt = "optional" }),
			[]string{"signed by unknown authority", "SSL_CERT_FILE"}, []string{"host_name_in_certificate"}},
		"a CA that did not sign": {with(named(t), func(c *mssql.Config) { c.Certificate = fixture("other-ca.pem") }),
			[]string{"signed by unknown authority", "the file certificate names holds the CA"}, []string{"SSL_CERT_FILE", "host_name_in_certificate"}},
		"a file with no certificate": {with(named(t), func(c *mssql.Config) { c.Certificate = fixture("empty.pem") }),
			[]string{"signed by unknown authority", "the file certificate names holds the CA"}, []string{"SSL_CERT_FILE"}},
		"another name": {with(named(t), func(c *mssql.Config) {
			c.Certificate, c.HostNameInCertificate = fixture("ca.pem"), "not-the-server.example"
		}),
			[]string{"not not-the-server.example", "host_name_in_certificate"}, []string{"SSL_CERT_FILE"}},
		"a pinned certificate that is not the server's": {with(nameless, func(c *mssql.Config) { c.ServerCertificate = fixture("ca.pem") }),
			[]string{"is not the one server_certificate names"}, []string{"SSL_CERT_FILE", "host_name_in_certificate", "trust_server_certificate"}},
	})
}

// Three refusals share their texts, and are told apart by the setting in
// force. A server that forces encryption is stood in for by one that says it
// does and hangs up.
func TestARefusedHandshakeIsToldByTheSettingInForce(t *testing.T) {
	t.Parallel()
	forcing := forcesEncryption(t)
	noAdviceOnCertificates := []string{"SSL_CERT_FILE", "server_certificate", "host_name_in_certificate"}
	refused(t, map[string]refusal{
		"disable, to a server that forces encryption": {mssql.Config{Host: "127.0.0.1", Port: forcing, User: "u", Password: "pw-of-nobody", Encrypt: "disable"},
			[]string{"encrypt is disable", "set encrypt to mandatory"}, append(noAdviceOnCertificates, "tls_min", "strict")},
		"no key, to the same server": {mssql.Config{Host: "127.0.0.1", Port: forcing, User: "u", Password: "pw-of-nobody"},
			nil, append(noAdviceOnCertificates, "tls_min", "strict", "encrypt is")},
		// The stand-in hangs up on the TLS hello, as SQL Server 2019 does on
		// one whose lowest version is above its own. The real server is not
		// asked: on Linux each such refusal can end a session of anyone's, a
		// load included, up to half a minute later (#282).
		"tls_min above the server's": {mssql.Config{Host: "127.0.0.1", Port: forcing, User: "u", Password: "pw-of-nobody", TLSMin: "1.3"},
			[]string{"tls_min is 1.3"}, append(noAdviceOnCertificates, "encrypt is")},
	})
	if _, have := testdb.MSSQL(""); !have {
		t.Skip("the rest needs SQL Server 2019")
	}
	refused(t, map[string]refusal{
		"strict, to a server without it": {environment(t, func(c *mssql.Config) { c.TrustServerCertificate, c.Encrypt = false, "strict" }),
			[]string{"encrypt is strict", "SQL Server 2022"}, append(noAdviceOnCertificates, "tls_min")},
	})
}

// forcesEncryption is the port of a server that answers a client's first
// packet with "encryption required" and then closes the connection, as a SQL
// Server that forces encryption does to a client that offers none.
func forcesEncryption(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				header := make([]byte, 8)
				if _, err := io.ReadFull(conn, header); err != nil {
					return
				}
				if _, err := io.CopyN(io.Discard, conn, int64(header[2])<<8+int64(header[3])-8); err != nil {
					return
				}
				// A reply packet with one option, ENCRYPTION, at offset 6
				// and one byte long: 3, required.
				_, _ = conn.Write([]byte{4, 1, 0, 15, 0, 0, 1, 0, 1, 0, 6, 0, 1, 0xff, 3})
				// What comes next is the client's TLS hello.
				_, _ = io.ReadFull(conn, header)
			}()
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}

// What is wrong with a certificate file is found when connecting, before
// anything is sent, and said in the project file's own key.
func TestACertificateFileThatCannotBeUsedIsCouldNotConnect(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ca, err := os.ReadFile(testdb.SQLServerTLSFixture("ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.pem")
	at := func(change func(*mssql.Config)) mssql.Config {
		// Nothing listens on port 1: the file is refused before that shows.
		cfg := mssql.Config{Host: "127.0.0.1", Port: 1, User: "u", Password: "pw-of-nobody"}
		change(&cfg)
		return cfg
	}
	refused(t, map[string]refusal{
		"certificate missing":           {at(func(c *mssql.Config) { c.Certificate = missing }), []string{": certificate: ", missing}, nil},
		"server_certificate missing":    {at(func(c *mssql.Config) { c.ServerCertificate = missing }), []string{": server_certificate: ", missing}, nil},
		"certificate of another ending": {at(func(c *mssql.Config) { c.Certificate = write("ca.crt", string(ca)) }), []string{": certificate: ", "ca.crt", ".pem or .der"}, nil},
		"certificate not DER":           {at(func(c *mssql.Config) { c.Certificate = write("text.der", "no") }), []string{": certificate: ", "text.der"}, nil},
		"server_certificate not PEM":    {at(func(c *mssql.Config) { c.ServerCertificate = write("text.pem", "no") }), []string{": server_certificate: ", "text.pem"}, nil},
		"an unknown encrypt":            {at(func(c *mssql.Config) { c.Encrypt = "sometimes" }), []string{`encrypt: "sometimes"`}, nil},
		"an unknown tls_min":            {at(func(c *mssql.Config) { c.TLSMin = "1.4" }), []string{`tls_min: "1.4"`}, nil},
	})
}
