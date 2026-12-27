package project

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// The values of a SQL Server connection's `encrypt` (ADR 0017), in the
// driver's words.
const (
	// EncryptMandatory encrypts the whole session, or the connection fails.
	EncryptMandatory = "mandatory"
	// EncryptOptional encrypts the login alone unless the server forces more.
	EncryptOptional = "optional"
	// EncryptDisable uses no TLS.
	EncryptDisable = "disable"
	// EncryptStrict is TDS 8: SQL Server 2022 or later, and the certificate
	// is always checked.
	EncryptStrict = "strict"
)

// EncryptValues are the values of encrypt.
var EncryptValues = []string{EncryptMandatory, EncryptOptional, EncryptDisable, EncryptStrict}

// TLSVersions are the values of tls_min. The driver takes any other value
// for none given, so this list is the only check there is.
var TLSVersions = []string{"1.0", "1.1", "1.2", "1.3"}

// certificateEndings are how the name of a certificate file ends: the
// driver goes by the name, ignoring case, and takes no other.
var certificateEndings = []string{".pem", ".der"}

// sqlServerEncryption is the encryption keys of a SQL Server connection, as
// an environment and a source both have them.
type sqlServerEncryption struct {
	encrypt           Value[string]
	trust             Value[bool]
	hostName          Value[string]
	certificate       Value[string]
	serverCertificate Value[string]
	tlsMin            Value[string]
}

func (e *Environment) encryption() sqlServerEncryption {
	return sqlServerEncryption{e.Encrypt, e.TrustServerCertificate, e.HostNameInCertificate, e.Certificate, e.ServerCertificate, e.TLSMin}
}

func (s *SQLServerSource) encryption() sqlServerEncryption {
	return sqlServerEncryption{s.Encrypt, s.TrustServerCertificate, s.HostNameInCertificate, s.Certificate, s.ServerCertificate, s.TLSMin}
}

func (k sqlServerEncryption) refs(r *refs) {
	ref(r, k.encrypt)
	ref(r, k.trust)
	ref(r, k.hostName)
	ref(r, k.certificate)
	ref(r, k.serverCertificate)
	ref(r, k.tlsMin)
}

// ineffective are the keys that can have no effect beside the others (ADR
// 0017), given encrypt and trust_server_certificate where they are known: ""
// and false where they are not. The pair of trust and a host name is not
// here: validate judges it when both are literals.
func (k sqlServerEncryption) ineffective(encrypt string, trusted bool) []ineffectiveKey {
	var out []ineffectiveKey
	add := func(at Pos, format string, args ...any) {
		out = append(out, ineffectiveKey{at, fmt.Sprintf(format, args...)})
	}
	if encrypt == EncryptDisable {
		for _, key := range []struct {
			name string
			at   Pos
		}{
			{"trust_server_certificate", k.trust.Pos}, {"host_name_in_certificate", k.hostName.Pos},
			{"certificate", k.certificate.Pos}, {"server_certificate", k.serverCertificate.Pos}, {"tls_min", k.tlsMin.Pos},
		} {
			if key.at != (Pos{}) {
				add(key.at, "%s: it has no effect with encrypt: disable, which uses no TLS; remove one of the two", key.name)
			}
		}
		return out
	}
	if k.serverCertificate.IsSet() {
		const pinned = "%s: it has no effect with server_certificate, the one certificate the server must present; remove one of the two"
		if k.certificate.IsSet() {
			add(k.certificate.Pos, pinned, "certificate")
		}
		if k.hostName.IsSet() {
			add(k.hostName.Pos, pinned, "host_name_in_certificate")
		}
		if trusted {
			add(k.trust.Pos, pinned, "trust_server_certificate")
		}
	}
	if trusted && k.certificate.IsSet() {
		add(k.certificate.Pos, "certificate: it has no effect with trust_server_certificate: true, which checks no certificate; remove one of the two")
	}
	if trusted && encrypt == EncryptStrict {
		add(k.trust.Pos, "trust_server_certificate: it has no effect with encrypt: strict, which always checks the certificate; remove one of the two")
	}
	return out
}

// encryption checks the encryption keys of a SQL Server connection. What a
// reference holds is judged when it is read.
func (c check) encryption(k sqlServerEncryption) { c.encryptionOf(k, EncryptValues) }

// encryptionOf is encryption for a source of another type that has the same
// keys, whose encrypt has values of its own.
func (c check) encryptionOf(k sqlServerEncryption, values []string) {
	c.oneOf("encrypt", k.encrypt, values)
	c.oneOf("tls_min", k.tlsMin, TLSVersions)
	c.certificateFile("certificate", k.certificate)
	c.certificateFile("server_certificate", k.serverCertificate)
	trusted := k.trust.IsLiteral() && k.trust.Literal
	if trusted && k.hostName.IsLiteral() && k.encrypt.Literal != EncryptDisable {
		c.add(k.trust.Pos, "trust_server_certificate: true cannot be combined with host_name_in_certificate; a trusted certificate is not checked against a name, so remove one of the two")
	}
	for _, p := range k.ineffective(k.encrypt.Literal, trusted) {
		c.add(p.at, "%s", p.message)
	}
}

// encryption refuses the keys that turn out to have no effect once every
// value is read, which validate can only do for literals.
func (r *resolver) encryption(k sqlServerEncryption, encrypt string, trusted bool) {
	if trusted && k.hostName.IsSet() && encrypt != EncryptDisable {
		r.add(k.hostName.Pos, "host_name_in_certificate: it has no effect with trust_server_certificate true; give one or the other")
	}
	for _, p := range k.ineffective(encrypt, trusted) {
		r.add(p.at, p.message)
	}
}

// oneOf checks a value that is one of a few words.
func (c check) oneOf(key string, v Value[string], words []string) {
	if v.IsLiteral() && !slices.Contains(words, v.Literal) {
		c.add(v.Pos, "%s: %q is not one of %s", key, v.Literal, strings.Join(words, ", "))
	}
}

// certificateFile checks the name of a certificate file. Whether there is
// one is found when connecting: validate may run on another machine.
func (c check) certificateFile(key string, v Value[string]) {
	switch {
	case !v.IsLiteral():
	case v.Literal == "":
		c.add(v.Pos, "%s: must not be empty", key)
	case !slices.Contains(certificateEndings, strings.ToLower(filepath.Ext(v.Literal))):
		c.add(v.Pos, "%s: %q must end in %s", key, v.Literal, strings.Join(certificateEndings, " or "))
	}
}
