// Package xmlatest is the fake SSAS server the XMLA client's tests run
// against (spec #123, "The fake server"). It listens on a loopback TCP port
// and does the server side of the NTLM login and of the seal for real, with
// one known account, so a test opens a sealed connection with no Windows
// machine. It is test code only.
//
// Ported from test/cpp/fake_server.hpp of druarnfield/xmla-extension,
// Apache-2.0, translated to Go: the three split sizes (sealed frame, DIME
// record, TCP write) are set independently, as there.
package xmlatest

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The fake's one account. The password is a test value and opens nothing.
const (
	User     = "reader"
	Domain   = "FAKE"
	Password = "Fake-passw0rd-for-tests"
)

// EndSessionReply is what the fake does with an EndSession request.
type EndSessionReply int

const (
	// EndSessionReplies answers as SSAS does, with an empty result.
	EndSessionReplies EndSessionReply = iota
	// EndSessionNeverReplies reads the request and sends nothing.
	EndSessionNeverReplies
	// EndSessionFaults answers with a soap:Fault.
	EndSessionFaults
	// EndSessionHangsUp closes the socket in place of a reply.
	EndSessionHangsUp
	// EndSessionGarbage answers with a sealed message that is not XML.
	EndSessionGarbage
)

// Split sizes one reply's pieces at each layer, independently of the others.
// Zero is no split.
type Split struct {
	// FrameBytes is the most plaintext put in one sealed frame of a reply.
	FrameBytes int
	// RecordBytes is the most data put in one DIME record of a reply. It is
	// counted after sealing, so a frame may span records.
	RecordBytes int
	// WriteBytes is the most bytes handed to the socket in one write.
	WriteBytes int
}

// Damage is what the fake does to one sealed frame of a statement's reply.
type Damage int

const (
	// Undamaged sends every frame as it was sealed.
	Undamaged Damage = iota
	// DamageToken flips a bit of the frame's token.
	DamageToken
	// DamageData flips a bit of the frame's ciphertext.
	DamageData
	// CutHeader, CutData and CutToken end the message inside that part of the
	// frame. The DIME records are whole, and the socket stays open.
	CutHeader
	CutData
	CutToken
)

// Options shape one fake server. The zero value behaves as SSAS 2022 was seen
// to: whole replies in one sealed frame, one DIME record and one write.
type Options struct {
	// The three split sizes, as in Split. Server.SetSplit changes them on a
	// running server.
	FrameBytes, RecordBytes, WriteBytes int

	// LoginContentType and ContentType replace text/xml as the DIME type of
	// the replies during the login and after it.
	LoginContentType string
	ContentType      string

	// NoCompression is a server with compression switched off: it answers a
	// request that asks for a compressed reply with a plain one, as SSAS does
	// with EnableCompression set to 0. Without it the fake compresses every
	// reply whose request asks, but the first of a connection, as SSAS 2022
	// was seen to. A reply given a TYPE by LoginContentType or ContentType is
	// sent as it is written, whatever was asked.
	NoCompression bool
	// NoBinaryXML is a server with binary XML switched off: it answers a
	// request that asks for a binary XML reply in text, as SSAS does with
	// EnableBinaryXML set to 0. Without it the fake answers a request that
	// asks for binary XML with the reply written again by Binary, which
	// departs from what SSAS would send where BinaryReplies says. A reply
	// given a TYPE by ContentType is sent as it is written.
	NoBinaryXML bool
	// BinaryReplies says where the fake's binary XML replies depart from
	// the server's.
	BinaryReplies BinaryOptions
	// BlockBytes is the most original data put in one compression block.
	// Zero is SSASBlockBytes, what SSAS sends.
	BlockBytes int

	// Expanding, when set, makes one reply of the login or the lookup small
	// on the wire and large as text.
	Expanding *Expanding

	// NoConfidentiality leaves NTLMSSP_NEGOTIATE_SEAL out of the CHALLENGE.
	NoConfidentiality bool
	// StallLogin reads the first Authenticate and never answers it.
	StallLogin bool
	// OmitFinalHandshake ends a good login with a reply that carries no
	// SspiHandshake element.
	OmitFinalHandshake bool
	// AbortOnRefusal refuses a login with a TCP reset, as SSAS was seen to.
	// Without it the socket is closed.
	AbortOnRefusal bool
	// NegotiateReply and AuthenticateReply, when set, are the documents sent
	// in reply to the login's first and second token, in place of the
	// CHALLENGE and of the verdict. The socket stays open.
	NegotiateReply, AuthenticateReply string
	// Databases, when set, are the only ones a statement may name. Any other
	// is answered with the fault for an unknown database, 0xC1180001, at
	// once and whole: what Reply, ReplyAfter, Stall or Stream set for the
	// statement, a delay included, is not used.
	Databases []string
	// BeginSessionReply, when set, is the document sent in reply to
	// BeginSession.
	BeginSessionReply string
	// CorruptSeal damages the token of the first sealed frame sent.
	CorruptSeal bool
	// ReplyDamage is done to one frame of every statement's reply: the one
	// DamagedFrame counts to, from 1. A fault is a reply, and so is what
	// Stall sends before it stops; a reply that Stream writes or ReplyRaw
	// set is not damaged.
	ReplyDamage  Damage
	DamagedFrame int

	EndSession EndSessionReply

	// Browser, when set, puts a SQL Server Browser on port 2382 of the
	// server's address.
	Browser *Browser
}

// Stats is what the fake has seen so far.
type Stats struct {
	// Connections counts the sockets opened to the server's own port, and
	// Lookups the requests its Browser read.
	Connections, Lookups int

	Logins, Refusals             int
	SessionsBegun, SessionsEnded int
	// Statements counts the Execute requests that carried a statement.
	Statements int
	// SealedMessages counts the messages received after a login.
	SealedMessages int
	// ByteOrderMarks counts the messages received, sealed or not, that began
	// with a UTF-8 byte-order mark.
	ByteOrderMarks int
	// Replies counts the messages sent in reply, a login's included, and
	// CompressedReplies those of them sent compressed. What ReplyRaw set is
	// not counted.
	Replies, CompressedReplies int
	// BinaryReplies are the replies sent as binary XML because their
	// request asked.
	BinaryReplies int
	// Cancels counts the requests that carried an XMLA Cancel command, and
	// TimeoutProperties those that carried a Timeout property.
	Cancels, TimeoutProperties int
}

// Request is what the fake saw of one message a client sent: the first
// OPTIONS byte and the TYPE of its first DIME record.
type Request struct {
	Options byte
	Type    string
}

// Server is a running fake.
type Server struct {
	opts Options
	ln   net.Listener

	mu       sync.Mutex
	split    Split
	stats    Stats
	requests []Request
	conns    map[net.Conn]struct{}
	sessions map[string]bool
	replies  map[string]reply
	raw      map[string][]byte
	handlers sync.WaitGroup
}

// Start runs a fake server on a loopback port until the test ends.
func Start(tb testing.TB, opts Options) *Server {
	tb.Helper()
	var ln, browser net.Listener
	if opts.Browser != nil {
		ln, browser = listenWithBrowser(tb)
	} else {
		var err error
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			tb.Fatalf("xmlatest: %v", err)
		}
	}
	s := newServer(opts, ln)
	s.handlers.Add(1)
	go s.accept(ln, func(conn net.Conn) {
		s.count(func(st *Stats) { st.Connections++ })
		s.serve(conn)
	})
	if browser != nil {
		s.handlers.Add(1)
		go s.accept(browser, s.serveBrowser)
		if opts.Browser.Reply == BrowserNotRunning {
			_ = browser.Close()
		}
		if opts.Browser.Stopped {
			_ = ln.Close()
		}
	}
	tb.Cleanup(func() {
		_ = ln.Close()
		if browser != nil {
			_ = browser.Close()
		}
		s.DropConnections()
		s.handlers.Wait()
	})
	return s
}

// Host is the address the fake listens on.
func (s *Server) Host() string { return s.ln.Addr().(*net.TCPAddr).IP.String() }

// Port is the TCP port the fake listens on.
func (s *Server) Port() int { return s.ln.Addr().(*net.TCPAddr).Port }

// Stats returns what the fake has seen so far.
func (s *Server) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats
}

// Requests returns every message the fake has read, a login's included, in
// the order they came.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Reply makes the fake answer the statement with the document: a whole
// response held as plaintext XML, sent as it is written. A statement nothing
// was given for is answered with a fault.
func (s *Server) Reply(statement, document string) {
	s.setReply(statement, reply{document: document})
}

// ReplyWithBadBlock is Reply with one compression block, counted from 1,
// sent as a block that does not decompress: it says as many original bytes
// as the block it takes the place of, and its data begins with a match,
// which has nothing before it to copy. The frames around it are sealed as
// any other, so it is what a server that compressed wrongly would send, and
// not damage on the wire. A reply that is not compressed, or has fewer
// blocks, is sent as it is.
func (s *Server) ReplyWithBadBlock(statement, document string, block int) {
	s.setReply(statement, reply{document: document, badBlock: block})
}

// ReplyAfter is Reply with a silence first: the fake sends nothing for the
// delay, as SSAS does while a long statement runs.
func (s *Server) ReplyAfter(statement, document string, delay time.Duration) {
	s.setReply(statement, reply{document: document, delay: delay})
}

// Stall makes the fake answer the statement with sent, the start of a
// response, and then nothing: the message is never ended and the socket
// stays open. An empty sent is a server that sends no byte at all.
func (s *Server) Stall(statement, sent string) {
	s.setReply(statement, reply{document: sent, stall: true})
}

// reply is what the fake does with one statement.
type reply struct {
	document string
	delay    time.Duration
	stall    bool
	// badBlock, when set, is the compression block, from 1, sent as one
	// that does not decompress.
	badBlock int
	// binary, when set, is what is sent when the reply goes out as binary
	// XML, in place of the document written again.
	binary []byte
	// stream, when set, writes the document in place of document, and
	// streamBinary, when set with it, writes the bytes of the reply when it
	// goes out as binary XML.
	stream, streamBinary func(w io.Writer) error
	// recorded, when set, is played back in place of document (recorded.go).
	recorded *Recorded
}

// ReplyInBinary is Reply with the bytes the statement is answered with when
// the reply goes out as binary XML: a reply a real server sent, say, beside
// its text twin. They are sent as they are, whatever Options.BinaryReplies
// says.
func (s *Server) ReplyInBinary(statement, document string, binary []byte) {
	s.setReply(statement, reply{document: document, binary: binary})
}

func (s *Server) setReply(statement string, r reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replies[statement] = r
}

// ReplyRaw makes the fake answer the statement with bytes written to the
// socket as they are, with no DIME record and no seal around them.
func (s *Server) ReplyRaw(statement string, wire []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.raw[statement] = wire
}

// ForgetSessions drops every session the fake holds and leaves the sockets
// open, as a server that ended idle sessions would.
func (s *Server) ForgetSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.sessions)
}

// SetSplit changes how the replies from now on are split.
func (s *Server) SetSplit(split Split) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.split = split
}

// DropConnections closes every connection the fake holds, as a server that
// went away would.
func (s *Server) DropConnections() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		_ = c.Close()
	}
}

// AwaitDisconnect fails the test unless every client has closed its socket
// within five seconds.
func (s *Server) AwaitDisconnect(tb testing.TB) {
	tb.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.mu.Lock()
		open := len(s.conns)
		s.mu.Unlock()
		if open == 0 {
			return
		}
		if time.Now().After(deadline) {
			tb.Fatalf("xmlatest: %d client sockets are still open", open)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (s *Server) count(f func(*Stats)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.stats)
}

func (s *Server) accept(ln net.Listener, serve func(net.Conn)) {
	defer s.handlers.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()
		s.handlers.Add(1)
		go func() {
			defer s.handlers.Done()
			serve(conn)
			// serve returns when the socket is closed, by the client or by
			// the fake: only then does it leave the count.
			s.mu.Lock()
			delete(s.conns, conn)
			s.mu.Unlock()
			_ = conn.Close()
		}()
	}
}

// peer is one client connection.
type peer struct {
	s    *Server
	conn net.Conn
	r    *bufio.Reader
	sec  *session // nil until the login is done
	sent int      // sealed frames sent

	asked   byte // the OPTIONS byte of the request being answered
	replies int  // replies sent on this connection
	comp    compressor
	blocks  []byte // the compression blocks of the reply being sent
	// badBlock is reply.badBlock for the reply about to be sent.
	badBlock int
	// binary is reply.binary for the reply about to be sent.
	binary []byte
}

func (s *Server) serve(conn net.Conn) {
	p := &peer{s: s, conn: conn, r: bufio.NewReader(conn)}
	if !p.login() {
		return
	}
	for {
		request, err := p.read()
		if err != nil {
			return
		}
		s.count(func(st *Stats) { st.SealedMessages++ })
		if !p.answer(request) {
			return
		}
	}
}

// login runs the Authenticate loop ([MS-SSAS] 3.1.4.1) and reports whether
// the client is now logged in.
func (p *peer) login() bool {
	o := p.s.opts
	if _, err := p.readToken(); err != nil {
		return false
	}
	if o.StallLogin {
		_, _ = io.Copy(io.Discard, p.r)
		return false
	}
	if o.NegotiateReply != "" {
		_ = p.write(o.NegotiateReply, "")
		_, _ = io.Copy(io.Discard, p.r)
		return false
	}
	flags := uint32(challengeFlags)
	if o.NoConfidentiality {
		flags &^= flagSeal
	}
	challenge, serverChallenge := newChallenge(flags)
	if e := o.Expanding; e != nil && e.Reply == ExpandChallenge {
		_ = p.sendData(expanding(authenticateResponse(expandAt), e.Bytes))
		_, _ = io.Copy(io.Discard, p.r)
		return false
	}
	if p.write(authenticateResponse(wrap76(base64.StdEncoding.EncodeToString(challenge))), o.LoginContentType) != nil {
		return false
	}

	token, err := p.readToken()
	if err != nil {
		return false
	}
	if o.AuthenticateReply != "" {
		_ = p.write(o.AuthenticateReply, "")
		_, _ = io.Copy(io.Discard, p.r)
		return false
	}
	key, err := checkAuthenticate(token, serverChallenge, flags)
	if err != nil {
		// SSAS gives no fault: the next read on the client fails.
		p.s.count(func(st *Stats) { st.Refusals++ })
		if tcp, ok := p.conn.(*net.TCPConn); ok && o.AbortOnRefusal {
			_ = tcp.SetLinger(0)
		}
		_ = p.conn.Close()
		return false
	}
	p.s.count(func(st *Stats) { st.Logins++ })

	final := authenticateResponse("")
	if o.OmitFinalHandshake {
		final = noHandshake
	}
	if p.write(final, o.LoginContentType) != nil {
		return false
	}
	p.sec = newSession(key)
	return true
}

// readToken reads one Authenticate request and returns its security token.
func (p *peer) readToken() ([]byte, error) {
	body, err := p.read()
	if err != nil {
		return nil, err
	}
	req, err := parseRequest(body)
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(strings.TrimSpace(req.token))
}

// answer replies to one request after the login and reports whether to carry
// on serving.
func (p *peer) answer(body []byte) bool {
	o := p.s.opts
	req, err := parseRequest(body)
	if err != nil {
		return false
	}
	p.s.count(func(st *Stats) {
		if req.cancel {
			st.Cancels++
		}
		if req.timeout {
			st.TimeoutProperties++
		}
	})
	switch {
	case req.begin && o.BeginSessionReply != "":
		return p.write(o.BeginSessionReply, o.ContentType) == nil

	case req.begin:
		id := newSessionID()
		p.s.mu.Lock()
		p.s.sessions[id] = true
		p.s.stats.SessionsBegun++
		p.s.mu.Unlock()
		header := sessionHeader(id)
		if e := o.Expanding; e != nil && e.Reply == ExpandBeginSession {
			return p.sendData(expanding(envelope(header, paddingStart+expandAt+paddingEnd), e.Bytes)) == nil
		}
		return p.write(envelope(header, empty), o.ContentType) == nil

	case req.end != "":
		if !p.known(req.end) {
			return p.write(unknownSession(req.end), o.ContentType) == nil
		}
		p.s.mu.Lock()
		delete(p.s.sessions, req.end)
		p.s.stats.SessionsEnded++
		p.s.mu.Unlock()
		switch o.EndSession {
		case EndSessionNeverReplies:
			return true
		case EndSessionFaults:
			return p.write(endSessionFault, o.ContentType) == nil
		case EndSessionHangsUp:
			_ = p.conn.Close()
			return false
		case EndSessionGarbage:
			return p.write("\x00\x01 this is not XML", o.ContentType) == nil
		}
		return p.write(envelope("", empty), o.ContentType) == nil

	case req.session != "" && !p.known(req.session):
		return p.write(unknownSession(req.session), o.ContentType) == nil

	case req.statement != "":
		p.s.mu.Lock()
		r, ok := p.s.replies[req.statement]
		raw := p.s.raw[req.statement]
		p.s.stats.Statements++
		p.s.mu.Unlock()
		switch {
		case raw != nil:
			_, err := p.conn.Write(raw)
			return err == nil
		case o.Databases != nil && !slices.Contains(o.Databases, req.catalog):
			r = reply{document: unknownDatabase(req.catalog)}
		case !ok:
			r = reply{document: noReply}
		case req.format != "Tabular":
			// Without Format=Tabular SSAS answers with a cellset.
			r = reply{document: envelope("", cellset)}
		}
		time.Sleep(r.delay)
		if r.recorded != nil {
			return p.playBack(r.recorded) == nil
		}
		if r.stream != nil {
			return p.stream(r.stream, r.streamBinary, o.ContentType) == nil
		}
		if r.stall {
			// The client is waited for: the next read ends when it closes
			// the socket.
			return p.send(r.document, o.ContentType, false, o.ReplyDamage, o.DamagedFrame) == nil
		}
		p.badBlock, p.binary = r.badBlock, r.binary
		return p.send(r.document, o.ContentType, true, o.ReplyDamage, o.DamagedFrame) == nil
	}
	return p.write(envelope("", empty), o.ContentType) == nil
}

// cellset is the start of what SSAS sends for a statement that did not ask
// for Format=Tabular: a root in the mddataset namespace.
const cellset = `<ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return>` +
	`<root xmlns="urn:schemas-microsoft-com:xml-analysis:mddataset" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd="http://www.w3.org/2001/XMLSchema">` +
	`<OlapInfo><CubeInfo/><AxesInfo/><CellInfo/></OlapInfo><Axes/><CellData/></root></return></ExecuteResponse>`

func (p *peer) known(id string) bool {
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	return p.s.sessions[id]
}

// read returns the plaintext of the next message from the client: the DIME
// records up to the one that ends the message, unsealed once logged in.
func (p *peer) read() ([]byte, error) {
	var payload []byte
	for first := true; ; first = false {
		rec, err := readRecord(p.r)
		if err != nil {
			return nil, err
		}
		if first {
			p.asked = 0
			if len(rec.options) > 0 {
				p.asked = rec.options[0]
			}
			p.s.mu.Lock()
			p.s.requests = append(p.s.requests, Request{Options: p.asked, Type: rec.mediaType})
			p.s.mu.Unlock()
		}
		payload = append(payload, rec.data...)
		if rec.end {
			break
		}
	}
	plain := payload
	if p.sec != nil {
		plain = nil
		for len(payload) > 0 {
			// The sealed frame of [MS-SSAS] 2.1.3.
			if len(payload) < 4 {
				return nil, errors.New("a sealed frame's header is cut short")
			}
			dataSize := int(binary.LittleEndian.Uint16(payload))
			tokenSize := int(binary.LittleEndian.Uint16(payload[2:]))
			if len(payload) < 4+dataSize+tokenSize {
				return nil, errors.New("a sealed frame runs past its message")
			}
			part, err := p.sec.unseal(payload[4:4+dataSize], payload[4+dataSize:4+dataSize+tokenSize])
			if err != nil {
				return nil, err
			}
			if len(plain) == 0 && bytes.HasPrefix(part, []byte{0xEF, 0xBB, 0xBF}) {
				p.s.count(func(st *Stats) { st.ByteOrderMarks++ })
			}
			plain = append(plain, part...)
			payload = payload[4+dataSize+tokenSize:]
		}
	} else if bytes.HasPrefix(plain, []byte{0xEF, 0xBB, 0xBF}) {
		p.s.count(func(st *Stats) { st.ByteOrderMarks++ })
	}
	return bytes.TrimPrefix(plain, []byte{0xEF, 0xBB, 0xBF}), nil
}

// write sends one reply: sealed once logged in, then cut into DIME records,
// then into socket writes, each at its own size.
func (p *peer) write(document, contentType string) error {
	return p.send(document, contentType, true, Undamaged, 0)
}

// send is write for a message that may be left open, with the damage done
// to one sealed frame, counted from 1. Without end, the last DIME record
// sent does not end the message, and an empty document sends nothing.
func (p *peer) send(document, contentType string, end bool, damage Damage, frame int) error {
	if document == "" && !end {
		return nil
	}
	contentType, options, binary := p.replyAs(contentType)
	badBlock := p.badBlock
	p.badBlock = 0
	plain := []byte(document)
	given := p.binary
	p.binary = nil
	switch {
	case binary && given != nil:
		plain = given
	case binary:
		var err error
		if plain, err = Binary(document, p.s.opts.BinaryReplies); err != nil {
			return err
		}
	}
	if options&optionCompressedReply != 0 && len(plain) > 0 {
		p.blocks = p.blocks[:0]
		for i, part := range chunks(plain, p.blockBytes(), SSASBlockBytes) {
			if i+1 == badBlock {
				p.blocks = appendBadBlock(p.blocks, len(part))
				continue
			}
			p.blocks = p.comp.appendBlock(p.blocks, part)
		}
		plain = p.blocks
	}
	return p.sendMessage(plain, contentType, options, end, damage, frame)
}

// sendData sends the data of a compressed message as it is, under the TYPE
// of one, whatever the request asked.
func (p *peer) sendData(data []byte) error {
	p.replies++
	p.s.count(func(st *Stats) {
		st.Replies++
		st.CompressedReplies++
	})
	return p.sendMessage(data, ContentTypeCompressed, optionCompressedReply, true, Undamaged, 0)
}

// sendMessage sends a message's data: sealed once logged in, then cut into
// DIME records, then into socket writes.
func (p *peer) sendMessage(plain []byte, contentType string, options byte, end bool, damage Damage, frame int) error {
	o := p.s.opts
	p.s.mu.Lock()
	split := p.s.split
	p.s.mu.Unlock()
	payload := plain
	if p.sec != nil {
		payload = nil
		for i, part := range chunks(plain, split.FrameBytes, 0xFFFF) {
			data, token := p.sec.seal(part)
			if o.CorruptSeal && p.sent == 0 {
				token[5] ^= 0x40
			}
			p.sent++
			payload = binary.LittleEndian.AppendUint16(payload, uint16(len(data)))
			payload = binary.LittleEndian.AppendUint16(payload, uint16(len(token)))
			at := len(payload) // where the data starts
			payload = append(append(payload, data...), token...)
			if i+1 == frame && damage != Undamaged {
				var ends bool
				if payload, ends = damageFrame(payload, at, len(data), damage); ends {
					break
				}
			}
		}
	}

	var wire []byte
	parts := chunks(payload, split.RecordBytes, len(payload))
	for i, part := range parts {
		rec := record{begin: i == 0, end: end && i == len(parts)-1, data: part}
		if i == 0 {
			// Only the first record of a chunked message carries the type
			// and the options (the DIME draft, on chunked records).
			rec.mediaType, rec.options = contentType, []byte{options, 0, 0, 0}
		}
		wire = rec.append(wire)
	}
	for _, part := range chunks(wire, split.WriteBytes, len(wire)) {
		if _, err := p.conn.Write(part); err != nil {
			return err
		}
	}
	return nil
}

// replyAs counts one reply and says what it is sent as: its TYPE, the
// OPTIONS byte that echoes what was granted, and whether it is written
// again as binary XML. Each of the two is granted by itself (spec #581,
// section 3). A reply is compressed when its request asked, the server has
// compression, it is not the first of its connection and no test gave it a
// TYPE of its own; it is binary XML when its request asked, the server has
// binary XML and no test gave it a TYPE.
func (p *peer) replyAs(contentType string) (mediaType string, options byte, binary bool) {
	p.replies++
	compress := contentType == "" && p.asked&optionCompressedReply != 0 && !p.s.opts.NoCompression && p.replies > 1
	binary = contentType == "" && p.asked&optionBinaryReply != 0 && !p.s.opts.NoBinaryXML
	p.s.count(func(st *Stats) {
		st.Replies++
		if compress {
			st.CompressedReplies++
		}
		if binary {
			st.BinaryReplies++
		}
	})
	if contentType != "" {
		return contentType, 0, false
	}
	switch {
	case compress && binary:
		return ContentTypeBinaryCompressed, optionCompressedReply | optionBinaryReply, true
	case compress:
		return ContentTypeCompressed, optionCompressedReply, false
	case binary:
		return ContentTypeBinary, optionBinaryReply, true
	}
	return "text/xml", 0, false
}

// blockBytes is the most original data of one compression block.
func (p *peer) blockBytes() int {
	if n := p.s.opts.BlockBytes; n > 0 && n < SSASBlockBytes {
		return n
	}
	return SSASBlockBytes
}

// damageFrame damages the last frame of payload, whose data starts at at and
// is n bytes long, and reports whether the message ends with it.
func damageFrame(payload []byte, at, n int, damage Damage) (damaged []byte, ends bool) {
	switch damage {
	case DamageToken:
		payload[at+n+5] ^= 0x40
	case DamageData:
		payload[at+n/2] ^= 0x40
	case CutHeader:
		return payload[:at-2], true
	case CutData:
		return payload[:at+n/2], true
	case CutToken:
		return payload[:at+n+8], true
	}
	return payload, false
}

// chunks cuts b into pieces of at most size bytes, or of most when size is 0.
// An empty b is one empty piece.
func chunks(b []byte, size, most int) [][]byte {
	if size <= 0 || size > most {
		size = most
	}
	if len(b) == 0 || size <= 0 {
		return [][]byte{b}
	}
	var out [][]byte
	for len(b) > size {
		out, b = append(out, b[:size]), b[size:]
	}
	return append(out, b)
}

// record is one DIME record as [MS-SSAS] 2.1.1 lays it out.
type record struct {
	begin, end bool
	options    []byte
	mediaType  string
	data       []byte
}

func padding(n int) int { return (4 - n%4) % 4 }

func (rec record) append(out []byte) []byte {
	first := byte(1 << 3) // VERSION 1
	typeFormat := byte(0) // unchanged: a later chunk
	if rec.begin {
		first |= 1 << 2
		typeFormat = 1 << 4 // a media type
	}
	if rec.end {
		first |= 1 << 1
	} else {
		first |= 1 // CF: more chunks follow
	}
	out = append(out, first, typeFormat)
	out = binary.BigEndian.AppendUint16(out, uint16(len(rec.options)))
	out = binary.BigEndian.AppendUint16(out, 0)
	out = binary.BigEndian.AppendUint16(out, uint16(len(rec.mediaType)))
	out = binary.BigEndian.AppendUint32(out, uint32(len(rec.data)))
	for _, f := range [][]byte{rec.options, nil, []byte(rec.mediaType), rec.data} {
		out = append(out, f...)
		out = append(out, make([]byte, padding(len(f)))...)
	}
	return out
}

func readRecord(r io.Reader) (record, error) {
	var h [12]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return record{}, err
	}
	if h[0]>>3 != 1 {
		return record{}, fmt.Errorf("DIME version %d", h[0]>>3)
	}
	rec := record{begin: h[0]&4 != 0, end: h[0]&2 != 0}
	lengths := []int{
		int(binary.BigEndian.Uint16(h[2:])), int(binary.BigEndian.Uint16(h[4:])),
		int(binary.BigEndian.Uint16(h[6:])), int(binary.BigEndian.Uint32(h[8:])),
	}
	fields := make([][]byte, len(lengths))
	for i, n := range lengths {
		b := make([]byte, n+padding(n))
		if _, err := io.ReadFull(r, b); err != nil {
			return record{}, err
		}
		fields[i] = b[:n]
	}
	rec.options, rec.mediaType, rec.data = fields[0], string(fields[2]), fields[3]
	return rec, nil
}

// request is what the fake reads out of a client's envelope.
type request struct {
	token   string // the text of SspiHandshake
	begin   bool   // a BeginSession header
	session string // the SessionId of a Session header
	end     string // the SessionId of an EndSession header

	statement string // the text of Statement
	format    string // the text of the Format property
	catalog   string // the text of the Catalog property

	cancel  bool // a Cancel command
	timeout bool // a Timeout property
}

func parseRequest(body []byte) (request, error) {
	var req request
	dec := xml.NewDecoder(bytes.NewReader(body))
	inside := ""
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return req, nil
		}
		if err != nil {
			return req, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			id := ""
			for _, a := range t.Attr {
				if a.Name.Local == "SessionId" {
					id = a.Value
				}
			}
			inside = t.Name.Local
			switch t.Name.Local {
			case "BeginSession":
				req.begin = true
			case "Session":
				req.session = id
			case "EndSession":
				req.end = id
			case "Cancel":
				req.cancel = true
			case "Timeout":
				req.timeout = true
			}
		case xml.EndElement:
			inside = ""
		case xml.CharData:
			switch inside {
			case "SspiHandshake":
				req.token += string(t)
			case "Statement":
				req.statement += string(t)
			case "Catalog":
				req.catalog += string(t)
			case "Format":
				req.format += string(t)
			}
		}
	}
}

// The reply shapes below are the ones SSAS 2022 sent (the run logs on
// prototype/xmla-ntlm-probe and prototype/xmla-fault-probe).

func envelope(header, body string) string {
	if header != "" {
		header = "<soap:Header>" + header + "</soap:Header>"
	}
	return `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">` + header +
		"<soap:Body>" + body + "</soap:Body></soap:Envelope>"
}

func authenticateResponse(token string) string {
	handshake := "<SspiHandshake/>"
	if token != "" {
		handshake = "<SspiHandshake>" + token + "</SspiHandshake>"
	}
	return envelope("", `<AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return>`+
		handshake+`</return></AuthenticateResponse>`)
}

// The replies the fake writes of itself, apart from those to a statement a
// test gave it one for.
const (
	empty = `<ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse>`
	// An Expanding reply to BeginSession grows between these.
	paddingStart, paddingEnd = "<Padding>", "</Padding>"
)

var (
	noHandshake     = envelope("", `<AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return/></AuthenticateResponse>`)
	endSessionFault = Fault(Error{0xC1000007, "Internal error: The operation terminated unsuccessfully."})
	noReply         = Fault(Error{0xC10A0049, "Query (1, 1) The fake server holds no reply for this statement."})
)

func sessionHeader(id string) string {
	return `<Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="` + id + `"/>`
}

func unknownDatabase(catalog string) string {
	return Fault(Error{0xC1180001, "Either the user, 'FAKE\\reader', does not have access to the '" + catalog + "' database, or the database does not exist."})
}

// OwnReplies returns one of each reply the fake writes of itself, by name:
// what it sends during a login, for a session, for a statement it has no
// reply for and as the SQL Server Browser. Rowset, Fault and the functions beside them write the others.
func OwnReplies() map[string]string {
	challenge, _ := newChallenge(challengeFlags)
	session := newSessionID()
	return map[string]string{
		"the challenge":             authenticateResponse(wrap76(base64.StdEncoding.EncodeToString(challenge))),
		"the login's end":           authenticateResponse(""),
		"no handshake":              noHandshake,
		"a session begun":           envelope(sessionHeader(session), empty),
		"a session begun, expanded": envelope(sessionHeader(session), paddingStart+"AAA"+paddingEnd),
		"a session ended":           envelope("", empty),
		"a session not ended":       endSessionFault,
		"an unknown session":        unknownSession(session),
		"an unknown database":       unknownDatabase("nowhere"),
		"a statement with no reply": noReply,
		"a cellset":                 envelope("", cellset),
		"an instance found":         instances(instanceRow("TABULAR", "2383", 4)),
		"no instance found":         instances(""),
		"no instance named":         noInstanceName,
		"no rowset":                 envelope("", ""),
	}
}

// unknownSession is the fault for a session id the server does not hold,
// 0xC10C000A.
func unknownSession(id string) string {
	return Fault(Error{0xC10C000A, "The '" + id + "' session ID cannot be found. Either the session does not exist or it has already expired."})
}

// wrap76 breaks base64 text into lines of 76 characters, as SSAS does to the
// token in its AuthenticateResponse.
func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76])
		b.WriteString(" \r\n")
		s = s[76:]
	}
	b.WriteString(s)
	return b.String()
}

func newSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%X-%X-%X-%X-%X", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
