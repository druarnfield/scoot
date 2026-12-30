package oracle

import (
	"context"
	"crypto/tls"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"

	"github.com/sijms/go-ora/v3/network"

	"github.com/druarnfield/scoot/internal/duck"
)

// Error is the error for anything that failed on an Oracle connection,
// recognised by the driver's type and code and worded by scoot (ADR 0018).
// It holds no cell's value, no statement and no password.
type Error struct {
	// Code is Oracle's code, the 1017 of ORA-01017, for an error the server
	// sent; zero for any other.
	Code int
	Text string
	// Cause is the error the text was made from.
	Cause error
}

func (e *Error) Error() string { return e.Text }

func (e *Error) Unwrap() error { return e.Cause }

// The codes with which a server refuses a login: a wrong user or password,
// a locked account, an expired password, and a user with no privilege to
// log on. A code is added when a test has shown it (ADR 0018).
var loginRefused = map[int]bool{1017: true, 28000: true, 28001: true, 1045: true}

// refusedLevel is the server refusing the native encryption or integrity
// level a connection asked for.
const refusedLevel = 12660

// LoginRefused reports whether the error is the server refusing the login.
// Every other error of Connect is that scoot could not connect.
func LoginRefused(err error) bool {
	var e *Error
	return errors.As(err, &e) && loginRefused[e.Code]
}

// doing is what a connection was doing when it failed.
type doing int

const (
	connecting doing = iota
	reading
)

// failed words an error of the driver's. Any error under a context that is
// done is the cancel, whatever the driver made of it, or the limit of the
// connect running out: that is a server scoot could not connect to, and is
// no context's error, so that it is tried again as any other is.
func (d *Database) failed(ctx context.Context, err error, at doing) error {
	if ctx.Err() != nil {
		cause := context.Cause(ctx)
		if limit, ok := cause.(*unanswered); ok {
			return &Error{Text: fmt.Sprintf("could not connect to the Oracle server at %s: %v", d.address(), limit), Cause: limit}
		}
		return &Error{Text: cause.Error(), Cause: fmt.Errorf("%w: %w", ctx.Err(), err)}
	}
	var (
		mine   *Error
		decode *DecodeError
		server *network.OracleError
		dial   *net.OpError
		lookup *net.DNSError

		certificate *tls.CertificateVerificationError
	)
	switch {
	case errors.As(err, &mine):
		return mine
	case errors.As(err, &decode):
		return &Error{Text: decode.Error() + ": scoot cannot read the value; in a query, cast the column or leave it out", Cause: err}
	case errors.As(err, &server):
		return d.serverError(server, at)
	case errors.As(err, &lookup):
		return &Error{Text: fmt.Sprintf("could not connect to the Oracle server at %s: no address was found for the host", d.address()), Cause: err}
	case errors.As(err, &certificate):
		return &Error{Text: d.certificateRefused(certificate), Cause: err}
	case at == connecting && errors.Is(err, io.EOF):
		text := fmt.Sprintf("could not connect to the Oracle server at %s: the server closed the connection during the handshake", d.address())
		if d.cfg.TCPS {
			text += "; with tcps: true the port must be the listener's TCPS port"
		}
		return &Error{Text: text + d.mayBeTCPS(), Cause: err}
	case at == connecting && errors.Is(err, brokenByPeer) && errors.As(err, &dial):
		return &Error{Text: fmt.Sprintf("could not connect to the Oracle server at %s: %v", d.address(), dial.Err) + d.mayBeTCPS(), Cause: err}
	case at == connecting && errors.As(err, &dial):
		return &Error{Text: fmt.Sprintf("could not connect to the Oracle server at %s: %v", d.address(), dial.Err), Cause: err}
	case at == connecting:
		return &Error{Text: fmt.Sprintf("could not connect to the Oracle server at %s: %s", d.address(), withoutPosition(err.Error())), Cause: err}
	case lost(err):
		text := fmt.Sprintf("the connection to the Oracle server at %s was lost", d.address())
		duck.TraceLost(ctx, text, err.Error())
		return &Error{Text: text, Cause: err}
	}
	return &Error{Text: withoutPosition(err.Error()), Cause: err}
}

// mayBeTCPS is the advice for a handshake the server ended by resetting or
// closing the connection, as a TCPS port does when it is asked for TCP. It
// is "may be": a firewall does the same. There is none with tcps on, nor
// once the login is through, when the port has shown that it speaks TCP.
func (d *Database) mayBeTCPS() string {
	if d.cfg.TCPS || d.conn != nil {
		return ""
	}
	return "; the port may be the listener's TCPS port: if it is, set tcps: true"
}

// lost says the error is the connection going away under a statement: the
// driver's word for a session it can no longer use, or the network's.
func lost(err error) bool {
	var broken *net.OpError
	return errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) || errors.Is(err, net.ErrClosed) || errors.As(err, &broken)
}

// serverError words an error the server sent: its own message, with its
// code, without the driver's character position.
func (d *Database) serverError(server *network.OracleError, at doing) error {
	message := serverMessage(server)
	e := &Error{Code: server.ErrCode, Text: message, Cause: server}
	switch {
	case loginRefused[server.ErrCode]:
		e.Text = fmt.Sprintf("the Oracle server at %s refused the login: %s", d.address(), message)
	case server.ErrCode == refusedLevel:
		e.Text = fmt.Sprintf("could not connect to the Oracle server at %s: the server refused the connection's native encryption or data integrity level (%s): %s", d.address(), d.cfg.levels(), message)
	case at == connecting:
		e.Text = fmt.Sprintf("could not connect to the Oracle server at %s: %s", d.address(), message)
	}
	return e
}

// serverMessage is the server's message, trimmed. The driver adds its
// character position only when the error is printed, so the message itself
// has none. A line that only points at Oracle's help pages is left out.
func serverMessage(server *network.OracleError) string {
	// Printing the error fills in the message of a code the driver made.
	_ = server.Error()
	var lines []string
	for _, line := range strings.Split(server.ErrMsg, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Help: ") {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return fmt.Sprintf("ORA-%05d", server.ErrCode)
	}
	return strings.Join(lines, "\n")
}

// withoutPosition is an error's text without the character position go-ora
// ends a server error with, which counts into SQL scoot generated.
func withoutPosition(text string) string {
	if i := strings.Index(text, " error occur at position: "); i >= 0 {
		text = text[:i]
	}
	return strings.TrimSpace(text)
}
