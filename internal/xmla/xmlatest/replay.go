package xmlatest

import (
	"encoding/binary"
	"fmt"
	"net"
)

// Recorded is one reply as a client heard it below its decode stage: the
// plaintext of each sealed frame, which for a compressed reply is the
// compression blocks as the server wrote them, and how the sealed frames
// were cut into DIME records.
type Recorded struct {
	// Type is the reply's TYPE.
	Type string
	// Records are the bytes of each DIME record's data, in order.
	Records []uint32
	// Frames are the plaintext of each sealed frame, in order.
	Frames [][]byte
}

// sealTokenBytes is the token of a frame the fake seals: NTLM's signature.
const sealTokenBytes = 16

// Replay makes the fake answer the statement with a recorded reply: the
// same frames, each sealed anew under this connection's keys, which are
// each login's own, in DIME records of the same sizes. Nothing is
// compressed and nothing is held back: a frame is sealed and sent as soon
// as the client has taken what came before. A recording whose records and
// frames do not come to the same bytes is refused.
func (s *Server) Replay(statement string, r *Recorded) error {
	frames, records := 0, 0
	for _, f := range r.Frames {
		if len(f) > 0xFFFF {
			return fmt.Errorf("xmlatest: a recorded frame of %d bytes does not fit a sealed frame", len(f))
		}
		frames += 4 + len(f) + sealTokenBytes
	}
	for _, n := range r.Records {
		records += int(n)
	}
	if frames != records || len(r.Records) == 0 {
		return fmt.Errorf("xmlatest: the recording's %d frames are %d bytes sealed, and its %d records hold %d", len(r.Frames), frames, len(r.Records), records)
	}
	s.setReply(statement, reply{replay: r})
	return nil
}

// replay sends a recorded reply.
func (p *peer) replay(r *Recorded) error {
	if p.sec == nil {
		return fmt.Errorf("xmlatest: a recorded reply is sealed, and this connection is not")
	}
	p.replies++
	compressed := r.Type == ContentTypeCompressed
	p.s.count(func(st *Stats) {
		st.Replies++
		if compressed {
			st.CompressedReplies++
		}
	})
	var options byte
	if compressed {
		options = optionCompressedReply
	}
	var payload, wire []byte // sealed frames not yet sent, and the record being sent
	next := 0
	for i, size := range r.Records {
		for len(payload) < int(size) {
			frame := r.Frames[next]
			next++
			at := len(payload)
			payload = binary.LittleEndian.AppendUint16(payload, uint16(len(frame)))
			payload = binary.LittleEndian.AppendUint16(payload, sealTokenBytes)
			payload = append(payload, frame...)
			token := p.sec.sealInPlace(payload[at+4:])
			p.sent++
			payload = append(payload, token...)
		}
		rec := record{begin: i == 0, end: i == len(r.Records)-1, data: payload[:size]}
		if rec.begin {
			rec.mediaType, rec.options = r.Type, []byte{options, 0, 0, 0}
		}
		wire = rec.append(wire[:0])
		if _, err := p.conn.Write(wire); err != nil {
			return err
		}
		payload = payload[:copy(payload, payload[size:])]
	}
	return nil
}

// Serve runs a fake server on a loopback port until Close, for a program
// that is not a test. It has no SQL Server Browser.
func Serve(opts Options) (*Server, error) {
	if opts.Browser != nil {
		return nil, fmt.Errorf("xmlatest: Serve has no SQL Server Browser")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := newServer(opts, ln)
	s.handlers.Add(1)
	go s.accept(ln, func(conn net.Conn) {
		s.count(func(st *Stats) { st.Connections++ })
		s.serve(conn)
	})
	return s, nil
}

// Close stops a server that Serve started, and waits for its connections.
func (s *Server) Close() {
	_ = s.ln.Close()
	s.DropConnections()
	s.handlers.Wait()
}

func newServer(opts Options, ln net.Listener) *Server {
	return &Server{opts: opts, ln: ln, split: Split{opts.FrameBytes, opts.RecordBytes, opts.WriteBytes}, conns: map[net.Conn]struct{}{}, sessions: map[string]bool{}, replies: map[string]reply{}, raw: map[string][]byte{}}
}
