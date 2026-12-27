package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// runSFTP: every key and the host key line come from environment variables,
// as ADR 0028 has a source file name them; run.sh sets them.
//
//	SPIKE_SFTP_KEY_ED25519   an unencrypted OpenSSH ed25519 key's text
//	SPIKE_SFTP_KEY_RSA_PEM   an RSA key in the old PEM (PKCS#1) form
//	SPIKE_SFTP_KEY_ENC       an ed25519 key encrypted with a passphrase
//	SPIKE_SFTP_KEY_PASS      that passphrase
//	SPIKE_SFTP_HOSTKEY_ED    the server's ed25519 key as ssh-keyscan prints it
//	SPIKE_SFTP_HOSTKEY_RSA   the server's RSA key as ssh-keyscan prints it
//	SPIKE_SFTP_HOSTKEY_WRONG some other ed25519 key, for the mismatch
func runSFTP(args []string) error {
	fs := flag.NewFlagSet("sftp", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:23822", "server address")
	user := fs.String("user", "testuser", "login")
	knownHosts := fs.String("known-hosts", "", "a known_hosts file with the server's ed25519 key")
	container := fs.String("container", "", "container to pause for the stall trial")
	penaltyOnly := fs.Bool("penalty-only", false, "run only the trial of OpenSSH's per-source penalties")
	fs.Parse(args)

	edKey := os.Getenv("SPIKE_SFTP_KEY_ED25519")
	hostED := os.Getenv("SPIKE_SFTP_HOSTKEY_ED")
	// x/crypto asks for RSA before ed25519 by default, so a pinned key's
	// type must be asked for by name (trial 1b shows the default failing).
	edAlgos := algosFor(hostED)

	// Readiness: how long after `docker run` the first login lists the root.
	var c *sftp.Client
	err := retry(time.Duration(envInt("SPIKE_READY_SECONDS", 60))*time.Second, func() error {
		var err error
		c, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), pinned(hostED), edAlgos)
		return err
	})
	result("first login after docker run", err, "after "+sinceStart())
	if err != nil {
		return err
	}
	c.Close()
	if *penaltyOnly {
		penaltyTrial(*addr, *user, edKey, hostED, edAlgos)
		return nil
	}

	// 1. The key's text from a variable, the host key pinned as ssh-keyscan prints it.
	c, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), pinned(hostED), edAlgos)
	if err == nil {
		err = listAndFetch(c, "data", "listing and fetch, ed25519 key from env, pinned host key")
		c.Close()
	} else {
		result("ed25519 key from env, pinned ed25519 host key", err, "")
	}
	_, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), pinned(hostED), nil)
	expectFail("1b. pinned ed25519 host key, default HostKeyAlgorithms", err)

	// 2. An RSA key in PEM form, as older tools write it.
	c, err = dialSFTP(*addr, *user, keyAuth(os.Getenv("SPIKE_SFTP_KEY_RSA_PEM"), ""), pinned(hostED), edAlgos)
	closeOK(c)
	result("RSA PKCS#1 PEM key from env", err, "logged in")

	// 3. An encrypted key: without the passphrase, then with it.
	_, perr := ssh.ParsePrivateKey([]byte(os.Getenv("SPIKE_SFTP_KEY_ENC")))
	var missing *ssh.PassphraseMissingError
	if errors.As(perr, &missing) {
		result("encrypted key without passphrase is told apart", nil, fmt.Sprintf("PassphraseMissingError: %v", perr))
	} else {
		result("encrypted key without passphrase is told apart", fmt.Errorf("got %v", perr), "")
	}
	c, err = dialSFTP(*addr, *user, keyAuth(os.Getenv("SPIKE_SFTP_KEY_ENC"), os.Getenv("SPIKE_SFTP_KEY_PASS")), pinned(hostED), edAlgos)
	closeOK(c)
	result("encrypted ed25519 key with passphrase from env", err, "logged in")

	// 4. What a variable may do to a key's text on the way.
	crlf := strings.ReplaceAll(edKey, "\n", "\r\n")
	_, err = ssh.ParsePrivateKey([]byte(crlf))
	result("key text with CRLF line ends parses", err, "parsed")
	_, err = ssh.ParsePrivateKey([]byte("  \n" + edKey + "\n\n  "))
	result("key text with blank lines and spaces around it parses", err, "parsed")
	_, err = ssh.ParsePrivateKey([]byte(strings.TrimRight(edKey, "\n")))
	result("key text without its final newline parses", err, "parsed")
	escaped := strings.ReplaceAll(strings.TrimRight(edKey, "\n"), "\n", `\n`)
	_, err = ssh.ParsePrivateKey([]byte(escaped))
	expectFail("key text flattened to one line with literal \\n", err)
	spaced := strings.ReplaceAll(strings.TrimRight(edKey, "\n"), "\n", " ")
	_, err = ssh.ParsePrivateKey([]byte(spaced))
	expectFail("key text flattened to one line with spaces", err)

	// 5. A wrong pinned key: the error can carry the key the server presented.
	var presented ssh.PublicKey
	_, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), func(h string, r net.Addr, k ssh.PublicKey) error {
		presented = k
		return pinned(os.Getenv("SPIKE_SFTP_HOSTKEY_WRONG"))(h, r, k)
	}, edAlgos)
	expectFail("wrong pinned host key", err)
	if presented != nil {
		fmt.Printf("%-58s %s", "  key the server presented, ssh-keyscan form:", strings.TrimPrefix(string(ssh.MarshalAuthorizedKey(presented)), ""))
	}

	// 6. Pinning the server's RSA key: the server also has ed25519, and the
	// client's default algorithm order decides which one it presents.
	hostRSA := os.Getenv("SPIKE_SFTP_HOSTKEY_RSA")
	_, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), pinned(hostRSA), nil)
	if err != nil {
		expectFail("pinned RSA host key, default HostKeyAlgorithms", err)
	} else {
		result("pinned RSA host key, default HostKeyAlgorithms", nil, "the server presented RSA")
	}
	c, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), pinned(hostRSA), algosFor(hostRSA))
	closeOK(c)
	result("pinned RSA host key, HostKeyAlgorithms from the pinned key", err, "logged in")

	// 7. Two keys listed for a server that is changing keys.
	c, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), pinnedAny(os.Getenv("SPIKE_SFTP_HOSTKEY_WRONG"), hostED), algosFor(os.Getenv("SPIKE_SFTP_HOSTKEY_WRONG"), hostED))
	closeOK(c)
	result("a list of two host keys, one right", err, "logged in")

	// 8. A known_hosts file, with the [host]:port form for a port that is not 22.
	if *knownHosts != "" {
		cb, err := knownhosts.New(*knownHosts)
		if err == nil {
			_, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), cb, nil)
			expectFail("known_hosts (ed25519 only), default HostKeyAlgorithms", err)
			c, err = dialSFTP(*addr, *user, keyAuth(edKey, ""), cb, knownHostsAlgos(*knownHosts))
			closeOK(c)
		}
		result("known_hosts [127.0.0.1]:port entry, algorithms from the file", err, "logged in")
	}

	// 9. A password login the server does not allow, to see the error.
	_, err = dialSFTPAuth(*addr, *user, []ssh.AuthMethod{ssh.Password("not-the-password")}, pinned(hostED), edAlgos)
	expectFail("password login on a key-only user", err)

	// 10. The server stops sending in the middle of a fetch, by Read calls
	// and by File.WriteTo (what io.Copy uses, with concurrent requests).
	if *container != "" {
		for _, how := range []string{"Read loop", "WriteTo"} {
			cl, c, err := dialSFTPBoth(*addr, *user, keyAuth(edKey, ""), pinned(hostED), edAlgos)
			if err != nil {
				result("stall mid-fetch, "+how, err, "")
				continue
			}
			f, err := c.Open("data/big.bin")
			if err != nil {
				result("stall mid-fetch, "+how, err, "")
				continue
			}
			copyTo := readLoop(f)
			if how == "WriteTo" {
				copyTo = func(w io.Writer) error { _, err := f.WriteTo(w); return err }
			}
			stallTrial("stall mid-fetch (docker pause), "+how+", 3s watchdog", *container, 8<<20, copyTo, cl.Close, 3*time.Second)
			time.Sleep(500 * time.Millisecond)
		}
	}
	return nil
}

func closeOK(c *sftp.Client) {
	if c != nil {
		c.Close()
	}
}

type keySource struct{ text, pass string }

func keyAuth(text, pass string) keySource { return keySource{text, pass} }

func (k keySource) methods() ([]ssh.AuthMethod, error) {
	var s ssh.Signer
	var err error
	if k.pass != "" {
		s, err = ssh.ParsePrivateKeyWithPassphrase([]byte(k.text), []byte(k.pass))
	} else {
		s, err = ssh.ParsePrivateKey([]byte(k.text))
	}
	if err != nil {
		return nil, err
	}
	return []ssh.AuthMethod{ssh.PublicKeys(s)}, nil
}

func parseKeyscan(line string) ssh.PublicKey {
	// ssh-keyscan prints "host keytype base64"; ParseAuthorizedKey wants
	// "keytype base64", so the host is dropped when there are three fields.
	f := strings.Fields(line)
	if len(f) == 3 {
		f = f[1:]
	}
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.Join(f, " ")))
	if err != nil {
		return nil
	}
	return k
}

func pinned(line string) ssh.HostKeyCallback { return pinnedAny(line) }

func pinnedAny(lines ...string) ssh.HostKeyCallback {
	var keys []ssh.PublicKey
	for _, l := range lines {
		if k := parseKeyscan(l); k != nil {
			keys = append(keys, k)
		}
	}
	return func(_ string, _ net.Addr, k ssh.PublicKey) error {
		for _, want := range keys {
			if bytes.Equal(want.Marshal(), k.Marshal()) {
				return nil
			}
		}
		return fmt.Errorf("host key mismatch: the server presented %s", strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))))
	}
}

// algosFor lists the host key algorithms the pinned keys can be checked by,
// so the server is asked for a key of a pinned type.
func algosFor(lines ...string) []string {
	var out []string
	for _, l := range lines {
		k := parseKeyscan(l)
		if k == nil {
			continue
		}
		if k.Type() == ssh.KeyAlgoRSA {
			out = append(out, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA)
		} else {
			out = append(out, k.Type())
		}
	}
	return out
}

func dialSFTP(addr, user string, k keySource, hk ssh.HostKeyCallback, algos []string) (*sftp.Client, error) {
	m, err := k.methods()
	if err != nil {
		return nil, err
	}
	return dialSFTPAuth(addr, user, m, hk, algos)
}

func dialSFTPAuth(addr, user string, m []ssh.AuthMethod, hk ssh.HostKeyCallback, algos []string) (*sftp.Client, error) {
	cfg := &ssh.ClientConfig{User: user, Auth: m, HostKeyCallback: hk, HostKeyAlgorithms: algos, Timeout: 10 * time.Second}
	cl, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		return nil, err
	}
	c, err := sftp.NewClient(cl)
	if err != nil {
		cl.Close()
		return nil, err
	}
	return c, nil
}

func dialSFTPBoth(addr, user string, k keySource, hk ssh.HostKeyCallback, algos []string) (*ssh.Client, *sftp.Client, error) {
	m, err := k.methods()
	if err != nil {
		return nil, nil, err
	}
	cl, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{User: user, Auth: m, HostKeyCallback: hk, HostKeyAlgorithms: algos, Timeout: 10 * time.Second})
	if err != nil {
		return nil, nil, err
	}
	c, err := sftp.NewClient(cl)
	return cl, c, err
}

func listAndFetch(c *sftp.Client, dir, name string) error {
	entries, err := c.ReadDir(dir)
	if err != nil {
		result(name, err, "")
		return err
	}
	var parts []string
	for _, e := range entries {
		parts = append(parts, fmt.Sprintf("%s %dB %s", e.Name(), e.Size(), e.ModTime().UTC().Format(time.RFC3339Nano)))
	}
	sorted := sort.SliceIsSorted(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	f, err := c.Open(dir + "/small.csv")
	if err != nil {
		result(name, err, "")
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	result(name, err, fmt.Sprintf("%d entries (sorted by name: %v): %s; small.csv sha256 %s", len(entries), sorted, strings.Join(parts, ", "), sha(b)))
	return err
}

// knownHostsAlgos asks for the key types a known_hosts file holds.
func knownHostsAlgos(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var lines []string
	for len(b) > 0 {
		_, _, key, _, rest, err := ssh.ParseKnownHosts(b)
		if err != nil {
			break
		}
		lines = append(lines, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))))
		b = rest
	}
	return algosFor(lines...)
}

// penaltyTrial: OpenSSH 9.8 and later penalise a source address whose
// connections end without a login. Every test connection to a container
// comes from the one bridge address, so a run of refused host keys (the
// client hangs up before logging in) can lock the good tests out.
func penaltyTrial(addr, user, edKey, hostED string, algos []string) {
	wrong := os.Getenv("SPIKE_SFTP_HOSTKEY_WRONG")
	for i := 0; i < 25; i++ {
		dialSFTP(addr, user, keyAuth(edKey, ""), pinned(wrong), algos)
	}
	c, err := dialSFTP(addr, user, keyAuth(edKey, ""), pinned(hostED), algos)
	closeOK(c)
	if err != nil {
		expectFail("good login after 25 refused host keys from one address", err)
		return
	}
	result("good login after 25 refused host keys from one address", nil, "logged in: no penalty applied")
}
