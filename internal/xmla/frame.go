package xmla

// The sealed frame every message travels in once the login is done
// ([MS-SSAS] 2.1.3):
//
//	DATA_SIZE (2 bytes) | TOKEN_SIZE (2 bytes) | DATA | TOKEN
//
// Both sizes are little-endian. The ciphertext comes first and the security
// token second.
//
// Ported from src/xmla/sealing.cpp of druarnfield/xmla-extension, Apache-2.0,
// translated to Go.

import (
	"encoding/binary"
	"errors"
	"io"
)

// A sealer seals and unseals message bodies under a security context that a
// mechanism established. It owns its sequence numbers and its token size;
// nothing that uses it knows which mechanism made it.
type sealer interface {
	// Seal returns the ciphertext of plain, which must be exactly as long,
	// and the detached token that goes with it.
	Seal(plain []byte) (data, token []byte, err error)
	// Unseal returns the plaintext of one frame, or an error when the token
	// does not match.
	Unseal(data, token []byte) ([]byte, error)
	// MaxChunk is the most plaintext the sealer takes in one frame.
	MaxChunk() int
}

// frameFieldMax is the most either size field of a frame can say.
const frameFieldMax = 0xFFFF

const frameHeaderLen = 4

var errOversizeFrame = errors.New("xmla: a sealed frame does not fit the 16-bit size fields of [MS-SSAS] 2.1.3")

// appendSealed appends plain as sealed frames of at most s.MaxChunk()
// plaintext bytes each. A frame that would not fit the size fields, or a
// sealer that pads its ciphertext, is refused: the frame has no field for an
// unpadded length.
func appendSealed(out []byte, s sealer, plain []byte) ([]byte, error) {
	chunk := s.MaxChunk()
	if chunk <= 0 || chunk > frameFieldMax {
		return nil, errOversizeFrame
	}
	for len(plain) > 0 {
		n := min(len(plain), chunk)
		data, token, err := s.Seal(plain[:n])
		if err != nil {
			return nil, err
		}
		if len(data) > frameFieldMax || len(token) > frameFieldMax {
			return nil, errOversizeFrame
		}
		pads, _ := s.(interface{ padsData() bool })
		if len(data) != n && (pads == nil || !pads.padsData()) {
			return nil, errors.New("xmla: the sealer changed the length of the data, which a sealed frame cannot carry")
		}
		out = binary.LittleEndian.AppendUint16(out, uint16(len(data)))
		out = binary.LittleEndian.AppendUint16(out, uint16(len(token)))
		out = append(out, data...)
		out = append(out, token...)
		plain = plain[n:]
	}
	return out, nil
}

// frameReader unseals a message frame by frame as its bytes arrive. The
// frames are read from the data of DIME records and may span them, so it
// reads through whatever boundaries r has. It holds one frame at a time.
//
// A message that ends inside a frame, and a frame that fails to unseal, are
// Response errors. An error from r that is not io.EOF is passed on.
type frameReader struct {
	r     io.Reader
	s     sealer
	buf   []byte // the frame being read: data, then token
	plain []byte // unsealed bytes not yet handed out

	traced func(sent bool, plain []byte) // given each frame, or nil
}

func (f *frameReader) Read(p []byte) (int, error) {
	for len(f.plain) == 0 {
		if err := f.next(); err != nil {
			return 0, err
		}
	}
	n := copy(p, f.plain)
	f.plain = f.plain[n:]
	return n, nil
}

// next reads and unseals one frame.
func (f *frameReader) next() error {
	var h [frameHeaderLen]byte
	if n, err := readWhole(f.r, h[:]); err != nil {
		if err == io.EOF && n > 0 {
			return responseError("the message ends inside a sealed frame's header")
		}
		return err // io.EOF between frames is the end of the message
	}
	dataSize := int(binary.LittleEndian.Uint16(h[0:]))
	tokenSize := int(binary.LittleEndian.Uint16(h[2:]))
	if cap(f.buf) < dataSize+tokenSize {
		f.buf = make([]byte, dataSize+tokenSize)
	}
	f.buf = f.buf[:dataSize+tokenSize]
	if _, err := readWhole(f.r, f.buf); err != nil {
		if err == io.EOF {
			return responseError("a sealed frame of %d bytes runs past the end of its message", dataSize+tokenSize)
		}
		return err
	}
	plain, err := f.s.Unseal(f.buf[:dataSize], f.buf[dataSize:])
	if err != nil {
		return &Error{Kind: Response, text: "a frame failed to unseal", err: err}
	}
	if f.traced != nil {
		f.traced(false, plain)
	}
	f.plain = plain
	return nil
}

// readWhole fills b from r. Where io.ReadFull turns an io.EOF part way into
// io.ErrUnexpectedEOF, this passes r's error on as it came: io.EOF is the end
// of the message, and errCut (dime.go) a socket that closed inside it.
func readWhole(r io.Reader, b []byte) (n int, err error) {
	for n < len(b) {
		got, err := r.Read(b[n:])
		n += got
		if err != nil && n < len(b) {
			return n, err
		}
	}
	return n, nil
}
