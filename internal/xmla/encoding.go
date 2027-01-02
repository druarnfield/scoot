package xmla

// Encoding is a response encoding: what a statement's reply is asked to come
// as (the SSAS reader spec #581, section 3). It says what is asked and not
// what is read: each reply is read as what its TYPE says.
type Encoding int

const (
	// Text asks for text XML.
	Text Encoding = iota
	// Binary asks for binary XML. It is asked for only on the message that
	// carries a statement, and always together with compression.
	Binary
)

func (e Encoding) String() string {
	if e == Binary {
		return "binary"
	}
	return "text"
}

// asks is the first OPTIONS byte of the record that carries a statement
// asking for the encoding, less the NEGO bit: compression as on every
// record, and binary XML when that is asked. No other record asks for binary
// XML.
func (e Encoding) asks() byte {
	if e == Binary {
		return requestOptions | optionBinaryReply
	}
	return requestOptions
}
