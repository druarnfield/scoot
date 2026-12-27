// Package ftptest puts data files on the FTP servers of the tests
// (compose.yaml) and says how to reach each. Beside them it has a server of
// its own, in the test's process, for the answers a container cannot be made
// to give. Only tests import it.
package ftptest

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/ftpsource"
	"github.com/druarnfield/scoot/internal/testdb"
)

// User is the one user of each server.
const User = "drop"

// Server is one FTP server of the tests.
type Server struct {
	Host     string
	Port     int
	Password string
	// Encrypt is how it is reached: explicit, implicit or disable.
	Encrypt string
}

// Encryptions are the values of encrypt, each of which has a server.
var Encryptions = []string{ftpsource.Explicit, ftpsource.Implicit, ftpsource.Disable}

// Find is the server of one of them, or skips the test when there is none.
func Find(t testing.TB, encrypt string) Server {
	t.Helper()
	host, port, password := testdb.FTPServer(t, map[string]string{
		ftpsource.Explicit: testdb.EnvFTPPort, ftpsource.Implicit: testdb.EnvFTPImplicitPort, ftpsource.Disable: testdb.EnvFTPPlainPort,
	}[encrypt])
	return Server{Host: host, Port: port, Password: password, Encrypt: encrypt}
}

// FindMLSD is the opt-in server that has MLSD, or skips the test when there
// is none.
func FindMLSD(t testing.TB) Server {
	t.Helper()
	host, port, password := testdb.FTPServer(t, testdb.EnvFTPMLSDPort)
	return Server{Host: host, Port: port, Password: password, Encrypt: ftpsource.Explicit}
}

// Address is the server's host and port.
func (s Server) Address() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// CA is the file of the CA that signed the servers' certificate.
func CA() string { return testdb.SQLServerTLSFixture("ca.pem") }

// Config reaches the server as its user, its certificate checked against the
// tests' CA, with the root given.
func (s Server) Config(root string) ftpsource.Config {
	cfg := ftpsource.Config{Host: s.Host, Port: s.Port, User: User, Password: s.Password, Root: root, Encrypt: s.Encrypt}
	if s.Encrypt != ftpsource.Disable {
		cfg.Certificate = CA()
	}
	return cfg
}

// File is one file to put on the server.
type File struct {
	// Name is the file's name under the root, with / between folders.
	Name    string
	Content []byte
	// Modified is when it is to have been modified; zero leaves it at now.
	Modified time.Time
}

// Root makes a folder of the test's own in the folder the servers mount, with
// the files given in it, and returns the root of a source on it, which is
// written from the login's own folder. It is removed when the test ends.
func Root(t testing.TB, files ...File) string {
	t.Helper()
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	name := "t" + hex.EncodeToString(id)
	folder(t, filepath.Join(testdb.FTPFiles(t), name))
	t.Cleanup(func() {
		if err := os.RemoveAll(filepath.Join(testdb.FTPFiles(t), name)); err != nil {
			t.Errorf("remove %s from the FTP servers' folder: %v", name, err)
		}
	})
	root := path.Join("files", name)
	for _, f := range files {
		Put(t, root, f)
	}
	return root
}

// folder makes a folder the servers' user can read, whatever this process's
// umask.
func folder(t testing.TB, at string) {
	t.Helper()
	if err := os.MkdirAll(at, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(at, 0o755); err != nil {
		t.Fatal(err)
	}
}

// Local is where a file of a root that Root made is on this machine.
func Local(t testing.TB, root, name string) string {
	t.Helper()
	return filepath.Join(testdb.FTPFiles(t), path.Base(root), filepath.FromSlash(name))
}

// Put writes one file under a root that Root made, over what is there.
func Put(t testing.TB, root string, f File) {
	t.Helper()
	for at := path.Dir(f.Name); at != "."; at = path.Dir(at) {
		defer folder(t, Local(t, root, at))
	}
	at := Local(t, root, f.Name)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, f.Content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(at, 0o644); err != nil {
		t.Fatal(err)
	}
	if !f.Modified.IsZero() {
		if err := os.Chtimes(at, f.Modified, f.Modified); err != nil {
			t.Fatal(err)
		}
	}
}

// ListedToTheMinute says a time is what a server without MLSD lists of a
// file: the minute of it, or for one half a year old the day.
func ListedToTheMinute(listed, modified time.Time) bool {
	return listed.Equal(modified.Truncate(time.Minute)) || listed.Equal(modified.Truncate(24*time.Hour))
}
