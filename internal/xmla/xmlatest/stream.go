package xmlatest

import (
	"encoding/binary"
	"errors"
	"io"
	"sync"
)

// SSASFrameBytes is the plaintext of each sealed frame SSAS 2022 sends but a
// reply's first and last, one frame to a DIME record. A streamed reply is cut
// so unless Split.FrameBytes says otherwise.
const SSASFrameBytes = 7268

// Stream makes the fake answer the statement with what write writes: a whole
// response as plaintext XML, sealed and sent as it is written, so a reply of
// any length is never held. It is split as Split says. The damage of
// Options is not done to it.
//
// Once the reply is under way the fake allocates nothing to send it, so that
// the allocations of a test process are the client's.
func (s *Server) Stream(statement string, write func(w io.Writer) error) {
	s.setReply(statement, reply{stream: write})
}

// StreamInBinary is Stream with what writes the reply when it goes out as
// binary XML: the bytes themselves, as Document.Binary's Write writes them,
// so that the fake allocates nothing for a binary reply either. Without it a
// streamed reply that goes out as binary XML is written again token by
// token, which allocates.
func (s *Server) StreamInBinary(statement string, write, writeBinary func(w io.Writer) error) {
	s.setReply(statement, reply{stream: write, streamBinary: writeBinary})
}

// stream sends one reply as write writes it, or as writeBinary does when it
// is set and the reply goes out as binary XML.
func (p *peer) stream(write, writeBinary func(w io.Writer) error, contentType string) error {
	p.s.mu.Lock()
	split := p.s.split
	p.s.mu.Unlock()
	contentType, options, binary := p.replyAs(contentType)
	frame := split.FrameBytes
	if frame <= 0 {
		frame = SSASFrameBytes
	}
	w := &replyWriter{
		p: p, split: split, contentType: contentType, options: options,
		plain: make([]byte, 0, min(frame, 0xFFFF)),
	}
	if options&optionCompressedReply != 0 {
		w.block = make([]byte, 0, p.blockBytes())
	}
	if binary && writeBinary != nil {
		if err := writeBinary(w); err != nil {
			return err
		}
	} else if binary {
		// The writer is closed also when the reply is cut, so that a cut
		// reply sends its start.
		b := NewBinaryWriter(w, p.s.opts.BinaryReplies)
		err := write(b)
		if closed := b.Close(); err == nil {
			err = closed
		}
		if err != nil {
			return err
		}
	} else if err := write(w); err != nil {
		return err
	}
	if err := w.compress(); err != nil {
		return err
	}
	w.seal()
	return w.record(w.payload, true)
}

// replyWriter seals what is written to it frame by frame and sends it record
// by record. It holds one frame and one record back, since only the last
// record ends the message.
type replyWriter struct {
	p           *peer
	split       Split
	contentType string
	options     byte // the OPTIONS byte of the reply's first record
	begun       bool // the first record is sent

	block []byte // the compression block being filled, at most its capacity; nil when the reply is plain

	plain   []byte // the frame being filled, at most its capacity
	payload []byte // sealed frames not yet sent
	wire    []byte // the record being sent
}

// Write takes the reply's plaintext. Of a compressed reply it fills blocks,
// and each full block is compressed and sent on.
func (w *replyWriter) Write(b []byte) (int, error) {
	if w.block == nil {
		return w.fill(b)
	}
	written := len(b)
	for len(b) > 0 {
		if len(w.block) == cap(w.block) {
			if err := w.compress(); err != nil {
				return 0, err
			}
		}
		n := min(len(b), cap(w.block)-len(w.block))
		w.block, b = append(w.block, b[:n]...), b[n:]
	}
	return written, nil
}

// compress sends on the block being filled, if there is one.
func (w *replyWriter) compress() error {
	if len(w.block) == 0 {
		return nil
	}
	w.p.blocks = w.p.comp.appendBlock(w.p.blocks[:0], w.block)
	w.block = w.block[:0]
	_, err := w.fill(w.p.blocks)
	return err
}

// fill takes the bytes that are sealed: the plaintext, or its blocks.
func (w *replyWriter) fill(b []byte) (int, error) {
	written := len(b)
	for len(b) > 0 {
		if len(w.plain) == cap(w.plain) {
			if err := w.frame(); err != nil {
				return 0, err
			}
		}
		n := min(len(b), cap(w.plain)-len(w.plain))
		w.plain, b = append(w.plain, b[:n]...), b[n:]
	}
	return written, nil
}

// frame seals the full frame and sends the records it completes.
func (w *replyWriter) frame() error {
	size := w.split.RecordBytes
	if size <= 0 && len(w.payload) > 0 {
		// A record to a frame: the one before this is not the last.
		if err := w.record(w.payload, false); err != nil {
			return err
		}
		w.payload = w.payload[:0]
	}
	w.seal()
	if size <= 0 {
		return nil
	}
	rest := w.payload
	for len(rest) > size {
		if err := w.record(rest[:size], false); err != nil {
			return err
		}
		rest = rest[size:]
	}
	w.payload = append(w.payload[:0], rest...)
	return nil
}

// seal adds the frame being filled to the payload.
func (w *replyWriter) seal() {
	if len(w.plain) == 0 {
		return
	}
	token := w.p.sec.sealInPlace(w.plain)
	w.p.sent++
	w.payload = binary.LittleEndian.AppendUint16(w.payload, uint16(len(w.plain)))
	w.payload = binary.LittleEndian.AppendUint16(w.payload, uint16(len(token)))
	w.payload = append(append(w.payload, w.plain...), token...)
	w.plain = w.plain[:0]
}

// record sends one DIME record. The last of a message may still be longer
// than the split's size, and is then cut as the others are.
func (w *replyWriter) record(data []byte, end bool) error {
	for size := w.split.RecordBytes; end && size > 0 && len(data) > size; data = data[size:] {
		if err := w.record(data[:size], false); err != nil {
			return err
		}
	}
	rec := record{begin: !w.begun, end: end, data: data}
	if rec.begin {
		rec.mediaType, rec.options = w.contentType, []byte{w.options, 0, 0, 0}
		w.begun = true
	}
	w.wire = rec.append(w.wire[:0])
	size := w.split.WriteBytes
	if size <= 0 {
		size = len(w.wire)
	}
	for rest := w.wire; len(rest) > 0; {
		n := min(size, len(rest))
		if _, err := w.p.conn.Write(rest[:n]); err != nil {
			return err
		}
		rest = rest[n:]
	}
	return nil
}

// Turn is what the fake does with a statement one of the times it is sent.
type Turn struct {
	// Document is the response as plaintext XML, or the start of one when
	// the turn is cut.
	Document string
	// Cut closes the socket in place of ending the response, as a
	// connection lost mid-reply would. The client is sent the document
	// but for what the fake still holds: the compression block it is
	// filling, of up to SSASBlockBytes of the text, when the reply is
	// compressed, and the last frames, each of SSASFrameBytes. A short
	// document is not seen at all, and of a compressed reply whose text
	// fits one block nothing is.
	Cut bool
	// Before, when set, is called as the statement arrives.
	Before func()
}

// errCut ends a turn that is cut.
var errCut = errors.New("xmlatest: the turn is cut")

// InTurn makes the fake answer the statement with the next of the turns each
// time it is sent, and with the last of them from then on.
func (s *Server) InTurn(statement string, turns ...Turn) {
	var (
		mu   sync.Mutex
		sent int
	)
	s.Stream(statement, func(w io.Writer) error {
		mu.Lock()
		turn := turns[min(sent, len(turns)-1)]
		sent++
		mu.Unlock()
		if turn.Before != nil {
			turn.Before()
		}
		if _, err := io.WriteString(w, turn.Document); err != nil {
			return err
		}
		if turn.Cut {
			return errCut
		}
		return nil
	})
}
