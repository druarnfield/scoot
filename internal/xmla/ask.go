package xmla

import (
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Everything here is for the measurements of tickets #550, #572 and #573:
// nothing of scoot calls it.

// Option bits of [MS-SSAS] 2.1.1.
const (
	RespSX     byte = 0x08
	RespXpress byte = 0x10
)

// AskFor has every connection opened from now on ask for the RESP bits:
// compression from the first record, binary XML only once the session has
// begun, since the client cannot open on a binary reply (#549). With copies
// the decompressor copies in runs (#550).
func AskFor(bits byte, copies bool) {
	xpressBlockCopies = copies
	captureOptions = func(c *Conn) byte {
		if bits&RespSX != 0 && c.sessionID == "" {
			return 0
		}
		return bits
	}
	messageSeen = func(activity Activity, contentType string, options byte) {
		seenMu.Lock()
		defer seenMu.Unlock()
		_ = options
		who := "other"
		if activity == ActivityStatement {
			who = "statement"
			lastType, lastOptions = contentType, options
		}
		seenTypes[who+" "+contentType]++
	}
}

var (
	seenMu    sync.Mutex
	seenTypes = map[string]int{}
)

// TypesSeen is the count of messages received since AskFor, by whether they
// answered a statement and by content type, as "statement text/xml: 1".
func TypesSeen() string {
	seenMu.Lock()
	defer seenMu.Unlock()
	var parts []string
	for k, n := range seenTypes {
		parts = append(parts, k+": "+strconv.Itoa(n))
	}
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

// extraProperties is written into every statement's PropertyList, before
// Format.
var extraProperties string

// SetExtraProperties has every statement sent from now on carry these
// elements in its PropertyList, as written.
func SetExtraProperties(elements string) { extraProperties = elements }

// BinRows is the rowset of a statement read from binary XML by the throwaway
// reader of #572.
type BinRows struct {
	b *binRows
	// Type is the reply's content type.
	Type string
}

func (r *BinRows) Columns() []Column   { return r.b.cols }
func (r *BinRows) Next() (bool, error) { return r.b.Next() }

// Row is the row Next read; it is overwritten by the next.
func (r *BinRows) Row() []Value { return r.b.row }

// QueryBinary sends a statement on a connection that asks for binary XML
// and reads the head of its reply with the throwaway rowset reader.
func QueryBinary(c *Conn, statement string, limit time.Duration) (*BinRows, error) {
	c.activity = ActivityStatement
	_ = c.nc.SetDeadline(time.Now().Add(limit))
	if err := c.send(executeEnvelope(c.sessionID, c.database, statement)); err != nil {
		return nil, err
	}
	m, err := readDIMEMessage(c.br)
	if err != nil {
		return nil, err
	}
	if messageSeen != nil {
		messageSeen(c.activity, m.Type, m.Options)
	}
	c.frames.r, c.frames.plain = m, nil
	var r io.Reader = &c.frames
	switch m.Type {
	case typeSX:
	case typeSXXpress:
		r = &xpressReader{r: r}
	default:
		return &BinRows{Type: m.Type}, responseError("the reply is %q, not binary XML", m.Type)
	}
	b, err := readBinRowset(r)
	if err != nil {
		return &BinRows{Type: m.Type}, err
	}
	return &BinRows{b: b, Type: m.Type}, nil
}

// QuerySX is QueryBinary as the tests of #572 call it.
func QuerySX(c *Conn, statement string, limit time.Duration) (func() (bool, error), string, error) {
	rows, err := QueryBinary(c, statement, limit)
	if err != nil {
		typ := ""
		if rows != nil {
			typ = rows.Type
		}
		return nil, typ, err
	}
	return rows.Next, rows.Type, nil
}

// PrintUndeclared has the binary reader give each cell of an undeclared
// column a printed text too.
func PrintUndeclared(on bool) { binPrintUndeclared = on }

// Ticket #578.

// rulings has both readers land what #551 ruled: negative zero as 0, and a
// 4-byte real as the real, widened.
var rulings bool

// SetRulings switches #551's rulings on the values on or off.
func SetRulings(on bool) { rulings = on }

// binMaxUnits bounds one string of a binary reply, in UTF-16 units: a length
// on the wire can ask for gigabytes before a byte of it has arrived.
var binMaxUnits = 1 << 28

// SetBinaryLimit sets the longest string the binary reader reads.
func SetBinaryLimit(units int) { binMaxUnits = units }

// binaryReplies, when set, says whether a connection's statements are
// answered in binary XML, so that Query reads them with the binary reader.
var binaryReplies func(c *Conn) bool

// QueryAsBinary has Query itself read statements through the binary reader
// on connections that ask for binary XML: the rows then pass through
// everything above the client as the text reader's do, and can be landed.
func QueryAsBinary(on bool) {
	if !on {
		binaryReplies = nil
		return
	}
	binaryReplies = func(c *Conn) bool { return captureOptions != nil && captureOptions(c)&RespSX != 0 }
}

// readBinary reads the head of a statement's reply as binary XML.
func (c *Conn) readBinary() (*Rows, error) {
	m, err := readDIMEMessage(c.br)
	if err != nil {
		return nil, err
	}
	if messageSeen != nil {
		messageSeen(c.activity, m.Type, m.Options)
	}
	var r io.Reader = m
	if c.seal != nil {
		c.frames.r, c.frames.plain = m, nil
		r = &c.frames
	}
	switch m.Type {
	case typeSX:
	case typeSXXpress:
		r = &xpressReader{r: r}
	default:
		// The server answered in another format than was asked for: read
		// as what it is.
		message, err := decodeStage(m.Type, r)
		if err != nil {
			return nil, err
		}
		return c.readRowset(message)
	}
	b, err := readBinRowset(r)
	if err != nil {
		return nil, err
	}
	return &Rows{c: c, cols: b.cols, bin: b}, nil
}

// Tokens is the count of atoms the binary reader has read for cells so far,
// by the name of their type.
func (r *BinRows) Tokens() map[string]int {
	out := map[string]int{}
	for t, n := range r.b.Types {
		if n > 0 {
			out[bxTokenName(byte(t))] = n
		}
	}
	return out
}

// OptionsNow changes what connections ask for from the next message on,
// without touching the counts: one statement as text and the next as binary.
func OptionsNow(bits byte) {
	captureOptions = func(c *Conn) byte {
		if bits&RespSX != 0 && c.sessionID == "" {
			return 0
		}
		return bits
	}
}

// keepPrinted has both readers give every cell a printed text, declared
// column or not: the text reader the server's own, the binary reader its
// spelling of the value. For the comparison of the two spellings.
var keepPrinted bool

// KeepPrinted switches the printed text of every cell on or off.
func KeepPrinted(on bool) { keepPrinted = on }

// rulingCells counts the cells met that one of #551's rulings is about,
// whether or not the rulings are switched on.
var rulingCells = map[string]int{}

// RulingCells gives the counts and clears them.
func RulingCells() map[string]int {
	out := rulingCells
	rulingCells = map[string]int{}
	return out
}

// ColumnTokens is, for each column of rows read as binary XML, the count of
// atoms its cells held, by the name of their type. It is nil for rows read
// as text.
func (r *Rows) ColumnTokens() []map[string]int {
	if r.bin == nil {
		return nil
	}
	out := make([]map[string]int, len(r.bin.colTypes))
	for i := range r.bin.colTypes {
		out[i] = map[string]int{}
		for t, n := range r.bin.colTypes[i] {
			if n > 0 {
				out[i][bxTokenName(byte(t))] = n
			}
		}
	}
	return out
}

// lastType is the content type of the last reply to a statement.
var lastType string

// LastType is the content type the last statement's reply came back as.
func LastType() string { return lastType }

// lastOptions is the OPTIONS byte of the last reply to a statement.
var lastOptions byte

// LastOptions is the OPTIONS byte the server set on the last statement's reply.
func LastOptions() byte { return lastOptions }

// AskFromTheFirstRecord has every connection opened from now on ask for the
// RESP bits on every record, binary XML too, as the native provider does:
// the login's second reply and the session's then come as binary XML.
func AskFromTheFirstRecord(bits byte, copies bool) {
	AskFor(bits, copies)
	captureOptions = func(*Conn) byte { return bits }
}
