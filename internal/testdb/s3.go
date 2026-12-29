package testdb

import "testing"

// The S3-compatible store of the tests (compose.yaml, services s3 and
// s3-tls): a file source of type s3. An unset port means the store is not
// there, and its tests skip. Its region and its key's id are fixed in
// compose.yaml and made up; its secret is the containers' password.
const (
	EnvS3Host    = "SCOOT_TEST_S3_HOST"
	EnvS3Port    = "SCOOT_TEST_S3_PORT"
	EnvS3TLSPort = "SCOOT_TEST_S3_TLS_PORT"
	EnvS3Secret  = "SCOOT_TEST_S3_SECRET"

	// S3Region is the one region the store signs for: a request signed for
	// another is refused.
	S3Region = "scoot-test-1"
	// S3KeyID is the id of the store's one access key.
	S3KeyID = "scoot-test-key"
)

// S3Store is where the store listens, over HTTP and over HTTPS, and the
// secret of its access key. It skips the test when no variable names the
// port, as SFTPServer does: the dev servers and the Windows runner have no
// such store. Over HTTPS it presents the certificate of SQLServerTLSFixture,
// which names localhost, 127.0.0.1 and ::1.
func S3Store(t testing.TB) (host string, port, tlsPort int, secret string) {
	t.Helper()
	port, tlsPort = envInt(EnvS3Port, 0), envInt(EnvS3TLSPort, 0)
	if port == 0 || tlsPort == 0 {
		t.Skipf("%s and %s are not both set: no S3-compatible store to test against (make databases starts one)", EnvS3Port, EnvS3TLSPort)
	}
	return env(EnvS3Host, "127.0.0.1"), port, tlsPort, env(EnvS3Secret, "Scoot-test-0nly")
}
