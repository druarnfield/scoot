package project

import "strings"

// The rules of an sftp source file (file sources spec #394, sections 3 and
// 18; ADR 0028): one login, one way to check the server's host key, and
// every secret a reference.

// hostKeyWays are the keys that say how the server's host key is checked.
const hostKeyWays = "host_key, known_hosts and trust_host_key: true"

func (c check) sftp(s *SFTPSource) {
	c.connection(connection{
		host: s.Host, port: s.Port, user: s.User, password: s.Password,
		named: map[string]Value[string]{"root": s.Root, "known_hosts": s.KnownHosts},
	})
	// The key itself is never repeated.
	if s.PrivateKey.IsLiteral() {
		c.add(s.PrivateKey.Pos, "private_key: a literal private key is refused; give it as {env: NAME} and set that environment variable to the key's text")
	}
	if s.PrivateKeyPassphrase.IsLiteral() {
		c.add(s.PrivateKeyPassphrase.Pos, "private_key_passphrase: a literal passphrase is refused; give it as {env: NAME} and set that environment variable")
	}

	switch {
	case s.Password.IsSet() && s.PrivateKey.IsSet():
		second, first := "password", "private_key"
		if s.PrivateKey.Pos.Line > s.Password.Pos.Line {
			second, first = first, second
		}
		c.add(s.At(second), "%s: it cannot be combined with %s: an sftp source logs in one way; remove one of the two", second, first)
	case !s.seen["password"] && !s.seen["private_key"]:
		c.add(s.Pos(), "an sftp source needs a login: password, or private_key with the key's text, each as {env: NAME}")
	}
	if s.PrivateKeyPassphrase.IsSet() && !s.seen["private_key"] {
		c.add(s.PrivateKeyPassphrase.Pos, "private_key_passphrase: it has no effect without private_key")
	}

	// The ways given, in the order the file gives them.
	var ways []string
	for _, key := range []string{"host_key", "known_hosts", "trust_host_key"} {
		if s.seen[key] && !(key == "trust_host_key" && s.Has(key) && !s.TrustHostKey) {
			ways = append(ways, key)
		}
	}
	for i := range ways {
		for j := i + 1; j < len(ways); j++ {
			if s.At(ways[j]).Line < s.At(ways[i]).Line {
				ways[i], ways[j] = ways[j], ways[i]
			}
		}
	}
	switch {
	case len(ways) == 0 && s.Has("trust_host_key"):
		c.add(s.At("trust_host_key"), "trust_host_key: false leaves nothing to check the server's host key against: give host_key or known_hosts")
	case len(ways) == 0:
		c.add(s.Pos(), "an sftp source needs exactly one of %s: there is nothing to check the server's host key against by default", hostKeyWays)
	}
	for _, way := range ways[min(1, len(ways)):] {
		c.add(s.At(way), "%s: it cannot be combined with %s: exactly one of %s is needed", way, ways[0], hostKeyWays)
	}
	if s.Has("host_key") {
		if len(s.HostKey) == 0 {
			c.add(s.At("host_key"), "host_key: at least one key is needed")
		}
		for _, key := range s.HostKey {
			if !looksLikeAHostKey(key) {
				c.add(s.At("host_key"), "host_key: %q is not a public key as ssh-keyscan prints one: the key's type and then its text, such as ssh-ed25519 AAAAC3..., with or without the host before them", key)
			}
		}
	}
}

// looksLikeAHostKey reports whether a text has the shape of a public key as
// ssh-keyscan prints it: a type, and after it the key's text, which in
// base64 always starts AAAA. Whether it is a key is found when it is used:
// validate reads no key.
func looksLikeAHostKey(text string) bool {
	fields := strings.Fields(text)
	for i := 1; i < len(fields); i++ {
		if strings.HasPrefix(fields[i], "AAAA") {
			return true
		}
	}
	return false
}
