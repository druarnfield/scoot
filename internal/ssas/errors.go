package ssas

// What scoot says when an SSAS source cannot be reached (SSAS spec #123,
// section 12). `doctor` and a pipeline run both fail through here, so both
// say the same. Each error keeps the client's under it: errors.As finds the
// *xmla.Error, whose Kind decides what is retried.

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"syscall"

	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/xmla"
)

const (
	// browserPort is the port the client asks the SQL Server Browser on.
	browserPort = "2382"
	// stateStopped is the one INSTANCE_STATE that is given a meaning, and
	// only in a message: the client connects whatever the state says.
	stateStopped = 1
	// codeDatabase is the code for a database that does not exist, and for
	// one the account has no role on.
	codeDatabase = "0xC1180001"
)

// failure is a client's error in scoot's words.
type failure struct {
	text string
	err  error
}

func (f *failure) Error() string { return f.text }
func (f *failure) Unwrap() error { return f.err }

// openFailure words an error of xmla.Open. addr is the host and port last
// dialled, and connected says whether that dial gave a socket.
func openFailure(cfg Config, addr string, connected bool, err error) error {
	var e *xmla.Error
	if !errors.As(err, &e) {
		return err
	}
	say := func(format string, args ...any) error {
		return &failure{text: fmt.Sprintf(format, args...), err: err}
	}
	switch {
	case errors.Is(err, xmla.ErrUnknownInstance):
		return say("the SQL Server Browser on %s knows no Analysis Services instance named %s. Check the name; upper and lower case do not matter.",
			cfg.Host, cfg.Instance)
	case e.Kind == xmla.Connection && cfg.Instance != "" && e.Instance == nil:
		return say("cannot reach the SQL Server Browser on %s to look up instance %s: %s. "+
			"The Browser service may be stopped or disabled (setup leaves it disabled), or the port may be blocked. "+
			"Start it, or give the source a port in place of an instance.",
			net.JoinHostPort(cfg.Host, browserPort), cfg.Instance, cause(e))
	case e.Kind == xmla.Connection && !connected && e.Instance != nil:
		did := "could not be connected to"
		if errors.Is(err, syscall.ECONNREFUSED) {
			did = "refused the connection"
		}
		stopped := ""
		if e.Instance.State == stateStopped {
			stopped = " The Browser reports it as stopped."
		}
		return say("instance %s on %s is known to the SQL Server Browser but %s on port %d: %s.%s Start the Analysis Services service for that instance.",
			cfg.Instance, cfg.Host, did, e.Instance.Port, cause(e), stopped)
	case e.Kind == xmla.Connection && !connected:
		return say("could not connect to %s: %s", addr, cause(e))
	case e.Kind == xmla.Refused && connected && e.Unwrap() != nil:
		// The socket was closed on the login. A refusal the server put in
		// words has no error under it, and is left in those words.
		return say("%s closed the connection during login as %s. The server gives no reason. "+
			"Check the account and its password, and that the account may connect to this server.", addr, cfg.User)
	}
	return err
}

// Refused reports whether an error of Open is the server's refusal: the
// login above all. The answer was no, and asking again repeats the bad
// login, so nothing tries it again.
func Refused(err error) bool {
	var e *xmla.Error
	return errors.As(err, &e) && e.Kind == xmla.Refused
}

// statementFailure words an error of a statement. A database that cannot be
// opened is met by the first statement and not at login. A connection that
// was lost, the session the server no longer holds among them, is said to be
// the one to this host and port. Any other error is left as it is, with the
// server's code and message in it.
func (c *Connection) statementFailure(err error) error {
	var e *xmla.Error
	switch {
	case !errors.As(err, &e):
	case e.Kind == xmla.Statement && e.Code == codeDatabase:
		return &failure{err: err, text: fmt.Sprintf("logged in to %s as %s, but database %s could not be opened: %s %s. "+
			"The database does not exist, or the account has no role on it; the server gives the same code for both.",
			c.addr, c.user, c.database, e.Code, strings.TrimSuffix(strings.TrimSpace(e.Message), "."))}
	case e.Kind == xmla.Connection:
		return &failure{err: err, text: fmt.Sprintf("the connection to %s was lost: %v", c.addr, err)}
	}
	return err
}

// rowsFailure words an error that ended a statement's rows, a late error:
// the statement's failure, and how many rows had arrived before it.
func (c *Connection) rowsFailure(err error, arrived int64) error {
	var e *xmla.Error
	if !errors.As(err, &e) {
		return err
	}
	err = c.statementFailure(err)
	return &failure{err: err, text: fmt.Sprintf("%v (%s had arrived)", err, numtext.Count(arrived, "row"))}
}

// cause is why a connection failed, as the operating system says it, without
// the address that Go's net package puts before it.
func cause(e *xmla.Error) string {
	var number syscall.Errno
	under := e.Unwrap()
	switch {
	case errors.As(under, &number):
		return number.Error()
	case under == nil:
		return e.Error()
	}
	return under.Error()
}
