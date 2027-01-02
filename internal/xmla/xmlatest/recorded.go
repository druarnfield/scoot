package xmlatest

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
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

// PlayBack makes the fake answer the statement with a recorded reply: the
// same frames, each sealed anew under this connection's keys, which are
// each login's own, in DIME records of the same sizes. Nothing is
// compressed and nothing is held back: a frame is sealed and sent as soon
// as the client has taken what came before. A recording whose records and
// frames do not come to the same bytes is refused.
func (s *Server) PlayBack(statement string, r *Recorded) error {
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
	s.setReply(statement, reply{recorded: r})
	return nil
}

// playBack sends a recorded reply.
func (p *peer) playBack(r *Recorded) error {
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

// A recording as a file: a line that names the form, then the reply's TYPE,
// then each record's size and each frame as it was heard, in that order.
// Sizes are 4 bytes, little-endian.
const recordedForm = "scoot ssas reply 1\n"

// RecordedWriter writes a recording as its reply is heard, so that none of
// it is held.
type RecordedWriter struct{ w io.Writer }

// NewRecordedWriter begins a recording of a reply of that TYPE.
func NewRecordedWriter(w io.Writer, contentType string) (*RecordedWriter, error) {
	if _, err := io.WriteString(w, recordedForm); err != nil {
		return nil, err
	}
	out := &RecordedWriter{w}
	return out, out.entry('T', []byte(contentType))
}

// Record writes the size of a DIME record's data.
func (w *RecordedWriter) Record(data uint32) error {
	_, err := w.w.Write([]byte{'R', byte(data), byte(data >> 8), byte(data >> 16), byte(data >> 24)})
	return err
}

// Frame writes the plaintext of one sealed frame.
func (w *RecordedWriter) Frame(plain []byte) error { return w.entry('F', plain) }

func (w *RecordedWriter) entry(kind byte, b []byte) error {
	n := uint32(len(b))
	if _, err := w.w.Write([]byte{kind, byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)}); err != nil {
		return err
	}
	_, err := w.w.Write(b)
	return err
}

// ReadRecorded reads a recording that a RecordedWriter wrote.
func ReadRecorded(r io.Reader) (*Recorded, error) {
	br := bufio.NewReaderSize(r, 1<<20)
	form := make([]byte, len(recordedForm))
	if _, err := io.ReadFull(br, form); err != nil || string(form) != recordedForm {
		return nil, fmt.Errorf("xmlatest: not a recorded reply: %q, %v", form, err)
	}
	out := &Recorded{}
	for {
		var head [5]byte
		if _, err := io.ReadFull(br, head[:]); err == io.EOF {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("xmlatest: the recording ends inside an entry: %w", err)
		}
		n := binary.LittleEndian.Uint32(head[1:])
		if head[0] == 'R' {
			out.Records = append(out.Records, n)
			continue
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(br, b); err != nil {
			return nil, fmt.Errorf("xmlatest: the recording ends inside an entry: %w", err)
		}
		switch head[0] {
		case 'T':
			out.Type = string(b)
		case 'F':
			out.Frames = append(out.Frames, b)
		default:
			return nil, fmt.Errorf("xmlatest: the recording holds an entry of the kind %q", head[0])
		}
	}
}
