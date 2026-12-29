package sftpsource_test

// The sftp driver against the SFTP server of the tests (issue #421): the one
// suite of list-and-fetch cases every file source kind passes, and then what
// is this kind's own: the login, the host key, and the step a failure names.
// Each test skips itself without the server.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/drivertest"
	"github.com/druarnfield/scoot/internal/sftpsource"
	"github.com/druarnfield/scoot/internal/sftpsource/sftptest"
)

func connect(t *testing.T, cfg sftpsource.Config) *sftpsource.Driver {
	t.Helper()
	driver, err := sftpsource.Connect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { driver.Close() })
	return driver
}

func TestAnSFTPSourcePassesTheSuiteOfEveryKind(t *testing.T) {
	server := sftptest.Find(t)
	drivertest.Run(t, func(t *testing.T, files []drivertest.Seed) filesource.Driver {
		var put []sftptest.File
		for _, f := range files {
			put = append(put, sftptest.File{Name: f.Name, Content: f.Content, Modified: f.Modified})
		}
		return connect(t, server.Config(t, server.Root(t, put...)))
	})
}

// Each way to log in that ADR 0028 names, and each way to check the host
// key, reaches the root.
func TestEachLoginAndEachHostKeyCheckConnects(t *testing.T) {
	server := sftptest.Find(t)
	root := server.Root(t, sftptest.File{Name: "orders.csv", Content: []byte("a\n")})
	keyed := server.Config(t, root)
	for name, change := range map[string]func(*sftpsource.Config){
		"a private key in OpenSSH's form":   func(*sftpsource.Config) {},
		"a private key in the old PEM form": func(c *sftpsource.Config) { c.PrivateKey = sftptest.Fixture(t, "client/id_rsa_pem") },
		"an encrypted private key with its passphrase": func(c *sftpsource.Config) {
			c.PrivateKey, c.Passphrase = sftptest.Fixture(t, "client/id_enc"), sftptest.Fixture(t, "client/id_enc.passphrase")
		},
		"a private key with Windows line ends and space around it": func(c *sftpsource.Config) {
			c.PrivateKey = "\r\n  " + strings.ReplaceAll(strings.TrimSpace(c.PrivateKey), "\n", "\r\n") + "  "
		},
		"a password": func(c *sftpsource.Config) { c.PrivateKey, c.Password = "", server.Password },
		// The server would present its RSA key first, left to the library.
		"the ed25519 host key as ssh-keyscan prints it, host and all": func(c *sftpsource.Config) {
			c.HostKeys = []string{"[" + server.Host + "]:2222 " + sftptest.HostKey(t, "ed25519")}
		},
		"the RSA host key": func(c *sftpsource.Config) { c.HostKeys = []string{sftptest.HostKey(t, "rsa")} },
		"a list of host keys, one of them the server's": func(c *sftpsource.Config) {
			c.HostKeys = []string{strings.TrimSpace(sftptest.Fixture(t, "client/other_host.pub")), sftptest.HostKey(t, "ed25519")}
		},
		"a known_hosts file with the server's ed25519 key alone": func(c *sftpsource.Config) {
			c.HostKeys, c.KnownHosts = nil, knownHosts(t, server, sftptest.HostKey(t, "ed25519"))
		},
		"trust_host_key": func(c *sftpsource.Config) { c.HostKeys, c.TrustHostKey = nil, true },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := keyed
			change(&cfg)
			driver := connect(t, cfg)
			if err := driver.Check(context.Background()); err != nil {
				t.Fatalf("Check: %v", err)
			}
			files, err := driver.List(context.Background(), "", false)
			if err != nil || len(files) != 1 || files[0].Name != "orders.csv" {
				t.Errorf("the listing gave %v and %v, want orders.csv", files, err)
			}
		})
	}
}

// A failure says which step failed, and what an author can do about it.
func TestAFailureToConnectNamesItsStep(t *testing.T) {
	server := sftptest.Find(t)
	root := server.Root(t, sftptest.File{Name: "orders.csv", Content: []byte("a\n")})
	other := strings.TrimSpace(sftptest.Fixture(t, "client/other_host.pub"))
	key := sftptest.Fixture(t, "client/id_ed25519")
	for _, c := range []struct {
		name    string
		change  func(*sftpsource.Config)
		part    sftpsource.Part
		refused bool
		says    []string
	}{
		{"a port nothing listens on", func(c *sftpsource.Config) { c.Port = 1 }, sftpsource.PartReach, false,
			[]string{"could not reach " + server.Host + ":1", "connection refused"}},
		{"a host key that is not the server's", func(c *sftpsource.Config) { c.HostKeys = []string{other} }, sftpsource.PartHostKey, false,
			// The key the server presented, whole, and its type.
			[]string{"is not the key given as host_key", "the server presented " + sftptest.HostKey(t, "ed25519") + ",", "a key of type ssh-ed25519"}},
		{"a known_hosts file with another key for the server", func(c *sftpsource.Config) {
			c.HostKeys, c.KnownHosts = nil, knownHosts(t, server, other)
		}, sftpsource.PartHostKey, false, []string{"is not the one", "the server presented " + sftptest.HostKey(t, "ed25519") + ",", "a key of type ssh-ed25519"}},
		{"a known_hosts file without the server", func(c *sftpsource.Config) {
			c.HostKeys, c.KnownHosts = nil, knownHosts(t, sftptest.Server{Host: "other.example", Port: 22}, other)
		}, sftpsource.PartHostKey, false, []string{"has no key for"}},
		{"a host key that is no key", func(c *sftpsource.Config) { c.HostKeys = []string{"ssh-ed25519 not-a-key"} }, sftpsource.PartHostKey, false,
			[]string{`host_key: "ssh-ed25519 not-a-key" cannot be read`}},
		{"a password that is wrong", func(c *sftpsource.Config) { c.PrivateKey, c.Password = "", "Not-the-password" }, sftpsource.PartLogin, true,
			[]string{"refused the login of drop with its password"}},
		{"a private key the server does not know", func(c *sftpsource.Config) { c.PrivateKey = sftptest.Fixture(t, "client/id_stranger") }, sftpsource.PartLogin, true,
			[]string{"refused the login of drop with its private key"}},
		{"a user the server does not know", func(c *sftpsource.Config) { c.User = "nobody-here" }, sftpsource.PartLogin, true,
			[]string{"refused the login of nobody-here"}},
		// A private key flattened to one line, as a secret store may leave it.
		{"a private key whose line breaks became spaces", func(c *sftpsource.Config) { c.PrivateKey = strings.ReplaceAll(strings.TrimSpace(key), "\n", " ") }, sftpsource.PartLogin, false,
			[]string{"private_key: the key's line breaks were lost"}},
		{`a private key whose line breaks became \n`, func(c *sftpsource.Config) { c.PrivateKey = strings.ReplaceAll(strings.TrimSpace(key), "\n", `\n`) }, sftpsource.PartLogin, false,
			[]string{"private_key: the key's line breaks were lost"}},
		{"an encrypted private key with no passphrase", func(c *sftpsource.Config) { c.PrivateKey = sftptest.Fixture(t, "client/id_enc") }, sftpsource.PartLogin, false,
			[]string{"private_key: the key is encrypted", "private_key_passphrase"}},
		{"an encrypted private key with another passphrase", func(c *sftpsource.Config) {
			c.PrivateKey, c.Passphrase = sftptest.Fixture(t, "client/id_enc"), "Not-the-passphrase"
		}, sftpsource.PartLogin, false, []string{"private_key_passphrase: it is not the passphrase"}},
		{"a path where the private key's text belongs", func(c *sftpsource.Config) { c.PrivateKey = "/run/secrets/drop_key" }, sftpsource.PartLogin, false,
			[]string{"private_key: the variable does not hold a private key", "not the path of its file"}},
		{"a root that is not there", func(c *sftpsource.Config) { c.Root = root + "/gone" }, sftpsource.PartRoot, false,
			[]string{"the root " + root + "/gone does not exist"}},
		{"a root that is a file", func(c *sftpsource.Config) { c.Root = root + "/orders.csv" }, sftpsource.PartRoot, false,
			[]string{"the root " + root + "/orders.csv is not a folder"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := server.Config(t, root)
			c.change(&cfg)
			driver, err := sftpsource.Connect(context.Background(), cfg)
			if err == nil {
				defer driver.Close()
				err = driver.Check(context.Background())
			}
			var failed *sftpsource.Error
			if !errors.As(err, &failed) {
				t.Fatalf("got %v, want a failure of the step %q", err, c.part)
			}
			if failed.Part != c.part || failed.Refused != c.refused {
				t.Errorf("the failure is of the step %q, refused %v: want %q, refused %v\n  %v", failed.Part, failed.Refused, c.part, c.refused, err)
			}
			for _, want := range c.says {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the failure lacks %q:\n  %v", want, err)
				}
			}
			// Nothing of a secret is in what an author is shown, nor in the
			// library's own words under it.
			for said := error(failed); said != nil; said = errors.Unwrap(said) {
				for _, secret := range strings.Fields(cfg.PrivateKey + " " + cfg.Password + " " + cfg.Passphrase) {
					if len(secret) >= 6 && !strings.HasPrefix(secret, "-----") && !strings.HasSuffix(secret, "-----") && secret != "OPENSSH" && secret != "PRIVATE" &&
						strings.Contains(said.Error(), secret) {
						t.Errorf("the failure holds %q, which is of a secret:\n  %v", secret, said)
					}
				}
			}
		})
	}
}

// A link to a file is the file; one that leads nowhere, or to a folder, is
// not listed.
func TestAnSFTPListingFollowsALinkToAFileAndNoOther(t *testing.T) {
	server := sftptest.Find(t)
	root := server.Root(t, sftptest.File{Name: "2026/orders.csv", Content: []byte("a\n1\n")})
	server.Link(t, root, root+"/2026/orders.csv", "latest.csv")
	server.Link(t, root, root+"/gone.csv", "broken.csv")
	server.Link(t, root, root+"/2026", "this-year")
	files, err := connect(t, server.Config(t, root)).List(context.Background(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	if got, want := strings.Join(names, " "), "2026/orders.csv latest.csv"; got != want {
		t.Errorf("the listing is %s, want %s", got, want)
	}
	if files[1].Size != 4 {
		t.Errorf("the link is listed with %d bytes, want the 4 of the file it leads to", files[1].Size)
	}
}
