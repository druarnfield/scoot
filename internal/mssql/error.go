package mssql

import (
	"errors"

	mssqldb "github.com/microsoft/go-mssqldb"
)

// Error is the one error type for anything SQL Server or the driver refused.
// Every statement and every load this package sends returns its failure as
// one. An error of the driver's is recognised by its type and worded by
// scoot (sessionerror.go).
type Error struct {
	// Number is the SQL Server error number, or zero when there is none, as
	// for a timeout or a lost connection.
	Number int
	// Text is the failure's text, as scoot worded the driver's error.
	Text string
	// Cause is the error the text was read from.
	Cause error
	// refused says the server refused the login (LoginRefused).
	refused bool
}

func (e *Error) Error() string { return e.Text }

func (e *Error) Unwrap() error { return e.Cause }

// Has reports whether the server sent the error number anywhere in the
// reply that failed: Number is only the first of them.
func (e *Error) Has(number int) bool {
	if e.Number == number {
		return true
	}
	var server mssqldb.Error
	if !errors.As(e.Cause, &server) {
		return false
	}
	for _, one := range server.All {
		if int(one.Number) == number {
			return true
		}
	}
	return false
}

// CertificateAdvice is what scoot advises after a certificate refusal, in
// the project file's own keys.
const CertificateAdvice = "Give scoot the CA that issued the server's certificate by setting SSL_CERT_FILE to a bundle holding it; " +
	"or set host_name_in_certificate to the name the certificate was issued for; " +
	"or set trust_server_certificate: true to accept the certificate without verifying it"
