package ftpsource_test

// Connecting to an FTP server (issue #424): the certificate, the login, and
// the step a failure names with what an author can do about it.

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/ftpsource"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
	"github.com/druarnfield/scoot/internal/testdb"
)

func ordersRoot(t *testing.T) string {
	return ftptest.Root(t, ftptest.File{Name: "orders.csv", Content: []byte("a\n1\n")})
}

// listsAndFetches holds that a source works end to end: each listing and
// each fetch is a data connection of its own.
func listsAndFetches(t *testing.T, cfg ftpsource.Config) {
	t.Helper()
	driver := connect(t, cfg)
	if err := driver.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}
	files, err := driver.List(context.Background(), "", false)
	if err != nil || len(files) != 1 || files[0].Name != "orders.csv" {
		t.Errorf("the listing gave %v and %v, want orders.csv", files, err)
	}
	var got strings.Builder
	if err := driver.Fetch(context.Background(), "orders.csv", &got); err != nil || got.String() != "a\n1\n" {
		t.Errorf("the fetch gave %q and %v", got.String(), err)
	}
}

// The four certificate keys, under explicit and implicit TLS, against
// servers that refuse a data connection which does not resume the control
// connection's session.
func TestEachCertificateKeyConnectsListsAndFetches(t *testing.T) {
	for name, change := range map[string]func(*ftpsource.Config){
		"a CA file":                                      func(*ftpsource.Config) {},
		"a CA file in DER form":                          func(c *ftpsource.Config) { c.Certificate = testdb.SQLServerTLSFixture("ca.der") },
		"trust_server_certificate and no CA":             func(c *ftpsource.Config) { c.Certificate, c.TrustServerCertificate = "", true },
		"host_name_in_certificate for another host name": func(c *ftpsource.Config) { c.Host, c.HostNameInCertificate = "127.0.0.2", "localhost" },
		"tls_min 1.3":                                    func(c *ftpsource.Config) { c.TLSMin = "1.3" },
		"tls_min 1.2":                                    func(c *ftpsource.Config) { c.TLSMin = "1.2" },
	} {
		for _, encrypt := range []string{ftpsource.Explicit, ftpsource.Implicit} {
			t.Run(name+"/"+encrypt, func(t *testing.T) {
				cfg := ftptest.Find(t, encrypt).Config(ordersRoot(t))
				change(&cfg)
				if cfg.Host == "127.0.0.2" {
					// The server is on 127.0.0.1 alone; its certificate does
					// not name the address scoot is given.
					ftpsource.Redirect(t, func(address string) string { return strings.Replace(address, "127.0.0.2:", "127.0.0.1:", 1) })
				}
				listsAndFetches(t, cfg)
			})
		}
	}
}

func TestARootFromTheTopOfTheServerAndOneFromTheLoginsFolder(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		root := ordersRoot(t)
		listsAndFetches(t, server.Config(root))
		listsAndFetches(t, server.Config("/ftp/drop/"+root+"/"))
	})
}

// A failure says which step failed, and what an author can do about it.
func TestAFailureToConnectNamesItsStep(t *testing.T) {
	explicit, implicit, disable := ftpsource.Explicit, ftpsource.Implicit, ftpsource.Disable
	port := func(encrypt string) func(t *testing.T, c *ftpsource.Config) {
		return func(t *testing.T, c *ftpsource.Config) { c.Port = ftptest.Find(t, encrypt).Port }
	}
	for name, c := range map[string]struct {
		encrypt string
		change  func(t *testing.T, c *ftpsource.Config)
		part    ftpsource.Part
		refused bool
		says    []string
	}{
		"a port nothing listens on": {explicit, func(_ *testing.T, c *ftpsource.Config) { c.Port = 1 }, ftpsource.PartReach, false,
			[]string{"could not reach 127.0.0.1:1: ", "refused"}},
		"a host that is not there": {disable, func(_ *testing.T, c *ftpsource.Config) { c.Host = "drop.invalid" }, ftpsource.PartReach, false,
			[]string{"could not reach drop.invalid:", "the name drop.invalid could not be looked up"}},
		// The spec's case: a server with TLS off answers with a bare 530.
		"explicit TLS asked of a server with none": {explicit, port(disable), ftpsource.PartEncrypt, false,
			[]string{"refused AUTH TLS", `the server says "530 Please login with USER and PASS."`, "encrypt: implicit", "encrypt: disable"}},
		"implicit TLS asked of a server that greets in the clear": {implicit, port(explicit), ftpsource.PartEncrypt, false,
			[]string{"the TLS handshake with", "the server does not start with TLS: give encrypt: explicit"}},
		"a certificate of a CA the machine does not know": {explicit, func(_ *testing.T, c *ftpsource.Config) { c.Certificate = "" }, ftpsource.PartCertificate, false,
			[]string{"the certificate of", "unknown authority", "in certificate", "trust_server_certificate: true"}},
		"a certificate of a CA that is not the one given": {implicit, func(_ *testing.T, c *ftpsource.Config) { c.Certificate = testdb.SQLServerTLSFixture("other-ca.pem") }, ftpsource.PartCertificate, false,
			[]string{"unknown authority", "check that the file certificate names holds the CA"}},
		"a certificate for another name": {explicit, func(_ *testing.T, c *ftpsource.Config) { c.HostNameInCertificate = "drop.example" }, ftpsource.PartCertificate, false,
			[]string{"certificate is valid for localhost, not drop.example", "set host_name_in_certificate"}},
		"a CA file that is not there": {explicit, func(t *testing.T, c *ftpsource.Config) { c.Certificate = filepath.Join(t.TempDir(), "gone.pem") }, ftpsource.PartCertificate, false,
			[]string{"certificate: ", "gone.pem cannot be read"}},
		"a CA file with no certificate": {explicit, func(_ *testing.T, c *ftpsource.Config) { c.Certificate = testdb.SQLServerTLSFixture("empty.pem") }, ftpsource.PartCertificate, false,
			[]string{"empty.pem holds no certificate in PEM form"}},
		"a CA file that is no DER": {explicit, func(t *testing.T, c *ftpsource.Config) {
			c.Certificate = filepath.Join(t.TempDir(), "ca.der")
			if err := os.WriteFile(c.Certificate, []byte("no certificate"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, ftpsource.PartCertificate, false, []string{"ca.der is not a certificate in DER form"}},
		"a password that is wrong": {explicit, func(_ *testing.T, c *ftpsource.Config) { c.Password = "Not-the-password" }, ftpsource.PartLogin, true,
			[]string{"refused the login of drop with its password", `the server says "530 Login incorrect."`}},
		"a password that is wrong, in the clear": {disable, func(_ *testing.T, c *ftpsource.Config) { c.Password = "Not-the-password" }, ftpsource.PartLogin, true,
			[]string{"refused the login of drop with its password"}},
		"a password with a line break": {explicit, func(_ *testing.T, c *ftpsource.Config) { c.Password += "\n" }, ftpsource.PartLogin, false,
			[]string{"password: its value holds a line break"}},
		"no TLS at a server that asks for it": {disable, port(explicit), ftpsource.PartLogin, true,
			[]string{"refused the login of drop", "must use encryption", "the source has encrypt: disable"}},
		"a root that is not there": {explicit, func(_ *testing.T, c *ftpsource.Config) { c.Root += "/gone" }, ftpsource.PartRoot, false,
			[]string{"/gone cannot be listed", "it does not exist on 127.0.0.1, is not a folder, or drop may not read it"}},
		"a root that is a file": {implicit, func(_ *testing.T, c *ftpsource.Config) { c.Root += "/orders.csv" }, ftpsource.PartRoot, false,
			[]string{"/orders.csv cannot be listed"}},
	} {
		t.Run(name, func(t *testing.T) {
			server := ftptest.Find(t, c.encrypt)
			cfg := server.Config(ordersRoot(t))
			c.change(t, &cfg)
			fails(t, cfg, c.part, c.refused, c.says...)
		})
	}
}

// fails holds a source to a failure of one step. No secret is in what an
// author is shown, nor in the library's own words under it.
func fails(t *testing.T, cfg ftpsource.Config, part ftpsource.Part, refused bool, says ...string) {
	t.Helper()
	driver, err := ftpsource.Connect(context.Background(), cfg)
	if err == nil {
		defer driver.Close()
		err = driver.Check(context.Background())
	}
	var failed *ftpsource.Error
	if !errors.As(err, &failed) {
		t.Fatalf("got %v, want a failure of the step %q", err, part)
	}
	if failed.Part != part || failed.Refused != refused {
		t.Errorf("the failure is of the step %q, refused %v: want %q, refused %v\n  %v", failed.Part, failed.Refused, part, refused, err)
	}
	for _, want := range says {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure lacks %q:\n  %v", want, err)
		}
	}
	for said := error(failed); said != nil; said = errors.Unwrap(said) {
		if secret := strings.TrimSpace(cfg.Password); strings.Contains(said.Error(), secret) {
			t.Errorf("the failure holds the password:\n  %v", said)
		}
	}
}

// A no that is of now, and not of the password, is no refused login: asking
// again may do.
func TestAServerThatTakesNoConnectionNowHasRefusedNoLogin(t *testing.T) {
	answer := func(to, reply string) func(string, string) (string, bool) {
		return func(command, _ string) (string, bool) { return reply, command == to }
	}
	for name, c := range map[string]struct {
		fake    *ftptest.Fake
		part    ftpsource.Part
		refused bool
		says    string
	}{
		"too many connections, in its greeting":  {&ftptest.Fake{Greeting: "421 There are too many connected users."}, ftpsource.PartReach, false, "takes no connection: the server says \"421 There are too many connected users."},
		"a greeting that is a refusal":           {&ftptest.Fake{Greeting: "500 OOPS: vsftpd: refusing to run"}, ftpsource.PartReach, false, "takes no connection: the server says \"500 OOPS"},
		"too many connections, at the user":      {&ftptest.Fake{Answer: answer("USER", "421 Too many users.")}, ftpsource.PartLogin, false, "takes no login of drop now: the server says \"421 Too many users."},
		"a login server that is away":            {&ftptest.Fake{Answer: answer("PASS", "451 Try again later.")}, ftpsource.PartLogin, false, "takes no login of drop now: the server says \"451 Try again later."},
		"a password that is wrong, said as 430":  {&ftptest.Fake{Answer: answer("PASS", "430 Invalid username or password")}, ftpsource.PartLogin, true, "430 Invalid"},
		"an account it asks for beside the user": {&ftptest.Fake{Answer: answer("PASS", "332 Need account for login.")}, ftpsource.PartLogin, true, "332 Need account"},
		"a binary transfer it does not do":       {&ftptest.Fake{Answer: answer("TYPE", "504 Not that type.")}, ftpsource.PartLogin, false, "504 Not that type."},
	} {
		t.Run(name, func(t *testing.T) { fails(t, c.fake.Serve(t).Config("."), c.part, c.refused, c.says) })
	}
	t.Run("something that is no FTP server", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				_, _ = conn.Write([]byte("SSH-2.0-OpenSSH_10.6\r\n"))
				conn.Close()
			}
		}()
		cfg := ftptest.Server{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Password: "Some-password", Encrypt: ftpsource.Disable}.Config(".")
		fails(t, cfg, ftpsource.PartReach, false, "answered, and not as an FTP server")
	})
}

// A server that expects TLS from the first byte says nothing to one that
// waits for its greeting.
func TestAServerThatSaysNothingBeforeTLSIsNamed(t *testing.T) {
	server := ftptest.Find(t, ftpsource.Implicit)
	ftpsource.Limits(t, 500*time.Millisecond, time.Minute, time.Second)
	cfg := server.Config(".")
	cfg.Encrypt = ftpsource.Explicit
	fails(t, cfg, ftpsource.PartReach, false, "did not answer within 500ms", "encrypt: implicit")
}
