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
	messageSeen = func(activity Activity, contentType string, _ byte) {
		seenMu.Lock()
		defer seenMu.Unlock()
		who := "other"
		if activity == ActivityStatement {
			who = "statement"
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
