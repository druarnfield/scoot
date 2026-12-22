package mssql

import (
	"regexp"
	"strconv"
	"strings"
)

// Error is the one error type for anything SQL Server, the extension or the
// driver refused. Every statement this package sends returns its failure as
// one. An error of the extension's, which the target is still reached
// through, is read from its text (parse); an error of a Session's is
// recognised by the driver's type and worded by scoot (sessionerror.go).
type Error struct {
	// Number is the SQL Server error number, or zero when there is none, as
	// for a timeout or a lost connection.
	Number int
	// Text is the failure's text: as the extension gave it, or as scoot
	// worded a driver's error.
	Text string
	// Cause is the error the text was read from.
	Cause error
	// refused says the server refused the login (LoginRefused).
	refused bool
}

func (e *Error) Error() string { return e.Text }

func (e *Error) Unwrap() error { return e.Cause }

// The extension writes a SQL Server error number in three ways: from a
// statement that returns no rows, from one that returns rows, and from a
// write through the attached catalog.
var numberForms = []*regexp.Regexp{
	regexp.MustCompile(`SQL Server error (\d+):`),
	regexp.MustCompile(`SQL Server error \[(\d+), severity \d+\]`),
	regexp.MustCompile(`(?:INSERT|BCP|COPY)[^\n]*?\[(\d+)\] `),
	regexp.MustCompile(`server error (\d+)[ ,)]`),
}

// parse turns an error from DuckDB into an *Error. It returns nil for nil.
func parse(err error) *Error {
	if err == nil {
		return nil
	}
	text := err.Error()
	// DuckDB follows the message with the statement and a caret line.
	if i := strings.Index(text, "\n\nLINE "); i >= 0 {
		text = text[:i]
	}
	text = certificateAdvice(strings.TrimSpace(text))
	e := &Error{Text: text, Cause: err}
	for _, form := range numberForms {
		if m := form.FindStringSubmatch(text); m != nil {
			e.Number, _ = strconv.Atoi(m[1])
			break
		}
	}
	return e
}

// asError keeps a nil error nil: a nil *Error in an error is not nil.
func asError(err error) error {
	if e := parse(err); e != nil {
		return e
	}
	return nil
}

// extensionAdvice starts what the extension advises after a certificate
// refusal, in connection-string keys a project file does not have.
const extensionAdvice = ". Set TrustServerCertificate=yes"

// CertificateAdvice is what scoot advises after a certificate refusal, in
// the project file's own keys.
const CertificateAdvice = "Give scoot the CA that issued the server's certificate by setting SSL_CERT_FILE to a bundle holding it; " +
	"or set host_name_in_certificate to the name the certificate was issued for; " +
	"or set trust_server_certificate: true to accept the certificate without verifying it"

// certificateAdvice keeps the extension's reason for refusing a server's
// certificate and replaces its trailing advice with scoot's.
func certificateAdvice(text string) string {
	if !strings.Contains(text, "certificate verification failed") {
		return text
	}
	i := strings.Index(text, extensionAdvice)
	if i < 0 {
		return text
	}
	return text[:i] + ". " + CertificateAdvice
}
