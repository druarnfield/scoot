// Package xmla is scoot's XMLA client: it logs in to SQL Server Analysis
// Services over the native TCP binding with NTLM and keeps a sealed
// connection (spec #123, sections 3 and 4). It imports the standard library
// and Azure/go-ntlmssp only, and nothing of scoot's, so that it can be lifted
// into a module of its own.
//
// The layers, from the socket up: DIME records ([MS-SSAS] 2.1.1, dime.go),
// sealed frames ([MS-SSAS] 2.1.3, frame.go), the decode stage chosen by each
// message's content type, then XML: encoding/xml up to the end of a rowset's
// schema block (query.go), and a narrow tokenizer for its rows (rows.go). A
// response is read once, as its bytes arrive, and is never held whole. The
// login (login.go) and the seal are
// written against two unexported interfaces, mechanism and sealer; NTLM
// (ntlm.go) is the one implementation of each.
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
	Host     string
	Port     int
	Database string

	// User, Domain and Password are the Windows account. A user written
	// user@domain goes in User, with Domain empty.
	User, Domain, Password string

	// Dial, when set, opens the socket in place of the net package. It is
	// for injecting faults.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

// openLimit bounds the connect and the login together (spec #123, section
// 3). It is fixed, and declared nowhere a user can reach.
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

	sessionID string
	database  string
	closed    bool

	// body buffers the plaintext of the response being read.
	body *bufio.Reader
	// rows is the rowset being read, if one is open.
	rows *Rows
	// broken is set when a response was not read to its end: nothing more
	// can be read from the socket in step with the server.
	broken bool
}

// Open connects to cfg.Host on cfg.Port, logs in with NTLM, sets up the seal
// and begins a session, all inside a fixed 30 seconds.
func Open(ctx context.Context, cfg Config) (*Conn, error) {
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("xmla: open %s: port %d is not a TCP port", cfg.Host, cfg.Port)
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	limit := fmt.Errorf("the connect and the login did not finish within %v", openLimit)
	ctx, cancel := context.WithTimeoutCause(ctx, openLimit, limit)
	defer cancel()

	c, err := open(ctx, cfg, addr)
	if err == nil {
		return c, nil
	}
	// The caller's own cancel or deadline is not a kind of failure: it is
	// returned so that errors.Is finds it. The fixed limit running out is a
	// connection failure (spec #123, section 7).
	switch cause := context.Cause(ctx); {
	case cause == limit:
		return nil, &Error{Kind: Connection, text: "open " + addr, err: limit}
	case cause != nil:
		return nil, fmt.Errorf("xmla: open %s: %w", addr, cause)
	}
	var classified *Error
	if errors.As(err, &classified) {
		return nil, err
	}
	return nil, &Error{Kind: Connection, text: "open " + addr, err: err}
}

func open(ctx context.Context, cfg Config, addr string) (*Conn, error) {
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

	c := &Conn{nc: nc, br: bufio.NewReaderSize(nc, 64<<10), database: cfg.Database}
	err = c.handshake(cfg)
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
	if err := c.login(m); err != nil {
		return err
	}
	seal, err := m.Sealer()
	if err != nil {
		return &Error{Kind: Response, text: "login", err: err}
	}
	c.seal, c.frames.s = seal, seal
	return c.beginSession()
}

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
	if c.sessionID != "" && !c.broken && c.rows == nil {
		_ = c.nc.SetDeadline(time.Now().Add(endSessionWait))
		c.endSession()
	}
	_ = c.nc.Close()
	return nil
}

// send writes one message as one DIME record, sealed once the login is done.
func (c *Conn) send(document []byte) error {
	payload := document
	if c.seal != nil {
		var err error
		if payload, err = appendSealed(nil, c.seal, document); err != nil {
			return err
		}
	}
	options := requestOptions
	if c.negotiated {
		options |= optionNegotiated
	}
	c.negotiated = true
	_, err := c.nc.Write(appendDIMEMessage(nil, options, payload))
	return err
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
	if c.seal != nil {
		c.frames.r, c.frames.plain = m, nil
		r = &c.frames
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
