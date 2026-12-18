package mssql

import (
	"errors"
	"strings"
	"testing"
)

// The texts are what the extension returned on the dev server.
func TestAnErrorCarriesTheSQLServerNumberAndTheRawText(t *testing.T) {
	cases := []struct {
		name, text string
		number     int
		raw        string
	}{
		{
			"a statement with no rows",
			"Invalid Input Error: MSSQL execution error: SQL Server error 8134: Divide by zero error encountered.",
			8134, "Invalid Input Error: MSSQL execution error: SQL Server error 8134: Divide by zero error encountered.",
		},
		{
			"a statement with rows, with DuckDB's caret lines",
			"Invalid Input Error: SQL Server error [208, severity 16]: Invalid object name 'tempdb.dbo.x'.\n\nLINE 1: SELECT * FROM mssql_scan('env', 'SELECT 1')\n                      ^^^^^",
			208, "Invalid Input Error: SQL Server error [208, severity 16]: Invalid object name 'tempdb.dbo.x'.",
		},
		{
			"a write through the attached catalog",
			"IO Error: INSERT failed at statement 0 (rows 0-2): [2628] String or binary data would be truncated in table 'tempdb.dbo.x', column 'name'. Truncated value: 'xxxxxxxxxx'.; rolled back, the 0 row(s) from the batches before it included",
			2628, "",
		},
		{
			"a timeout has no number",
			"Invalid Input Error: MSSQL execution error: Query timeout",
			0, "Invalid Input Error: MSSQL execution error: Query timeout",
		},
		{
			"an aborted transaction has no number",
			"TransactionContext Error: Current transaction is aborted (please ROLLBACK)",
			0, "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cause := errors.New(c.text)
			got := parse(cause)
			if got.Number != c.number {
				t.Errorf("Number = %d, want %d", got.Number, c.number)
			}
			if c.raw != "" && got.Text != c.raw {
				t.Errorf("Text = %q, want %q", got.Text, c.raw)
			}
			if !errors.Is(got, cause) {
				t.Error("the error does not wrap its cause")
			}
		})
	}
	if asError(nil) != nil {
		t.Error("no error became an error")
	}
}

// The refusal is the one the tls-ca-bundle spike recorded; each reason is
// one the extension gives.
func TestACertificateRefusalKeepsTheReasonAndAdvisesInTheProjectFilesKeys(t *testing.T) {
	for _, reason := range []string{"unable to get local issuer certificate", "hostname mismatch", "IP address mismatch", "self-signed certificate"} {
		refusal := "Invalid Input Error: MSSQL connection validation failed: TLS negotiation failed to sql.scoot.test:1433 - check TLS configuration. " +
			"Details: TLS handshake failed: certificate verification failed for sql.scoot.test: " + reason
		got := parse(errors.New(refusal + ". Set TrustServerCertificate=yes to accept this server's certificate without verification, " +
			"or HostNameInCertificate=<name> if the certificate is valid but issued for a different name")).Text
		if want := refusal + ". " + CertificateAdvice; got != want {
			t.Errorf("%s:\n got %q\nwant %q", reason, got, want)
		}
	}
	for _, key := range []string{"host_name_in_certificate", "trust_server_certificate", "SSL_CERT_FILE"} {
		if !strings.Contains(CertificateAdvice, key) {
			t.Errorf("the advice does not name %s: %q", key, CertificateAdvice)
		}
	}
	// Any other failure is relayed as the extension wrote it.
	other := "Invalid Input Error: MSSQL connection validation failed: Authentication failed for user 'sa' (server error 18456, state 1)"
	if got := parse(errors.New(other)); got.Text != other || got.Number != 18456 {
		t.Errorf("a refused login became %+v", got)
	}
}

// Only a timed-out wait says another holder has the lock. The other
// negative codes of sp_getapplock are the request failing, and must not be
// reported as a lock that is held.
func TestALockRequestThatFailedIsAnErrorNotALockSomeoneHolds(t *testing.T) {
	for rc, want := range map[int64]struct {
		granted bool
		failed  bool
	}{0: {true, false}, 1: {true, false}, -1: {false, false}, -2: {false, true}, -3: {false, true}, -999: {false, true}} {
		granted, err := lockResult(rc)
		if granted != want.granted || (err != nil) != want.failed {
			t.Errorf("return code %d: granted %t, error %v; want granted %t, an error %t", rc, granted, err, want.granted, want.failed)
		}
	}
}
