package ftpsource

import (
	"cmp"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// versions are the values of tls_min.
var versions = map[string]uint16{"1.0": tls.VersionTLS10, "1.1": tls.VersionTLS11, "1.2": tls.VersionTLS12, "1.3": tls.VersionTLS13}

// tlsConfig is the TLS configuration of every connection to the server, or
// nil under Disable. secured is called at the end of each handshake's checks.
//
// A server may refuse a data connection that does not resume the control
// connection's TLS session. For that to be found, the two must share a
// session cache, and look it up under one name: Go goes by the server name,
// and with none by the address, whose port is another for each data
// connection. So both are always set, whatever is checked (ADR 0028).
func (c Config) tlsConfig(secured func()) (*tls.Config, error) {
	if c.Encrypt == Disable {
		return nil, nil
	}
	out := &tls.Config{
		ServerName:         cmp.Or(c.HostNameInCertificate, c.Host),
		ClientSessionCache: tls.NewLRUClientSessionCache(0),
		// The author's own trust_server_certificate: true.
		InsecureSkipVerify: c.TrustServerCertificate,
		VerifyConnection:   func(tls.ConnectionState) error { secured(); return nil },
	}
	if c.TLSMin != "" {
		version, known := versions[c.TLSMin]
		if !known {
			return nil, failed(PartEncrypt, nil, "tls_min: %q is not a version scoot knows", c.TLSMin)
		}
		out.MinVersion = version
	}
	if c.Certificate != "" {
		pool, err := certificates(c.Certificate)
		if err != nil {
			return nil, failed(PartCertificate, err, "certificate: %s", err)
		}
		out.RootCAs = pool
	}
	return out, nil
}

// certificates are those of a CA file, by the ending of its name: PEM, or one
// certificate in DER.
func certificates(file string) (*x509.CertPool, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		var in *fs.PathError
		if errors.As(err, &in) {
			err = in.Err
		}
		return nil, fmt.Errorf("%s cannot be read: %w", file, err)
	}
	pool := x509.NewCertPool()
	if strings.EqualFold(filepath.Ext(file), ".der") {
		one, err := x509.ParseCertificate(data)
		if err != nil {
			return nil, fmt.Errorf("%s is not a certificate in DER form: %w", file, err)
		}
		pool.AddCert(one)
		return pool, nil
	}
	if !pool.AppendCertsFromPEM(data) {
		return nil, fmt.Errorf("%s holds no certificate in PEM form", file)
	}
	return pool, nil
}

// certificateRefused says an error is the server's certificate failing its
// check.
func certificateRefused(err error) bool {
	var refused *tls.CertificateVerificationError
	return errors.As(err, &refused)
}

// certificateReason is why the certificate was refused, in Go's words, and
// what an author can do about it in the source file's own keys.
func (c Config) certificateReason(err error) string {
	var refused *tls.CertificateVerificationError
	if errors.As(err, &refused) {
		err = refused.Err
	}
	const trust = "trust_server_certificate: true checks no certificate"
	var unknown x509.UnknownAuthorityError
	var name x509.HostnameError
	switch {
	case errors.As(err, &unknown) && c.Certificate != "":
		return fmt.Sprintf("%s; check that the file certificate names holds the CA that issued it; %s", err, trust)
	case errors.As(err, &unknown):
		return fmt.Sprintf("%s; give the CA that issued it, as a file, in certificate; %s", err, trust)
	case errors.As(err, &name):
		return fmt.Sprintf("%s; set host_name_in_certificate to a name it was issued for; %s", err, trust)
	}
	return err.Error()
}

// handshakeAdvice is what may be behind a handshake that failed: a server
// that greets in the clear was not one of implicit TLS.
func (c Config) handshakeAdvice(err error) string {
	var record tls.RecordHeaderError
	if c.Encrypt == Implicit && errors.As(err, &record) {
		return "; the server does not start with TLS: give encrypt: explicit, which asks for it with AUTH TLS, and its port"
	}
	return ""
}
