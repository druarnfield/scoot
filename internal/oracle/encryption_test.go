package oracle_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/oracle"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Every refusal over TCPS comes at connect, is that scoot could not connect
// and never a refused login, and advises only what can help with the keys in
// force (ADR 0017). The CA is not one the test binary's system trusts.
func TestARefusalOverTCPSAdvisesOnlyWhatCanHelp(t *testing.T) {
	t.Parallel()
	tcps := testdb.OracleTCPS(t)
	plain, _ := testdb.Oracle()
	wallet := func(content []byte) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "cwallet.sso"), content, 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	whole, err := os.ReadFile(filepath.Join(testdb.TCPSFixture("client"), "cwallet.sso"))
	if err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "no-such-wallet")
	const ca, trust = "SSL_CERT_FILE", "trust_server_certificate: true"
	for name, c := range map[string]struct {
		change func(*oracle.Config)
		says   []string
		not    []string
	}{
		"a CA nothing trusts": {func(*oracle.Config) {},
			[]string{"unknown authority", ca, "wallet", trust}, nil},
		"a wallet that trusts another CA": {func(c *oracle.Config) { c.Wallet = testdb.TCPSFixture("other") },
			[]string{"unknown authority", "wallet", trust}, []string{ca}},
		"a wallet that holds no certificate": {func(c *oracle.Config) { c.Wallet = testdb.TCPSFixture("empty") },
			[]string{"unknown authority", "holds no certificate", ca, trust}, nil},
		"a host the certificate does not name": {func(c *oracle.Config) { c.Wallet, c.Host = testdb.TCPSFixture("client"), "127.0.0.1" },
			[]string{"127.0.0.1", "write the host", "without the wallet, set " + trust}, []string{ca, "add the CA"}},
		"no wallet there": {func(c *oracle.Config) { c.Wallet = missing },
			[]string{missing, "cwallet.sso", "no such file"}, []string{ca, trust}},
		"a file that is not a wallet": {func(c *oracle.Config) { c.Wallet = wallet([]byte("this is not a wallet, whatever its name says")) },
			[]string{"cwallet.sso", "auto-login"}, []string{ca, trust}},
		"a wallet cut short": {func(c *oracle.Config) { c.Wallet = wallet(whole[:60]) },
			[]string{"cwallet.sso", "auto-login"}, []string{ca, trust, "native"}},
		"tcps asked of the TCP port": {func(c *oracle.Config) { c.Port, c.TrustServerCertificate = plain.Port, true },
			[]string{"tcps: true", "port"}, []string{ca}},
		"TCP asked of the TCPS port": {func(c *oracle.Config) { c.TCPS = false },
			[]string{"the port may be the listener's TCPS port", "set tcps: true"}, []string{ca, "certificate", "wallet"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := connect(t, func(cfg *oracle.Config) {
				*cfg = tcps
				c.change(cfg)
			})
			if err == nil {
				t.Fatal("connected")
			}
			text := err.Error()
			for _, want := range append(c.says, "could not connect to the Oracle server at") {
				if !strings.Contains(text, want) {
					t.Errorf("the error does not say %q: %s", want, text)
				}
			}
			for _, not := range append(c.not, tcps.Password, "\n") {
				if strings.Contains(text, not) {
					t.Errorf("the error says %q, which cannot help or must not show: %s", not, text)
				}
			}
			if oracle.LoginRefused(err) {
				t.Errorf("a refused login: %s", text)
			}
		})
	}
}

func TestALoginRefusedOverTCPSIsARefusedLogin(t *testing.T) {
	t.Parallel()
	tcps := testdb.OracleTCPS(t)
	_, err := connect(t, func(c *oracle.Config) {
		*c = tcps
		c.Wallet, c.Password = testdb.TCPSFixture("client"), "not the password"
	})
	if !oracle.LoginRefused(err) {
		t.Errorf("error = %v, want a refused login", err)
	}
}

// An extract is the same over TCPS and under native encryption as over plain
// TCP.
func TestAnExtractIsTheSameWhateverTheEncryption(t *testing.T) {
	t.Parallel()
	tcps := testdb.OracleTCPS(t)
	const query = "SELECT LEVEL AS N, RPAD('é' || LEVEL, 300, 'x') AS WORD, DATE '2026-12-22' + LEVEL AS D FROM DUAL CONNECT BY LEVEL <= 3000"
	read := func(change func(*oracle.Config)) string {
		t.Helper()
		d, err := connect(t, change)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := d.QueryColumns(context.Background(), query)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.StageQuery(context.Background(), "same", query, columns); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(staged(t, d, "same"))
	}
	want := read(func(*oracle.Config) {})
	if got := read(func(c *oracle.Config) { c.NativeEncryption, c.DataIntegrity = "required", "required" }); got != want {
		t.Error("the rows differ under native encryption")
	}
	if got := read(func(c *oracle.Config) { *c = tcps; c.TrustServerCertificate = true }); got != want {
		t.Error("the rows differ over TCPS")
	}
	if got := read(func(c *oracle.Config) {
		*c = tcps
		c.TrustServerCertificate, c.NativeEncryption, c.DataIntegrity = true, "required", "required"
	}); got != want {
		t.Error("the rows differ over TCPS with native encryption")
	}
}
