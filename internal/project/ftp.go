package project

import "github.com/druarnfield/scoot/internal/engine"

// The rules of an ftp source file (file sources spec #394, sections 3 and
// 18; ADR 0028).

// The values of an ftp source's `encrypt`. EncryptDisable, plain FTP, is the
// third.
const (
	// EncryptExplicit asks for TLS with AUTH TLS, or the connection fails.
	EncryptExplicit = "explicit"
	// EncryptImplicit is TLS from the first byte.
	EncryptImplicit = "implicit"
)

// FTPEncryptValues are the values of an ftp source's encrypt.
var FTPEncryptValues = []string{EncryptExplicit, EncryptImplicit, EncryptDisable}

// The ports of an ftp source that gives none, by its encrypt.
const (
	DefaultFTPPort         = 21
	DefaultFTPImplicitPort = 990
)

// encryption are the source's encryption keys in the form a SQL Server
// connection's have. The certificate keys mean the same here (ADR 0028), and
// so the same ones have no effect beside each other; the values of encrypt
// are its own, but for disable, which is the one those rules ask for.
func (s *FTPSource) encryption() sqlServerEncryption {
	return sqlServerEncryption{
		encrypt: s.Encrypt, trust: s.TrustServerCertificate, hostName: s.HostNameInCertificate, certificate: s.Certificate, tlsMin: s.TLSMin,
	}
}

func (c check) ftp(s *FTPSource) {
	c.connection(connection{
		host: s.Host, port: s.Port, user: s.User, password: s.Password,
		named: map[string]Value[string]{"root": s.Root, "host_name_in_certificate": s.HostNameInCertificate},
	})
	c.encryptionOf(s.encryption(), FTPEncryptValues)
}

func (s *FTPSource) refs(r *refs) {
	ref(r, s.Host)
	ref(r, s.Port)
	ref(r, s.User)
	ref(r, s.Password)
	ref(r, s.Root)
	s.encryption().refs(r)
}

// ResolvedFTPSource is an ftp source with every value read and every default
// filled in.
type ResolvedFTPSource struct {
	Host     string
	Port     int
	User     string
	Password string
	Root     string
	// Encrypt is one of FTPEncryptValues, and TLSMin of TLSVersions or empty.
	Encrypt                string
	TrustServerCertificate bool
	HostNameInCertificate  string
	Certificate            string
	TLSMin                 string
}

// ResolveAt reads the source's values. The problems are reported against
// the source file at path.
func (s *FTPSource) ResolveAt(path string, lookup Lookup) (ResolvedFTPSource, []engine.Problem) {
	r := &resolver{lookup: lookup, path: path}
	out := ResolvedFTPSource{
		Host:                   resolve(r, "host", s.Host, ""),
		User:                   resolve(r, "user", s.User, ""),
		Password:               resolve(r, "password", s.Password, ""),
		Root:                   resolve(r, "root", s.Root, ""),
		Encrypt:                r.oneOf("encrypt", s.Encrypt, FTPEncryptValues, EncryptExplicit),
		TrustServerCertificate: resolve(r, "trust_server_certificate", s.TrustServerCertificate, false),
		HostNameInCertificate:  resolve(r, "host_name_in_certificate", s.HostNameInCertificate, ""),
		Certificate:            resolve(r, "certificate", s.Certificate, ""),
		TLSMin:                 r.oneOf("tls_min", s.TLSMin, TLSVersions, ""),
	}
	port := DefaultFTPPort
	if out.Encrypt == EncryptImplicit {
		port = DefaultFTPImplicitPort
	}
	out.Port = resolve(r, "port", s.Port, port)
	r.encryption(s.encryption(), out.Encrypt, out.TrustServerCertificate)
	return out, r.problems
}
