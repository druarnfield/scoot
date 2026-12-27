package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jlaffaye/ftp"
)

// runFTP tries jlaffaye/ftp against vsftpd, whose require_ssl_reuse is YES
// by default: every TLS data connection must resume the control
// connection's TLS session.
func runFTP(args []string) error {
	fs := flag.NewFlagSet("ftp", flag.ExitOnError)
	explicit := fs.String("explicit", "127.0.0.1:23821", "vsftpd with explicit FTPS (AUTH TLS)")
	implicit := fs.String("implicit", "127.0.0.1:23890", "vsftpd with implicit FTPS")
	plain := fs.String("plain", "127.0.0.1:23824", "vsftpd with no TLS")
	caFile := fs.String("ca", "", "the CA that signed the server certificate")
	user := fs.String("user", "testuser", "login")
	pass := fs.String("pass-env", "SPIKE_FTP_PASS", "variable holding the password")
	container := fs.String("container", "", "explicit server's container, for the stall trial")
	mlsd := fs.String("mlsd", "", "only try pure-ftpd (MLSD, optional TLS) at this address")
	fs.Parse(args)

	password := os.Getenv(*pass)
	pem, err := os.ReadFile(*caFile)
	if err != nil {
		return err
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)

	// The certificate names ftp.test and 127.0.0.1.
	withCache := func(serverName string, max uint16) *tls.Config {
		return &tls.Config{RootCAs: pool, ServerName: serverName, MaxVersion: max, ClientSessionCache: tls.NewLRUClientSessionCache(8)}
	}
	noCache := func(serverName string, max uint16) *tls.Config {
		return &tls.Config{RootCAs: pool, ServerName: serverName, MaxVersion: max}
	}

	if *mlsd != "" {
		return runPureFTPd(*mlsd, *user, password, withCache, noCache)
	}

	err = retry(60*time.Second, func() error {
		c, err := ftp.Dial(*explicit, ftp.DialWithExplicitTLS(withCache("ftp.test", 0)), ftp.DialWithTimeout(5*time.Second))
		if err == nil {
			err = c.Login(*user, password)
			c.Quit()
		}
		return err
	})
	result("explicit: first login after docker run", err, "after "+sinceStart())
	if err != nil {
		return err
	}

	// Seed: upload over the protocol, as a test would. Under TLS 1.3 first,
	// then 1.2.
	err = seedFTP(*explicit, *user, password, ftp.DialWithExplicitTLS(withCache("ftp.test", 0)))
	result("seed 8 MiB by STOR over explicit FTPS, TLS 1.3", err, "small.csv and big.bin uploaded")
	for _, addr := range []string{*explicit, *implicit} {
		opt := ftp.DialWithExplicitTLS(withCache("ftp.test", tls.VersionTLS12))
		if addr == *implicit {
			opt = ftp.DialWithTLS(withCache("ftp.test", tls.VersionTLS12))
		}
		err = retry(30*time.Second, func() error { return seedFTP(addr, *user, password, opt) })
		result("seed 8 MiB by STOR, TLS 1.2 at most, "+addr, err, "small.csv and big.bin uploaded")
		if err != nil {
			return err
		}
	}

	type trial struct {
		name   string
		addr   string
		opt    ftp.DialOption
		expect bool // whether a listing should work
	}
	trials := []trial{
		{"explicit, no session cache (library default)", *explicit, ftp.DialWithExplicitTLS(noCache("ftp.test", 0)), false},
		{"explicit, session cache, TLS 1.3", *explicit, ftp.DialWithExplicitTLS(withCache("ftp.test", 0)), true},
		{"explicit, session cache, TLS 1.2 at most", *explicit, ftp.DialWithExplicitTLS(withCache("ftp.test", tls.VersionTLS12)), true},
		{"explicit, session cache, ServerName is the IP", *explicit, ftp.DialWithExplicitTLS(withCache("127.0.0.1", 0)), true},
		{"explicit, session cache, no ServerName, skip verify", *explicit, ftp.DialWithExplicitTLS(&tls.Config{InsecureSkipVerify: true, ClientSessionCache: tls.NewLRUClientSessionCache(8)}), false},
		{"implicit, no session cache", *implicit, ftp.DialWithTLS(noCache("ftp.test", 0)), false},
		{"implicit, session cache, TLS 1.3", *implicit, ftp.DialWithTLS(withCache("ftp.test", 0)), true},
		{"implicit, session cache, TLS 1.2 at most", *implicit, ftp.DialWithTLS(withCache("ftp.test", tls.VersionTLS12)), true},
		{"implicit, session cache, no ServerName in config", *implicit, ftp.DialWithTLS(&tls.Config{RootCAs: pool, ClientSessionCache: tls.NewLRUClientSessionCache(8)}), false},
	}
	for _, t := range trials {
		detail, err := listFetch(t.addr, *user, password, t.opt)
		if t.expect {
			result(t.name, err, detail)
		} else if err != nil {
			expectFail(t.name, err)
		} else {
			result(t.name+" (expected to fail)", nil, "but it worked: "+detail)
		}
	}

	// Wrong certificate name, and explicit TLS asked of a server with none.
	_, err = listFetch(*explicit, *user, password, ftp.DialWithExplicitTLS(withCache("other.test", 0)))
	expectFail("explicit, certificate for another name", err)
	_, err = listFetch(*plain, *user, password, ftp.DialWithExplicitTLS(withCache("ftp.test", 0)))
	expectFail("explicit TLS asked of a plain FTP server", err)
	_, err = listFetch(*explicit, *user, password)
	expectFail("plain FTP against the TLS-only server", err)
	err = retry(30*time.Second, func() error { return seedFTP(*plain, *user, password) })
	if err == nil {
		var d string
		d, err = listFetch(*plain, *user, password)
		result("plain FTP (encrypt: disable)", err, d)
	} else {
		result("plain FTP (encrypt: disable)", err, "")
	}
	_, err = listFetch(*explicit, *user, "not-the-password", ftp.DialWithExplicitTLS(withCache("ftp.test", 0)))
	expectFail("wrong password", err)

	// The server stops sending in the middle of a RETR.
	if *container != "" {
		c, err := ftp.Dial(*explicit, ftp.DialWithExplicitTLS(withCache("ftp.test", 0)), ftp.DialWithTimeout(5*time.Second))
		if err == nil {
			err = c.Login(*user, password)
		}
		if err != nil {
			result("stall mid-fetch", err, "")
		} else {
			r, err := c.Retr("big.bin")
			if err != nil {
				result("stall mid-fetch", err, "")
			} else {
				stallTrial("stall mid-fetch (docker pause), 3s watchdog", *container, 8<<20, readLoop(r), r.Close, 3*time.Second)
			}
		}
	}
	return nil
}

func seedFTP(addr, user, pass string, opts ...ftp.DialOption) error {
	opts = append(opts, ftp.DialWithTimeout(5*time.Second))
	c, err := ftp.Dial(addr, opts...)
	if err != nil {
		return err
	}
	defer c.Quit()
	if err := c.Login(user, pass); err != nil {
		return err
	}
	if err := c.Stor("small.csv", strings.NewReader(smallCSV)); err != nil {
		return err
	}
	return c.Stor("big.bin", bytes.NewReader(bigBlob()))
}

const smallCSV = "id,name\n1,alpha\n2,beta\n"

func bigBlob() []byte {
	b := make([]byte, 8<<20)
	for i := range b {
		b[i] = byte(i * 7)
	}
	return b
}

func listFetch(addr, user, pass string, opts ...ftp.DialOption) (string, error) {
	opts = append(opts, ftp.DialWithTimeout(5*time.Second))
	c, err := ftp.Dial(addr, opts...)
	if err != nil {
		return "", fmt.Errorf("dial: %w", err)
	}
	defer c.Quit()
	if err := c.Login(user, pass); err != nil {
		return "", fmt.Errorf("login: %w", err)
	}
	entries, err := c.List(".")
	if err != nil {
		return "", fmt.Errorf("list: %w", err)
	}
	var parts []string
	for _, e := range entries {
		parts = append(parts, fmt.Sprintf("%s %dB %s", e.Name, e.Size, e.Time.Format("2006-01-02T15:04:05")))
	}
	r, err := c.Retr("small.csv")
	if err != nil {
		return "", fmt.Errorf("retr: %w", err)
	}
	b, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		return "", fmt.Errorf("read: %w", err)
	}
	mdtm := "no MDTM"
	if c.IsGetTimeSupported() {
		if t, err := c.GetTime("small.csv"); err == nil {
			mdtm = "MDTM " + t.Format(time.RFC3339Nano)
		}
	}
	return fmt.Sprintf("LIST precise time: %v; %s; %s; small.csv sha256 %s", c.IsTimePreciseInList(), strings.Join(parts, ", "), mdtm, sha(b)), nil
}

// runPureFTPd: a second FTP server, which has MLSD (vsftpd has not) and
// optional explicit TLS.
func runPureFTPd(addr, user, password string, withCache, noCache func(string, uint16) *tls.Config) error {
	err := retry(60*time.Second, func() error { return seedFTP(addr, user, password) })
	result("pure-ftpd: seed over plain FTP after docker run", err, "after "+sinceStart())
	if err != nil {
		return err
	}
	d, err := listFetch(addr, user, password)
	result("pure-ftpd: plain FTP", err, d)
	d, err = listFetch(addr, user, password, ftp.DialWithExplicitTLS(noCache("ftp.test", 0)))
	result("pure-ftpd: explicit, no session cache", err, d)
	d, err = listFetch(addr, user, password, ftp.DialWithExplicitTLS(withCache("ftp.test", 0)))
	result("pure-ftpd: explicit, session cache, TLS 1.3", err, d)
	err = seedFTP(addr, user, password, ftp.DialWithExplicitTLS(withCache("ftp.test", 0)))
	result("pure-ftpd: seed 8 MiB by STOR, explicit, TLS 1.3", err, "uploaded")
	return nil
}
