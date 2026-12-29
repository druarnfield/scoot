// Package sftptest puts data files on the SFTP server of the tests
// (compose.yaml) and says how to reach it. Only tests import it.
package sftptest

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/druarnfield/scoot/internal/sftpsource"
	"github.com/druarnfield/scoot/internal/testdb"
)

// User is the server's one user. It may write under Upload and nowhere else.
const (
	User   = "drop"
	Upload = "/upload"
)

// Server is the SFTP server of the tests.
type Server struct {
	Host     string
	Port     int
	Password string
}

// Find is the server, or skips the test when there is none.
func Find(t testing.TB) Server {
	t.Helper()
	host, port, password := testdb.SFTPServer(t)
	return Server{Host: host, Port: port, Password: password}
}

// Address is the server's host and port.
func (s Server) Address() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// Fixture is the text of a fixture of the server: client/id_ed25519, say.
func Fixture(t testing.TB, name string) string {
	t.Helper()
	text, err := os.ReadFile(testdb.SFTPFixture(name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// HostKey is one of the server's host keys as ssh-keyscan prints it without
// the host: kind is ed25519 or rsa.
func HostKey(t testing.TB, kind string) string {
	fields := strings.Fields(Fixture(t, "server/ssh_host_"+kind+"_key.pub"))
	return fields[0] + " " + fields[1]
}

// Config reaches the server as its user, with a private key, its ed25519
// host key pinned, and the root given.
func (s Server) Config(t testing.TB, root string) sftpsource.Config {
	return sftpsource.Config{
		Host: s.Host, Port: s.Port, User: User, Root: root,
		PrivateKey: Fixture(t, "client/id_ed25519"), HostKeys: []string{HostKey(t, "ed25519")},
	}
}

// File is one file to put on the server.
type File struct {
	// Name is the file's name under the root, with / between folders.
	Name    string
	Content []byte
	// Modified is when it is to have been modified; zero leaves it at now.
	Modified time.Time
}

// client opens a session of the tests' own, closed when the test ends.
func (s Server) client(t testing.TB) *sftp.Client {
	t.Helper()
	host, _, _, _, err := ssh.ParseAuthorizedKey([]byte(HostKey(t, "ed25519")))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := ssh.Dial("tcp", s.Address(), &ssh.ClientConfig{
		User: User, Auth: []ssh.AuthMethod{ssh.Password(s.Password)},
		HostKeyCallback: ssh.FixedHostKey(host), HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("the tests could not log in to the SFTP server %s: %v", s.Address(), err)
	}
	client, err := sftp.NewClient(conn)
	if err != nil {
		conn.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		client.Close()
		conn.Close()
	})
	return client
}

// Root makes a folder of the test's own on the server, with the files given
// in it, and returns its path: the root of a source. It is removed when the
// test ends.
func (s Server) Root(t testing.TB, files ...File) string {
	t.Helper()
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	root := path.Join(Upload, "t"+hex.EncodeToString(id))
	client := s.client(t)
	if err := client.Mkdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.RemoveAll(root); err != nil {
			t.Errorf("remove %s from the SFTP server: %v", root, err)
		}
	})
	for _, f := range files {
		s.put(t, client, root, f)
	}
	return root
}

// Put writes one file under a root that Root made, over what is there.
func (s Server) Put(t testing.TB, root string, f File) {
	t.Helper()
	s.put(t, s.client(t), root, f)
}

func (s Server) put(t testing.TB, client *sftp.Client, root string, f File) {
	t.Helper()
	at := path.Join(root, f.Name)
	if err := client.MkdirAll(path.Dir(at)); err != nil {
		t.Fatal(err)
	}
	file, err := client.Create(at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.ReadFrom(bytes.NewReader(f.Content)); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if !f.Modified.IsZero() {
		if err := client.Chtimes(at, f.Modified, f.Modified); err != nil {
			t.Fatal(err)
		}
	}
}

// Link makes a link under a root that Root made, to the name it is to lead
// to, which need not be there.
func (s Server) Link(t testing.TB, root, to, at string) {
	t.Helper()
	if err := s.client(t).Symlink(to, path.Join(root, at)); err != nil {
		t.Fatal(err)
	}
}
