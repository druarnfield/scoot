package sftpsource

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// loginWith is what the source logs in with, as a message names it.
func (c Config) loginWith() string {
	if c.PrivateKey != "" {
		return "its private key"
	}
	return "its password"
}

// login is the one way the source logs in. A private key that cannot be
// read is a failure of the login, found before the server is asked.
func (c Config) login() (ssh.AuthMethod, error) {
	if c.PrivateKey == "" {
		return ssh.Password(c.Password), nil
	}
	var (
		signer ssh.Signer
		err    error
		// A variable may hold space around the key, which is no part of it.
		text = []byte(strings.TrimSpace(c.PrivateKey))
	)
	if c.Passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(text, []byte(c.Passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey(text)
	}
	var encrypted *ssh.PassphraseMissingError
	switch {
	case err == nil:
		return ssh.PublicKeys(signer), nil
	case errors.As(err, &encrypted):
		return nil, failed(PartLogin, err, "private_key: the key is encrypted and the source gives no private_key_passphrase: add it, as {env: NAME}")
	case errors.Is(err, x509.IncorrectPasswordError):
		return nil, failed(PartLogin, err, "private_key_passphrase: it is not the passphrase the private key is encrypted under")
	case flattened(c.PrivateKey):
		return nil, failed(PartLogin, err, "private_key: the key's line breaks were lost: it is one line, and a key is many, each on its own; "+
			"set the variable to the whole text of the key file, line breaks and all")
	case !strings.Contains(c.PrivateKey, "-----BEGIN"):
		return nil, failed(PartLogin, err, "private_key: the variable does not hold a private key: a key's text starts with a line such as -----BEGIN OPENSSH PRIVATE KEY-----; it is the key's text, not the path of its file")
	}
	// The library's reason is of the key's form alone, and repeats none of it.
	return nil, failed(PartLogin, err, "private_key: the key could not be read: %s", lost(err))
}

// flattened reports whether a private key's text has its marker lines and no
// line of its own for each: its line breaks became spaces, or the two
// characters \n.
func flattened(key string) bool {
	key = strings.TrimSpace(key)
	return strings.Contains(key, "-----BEGIN") && (!strings.ContainsAny(key, "\r\n") || strings.Contains(key, `\n`))
}

// hostKeyCheck is how the server's host key is checked, and what the check
// found.
type hostKeyCheck struct {
	callback ssh.HostKeyCallback
	// algorithms are the key types the server is asked for: those of the
	// keys given, so that it presents a key scoot can check. Left to the
	// library's order a server presents its RSA key, and a pinned ed25519
	// key is refused. Nil leaves the order to the library.
	algorithms []string
	// asked says the server presented a key, and refused is why it was not
	// taken.
	asked   bool
	refused *Error
}

// step is the step a handshake that ended was at.
func (h *hostKeyCheck) part() Part {
	switch {
	case !h.asked:
		return PartReach
	case h.refused != nil:
		return PartHostKey
	}
	return PartLogin
}

// algorithmsOf are the algorithms a server can prove a key of each type by.
func algorithmsOf(keys []ssh.PublicKey) []string {
	var out []string
	for _, key := range keys {
		types := []string{key.Type()}
		if key.Type() == ssh.KeyAlgoRSA {
			types = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
		}
		for _, t := range types {
			if !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

// presented is a host key as ssh-keyscan prints it, without the host.
func presented(key ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

// ParseHostKey reads a host key as ssh-keyscan prints it: the key's type and
// its text in base64, after the host when the line has one, and before a
// comment.
func ParseHostKey(line string) (ssh.PublicKey, error) {
	fields := strings.Fields(line)
	// The type is the field before the one that starts as every key does.
	for i := 1; i < len(fields); i++ {
		if strings.HasPrefix(fields[i], "AAAA") {
			key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(fields[i-1] + " " + fields[i]))
			if err != nil {
				return nil, errors.New(lost(err))
			}
			return key, nil
		}
	}
	return nil, errors.New("it is not a public key as ssh-keyscan prints one, such as ssh-ed25519 followed by the key")
}

// hostKeyCheck builds the check of the one way the source declares.
func (c Config) hostKeyCheck() (*hostKeyCheck, error) {
	address := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	check := &hostKeyCheck{}
	var accept func(key ssh.PublicKey) *Error
	switch {
	case c.TrustHostKey:
		accept = func(ssh.PublicKey) *Error { return nil }
	case c.KnownHosts != "":
		known, err := knownhosts.New(c.KnownHosts)
		if err != nil {
			return nil, failed(PartHostKey, err, "known_hosts: %s could not be read: %s", c.KnownHosts, strings.TrimPrefix(err.Error(), "knownhosts: "))
		}
		// The file is asked for the host's keys with a key it cannot hold:
		// its refusal lists them.
		var wanted *knownhosts.KeyError
		var keys []ssh.PublicKey
		if err := known(address, &net.TCPAddr{}, noKey{}); errors.As(err, &wanted) {
			for _, k := range wanted.Want {
				keys = append(keys, k.Key)
			}
		}
		if len(keys) == 0 {
			return nil, failed(PartHostKey, nil, "known_hosts: %s has no key for %s: add the line ssh-keyscan prints for it", c.KnownHosts, knownhosts.Normalize(address))
		}
		check.algorithms = algorithmsOf(keys)
		accept = func(key ssh.PublicKey) *Error {
			err := known(address, &net.TCPAddr{}, key)
			if err == nil {
				return nil
			}
			return failed(PartHostKey, err, "the host key of %s is not the one %s has for it: the server presented %s, a key of type %s; "+
				"if the server's key was changed, put that line in the file", address, c.KnownHosts, presented(key), key.Type())
		}
	default:
		var keys []ssh.PublicKey
		for _, line := range c.HostKeys {
			key, err := ParseHostKey(line)
			if err != nil {
				return nil, failed(PartHostKey, err, "host_key: %q cannot be read: %s", line, err)
			}
			keys = append(keys, key)
		}
		if len(keys) == 0 {
			return nil, failed(PartHostKey, nil, "the source gives no host_key, no known_hosts and no trust_host_key: true, so there is nothing to check the server's host key against")
		}
		check.algorithms = algorithmsOf(keys)
		accept = func(key ssh.PublicKey) *Error {
			for _, want := range keys {
				if bytes.Equal(want.Marshal(), key.Marshal()) {
					return nil
				}
			}
			given := "the key given as host_key"
			if len(keys) > 1 {
				given = fmt.Sprintf("any of the %d keys given as host_key", len(keys))
			}
			return failed(PartHostKey, nil, "the host key of %s is not %s: the server presented %s, a key of type %s; "+
				"if that is the server's key, give that line as host_key", address, given, presented(key), key.Type())
		}
	}
	check.callback = func(_ string, _ net.Addr, key ssh.PublicKey) error {
		check.asked = true
		if refused := accept(key); refused != nil {
			check.refused = refused
			return refused
		}
		return nil
	}
	return check, nil
}

// noKey is a public key no known_hosts file holds.
type noKey struct{}

func (noKey) Type() string                        { return "scoot-asks" }
func (noKey) Marshal() []byte                     { return []byte("scoot-asks") }
func (noKey) Verify([]byte, *ssh.Signature) error { return errors.New("not a key") }
