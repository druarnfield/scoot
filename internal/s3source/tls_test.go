package s3source_test

// The certificate keys over HTTPS, with ADR 0017's meanings (issue #423):
// certificate is a CA file that replaces the system's, host_name_in_certificate
// the name the certificate must hold, trust_server_certificate checks nothing,
// and tls_min is the lowest version taken. The store presents a certificate
// that names localhost, 127.0.0.1 and ::1, signed by the tests' CA. And the
// step a failure names, for doctor.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/s3source"
	"github.com/druarnfield/scoot/internal/s3source/s3test"
	"github.com/druarnfield/scoot/internal/testdb"
)

func TestTheCertificateKeysOverHTTPS(t *testing.T) {
	store := s3test.FindTLS(t)
	root := store.Root(t, s3test.File{Name: "orders.csv", Content: []byte("id\n1\n")})
	for name, tc := range map[string]struct {
		change func(*s3source.Config)
		// fails is empty when the source is reached, or what the failure
		// says, of the step given.
		part  s3source.Part
		fails string
	}{
		"the CA that signed it, as PEM": {change: func(*s3source.Config) {}},
		"the CA that signed it, as DER": {change: func(c *s3source.Config) { c.Certificate = testdb.SQLServerTLSFixture("ca.der") }},
		"no CA file, so the system's CAs": {
			change: func(c *s3source.Config) { c.Certificate = "" },
			part:   s3source.PartCertificate, fails: "signed by no authority among the system's CAs; give the CA that signed it as certificate"},
		"a CA that did not sign it": {
			change: func(c *s3source.Config) { c.Certificate = testdb.SQLServerTLSFixture("other-ca.pem") },
			part:   s3source.PartCertificate, fails: "signed by no authority among the CA file"},
		"a CA file that holds no certificate": {
			change: func(c *s3source.Config) { c.Certificate = testdb.SQLServerTLSFixture("empty.pem") },
			part:   s3source.PartCertificate, fails: "holds no certificate"},
		"a CA file that is not there": {
			change: func(c *s3source.Config) { c.Certificate = testdb.SQLServerTLSFixture("missing.pem") },
			part:   s3source.PartCertificate, fails: "could not be read"},
		"a certificate that is not checked": {
			change: func(c *s3source.Config) { c.Certificate, c.TrustServerCertificate = "", true }},
		"a name the certificate holds, for a host it does not name": {
			change: func(c *s3source.Config) { c.HostNameInCertificate = "localhost" }},
		"a name the certificate does not hold": {
			change: func(c *s3source.Config) { c.HostNameInCertificate = "store.example" },
			part:   s3source.PartCertificate, fails: "does not name store.example: it names localhost, 127.0.0.1, ::1; give the name it holds as host_name_in_certificate"},
		"TLS 1.3 at the least": {change: func(c *s3source.Config) { c.TLSMin = "1.3" }},
		"TLS 1.0 at the least": {change: func(c *s3source.Config) { c.TLSMin = "1.0" }},
		"HTTP asked of a store that speaks HTTPS": {
			change: func(c *s3source.Config) { c.Endpoint = strings.Replace(c.Endpoint, "https://", "http://", 1) },
			part:   s3source.PartRoot},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := store.Config(root)
			tc.change(&cfg)
			driver, err := s3source.Connect(context.Background(), cfg)
			if err == nil {
				defer driver.Close()
				err = driver.Check(context.Background())
			}
			if tc.part == "" {
				if err != nil {
					t.Fatalf("got %v, want the source reached", err)
				}
				var got bytes.Buffer
				if err := driver.Fetch(context.Background(), "orders.csv", &got); err != nil || got.String() != "id\n1\n" {
					t.Errorf("a fetch gave %q and %v", got.String(), err)
				}
				return
			}
			var failed *s3source.Error
			if !errors.As(err, &failed) || failed.Part != tc.part || !strings.Contains(err.Error(), tc.fails) {
				t.Errorf("got %v, want a failure to %s that says %q", err, tc.part, tc.fails)
			}
		})
	}
}

func TestHTTPSAskedOfAStoreThatSpeaksHTTP(t *testing.T) {
	store := s3test.Find(t)
	cfg := store.Config(store.Root(t))
	cfg.Endpoint = strings.Replace(cfg.Endpoint, "http://", "https://", 1)
	err := connect(t, cfg).Check(context.Background())
	var failed *s3source.Error
	if !errors.As(err, &failed) || failed.Part != s3source.PartReach || !strings.Contains(err.Error(), "not with TLS: an endpoint that is not encrypted is written http://") {
		t.Errorf("got %v, want a failure to reach the store that says it did not answer with TLS", err)
	}
}

func TestAFailureSaysWhichStepFailed(t *testing.T) {
	store := s3test.Find(t)
	root := store.Root(t, s3test.File{Name: "orders.csv", Content: []byte("id\n")})
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := closed.Addr().String()
	closed.Close()
	for name, tc := range map[string]struct {
		change func(*s3source.Config)
		part   s3source.Part
		says   string
	}{
		"a port nothing listens on": {
			func(c *s3source.Config) { c.Endpoint = "http://" + nobody }, s3source.PartReach, "http://" + nobody + " could not be reached: "},
		"a host name that is none": {
			func(c *s3source.Config) { c.Endpoint = "http://store.invalid:7070" }, s3source.PartReach, "the name store.invalid could not be looked up"},
		"a bucket the store does not have": {
			func(c *s3source.Config) { c.Bucket = "scoot-test-no-such-bucket" }, s3source.PartRoot, "has no bucket scoot-test-no-such-bucket"},
		"a wrong secret": {
			func(c *s3source.Config) { c.SecretAccessKey = "not-the-secret" }, s3source.PartKey, "refused the access key " + testdb.S3KeyID},
		"a region the store does not sign for": {
			func(c *s3source.Config) { c.Region = "nowhere-9" }, s3source.PartRegion, "refused a request signed for the region nowhere-9"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := store.Config(root)
			tc.change(&cfg)
			err := within(t, 20*time.Second, "Check", func() error { return connect(t, cfg).Check(context.Background()) })
			var failed *s3source.Error
			if !errors.As(err, &failed) || failed.Part != tc.part || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("got %v, want a failure to %s that says %q", err, tc.part, tc.says)
			}
			if strings.Contains(fmt.Sprint(err), store.Secret) || strings.Contains(fmt.Sprint(err), "not-the-secret") {
				t.Errorf("the failure holds the secret: %v", err)
			}
		})
	}
}

// path_style is never guessed. A store that takes the bucket in the URL's
// path is not reached with path_style: false, which asks for the bucket at
// a host name of its own; the endpoint is given by a host name, since by an
// IP address the SDK asks by the path whatever it is told.
func TestPathStyleFalseFailsAgainstAStoreThatNeedsTrue(t *testing.T) {
	store := s3test.Find(t)
	root := store.Root(t, s3test.File{Name: "orders.csv", Content: []byte("id\n")})
	named := store.Config(root)
	named.Endpoint = fmt.Sprintf("http://localhost:%d", store.Port)
	if err := connect(t, named).Check(context.Background()); err != nil {
		t.Fatalf("with path_style: true, by the name localhost: %v", err)
	}
	named.PathStyle = false
	err := within(t, 20*time.Second, "Check", func() error { return connect(t, named).Check(context.Background()) })
	var failed *s3source.Error
	if !errors.As(err, &failed) {
		t.Fatalf("with path_style: false, got %v, want a failure", err)
	}
	if want := "path_style is false, so the bucket was asked for at the host " + s3test.Bucket + ".localhost: a store that takes the bucket in the URL's path needs path_style: true"; !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want it to say %q", err, want)
	}
	if _, err := connect(t, named).List(context.Background(), "", false); err == nil {
		t.Error("a listing with path_style: false gave no error")
	}
}
