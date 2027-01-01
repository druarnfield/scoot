package xmla

// Ticket #578: a binary XML message given as the text XML it stands for, so
// that the parts of the client that read text (the login, the session) can
// read a reply the server sent as binary. The native provider asks for
// binary XML from its first record and gets its second login reply so; with
// this the client can ask as the provider does. Throwaway: rows are never
// read this way.

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"io"
)

type binText struct {
	r       *binReader
	buf     bytes.Buffer
	stack   []string
	pending bool // a start tag is written and not yet closed
	inAttr  bool // an attribute's opening quote is written
	done    bool
}

// newBinText reads binary XML from r and gives text XML.
func newBinText(r io.Reader) io.Reader { return &binText{r: newBinReader(r)} }

func binQName(n *binName) string {
	switch {
	case n.Prefix == "":
		return n.Local
	case n.Local == "":
		return n.Prefix
	}
	return n.Prefix + ":" + n.Local
}

func (t *binText) Read(p []byte) (int, error) {
	for t.buf.Len() == 0 {
		if t.done {
			return 0, io.EOF
		}
		if err := t.step(); err != nil {
			return 0, err
		}
	}
	return t.buf.Read(p)
}

func (t *binText) closeAttr() {
	if t.inAttr {
		t.buf.WriteByte('"')
		t.inAttr = false
	}
}

func (t *binText) closeStart() {
	t.closeAttr()
	if t.pending {
		t.buf.WriteByte('>')
		t.pending = false
	}
}

func (t *binText) step() error {
	k, err := t.r.Next()
	if err != nil {
		return err
	}
	switch k {
	case binEOF:
		t.done = true
	case binStart:
		t.closeStart()
		name := binQName(t.r.Name)
		t.stack = append(t.stack, name)
		t.buf.WriteString("<" + name)
		t.pending = true
	case binAttr:
		t.closeAttr()
		t.buf.WriteString(" " + binQName(t.r.Name) + `="`)
		t.inAttr = true
	case binEndAttrs:
		t.closeAttr()
	case binValue, binCData:
		if !t.inAttr {
			t.closeStart()
		}
		a := &t.r.Atom
		var text string
		switch a.Type {
		case bxBinary, bxVarBinary, bxImage, bxBase64, bxBinHex, bxUDT:
			// A login token is base64 in text XML and bytes in binary.
			text = base64.StdEncoding.EncodeToString(a.Bytes)
		default:
			text = atomText(a)
		}
		_ = xml.EscapeText(&t.buf, []byte(text))
	case binEnd:
		t.closeAttr()
		if len(t.stack) == 0 {
			return t.r.errorf("an element ends that did not begin")
		}
		name := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		if t.pending {
			t.buf.WriteString("/>")
			t.pending = false
		} else {
			t.buf.WriteString("</" + name + ">")
		}
	}
	return nil
}
