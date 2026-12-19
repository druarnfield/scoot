package xmla

import "fmt"

// ErrorKind says where in the exchange a failure sits (spec #123, section 7).
// The client classifies by position and by the server's error code, never by
// the text of a message.
type ErrorKind int

const (
	// Connection: the socket could not be opened, or was lost.
	Connection ErrorKind = iota + 1
	// Refused: the server answered at open and the answer was no.
	Refused
	// Statement: the server refused or failed the statement.
	Statement
	// Response: the server's bytes were not what the protocol allows.
	Response
)

func (k ErrorKind) String() string {
	switch k {
	case Connection:
		return "connection"
	case Refused:
		return "refused"
	case Statement:
		return "statement"
	case Response:
		return "response"
	}
	return fmt.Sprintf("ErrorKind(%d)", int(k))
}

// Error is a failure the client has classified.
type Error struct {
	Kind      ErrorKind
	Transient bool   // set only by the client
	Code      string // the server's, or empty
	Message   string // the server's, or empty
	Column    string // set when the error is about one cell
	Row       int    // counts from 1, in the order received

	// Instance is set when Open had looked an instance up and failed after
	// it. Where Config.Instance is set and this is nil, the lookup itself
	// failed: Connection is a Browser that could not be reached, and Refused
	// a name it does not know.
	Instance *Instance

	text string
	err  error
}

func (e *Error) Error() string {
	s := "xmla: " + e.text
	if e.err != nil {
		s += ": " + e.err.Error()
	}
	return s
}

// Unwrap gives the underlying error.
func (e *Error) Unwrap() error { return e.err }

// responseError is a Response error: the bytes read broke the protocol.
func responseError(format string, args ...any) *Error {
	return &Error{Kind: Response, text: fmt.Sprintf(format, args...)}
}
