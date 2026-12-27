package sftpsource_test

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/druarnfield/scoot/internal/sftpsource/sftptest"
)

// knownHosts writes a known_hosts file that gives the server one key, a
// public key as ssh-keyscan prints it without the host.
func knownHosts(t *testing.T, server sftptest.Server, key string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Normalize(server.Address()) + " " + key + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
