package ftpsource_test

// The ftp driver against the FTP servers of the tests (issue #424): the one
// suite of list-and-fetch cases every file source kind passes, under each
// value of encrypt, and then what is this kind's own: the certificate, the
// login, and the step a failure names. The servers are vsftpd, which refuses
// a data connection that does not resume the control connection's TLS session
// and has no MLSD. Each test skips itself without its server.

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/drivertest"
	"github.com/druarnfield/scoot/internal/ftpsource"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
)

func connect(t *testing.T, cfg ftpsource.Config) *ftpsource.Driver {
	t.Helper()
	driver, err := ftpsource.Connect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { driver.Close() })
	return driver
}

// eachEncrypt runs a test against the server of each value of encrypt.
func eachEncrypt(t *testing.T, test func(t *testing.T, server ftptest.Server)) {
	for _, encrypt := range ftptest.Encryptions {
		t.Run(encrypt, func(t *testing.T) { test(t, ftptest.Find(t, encrypt)) })
	}
}

// seeded is a root of a driver that holds the suite's files.
func seeded(server ftptest.Server) drivertest.Root {
	return func(t *testing.T, files []drivertest.Seed) filesource.Driver {
		var put []ftptest.File
		for _, f := range files {
			put = append(put, ftptest.File(f))
		}
		return connect(t, server.Config(ftptest.Root(t, put...)))
	}
}

func TestAnFTPSourcePassesTheSuiteOfEveryKind(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		drivertest.Run(t, seeded(server), ftptest.ListedToTheMinute)
	})
}

// The same suite against a server that has MLSD, another product: its times
// are to the second.
func TestAnFTPSourceWithMLSDPassesTheSuiteOfEveryKind(t *testing.T) {
	drivertest.Run(t, seeded(ftptest.FindMLSD(t)))
}
