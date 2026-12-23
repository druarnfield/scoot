package mssql

import (
	"cmp"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/microsoft/go-mssqldb/msdsn"
)

// The values of Config.Encrypt, in the driver's words.
const (
	mandatory = "mandatory"
	optional  = "optional"
	disable   = "disable"
	strict    = "strict"
)

// encryptions are the driver's numbers for them.
var encryptions = map[string]msdsn.Encryption{
	mandatory: msdsn.EncryptionRequired,
	optional:  msdsn.EncryptionOff,
	disable:   msdsn.EncryptionDisabled,
	strict:    msdsn.EncryptionStrict,
}

func (c Config) encrypt() string { return cmp.Or(c.Encrypt, mandatory) }

// NotFullyEncrypted says which setting is in force when the whole session is
// not sure to be encrypted, and is empty when it is.
func (c Config) NotFullyEncrypted() string {
	switch c.encrypt() {
	case disable:
		return "it is not encrypted: encrypt is disable"
	case optional:
		return "encrypt is optional, so only the login is encrypted unless the server forces more"
	}
	return ""
}

// tlsSettings are the author's encryption keys (ADR 0017) as the driver
// takes them. The TLS settings are nil when there is to be no TLS.
func (c Config) tlsSettings() (msdsn.Encryption, *tls.Config, error) {
	encryption, known := encryptions[c.encrypt()]
	if !known {
		return 0, nil, fmt.Errorf("encrypt: %q is not a setting scoot knows", c.Encrypt)
	}
	// The driver takes a version it does not know for none given.
	if c.TLSMin != "" && msdsn.TLSVersionFromString(c.TLSMin) == 0 {
		return 0, nil, fmt.Errorf("tls_min: %q is not a version scoot knows", c.TLSMin)
	}
	if encryption == msdsn.EncryptionDisabled {
		return encryption, nil, nil
	}
	// The name is set after: given a name with a colon, an IPv6 address, the
	// driver would put a check of its own in place of the CA file.
	settings, err := msdsn.SetupTLS(c.Certificate, c.ServerCertificate, c.TrustServerCertificate, "", c.TLSMin)
	if err != nil {
		return 0, nil, c.unusableFile(err)
	}
	settings.ServerName = cmp.Or(c.HostNameInCertificate, c.Host)
	return encryption, settings, nil
}

// unusableFile words why the driver could not use the certificate file, in
// the key that names it.
func (c Config) unusableFile(err error) error {
	key, path := "certificate", c.Certificate
	if c.ServerCertificate != "" {
		key, path = "server_certificate", c.ServerCertificate
	}
	var file *fs.PathError
	if errors.As(err, &file) {
		return fmt.Errorf("%s: %s cannot be read: %w", key, path, file.Err)
	}
	return fmt.Errorf("%s: %s is not a certificate file scoot can use, whose name ends in .pem or .der and says what it holds: %w",
		key, path, cmp.Or(errors.Unwrap(err), err))
}

// The certificate and handshake refusals are matched on the driver's text,
// because it gives them no type (ADR 0018).
const handshakeFailed = "TLS Handshake failed"

// certificateRefused says the error is the server's certificate failing its
// check.
func (c Config) certificateRefused(err error) bool {
	text := err.Error()
	return c.encrypt() != disable && strings.Contains(text, handshakeFailed) && strings.Contains(text, "x509:")
}

// certificateReason is why Go refused the certificate, in its own words.
func certificateReason(err error) string {
	text := err.Error()
	return strings.TrimSpace(text[strings.Index(text, "x509:"):])
}

// otherCertificate says the server did not present the certificate that
// server_certificate names.
func otherCertificate(err error) bool {
	text := err.Error()
	return strings.Contains(text, handshakeFailed) && strings.Contains(text, "server certificate doesn't match the provided certificate")
}

// certificateAdvice is what scoot advises after a certificate refusal, in the
// project file's own keys, naming only what can help under the settings in
// force. It is empty when no key can.
func (c Config) certificateAdvice(err error) string {
	text := err.Error()
	if c.TrustServerCertificate || c.ServerCertificate != "" || strings.Contains(text, "failed to parse certificate") {
		// Go could not read the certificate, which it must whatever is set.
		return ""
	}
	holds := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(text, part) })
	}
	const (
		reissue = "have the server's certificate reissued with one"
		noName  = "no subject alternative name, which host_name_in_certificate cannot make up for: "
	)
	pin := c.instead("set server_certificate to a file that holds the very certificate the server presents")
	switch {
	case holds("doesn't contain any IP SANs"):
		return "The certificate names no IP address. If it names a host, set host_name_in_certificate to that name. If it names none, it has " +
			noName + alternatives(reissue, pin, c.trust())
	case holds("not valid for any names", "relies on legacy Common Name field"):
		return "The certificate has " + noName + alternatives(reissue, pin, c.trust())
	case holds("certificate signed by unknown authority") && c.Certificate != "":
		return sentence(alternatives("check that the file certificate names holds the CA that issued the server's certificate, "+
			"since a file that holds no certificate is not an error of its own", c.trust()))
	case holds("certificate signed by unknown authority"):
		return sentence(alternatives("give scoot the CA that issued the server's certificate, in the file SSL_CERT_FILE names or in certificate", c.trust()))
	case holds("certificate is valid for", "certificate is not valid for"):
		return sentence(alternatives("set host_name_in_certificate to a name the certificate was issued for", c.trust()))
	case holds("certificate has expired"):
		return sentence(alternatives("have the server's certificate renewed", pin, c.trust()))
	}
	return sentence(alternatives(pin, c.trust()))
}

// trust is the advice to check no certificate, which strict does not allow.
func (c Config) trust() string {
	if c.encrypt() == strict {
		return ""
	}
	return c.instead("set trust_server_certificate: true to accept the certificate without verifying it")
}

// instead is advice to set a key that is refused beside certificate and
// host_name_in_certificate.
func (c Config) instead(advice string) string {
	var given []string
	if c.Certificate != "" {
		given = append(given, "certificate")
	}
	if c.HostNameInCertificate != "" {
		given = append(given, "host_name_in_certificate")
	}
	if len(given) == 0 {
		return advice
	}
	return "in place of " + strings.Join(given, " and ") + ", " + advice
}

// alternatives joins the pieces of advice there are.
func alternatives(advice ...string) string {
	return strings.Join(slices.DeleteFunc(advice, func(a string) bool { return a == "" }), "; or ")
}

func sentence(text string) string {
	if text == "" {
		return ""
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

// handshakeRefused says how the setting in force accounts for a handshake
// the server ended, and is empty when none does. A server that forces
// encryption, one with no TLS version as high as asked and one without TDS 8
// all end it alike: only the setting tells them apart.
func (c Config) handshakeRefused(err error) string {
	_, reason, failed := strings.Cut(err.Error(), handshakeFailed+": ")
	if !failed || strings.Contains(reason, "i/o timeout") {
		return ""
	}
	why := "the TLS handshake failed (" + reason + "); "
	switch {
	case c.encrypt() == disable:
		return why + "encrypt is disable, and a server that forces encryption takes no connection without it: set encrypt to mandatory, or leave it out"
	case c.encrypt() == strict:
		return why + "encrypt is strict, which only SQL Server 2022 or later takes, and only with a certificate set up for it: for any other server set encrypt to mandatory, or leave it out"
	case c.TLSMin != "" && c.TLSMin != "1.0":
		return why + "tls_min is " + c.TLSMin + ", and a server that has no TLS version that high ends the handshake: set a lower tls_min, or leave it out"
	}
	return ""
}
