// Package xmla is scoot's XMLA client: it logs in to SQL Server Analysis
// Services over the native TCP binding with NTLM and keeps a sealed
// connection (spec #123, sections 3 and 4). A named instance's port is asked of
// the SQL Server Browser first (lookup.go). It imports the standard library
// and Azure/go-ntlmssp only, and nothing of scoot's, so that it can be lifted
// into a module of its own.
//
// The layers, from the socket up: DIME records ([MS-SSAS] 2.1.1, dime.go),
// sealed frames ([MS-SSAS] 2.1.3, frame.go), the decode stage chosen by each
// message's content type, then XML: encoding/xml up to the end of a rowset's
// schema block (query.go), and a narrow tokenizer for its rows (rows.go). The
// errors a server reports are read in faults.go. A response is read once, as
// its bytes arrive, and is never held whole. The login (login.go) and the
// seal are written against two unexported interfaces, mechanism and sealer;
// NTLM (ntlm.go) is the one implementation of each.
//
// The package is derived from an Apache-2.0 work: see LICENSE and
// ATTRIBUTION.md in this directory.
package xmla

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

// Config says where and as whom to open a connection.
type Config struct {
	Host string
	// Exactly one of Port and Instance is set. An instance's port is asked of
	// the SQL Server Browser on every Open, because it moves when the
	// instance restarts.
	Port     int
	Instance string
	Database string

	// User, Domain and Password are the Windows account. A user written
	// user@domain goes in User, with Domain empty.
	User, Domain, Password string

	// Windows, when set, logs in as the Windows account the process runs as,
	// through Windows' own security interface, and User, Domain and Password
	// are not read. Only the Windows binary can.
	Windows *WindowsLogin

	// Dial, when set, opens the socket in place of the net package. It is
	// for injecting faults.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)

	// Trace, when set, is called with the plaintext of every frame sent and
	// received. It runs on the goroutine that reads or writes, so a slow hook
	// slows the statement and counts against its time limit. A panic in it is
	// not caught.
	Trace func(TraceEvent)
}

// WindowsLogin is how a login as the running account is asked for.
type WindowsLogin struct {
	// Target is the target name Windows is asked for a ticket to, such as
	// MSOLAPSvc.3/host. Empty asks for none.
	Target string
	// Chunk is the plaintext per sealed frame. Zero takes it from the
	// security context.
	Chunk int
	// AppendPadding sends padding after the data where a frame would
	// otherwise be refused. A switch of the trace.
	AppendPadding bool
	// Tamper is "flip" or "swap": the first frame received is spoiled
	// before it is unsealed. A switch of the trace.
	Tamper string
	// Log, when set, is given a line for every call of the handshake and the
	// first of the seal. No line holds a token's bytes.
	Log func(line string)
}

// LoginInfo is what a login as the running account ended in.
type LoginInfo struct {
	// Package is the security package Windows chose: Kerberos or NTLM.
	Package string
	// Account is the account, as the security context names it.
	Account string
	// Target is the target name that was asked for.
	Target string
}

// openLimit bounds the lookup, the connect and the login together (spec #123,
// section 3). It is fixed, and declared nowhere a user can reach.
var openLimit = 30 * time.Second

// endSessionWait is how long Close waits for the reply to EndSession.
var endSessionWait = 5 * time.Second

// Conn is one socket, one login and one session. It is not safe for
// concurrent use.
type Conn struct {
	nc net.Conn
	br *bufio.Reader

	// negotiated is set once a DIME record has been sent: the NEGO bit is
	// clear on the first and set on every later one.
	negotiated bool
	// seal is nil until the login is done; from then on every message is
	// sealed.
	seal   sealer
	frames frameReader
	// release frees what the mechanism holds outside Go, if anything.
	release func()
	// windows is what a login as the running account ended in.
	windows LoginInfo

	trace    func(TraceEvent) // nil when nothing is traced
	activity Activity

	sessionID string
	database  string
	closed    bool

	// body buffers the plaintext of the response being read.
	body *bufio.Reader
	// rows is the rowset being read, if one is open.
	rows *Rows
	// stmt is the statement in flight, from its send to its last row.
	stmt *statement
	// broken is set when a response was not read to its end: nothing more
	// can be read from the socket in step with the server.
	broken bool
}

// Open connects to cfg.Host, logs in with NTLM, sets up the seal and begins a
// session. With cfg.Instance it first asks the SQL Server Browser for the
// instance's port. All of it happens inside a fixed 30 seconds.
func Open(ctx context.Context, cfg Config) (*Conn, error) {
	if (cfg.Port != 0) == (cfg.Instance != "") {
		return nil, fmt.Errorf("xmla: open %s: exactly one of Port and Instance must be set", cfg.Host)
	}
	if cfg.Instance == "" && !isPort(cfg.Port) {
		return nil, fmt.Errorf("xmla: open %s: port %d is not a TCP port", cfg.Host, cfg.Port)
	}
	limit := fmt.Errorf("the connection was not open within %v", openLimit)
	ctx, cancel := context.WithTimeoutCause(ctx, openLimit, limit)
	defer cancel()

	var at progress
	c, err := open(ctx, cfg, &at)
	if err == nil {
		return c, nil
	}
	// The caller's own cancel or deadline is not a kind of failure: it is
	// returned so that errors.Is finds it. The fixed limit running out is a
	// connection failure (spec #123, section 7).
	switch cause := context.Cause(ctx); {
	case cause == limit:
		return nil, &Error{Kind: Connection, Instance: at.instance, text: at.step, err: limit}
	case cause != nil:
		return nil, fmt.Errorf("xmla: %s: %w", at.step, cause)
	}
	var classified *Error
	if errors.As(err, &classified) {
		classified.Instance = at.instance
		return nil, err
	}
	return nil, &Error{Kind: Connection, Instance: at.instance, text: at.step, err: err}
}

// progress is how far Open got, for the error it returns.
type progress struct {
	step     string    // what it was doing
	instance *Instance // what the lookup found, once it has
}

func open(ctx context.Context, cfg Config, at *progress) (*Conn, error) {
	port, suffix := cfg.Port, ""
	if cfg.Instance != "" {
		browser := address(cfg.Host, browserPort)
		at.step = fmt.Sprintf("look up instance %s on %s", cfg.Instance, browser)
		found, err := lookupInstance(ctx, cfg, browser)
		if err != nil {
			return nil, err
		}
		at.instance = found
		port, suffix = found.Port, fmt.Sprintf(" (instance %s)", found.Name)
	}
	addr := address(cfg.Host, port)
	at.step = "open " + addr + suffix
	return connect(ctx, cfg, addr, ActivityLogin, func(c *Conn) error { return c.handshake(cfg) })
}

func isPort(n int) bool { return n > 0 && n <= 65535 }

func address(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }

// connect opens a socket to addr and runs do on it, both under ctx, as the
// activity of the trace. The socket is closed when either fails.
func connect(ctx context.Context, cfg Config, addr string, activity Activity, do func(*Conn) error) (*Conn, error) {
	dial := cfg.Dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	nc, err := dial(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	// A long statement sends nothing before its first row, so there is no
	// idle timeout: keepalive is what notices a peer that vanished.
	if tcp, ok := nc.(*net.TCPConn); ok {
		_ = tcp.SetKeepAlive(true)
	}
	// The context ends a read or a write in flight by moving the deadline
	// into the past.
	stop := context.AfterFunc(ctx, func() { _ = nc.SetDeadline(time.Unix(1, 0)) })

	c := &Conn{nc: nc, br: bufio.NewReaderSize(socketReader{nc}, 64<<10), database: cfg.Database, trace: cfg.Trace, activity: activity}
	c.frames.traced = c.traced
	err = do(c)
	if !stop() && err == nil {
		err = context.Cause(ctx)
	}
	if err != nil {
		_ = nc.Close()
		return nil, err
	}
	return c, nil
}

// handshake is everything Open does on the socket: the login, the seal, the
// session.
func (c *Conn) handshake(cfg Config) error {
	user := cfg.User
	if cfg.Domain != "" {
		user = cfg.Domain + `\` + cfg.User
	}
	var m mechanism = &ntlmMechanism{user: user, password: cfg.Password}
	if cfg.Windows != nil {
		var err error
		if m, err = newWindowsMechanism(cfg.Windows); err != nil {
			return &Error{Kind: Connection, text: "login", err: err}
		}
	}
	if r, ok := m.(interface{ release() }); ok {
		c.release = r.release
	}
	err := c.sealedSession(m)
	if err != nil && c.release != nil {
		c.release()
		c.release = nil
	}
	return err
}

func (c *Conn) sealedSession(m mechanism) error {
	if err := c.login(m); err != nil {
		return err
	}
	seal, err := m.Sealer()
	if err != nil {
		return &Error{Kind: Response, text: "login", err: err}
	}
	if w, ok := m.(interface{ loginInfo() LoginInfo }); ok {
		c.windows = w.loginInfo()
	}
	c.seal, c.frames.s = seal, seal
	return c.beginSession()
}

// WindowsLogin is what a login as the running account ended in; the zero
// value for a login with a password.
func (c *Conn) WindowsLogin() LoginInfo { return c.windows }

// Close ends the session and closes the socket. It sends EndSession, as
// [MS-SSAS] 3.1.3.1 requires of a client, waits up to 5 seconds for the
// reply, and closes the socket whatever happened. A failed or slow
// EndSession is never an error for the caller. A broken connection, and one
// whose rows are still open, only closes the socket.
func (c *Conn) Close() error {
	if c.closed {
		return nil
	}
	c.closed = true
	if c.stmt != nil {
		c.stmt.stop()
		c.stmt = nil
	}
	if c.sessionID != "" && !c.broken && c.rows == nil {
		c.activity = ActivityClose
		_ = c.nc.SetDeadline(time.Now().Add(endSessionWait))
		c.endSession()
	}
	_ = c.nc.Close()
	if c.release != nil {
		c.release()
		c.release = nil
	}
	return nil
}

// send writes one message as one DIME record, sealed once the login is done.
func (c *Conn) send(document []byte) error {
	payload, frame := document, len(document)
	if c.seal != nil {
		var err error
		if payload, err = appendSealed(nil, c.seal, document); err != nil {
			return err
		}
		frame = c.seal.MaxChunk()
	}
	options := requestOptions
	if c.negotiated {
		options |= optionNegotiated
	}
	c.negotiated = true
	if _, err := c.nc.Write(appendDIMEMessage(nil, options, payload)); err != nil {
		return err
	}
	// What was sent is traced once it has been: frame by frame, as
	// appendSealed cut it.
	for len(document) > 0 {
		n := min(len(document), frame)
		c.traced(true, document[:n])
		document = document[n:]
	}
	return nil
}

// receive returns the plaintext of the next message as a stream: the DIME
// records, unsealed frame by frame once the login is done, through the
// decode stage its content type names. The stream must be read to its end
// before the next message.
func (c *Conn) receive() (io.Reader, error) {
	m, err := readDIMEMessage(c.br)
	if err != nil {
		return nil, err
	}
	var r io.Reader = m
	switch {
	case c.seal != nil:
		c.frames.r, c.frames.plain = m, nil
		r = &c.frames
	case c.trace != nil:
		r = &tracedMessage{c: c, m: m}
	}
	return decodeStage(m.Type, r)
}

// decodeStage picks the reader for a message's content type, the TYPE of its
// first DIME record ([MS-SSAS] 2.1.1). The client asks for neither
// compression nor binary XML and reads neither: anything but text/xml is
// refused, during the login as after it.
func decodeStage(contentType string, r io.Reader) (io.Reader, error) {
	switch contentType {
	case typeTextXML:
		return r, nil
	}
	return nil, responseError("the server replied with content type %q; only %s is read", contentType, typeTextXML)
}
