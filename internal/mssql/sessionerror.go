package mssql

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"

	mssqldb "github.com/microsoft/go-mssqldb"

	"github.com/druarnfield/scoot/internal/mssql/encoder"
	"github.com/druarnfield/scoot/internal/numtext"
)

// The errors of a Session, and of a Server's and a Tx's statements, are recognised by the driver's type and the
// server's number and worded by scoot (ADR 0018): none holds a cell's value,
// a statement or a password. A certificate refusal is the one failure
// matched on text, because go-mssqldb gives it no type.

// loginRefused is the numbers with which a server refuses a login. A number
// is added when a test has shown it (ADR 0018): a locked or expired login
// (18486, 18487, 18488) is not here until one has.
var loginRefused = map[int]bool{18456: true}

// LoginRefused reports whether the error is the server refusing the login.
// Every other error of OpenSession is that scoot could not connect.
func LoginRefused(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.refused
}

// doing is what a session was doing when it failed.
type doing int

const (
	connecting doing = iota
	reading
)

// failed words an error of the driver's on the session's connection.
func (s *Session) failed(ctx context.Context, err error, at doing) error {
	return failed(ctx, s.address(), err, at)
}

// failed words an error of the driver's from the server at an address. Any
// error under a context that is done is the cancel, whatever the driver made
// of it.
func failed(ctx context.Context, address string, err error, at doing) error {
	if ctx.Err() != nil {
		cause := context.Cause(ctx)
		return &Error{Text: cause.Error(), Cause: fmt.Errorf("%w: %w", ctx.Err(), err)}
	}
	var (
		mine   *Error
		decode *DecodeError
		server mssqldb.Error
		dial   *net.OpError
		lookup *net.DNSError
		refuse *encoder.Refused
	)
	where := "the SQL Server at " + address
	switch {
	case errors.As(err, &mine):
		return mine
	case errors.As(err, &decode):
		return &Error{Text: decode.Error() + ": scoot cannot read the value; in a query, cast the column or leave it out", Cause: err}
	case errors.As(err, &refuse):
		return &Error{Text: fmt.Sprintf("%v. This is a fault in scoot: the check before writing should have stopped the value before anything was sent. Please report it, with the target column's type", refuse), Cause: err}
	case errors.As(err, &server):
		return serverError(address, server, at)
	case certificateRefused(err):
		return &Error{Text: fmt.Sprintf("could not connect to %s: it presented a certificate scoot does not accept: %s. %s",
			where, certificateReason(err), certificateAdviceFor(err)), Cause: err}
	case errors.As(err, &lookup):
		return &Error{Text: fmt.Sprintf("could not connect to %s: no address was found for the host", where), Cause: err}
	case at == connecting && errors.Is(err, os.ErrDeadlineExceeded):
		return &Error{Text: fmt.Sprintf("could not connect to %s: it took the connection and did not answer the login in time", where), Cause: err}
	case at == connecting && errors.Is(err, io.EOF):
		return &Error{Text: fmt.Sprintf("could not connect to %s: the server closed the connection during the handshake", where), Cause: err}
	case at == connecting && errors.As(err, &dial):
		return &Error{Text: fmt.Sprintf("could not connect to %s: %v", where, dial.Err), Cause: err}
	case at == connecting:
		return &Error{Text: fmt.Sprintf("could not connect to %s: %v", where, err), Cause: err}
	case lost(err):
		return &Error{Text: fmt.Sprintf("the connection to %s was lost", where), Cause: err}
	}
	return &Error{Text: err.Error(), Cause: err}
}

// readFailed words why a read failed, with the rows that had arrived when
// the connection was lost under it.
func (s *Session) readFailed(ctx context.Context, err error, rows int64) error {
	var (
		decode *DecodeError
		server mssqldb.Error
	)
	if ctx.Err() == nil && !errors.As(err, &decode) && !errors.As(err, &server) && lost(err) {
		e := s.failed(ctx, err, reading).(*Error)
		e.Text += ", after " + numtext.Count(rows, "row") + " had arrived"
		return e
	}
	return s.failed(ctx, err, reading)
}

// lost says the error is the connection going away under a statement: the
// driver's word for a session it can no longer use, or the network's.
func lost(err error) bool {
	var (
		broken *net.OpError
		stream mssqldb.StreamError
	)
	return errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) || errors.Is(err, net.ErrClosed) ||
		errors.As(err, &broken) || errors.As(err, &stream)
}

// serverError words what the server sent: every error of the reply in the
// order sent, each its message, then its number and state, and its
// procedure and line when it came from a procedure. The number kept is the
// first of severity 11 or higher: SQL Server sends the cause first, and the
// driver's own is the last.
func serverError(address string, server mssqldb.Error, at doing) error {
	all := server.All
	if len(all) == 0 {
		all = []mssqldb.Error{server}
	}
	e := &Error{Cause: server}
	messages := make([]string, len(all))
	for i, one := range all {
		if e.Number == 0 && one.Class >= 11 {
			e.Number = int(one.Number)
		}
		from := ""
		if one.ProcName != "" {
			from = fmt.Sprintf(", procedure %s, line %d", one.ProcName, one.LineNo)
		}
		messages[i] = fmt.Sprintf("%s (SQL Server error %d, state %d%s)", strings.TrimSpace(one.Message), one.Number, one.State, from)
		if loginRefused[int(one.Number)] {
			e.refused = true
		}
	}
	e.Text = strings.Join(messages, "\n")
	switch {
	case at == connecting && e.refused:
		e.Text = fmt.Sprintf("the SQL Server at %s refused the login: %s", address, e.Text)
	case at == connecting:
		e.Text = fmt.Sprintf("could not connect to the SQL Server at %s: %s", address, e.Text)
	}
	e.refused = e.refused && at == connecting
	return e
}

// certificateRefused says the error is the server's certificate failing its
// check, by the driver's text for it.
func certificateRefused(err error) bool {
	text := err.Error()
	return strings.Contains(text, "TLS Handshake failed") && strings.Contains(text, "x509:")
}

// certificateReason is why Go refused the certificate, in its own words.
func certificateReason(err error) string {
	text := err.Error()
	return strings.TrimSpace(text[strings.Index(text, "x509:"):])
}

// What scoot advises after a certificate refusal, in the project file's own
// keys, naming only what can help.
const (
	// The certificate names nothing a client can check it against, so no
	// name the author gives can match it.
	adviceNoNames = "The certificate has no subject alternative name, which host_name_in_certificate cannot make up for: " +
		"have the server's certificate reissued with one, or set trust_server_certificate: true to accept the certificate without verifying it"
	// The server was reached by an address and the certificate names no
	// address. It may still name a host.
	adviceNoAddress = "The certificate names no IP address. If it names a host, set host_name_in_certificate to that name; " +
		"if it has no subject alternative name at all, host_name_in_certificate cannot make up for it: " +
		"have the server's certificate reissued with one, or set trust_server_certificate: true to accept the certificate without verifying it"
	adviceUnknownIssuer = "Give scoot the CA that issued the server's certificate by setting SSL_CERT_FILE to a bundle holding it; " +
		"or set trust_server_certificate: true to accept the certificate without verifying it"
	adviceOtherName = "Set host_name_in_certificate to the name the certificate was issued for; " +
		"or set trust_server_certificate: true to accept the certificate without verifying it"
)

func certificateAdviceFor(err error) string {
	text := err.Error()
	holds := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(text, part) {
				return true
			}
		}
		return false
	}
	switch {
	case holds("doesn't contain any IP SANs"):
		return adviceNoAddress
	case holds("not valid for any names", "relies on legacy Common Name field"):
		return adviceNoNames
	case holds("certificate signed by unknown authority"):
		return adviceUnknownIssuer
	case holds("certificate is valid for", "certificate is not valid for"):
		return adviceOtherName
	}
	return CertificateAdvice
}
