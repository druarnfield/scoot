package xmla

// Sessions ([MS-SSAS] 3.1.3.1): BeginSession on the first sealed request,
// the SessionId the server answers with, and EndSession on a clean close.
//
// Ported from src/xmla/envelopes.cpp of druarnfield/xmla-extension,
// Apache-2.0, translated to Go. The fork never sent EndSession.

import (
	"encoding/xml"
	"io"
	"strings"
)

const nsXMLA = "urn:schemas-microsoft-com:xml-analysis"

// sessionEnvelope is an Execute with an empty statement under one session
// header: the request [MS-SSAS] 4.1.3 and 4.1.5 show for beginning and for
// ending a session. No byte-order mark precedes it.
func sessionEnvelope(header string) []byte {
	return []byte(`<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Header>` + header +
		`</Header><Body><Execute xmlns="` + nsXMLA + `"><Command><Statement></Statement></Command>` +
		`<Properties><PropertyList><Format>Tabular</Format></PropertyList></Properties></Execute></Body></Envelope>`)
}

// beginSession asks for a session and keeps the id the server gives. It
// names no database, so a database that cannot be opened is met by the first
// statement and not here.
func (c *Conn) beginSession() error {
	if err := c.send(sessionEnvelope(`<BeginSession xmlns="` + nsXMLA + `" mustUnderstand="1"/>`)); err != nil {
		return err
	}
	r, err := c.receiveSmall("the server's reply to BeginSession")
	if err != nil {
		return err
	}
	dec := xml.NewDecoder(r)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return xmlError(err)
		}
		start, ok := tok.(xml.StartElement)
		if ok && isFault(start.Name) {
			return loginFault(dec, &start)
		}
		if !ok || start.Name.Local != "Session" || start.Name.Space != nsXMLA {
			continue
		}
		for _, a := range start.Attr {
			if a.Name.Local == "SessionId" {
				c.sessionID = a.Value
			}
		}
	}
	if c.sessionID == "" {
		return responseError("the server's reply to BeginSession carries no SessionId")
	}
	return nil
}

// endSession sends EndSession and reads the reply to its end. Close is its
// only caller and has no use for a failure, so none is returned.
func (c *Conn) endSession() {
	var id strings.Builder
	_ = xml.EscapeText(&id, []byte(c.sessionID))
	if c.send(sessionEnvelope(`<EndSession xmlns="`+nsXMLA+`" mustUnderstand="1" SessionId="`+id.String()+`"/>`)) != nil {
		return
	}
	r, err := c.receive()
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, r)
}
