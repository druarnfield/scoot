package oracle

import (
	"cmp"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/sijms/go-ora/v3/configurations"
)

// nativeLevels are the driver's numbers for the levels of native encryption
// and data integrity.
var nativeLevels = map[string]int{"": 0, "accepted": 0, "rejected": 1, "requested": 2, "required": 3}

// encrypt sets the author's encryption keys (ADR 0017) on the driver's
// configuration. With none given it changes nothing.
func encrypt(c *configurations.ConnectionConfig, cfg Config) error {
	var known, alsoKnown bool
	c.EncServiceLevel, known = nativeLevels[cfg.NativeEncryption]
	c.IntServiceLevel, alsoKnown = nativeLevels[cfg.DataIntegrity]
	if !known || !alsoKnown {
		return fmt.Errorf("unknown level in %s", cfg.levels())
	}
	if !cfg.TCPS {
		return nil
	}
	// The driver goes by the protocol when it connects.
	c.SSL, c.Protocol = true, "tcps"
	c.SSLVerify = !cfg.TrustServerCertificate
	if cfg.Wallet == "" {
		return nil
	}
	var err error
	c.Wallet, err = readWallet(filepath.Join(cfg.Wallet, "cwallet.sso"))
	return err
}

// readWallet reads an auto-login wallet. The driver's reader does not check
// a length it was given, and panics on a file that is cut short.
func readWallet(file string) (w *configurations.Wallet, err error) {
	const unreadable = "wallet: %s is not an auto-login wallet that scoot can read"
	defer func() {
		if r := recover(); r != nil {
			w, err = nil, fmt.Errorf(unreadable, file)
		}
	}()
	w, err = configurations.NewWallet(file)
	var path *fs.PathError
	switch {
	case err == nil:
		return w, nil
	case errors.As(err, &path):
		return nil, fmt.Errorf("wallet: %w; it must be a directory that holds an auto-login cwallet.sso", err)
	}
	return nil, fmt.Errorf(unreadable+": %w", file, err)
}

// levels are the two native keys in force, as the author writes them.
func (c Config) levels() string {
	return fmt.Sprintf("native_encryption: %s, data_integrity: %s", cmp.Or(c.NativeEncryption, "accepted"), cmp.Or(c.DataIntegrity, "accepted"))
}

// NotFullyEncrypted says which setting is in force when the connection is
// not sure to be encrypted, and is empty when it is.
func (d *Database) NotFullyEncrypted() string {
	switch {
	case d.cfg.TCPS || d.cfg.NativeEncryption == "required":
		return ""
	case d.cfg.NativeEncryption == "rejected":
		return "it is not encrypted: tcps is false and native_encryption is rejected"
	}
	return "tcps is false, so whether it is encrypted is up to the server and the levels in force: " + d.cfg.levels()
}

// certificateRefused words a refusal of the server's certificate, with only
// the advice that can help under the keys in force.
func (d *Database) certificateRefused(refusal *tls.CertificateVerificationError) string {
	trust := "set trust_server_certificate: true to accept the certificate without checking it"
	if d.cfg.Wallet != "" {
		trust = "without the wallet, " + trust // the two together are refused
	}
	var (
		authority x509.UnknownAuthorityError
		roots     x509.SystemRootsError
		name      x509.HostnameError
		advice    string
	)
	switch {
	case errors.As(refusal, &name):
		advice = "write the host as the certificate names it, or " + trust
	case !errors.As(refusal, &authority) && !errors.As(refusal, &roots):
		advice = trust
	case d.cfg.Wallet == "":
		advice = "give the CA that signed it in the file SSL_CERT_FILE names or in a wallet, or " + trust
	case d.walletIsEmpty:
		advice = "the wallet holds no certificate, so the system's CAs were used: add the CA that signed it to the wallet or to the file SSL_CERT_FILE names, or " + trust
	default:
		advice = "add the CA that signed it to the wallet, whose certificates replace the system's CAs, or " + trust
	}
	return fmt.Sprintf("could not connect to the Oracle server at %s: its certificate was refused: %v; %s", d.address(), refusal.Err, advice)
}
