// Package xmla is scoot's XMLA client: it logs in to SQL Server Analysis
// Services over the native TCP binding with NTLM and keeps a sealed
// connection (spec #123, sections 3 and 4). A named instance's port is asked of
// the SQL Server Browser first (lookup.go). It imports the standard library
// and Azure/go-ntlmssp only, and of scoot's nothing but its own binary XML
// decoder, the package binxml beneath it, so that the two can be lifted into
// a module of their own.
//
// The layers, from the socket up: DIME records ([MS-SSAS] 2.1.1, dime.go),
// sealed frames ([MS-SSAS] 2.1.3, frame.go), the decode stage chosen by each
// message's content type (decompress.go for a compressed one), then XML: encoding/xml up to the end of a rowset's
// schema block (query.go), and a narrow tokenizer for its rows (rows.go). A
// statement's reply that comes as binary XML is read by the twins of those
// two (binhead.go, binrows.go, with the table of type pairs in binvalue.go),
// from the items of the decoder in binxml, behind the same Rows. The
// errors a server reports are read in faults.go and binfaults.go. A response is read once, as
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

	// Dial, when set, opens the socket in place of the net package. It is
	// for injecting faults.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)

	// Trace, when set, is called with the plaintext of every frame sent and
	// received. It runs on the goroutine that reads or writes, so a slow hook
	// slows the statement and counts against its time limit. A panic in it is
	// not caught.
	Trace func(TraceEvent)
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
	// blocks is the decode stage of a compressed message.
	blocks blockReader

	trace    func(TraceEvent) // nil when nothing is traced
	activity Activity

	sessionID string
	database  string
	closed    bool

	// body buffers the plaintext of the response being read.
	body *bufio.Reader
	// replyType is the TYPE of the last message received.
	replyType string
	// binary reads a response that came as binary XML.
	binary *binaryRows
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
	return nil
}

// send writes one message as one DIME record, sealed once the login is done.
// Its reply is asked for as compressed text, as every reply but a
// statement's is.
func (c *Conn) send(document []byte) error { return c.sendAsking(document, requestOptions) }

// sendAsking is send for a message whose OPTIONS byte, less the NEGO bit, is
// asks: what its reply is asked to come as.
func (c *Conn) sendAsking(document []byte, asks byte) error {
	payload, frame := document, len(document)
	if c.seal != nil {
		var err error
		if payload, err = appendSealed(nil, c.seal, document); err != nil {
			return err
		}
		frame = c.seal.MaxChunk()
	}
	options := asks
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

// receive returns the next message as a stream of text XML: the DIME
// records, unsealed frame by frame once the login is done, through the
// decode stage its content type names. The stream must be read to its end
// before the next message.
//
// The message is read as what its TYPE says and never as what was asked
// (spec #581, section 3): a server with compression switched off answers a
// request for a compressed reply with a plain one. Only a statement asks for
// binary XML, and only a statement's reply is read from it.
func (c *Conn) receive() (io.Reader, error) {
	r, binary, err := c.receiveReply()
	if err == nil && binary {
		return nil, responseError("the server replied with content type %q to a message that is not a statement; binary XML is read only of a statement's reply", c.replyType)
	}
	return r, err
}

// receiveReply is receive for a statement's reply, which may be binary XML:
// binary says whether the stream is.
func (c *Conn) receiveReply() (r io.Reader, binary bool, err error) {
	m, err := readDIMEMessage(c.br)
	if err != nil {
		return nil, false, err
	}
	heardMessage(c, m)
	c.replyType = m.Type
	if replySeen != nil {
		replySeen(c, c.activity, m.Type)
	}
	compressed := false
	switch m.Type {
	case typeTextXML:
	case typeCompressedXML:
		compressed = true
	case typeBinaryXML:
		binary = true
	case typeCompressedBinaryXML:
		compressed, binary = true, true
	default:
		return nil, false, responseError("the server replied with content type %q; only %s, %s, %s and %s are read",
			m.Type, typeTextXML, typeCompressedXML, typeBinaryXML, typeCompressedBinaryXML)
	}
	// The trace is of plaintext: a compressed message is traced by its
	// decode stage, a block at a time, and not below it.
	r = m
	switch {
	case c.seal != nil:
		c.frames.r, c.frames.plain, c.frames.traced = m, nil, c.traced
		if compressed {
			c.frames.traced = nil
		}
		r = &c.frames
	case c.trace != nil && !compressed:
		r = &tracedMessage{c: c, m: m}
	}
	if compressed {
		c.blocks.reset(r)
		c.blocks.traced, c.blocks.seen = c.traced, blockSeen
		r = &c.blocks
	}
	return r, binary, nil
}

// smallReplyMax is the most text read of a reply of the login or of the
// instance lookup. A real one is a few hundred bytes, or a few KB with a
// Kerberos token in it.
const smallReplyMax = 1 << 20

// receiveSmall is receive for a reply of the login or of the instance
// lookup, which what names: its text is read up to smallReplyMax bytes, and
// a longer one is a Response error. These replies come before anything is
// sealed or staged, the lookup's from a peer that has proved nothing, and a
// compressed one of a few KB can be hundreds of MiB as text. A statement's
// reply has no such bound.
func (c *Conn) receiveSmall(what string) (io.Reader, error) {
	r, err := c.receive()
	if err != nil {
		return nil, err
	}
	return &boundedReply{r: r, left: smallReplyMax, what: what}, nil
}

// boundedReply reads r for left bytes and then refuses it.
type boundedReply struct {
	r    io.Reader
	left int
	what string
}

func (b *boundedReply) Read(p []byte) (int, error) {
	if b.left == 0 {
		// One byte more tells a reply of exactly the bound from a longer
		// one.
		var one [1]byte
		for {
			n, err := b.r.Read(one[:])
			if n > 0 {
				return 0, responseError("%s is more than 1 MiB as text, and is not read", b.what)
			}
			if err != nil {
				return 0, err
			}
		}
	}
	n, err := b.r.Read(p[:min(len(p), b.left)])
	b.left -= n
	return n, err
}

// replySeen and blockSeen, when set, are given the TYPE of every message
// received and every compression block read. Only tests set them.
var (
	replySeen func(c *Conn, activity Activity, contentType string)
	blockSeen func(readBlock)
)
