// Package ftpsource is the driver of the file source kind ftp (file sources
// spec #394, sections 3 and 13; ADR 0028): it connects to an FTP server, with
// explicit TLS, implicit TLS or none, logs in with a password, and lists and
// fetches the data files under a root, in passive mode only. It reads and
// never writes.
//
// It is the only package that imports the FTP library, and it imports neither
// DuckDB nor anything of scoot's but the driver interface.
package ftpsource

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jlaffaye/ftp"

	"github.com/druarnfield/scoot/internal/filesource"
)

// The values of Config.Encrypt.
const (
	// Explicit asks for TLS on the control connection with AUTH TLS, and
	// fails when the server has none.
	Explicit = "explicit"
	// Implicit is TLS from the first byte.
	Implicit = "implicit"
	// Disable is plain FTP.
	Disable = "disable"
)

// Config is an ftp source with every value read.
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	// Root is the folder on the server every name is under. One that does
	// not start with a slash is under the folder the login starts in.
	Root string
	// Encrypt is Explicit, Implicit or Disable. Data connections are
	// encrypted whenever the control connection is.
	Encrypt string
	// How the server's certificate is checked, under TLS. Certificate is the
	// path of a CA file that replaces the system's, HostNameInCertificate the
	// name asked for in place of Host, and TLSMin the oldest version of TLS
	// taken, one of 1.0 to 1.3; empty is Go's default.
	TrustServerCertificate bool
	HostNameInCertificate  string
	Certificate            string
	TLSMin                 string
}

// The limits no setting changes (ADR 0028, ADR 0020). They are variables so
// that a test can wait less.
var (
	// connectWithin is how long reaching the host and logging in may take
	// together, and how long opening one data connection may.
	connectWithin = 30 * time.Second
	// silence is how long the server may send nothing, on the control
	// connection and on the data connection, while it is asked for something,
	// before the connection is taken for lost.
	silence = time.Minute
	// closeWithin is how long the goodbye of a close may take, before the
	// connection is cut without one.
	closeWithin = 2 * time.Second
)

// Part is the part of connecting that a failure is of.
type Part string

const (
	// PartReach is reaching the host: its name, its port, its greeting.
	PartReach Part = "reach the host"
	// PartEncrypt is turning TLS on.
	PartEncrypt Part = "encrypt the connection"
	// PartCertificate is the check of the server's certificate.
	PartCertificate Part = "check the certificate"
	// PartLogin is the login, and the settings of the session after it.
	PartLogin Part = "log in"
	// PartRoot is the listing of the root.
	PartRoot Part = "list the root"
)

// Error is why a source could not be connected to, and at which step.
type Error struct {
	Part Part
	// Refused says the server answered the login with a no: asking again
	// would be another bad login.
	Refused bool
	text    string
	err     error
}

func (e *Error) Error() string { return e.text }
func (e *Error) Unwrap() error { return e.err }

func failed(part Part, err error, format string, args ...any) *Error {
	return &Error{Part: part, text: fmt.Sprintf(format, args...), err: err}
}

// Driver is one connection to an ftp source: its control connection, and a
// data connection for each listing and each fetch. Its calls may be made one
// at a time; Close may be called beside any of them.
type Driver struct {
	cfg     Config
	address string
	// tls is the one TLS configuration of the control and the data
	// connections; nil under Disable. secured says a handshake was finished.
	tls     *tls.Config
	secured atomic.Bool
	conn    *ftp.ServerConn
	// root is the root as an absolute path.
	root string
	// said is what the two ends said on the control connection.
	said transcript
	// pulse is when the server last sent a byte on any of its connections.
	pulse pulse

	// calls is held for as long as a call uses the library, which takes one
	// at a time.
	calls sync.Mutex

	// mu guards what follows, which a close and the end of a context reach
	// while a call is under way.
	mu sync.Mutex
	// ctx is that of the call under way.
	ctx context.Context
	// control and data are the sockets; data is nil between two transfers.
	control, data net.Conn
	closed        bool
	// listing takes a copy of what the next data connection brings, while a
	// folder is listed.
	listing *bytes.Buffer
}

var _ filesource.Driver = (*Driver)(nil)

// Connect reaches the host, turns TLS on and logs in. It lists nothing: Check
// does. The error is an *Error, or the context's cause.
func Connect(ctx context.Context, cfg Config) (*Driver, error) {
	d := &Driver{cfg: cfg, address: net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))}
	for what, value := range map[string]string{"user": cfg.User, "password": cfg.Password, "root": cfg.Root} {
		if strings.ContainsAny(value, "\r\n") {
			return nil, failed(PartLogin, nil, "%s: its value holds a line break, which FTP cannot send", what)
		}
	}
	var err error
	if d.tls, err = cfg.tlsConfig(func() { d.secured.Store(true) }); err != nil {
		return nil, err
	}
	ctx, done := context.WithTimeoutCause(ctx, connectWithin, &unanswered{address: d.address, limit: connectWithin})
	defer done()
	d.ctx = ctx
	// The library takes no context for a login: an ended one cuts the
	// connection under it.
	stop := context.AfterFunc(ctx, d.cut)
	defer stop()
	if err := d.login(); err != nil {
		d.cut()
		return nil, d.connecting(ctx, err)
	}
	if !stop() {
		// The context ended as the last answer came.
		d.cut()
		return nil, d.connecting(ctx, context.Cause(ctx))
	}
	return d, nil
}

// login makes the control connection and logs in.
func (d *Driver) login() error {
	options := []ftp.DialOption{ftp.DialWithDialFunc(d.dial), ftp.DialWithDebugOutput(&d.said)}
	switch d.cfg.Encrypt {
	case Explicit:
		options = append(options, ftp.DialWithExplicitTLS(d.tls))
	case Implicit:
		options = append(options, ftp.DialWithTLS(d.tls))
	}
	var err error
	if d.conn, err = ftp.Dial(d.address, options...); err != nil {
		return err
	}
	if err := d.conn.Login(d.cfg.User, d.cfg.Password); err != nil {
		return err
	}
	if d.root = path.Clean(d.cfg.Root); !path.IsAbs(d.root) {
		home, err := d.conn.CurrentDir()
		if err != nil {
			return err
		}
		d.root = path.Join("/", home, d.root)
	}
	return nil
}

// unanswered is the cause of a connect that ran out of time.
type unanswered struct {
	address string
	limit   time.Duration
}

func (e *unanswered) Error() string {
	return fmt.Sprintf("%s did not answer within %s", e.address, e.limit)
}

// unreached is the error of a socket that could not be opened.
type unreached struct {
	port string
	err  error
}

func (e *unreached) Error() string { return dialReason(e.err) }
func (e *unreached) Unwrap() error { return e.err }

// dialReason is why a host could not be reached, without the address the
// message has already.
func dialReason(err error) string {
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return "the name " + dns.Name + " could not be looked up: " + dns.Err
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		return op.Err.Error()
	}
	return err.Error()
}

// dial opens a socket for the library: the first is the control connection's,
// and each other a data connection's. The library leaves the TLS of a socket
// it did not open to whoever did, but for explicit TLS on the control
// connection, which begins in the clear.
func (d *Driver) dial(network, address string) (net.Conn, error) {
	d.mu.Lock()
	ctx, first, closed := d.ctx, d.control == nil, d.closed
	d.mu.Unlock()
	if closed {
		return nil, net.ErrClosed
	}
	ctx, done := context.WithTimeoutCause(ctx, connectWithin, fmt.Errorf("it did not answer within %s", connectWithin))
	defer done()
	raw, err := (&net.Dialer{}).DialContext(ctx, network, redirect(address))
	if err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		_, port, _ := net.SplitHostPort(address)
		return nil, &unreached{port: port, err: err}
	}
	socket := &watched{Conn: raw, pulse: &d.pulse}
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.closed:
		_ = raw.Close()
		return nil, net.ErrClosed
	case first:
		d.control = socket
		if d.cfg.Encrypt == Implicit {
			return tls.Client(socket, d.tls), nil
		}
		return socket, nil
	}
	d.data = socket
	if d.tls == nil {
		return &transfer{Conn: socket, copied: d.listing}, nil
	}
	return &transfer{Conn: tls.Client(socket, d.tls), copied: d.listing}, nil
}

// transfer is one data connection. What it brings is copied to copied, when
// there is one. It closes without an error: the server says on the control
// connection whether the transfer was whole, and one that has hung up already
// takes no goodbye.
type transfer struct {
	net.Conn
	copied *bytes.Buffer
}

func (t *transfer) Read(p []byte) (int, error) {
	n, err := t.Conn.Read(p)
	if t.copied != nil {
		t.copied.Write(p[:n])
	}
	return n, err
}

func (t *transfer) Close() error {
	_ = t.Conn.Close()
	return nil
}

// connecting words a failure to connect, by how far it had come.
func (d *Driver) connecting(ctx context.Context, err error) error {
	command, reply := d.said.command, d.said.reply
	// The library shakes hands as it sends the first command after AUTH, so a
	// handshake that failed has that command as the last.
	handshaking := d.tls != nil && !d.secured.Load() && (d.cfg.Encrypt == Implicit || command != "" && command != "AUTH")
	greeting := !handshaking && (command == "" || command == "AUTH")
	if cause := context.Cause(ctx); cause != nil {
		var late *unanswered
		if !errors.As(cause, &late) {
			return cause
		}
		return d.tooLate(late, greeting, handshaking)
	}
	var unreachable *unreached
	switch {
	case errors.As(err, &unreachable):
		return failed(PartReach, err, "could not reach %s: %s", d.address, unreachable)
	case certificateRefused(err):
		return failed(PartCertificate, err, "the certificate of %s was refused: %s", d.address, d.cfg.certificateReason(err))
	case handshaking:
		return failed(PartEncrypt, err, "the TLS handshake with %s failed: %s%s", d.address, reason(err), d.cfg.handshakeAdvice(err))
	case greeting && command == "AUTH" && refused(err) && !strings.HasPrefix(reply, "421"):
		return failed(PartEncrypt, err, "%s refused AUTH TLS, and the source asks for explicit TLS: the server says %q; "+
			"if it takes TLS from the first byte, give encrypt: implicit and its port; encrypt: disable sends the password and the data files unencrypted", d.address, reply)
	case greeting && reply != "":
		return failed(PartReach, err, "%s takes no connection: the server says %q", d.address, reply)
	case greeting:
		return failed(PartReach, err, "%s answered, and not as an FTP server: %s", d.address, d.answer(err))
	case (command == "USER" || command == "PASS") && refused(err) && !d.said.loggedIn:
		return d.loginRefused(err)
	}
	return failed(PartLogin, err, "the login of %s at %s did not finish: %s", d.cfg.User, d.address, d.answer(err))
}

// tooLate words a connect that ran out of time, by what was being waited for.
func (d *Driver) tooLate(late *unanswered, greeting, handshaking bool) *Error {
	switch {
	case handshaking:
		return failed(PartEncrypt, late, "%s, while TLS was being turned on", late)
	case greeting && d.said.command == "" && d.said.reply == "":
		return failed(PartReach, late, "%s; a server that expects TLS from the first byte says nothing before it: that is encrypt: implicit, most often on port 990", late)
	case greeting:
		return failed(PartReach, late, "%s", late)
	}
	return failed(PartLogin, late, "%s, while %s was logging in", late, d.cfg.User)
}

// loginRefused words the server's no to a login. A reply that starts with 4,
// but for 430, is of now and not of the password.
func (d *Driver) loginRefused(err error) *Error {
	reply := d.said.reply
	if strings.HasPrefix(reply, "4") && !strings.HasPrefix(reply, "430") {
		return failed(PartLogin, err, "%s takes no login of %s now: the server says %q", d.address, d.cfg.User, reply)
	}
	hint := ""
	if d.cfg.Encrypt == Disable && asksForTLS(reply) {
		hint = "; the source has encrypt: disable, and the server asks for an encrypted connection"
	}
	out := failed(PartLogin, err, "%s refused the login of %s with its password: the server says %q%s", d.address, d.cfg.User, reply, hint)
	out.Refused = true
	return out
}

// refused says an error is an answer of the server's, not a failure to get
// one. The library gives a refused USER as its text alone.
func refused(err error) bool {
	var reply *textproto.Error
	return errors.As(err, &reply) || !ofTheConnection(err)
}

func asksForTLS(reply string) bool {
	lower := strings.ToLower(reply)
	return strings.Contains(lower, "tls") || strings.Contains(lower, "ssl") || strings.Contains(lower, "encrypt")
}

// answer is what went wrong as a message gives it: the server's own words
// where it said some.
func (d *Driver) answer(err error) string {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return fmt.Sprintf("the server says %q", fmt.Sprintf("%d %s", reply.Code, lastLine(reply.Msg)))
	}
	return reason(err)
}

// lastLine is the last line of a reply of many.
func lastLine(text string) string {
	return strings.TrimSpace(text[strings.LastIndexByte(strings.TrimSpace(text), '\n')+1:])
}

// reason is an error without the addresses of this machine and the server.
func reason(err error) string {
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "the server hung up"
	case errors.Is(err, net.ErrClosed):
		return "the connection was closed"
	}
	return dialReason(err)
}

// ofTheConnection says an error is of a connection that broke, ran out of
// time or was closed.
func ofTheConnection(err error) bool {
	var network net.Error
	var unreachable *unreached
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.As(err, &network) || errors.As(err, &unreachable)
}

// failure is a failure of a call in words. A connection that was lost, or
// that the server gives up, is marked as one (filesource.ErrLost): the call
// may be made again on a new connection. The library's own error is not in
// the chain: the end of a stream may be under it, and nothing above is to
// meet that.
func (d *Driver) failure(what string, err error) error {
	var unreachable *unreached
	if errors.As(err, &unreachable) {
		return filesource.Lost(fmt.Errorf("%s: the port %s that %s opened for the data could not be reached: %s; scoot must be able to reach the server's passive ports",
			what, unreachable.port, d.cfg.Host, unreachable))
	}
	var reply *textproto.Error
	if errors.As(err, &reply) {
		out := fmt.Errorf("%s: %s", what, d.answer(err))
		switch reply.Code {
		case ftp.StatusNotAvailable, ftp.StatusCanNotOpenDataConnection, ftp.StatusTransfertAborted:
			return filesource.Lost(out)
		}
		return out
	}
	if ofTheConnection(err) {
		return filesource.Lost(fmt.Errorf("%s: the connection to %s was lost", what, d.cfg.Host))
	}
	return fmt.Errorf("%s: %s", what, err)
}

// OffersMLSD says the server lists with MLSD, whose times are to the second
// and in UTC. Without it a listing is LIST's: its times are to the minute, or
// to the day for an older file, in a time zone the server does not state.
func (d *Driver) OffersMLSD() bool { return d.conn.IsTimePreciseInList() }

// during runs one request, or several, under the two things that end a wait
// on the server: the context, and a minute in which it sent nothing. Either
// cuts the connection, which is the only way the library stops.
func (d *Driver) during(ctx context.Context, do func() error) error {
	d.calls.Lock()
	defer d.calls.Unlock()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	d.mu.Lock()
	d.ctx = ctx
	d.mu.Unlock()
	stop := context.AfterFunc(ctx, d.cut)
	defer stop()
	watching := d.pulse.watch(silence, d.cut)
	defer watching()
	err := do()
	switch {
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case err != nil && d.pulse.silent.Load():
		return filesource.Lost(&silentError{host: d.cfg.Host, limit: silence})
	}
	return err
}

// silentError is the error of a call that was given up because the server
// sent nothing for the limit.
type silentError struct {
	host  string
	limit time.Duration
}

func (e *silentError) Error() string {
	return fmt.Sprintf("%s sent nothing for %s, so the connection was taken for lost", e.host, e.limit)
}

// cut closes the sockets with no goodbye, and lets no other be opened.
func (d *Driver) cut() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	for _, socket := range []net.Conn{d.data, d.control} {
		if socket != nil {
			_ = socket.Close()
		}
	}
}

// Close says goodbye to the server and closes the connection. One that a call
// is using is cut without a goodbye, and so is one whose goodbye is not taken
// within closeWithin.
func (d *Driver) Close() error {
	if d.calls.TryLock() {
		defer d.calls.Unlock()
		d.mu.Lock()
		open := !d.closed
		d.mu.Unlock()
		if open {
			late := time.AfterFunc(closeWithin, d.cut)
			defer late.Stop()
			_ = d.conn.Quit()
		}
	}
	d.cut()
	return nil
}

// Check lists the root once.
func (d *Driver) Check(ctx context.Context) error {
	err := d.during(ctx, func() error {
		_, err := d.read("")
		return err
	})
	if err == nil || ctx.Err() != nil {
		return err
	}
	return failed(PartRoot, err, "%s", err)
}

// List lists the files of the prefix's folder, and with deep of every folder
// below it. A link is not listed and not followed: a listing does not say
// what it leads to.
func (d *Driver) List(ctx context.Context, prefix string, deep bool) ([]filesource.File, error) {
	folder := path.Dir(prefix + "x") // the folder part: "" lists the root
	if folder == "." {
		folder = ""
	}
	var out []filesource.File
	if err := d.during(ctx, func() error { return d.list(folder, prefix, deep, &out) }); err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b filesource.File) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (d *Driver) list(folder, prefix string, deep bool, out *[]filesource.File) error {
	entries, err := d.read(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := path.Join(folder, entry.name)
		switch {
		case entry.kind == aFolder:
			// A folder is on the way to the prefix, or under it.
			if deep && (strings.HasPrefix(name+"/", prefix) || strings.HasPrefix(prefix, name+"/")) {
				// One that went since it was listed holds nothing.
				if err := d.list(name, prefix, deep, out); err != nil && !errors.Is(err, filesource.ErrNoFolder) {
					return err
				}
			}
		case entry.kind == aFile && strings.HasPrefix(name, prefix):
			*out = append(*out, filesource.File{Name: name, Size: entry.size, Modified: entry.modified})
		}
	}
	return nil
}

// Fetch writes one file's bytes to into. It waits for what the server says
// once the data connection has ended: over plain FTP a cut one ends as a
// whole one does, and under TLS it does too when the cut comes between two
// records. The server's word is not enough either: it says 226 once the last
// byte has left it, and what is then on the way can still be lost. So the
// server is asked for the file's size first, and fewer bytes than that are a
// lost connection (#456, ADR 0020). A server that gives no size leaves a cut
// it called whole without an error here, and a file may have changed since it
// was listed: a run counts the bytes against the listing (internal/extract),
// and so must any other caller.
func (d *Driver) Fetch(ctx context.Context, name string, into io.Writer) error {
	err := d.during(ctx, func() error {
		size, err := d.size(name)
		if err != nil {
			return err
		}
		response, err := d.conn.Retr(path.Join(d.root, name))
		var reply *textproto.Error
		switch {
		case errors.As(err, &reply) && reply.Code == ftp.StatusFileUnavailable:
			// The one code of both, and the server's words may say which.
			return fmt.Errorf("%s could not be opened: %s; it is no longer there, or %s may not read it", name, d.answer(err), d.cfg.User)
		case err != nil:
			return d.failure(name+" could not be opened", err)
		}
		arrived, err := io.Copy(into, response)
		if ended := whole(response.Close()); err == nil {
			err = ended
		}
		d.transferred()
		if err != nil {
			return d.failure(name+" could not be fetched", err)
		}
		if arrived < size {
			return filesource.Lost(fmt.Errorf("%s could not be fetched: %d of the %d bytes that the server gave as its size arrived, though the server called the transfer whole: it was cut short on the way, or the file shrank meanwhile",
				name, arrived, size))
		}
		return nil
	})
	var silent *silentError
	if errors.As(err, &silent) {
		return filesource.Lost(fmt.Errorf("%s could not be fetched: %w", name, silent))
	}
	return err
}

// noSize is the size of a file whose server gives none.
const noSize = -1

// size is the size the server gives a file now, or noSize. Any answer that is
// not a size is noSize, whatever its code: servers without SIZE do not agree
// on one, and what is wrong with the file itself the fetch is told too. Only a
// lost connection is an error.
func (d *Driver) size(name string) (int64, error) {
	size, err := d.conn.FileSize(path.Join(d.root, name))
	if err == nil {
		return size, nil
	}
	if lost := d.failure(name+" could not be opened", err); errors.Is(lost, filesource.ErrLost) {
		return noSize, lost
	}
	return noSize, nil
}

// whole is the error of a transfer's end, but for a server that says 250
// where most say 226: RFC 959 has both for a transfer that was completed.
func whole(err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) && reply.Code == ftp.StatusRequestedFileActionOK {
		return nil
	}
	return err
}

// transferred forgets the data connection of a transfer that has ended.
func (d *Driver) transferred() {
	d.mu.Lock()
	d.data = nil
	d.mu.Unlock()
}

// pulse is when the server last sent a byte, on any of the connections of one
// driver.
type pulse struct {
	last   atomic.Int64
	silent atomic.Bool
}

// watch calls cut once the server has sent nothing for the limit, until it
// is stopped.
func (p *pulse) watch(limit time.Duration, cut func()) (stop func()) {
	p.last.Store(time.Now().UnixNano())
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(max(limit/8, time.Millisecond))
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				if time.Since(time.Unix(0, p.last.Load())) > limit {
					p.silent.Store(true)
					cut()
					return
				}
			}
		}
	}()
	return func() { close(done) }
}

// watched is one socket, which notes each byte the server sends.
type watched struct {
	net.Conn
	pulse *pulse
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.Conn.Read(p)
	if n > 0 {
		w.pulse.last.Store(time.Now().UnixNano())
	}
	return n, err
}

// redirect is the address a socket is opened to: the one asked for, but in a
// test that puts something between scoot and the server. The server names the
// port of each data connection, so nothing in front of it can.
var redirect = func(address string) string { return address }
