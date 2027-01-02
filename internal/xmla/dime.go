package xmla

// DIME record framing for the native TCP binding ([MS-SSAS] 2.1.1).
//
// Ported from src/xmla/dime.cpp of druarnfield/xmla-extension, Apache-2.0,
// translated to Go.

import (
	"bufio"
	"encoding/binary"
	"io"
)

// requestOptions is the first OPTIONS byte of every record the client sends,
// less the NEGO bit ([MS-SSAS] 2.1.1). Every record asks for a compressed
// reply, the login's included (spec #581, section 3). No REQ bit is set: the
// client's own messages are plain text XML. The record that carries a
// statement may ask for binary XML besides (Encoding.asks).
const requestOptions = optionCompressedReply

// optionCompressedReply is RESP_XPRESS: the reply may be compressed. A server
// with compression switched off answers without it, and says so in the
// reply's TYPE.
const optionCompressedReply byte = 0x10

// optionBinaryReply is RESP_SX: the reply may be binary XML. Only the
// record that carries a statement sets it (encoding.go), and never without
// optionCompressedReply. A server with binary XML switched off answers in
// text, and says so in the reply's TYPE.
const optionBinaryReply byte = 0x08

// optionNegotiated is the NEGO bit: clear on the first record of a
// connection and set on every later one.
const optionNegotiated byte = 0x01

const (
	dimeVersion   = 1
	dimeHeaderLen = 12
	typeTextXML   = "text/xml"
	// typeCompressedXML is text XML in compression data blocks.
	typeCompressedXML = "application/xml+xpress"
	// typeBinaryXML is binary XML ([MS-BINXML]), and typeCompressedBinaryXML
	// binary XML in compression data blocks.
	typeBinaryXML           = "application/sx"
	typeCompressedBinaryXML = "application/sx+xpress"
)

func dimePadding(n int) int { return (4 - n%4) % 4 }

// appendDIMEMessage appends one message as a single record, with MB and ME
// both set. OPTIONS, ID, TYPE and DATA are each padded to four bytes, and the
// lengths in the header leave the padding out.
func appendDIMEMessage(out []byte, options byte, data []byte) []byte {
	const mediaType = 1 // TYPE_T: TYPE holds a media type
	out = append(out, dimeVersion<<3|1<<2|1<<1, mediaType<<4)
	out = binary.BigEndian.AppendUint16(out, 4)                        // OPTIONS_LENGTH
	out = binary.BigEndian.AppendUint16(out, 0)                        // ID_LENGTH
	out = binary.BigEndian.AppendUint16(out, uint16(len(typeTextXML))) // TYPE_LENGTH
	out = binary.BigEndian.AppendUint32(out, uint32(len(data)))        // DATA_LENGTH
	out = append(out, options, 0, 0, 0)
	out = append(out, typeTextXML...)
	out = append(out, make([]byte, dimePadding(len(typeTextXML)))...)
	out = append(out, data...)
	return append(out, make([]byte, dimePadding(len(data)))...)
}

// dimeMessage reads the data of one DIME message, record by record, as its
// bytes arrive. Read returns io.EOF after the data of the record that sets
// ME. Nothing is held back but the record being read.
//
// An error from the socket is passed on as it came, with a socket that closes
// inside the message reported as errCut: never as io.EOF or
// io.ErrUnexpectedEOF, which the layers above read as the end of the message
// and would report as a Response error. A broken header is a Response error.
type dimeMessage struct {
	r *bufio.Reader

	// Type is the TYPE of the message's first record: its content type.
	Type string

	remain uint32 // data bytes of the current record not yet read
	pad    int    // padding after the current record's data
	last   bool   // the current record sets ME
}

// readDIMEMessage reads the header of the next message's first record.
func readDIMEMessage(r *bufio.Reader) (*dimeMessage, error) {
	m := &dimeMessage{r: r}
	if err := m.header(true); err != nil {
		return nil, err
	}
	return m, nil
}

// header reads one record's header and the fields before its data.
func (m *dimeMessage) header(first bool) error {
	var h [dimeHeaderLen]byte
	if _, err := io.ReadFull(m.r, h[:]); err != nil {
		return unexpected(err)
	}
	if v := h[0] >> 3; v != dimeVersion {
		return responseError("DIME version %d, want 1", v)
	}
	if begins := h[0]&4 != 0; begins != first {
		if first {
			return responseError("the first DIME record of a message does not set MB")
		}
		return responseError("a DIME record sets MB inside a message")
	}
	m.last = h[0]&2 != 0
	optionsLen := int(binary.BigEndian.Uint16(h[2:]))
	idLen := int(binary.BigEndian.Uint16(h[4:]))
	typeLen := int(binary.BigEndian.Uint16(h[6:]))
	m.remain = binary.BigEndian.Uint32(h[8:])
	m.pad = dimePadding(int(m.remain % 4))

	if err := m.skip(optionsLen + dimePadding(optionsLen) + idLen + dimePadding(idLen)); err != nil {
		return err
	}
	typ := make([]byte, typeLen+dimePadding(typeLen))
	if _, err := io.ReadFull(m.r, typ); err != nil {
		return unexpected(err)
	}
	// Only the first record of a chunked message names the type.
	if first {
		m.Type = string(typ[:typeLen])
	}
	heardRecord(first, m)
	return nil
}

func (m *dimeMessage) skip(n int) error {
	_, err := m.r.Discard(n)
	return unexpected(err)
}

// unexpected turns the end of the socket inside a message into errCut, the
// socket's failure and not the response's, so a Connection error once
// classified (spec #123, section 7: "including mid-frame").
func unexpected(err error) error {
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return errCut
	}
	return err
}

func (m *dimeMessage) Read(p []byte) (int, error) {
	for m.remain == 0 {
		if m.pad > 0 {
			if err := m.skip(m.pad); err != nil {
				return 0, err
			}
			m.pad = 0
		}
		if m.last {
			return 0, io.EOF
		}
		if err := m.header(false); err != nil {
			return 0, err
		}
	}
	if uint32(len(p)) > m.remain {
		p = p[:m.remain]
	}
	n, err := m.r.Read(p)
	m.remain -= uint32(n)
	if n > 0 {
		// The padding and the end of the message are met on the next call.
		return n, nil
	}
	return 0, unexpected(err)
}
