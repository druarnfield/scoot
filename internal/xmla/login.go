package xmla

// The login: the SOAP Authenticate loop that carries a mechanism's tokens
// before anything is sealed ([MS-SSAS] 3.1.4.1).
//
// Ported from src/xmla/auth.cpp of druarnfield/xmla-extension, Apache-2.0,
// translated to Go.

import (
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"strings"
)

// A mechanism is one side of a security handshake. Next takes the server's
// last token (nil at the start) and returns the next one to send; done says
// the context is complete on this side. Sealer is called once, after the
// server has acknowledged the last token.
//
// The mechanism and the sealer are the two interfaces everything above them
// is written against. NTLM is the one implementation; Kerberos would be
// another.
type mechanism interface {
	Next(in []byte) (out []byte, done bool, err error)
	Sealer() (sealer, error)
}

// maxLoginRounds bounds a handshake that never completes.
const maxLoginRounds = 8

const nsAuthenticate = "http://schemas.microsoft.com/analysisservices/2003/ext"

// login runs the Authenticate loop until the mechanism is done and the
// server has answered its last token with an empty SspiHandshake.
func (c *Conn) login(m mechanism) error {
	var in []byte
	for range maxLoginRounds {
		out, done, err := m.Next(in)
		if err != nil {
			return &Error{Kind: Response, text: "login", err: err}
		}
		if len(out) == 0 {
			if done {
				return nil
			}
			return responseError("login: the security mechanism produced no token and did not complete")
		}
		if err := c.send(authenticateEnvelope(out)); err != nil {
			return err
		}
		token, found, err := c.readHandshake()
		if err != nil {
			// Spec #123, section 7: the server refuses a login by closing
			// or resetting the socket on the first read after the last
			// token, with no fault. It is known by its place in the
			// handshake.
			if done && hungUp(err) {
				return &Error{Kind: Refused, text: "the server closed the connection during login and gave no reason", err: err}
			}
			return err
		}
		if !found {
			return responseError("login: the AuthenticateResponse carries no SspiHandshake")
		}
		if done {
			if len(token) != 0 {
				return responseError("login: the server sent a token after the login was complete")
			}
			return nil
		}
		in = token
	}
	return responseError("login: the handshake did not complete within %d rounds", maxLoginRounds)
}

// hungUp reports whether a read failed because the peer closed or reset the
// socket: a transport error that is not a timeout.
func hungUp(err error) bool {
	var classified *Error
	if errors.As(err, &classified) {
		return false
	}
	var ne net.Error
	return !(errors.As(err, &ne) && ne.Timeout())
}

// authenticateEnvelope is the Authenticate request. No byte-order mark
// precedes it.
func authenticateEnvelope(token []byte) []byte {
	return []byte(`<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/"><Body><Authenticate xmlns="` + nsAuthenticate +
		`"><SspiHandshake>` + base64.StdEncoding.EncodeToString(token) + `</SspiHandshake></Authenticate></Body></Envelope>`)
}

// readHandshake reads one AuthenticateResponse and returns the token in its
// SspiHandshake element, which is empty when the login is complete.
func (c *Conn) readHandshake() (token []byte, found bool, err error) {
	r, err := c.receive()
	if err != nil {
		return nil, false, err
	}
	var text strings.Builder
	inside := false
	dec := xml.NewDecoder(r)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, xmlError(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "SspiHandshake" && t.Name.Space == nsAuthenticate {
				found, inside = true, true
			}
		case xml.EndElement:
			inside = false
		case xml.CharData:
			if inside {
				text.Write(t)
			}
		}
	}
	token, err = decodeBase64(text.String())
	if err != nil {
		return nil, false, responseError("login: the server's security token is not base64")
	}
	return token, found, nil
}

// decodeBase64 accepts white space anywhere: SSAS wraps the token in its
// AuthenticateResponse at 76 characters.
func decodeBase64(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
}

// xmlError turns XML that does not parse into a Response error and leaves an
// error from the layers below as it is.
func xmlError(err error) error {
	var syntax *xml.SyntaxError
	if errors.As(err, &syntax) {
		return &Error{Kind: Response, text: "the server's XML does not parse", err: err}
	}
	return err
}
