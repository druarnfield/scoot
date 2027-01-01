package xmla

// Ticket #578: the bytes the native provider was sent for each type
// statement, as the relay kept them, read by scoot's binary reader and
// written a cell a line, to be set beside what the provider handed over for
// the same bytes. WIRE_VALUES is the relay's directory of the provider's
// run over the statements (a connection a statement, in the order of
// client.txt); the cells go to WIRE_VALUES_OUT.

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

type wireCell struct {
	Reading   string `json:"reading"`
	Statement string `json:"statement"`
	Row       *int   `json:"row,omitempty"`
	Col       *int   `json:"col,omitempty"`
	Name      string `json:"name,omitempty"`
	Declared  string `json:"declared,omitempty"`
	Type      string `json:"type,omitempty"`
	Value     string `json:"value,omitempty"`
	Raw       string `json:"raw,omitempty"`
	Key       string `json:"key,omitempty"`
	Rows      *int   `json:"rows,omitempty"`
	Columns   *int   `json:"columns,omitempty"`
	Error     string `json:"error,omitempty"`
}

// wireKey is the key the other readings of #573 and #578 give a value.
func wireKey(c *wireCell, v Value) {
	switch v.Kind {
	case Null:
		c.Type, c.Key = "null", "null"
	case Int:
		c.Type, c.Value = "int", strconv.FormatInt(v.Int, 10)
		c.Key = "i:" + c.Value
	case Float:
		c.Type, c.Value, c.Raw = "float", strconv.FormatFloat(v.Float, 'g', -1, 64), fmt.Sprintf("%016x", math.Float64bits(v.Float))
		c.Key = "f:" + c.Raw
	case Decimal:
		n := v.Str
		if strings.Contains(n, ".") {
			n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
		}
		if n == "-0" || n == "" {
			n = "0"
		}
		c.Type, c.Value, c.Key = "decimal", v.Str, "d:"+n
	case Time:
		ticks := (v.Time.Unix()+62135596800)*10_000_000 + int64(v.Time.Nanosecond()/100)
		c.Type, c.Value, c.Key = "time", v.Time.Format("2006-01-02T15:04:05.0000000"), "t:"+strconv.FormatInt(ticks, 10)
	case Bool:
		c.Type, c.Value = "bool", strconv.FormatBool(v.Bool)
		c.Key = "b:" + c.Value
	case String:
		units := utf16.Encode([]rune(v.Str))
		b := make([]byte, 2*len(units))
		for i, u := range units {
			binary.LittleEndian.PutUint16(b[2*i:], u)
		}
		sum := sha256.Sum256(b)
		c.Type, c.Value = "string", v.Str
		if r := []rune(v.Str); len(r) > 200 {
			c.Value = string(r[:200]) + "…"
		}
		c.Raw, c.Key = fmt.Sprintf("%d UTF-16 units", len(units)), fmt.Sprintf("s:%d:%s", len(units), hex.EncodeToString(sum[:8]))
	default:
		c.Type, c.Value, c.Key = "other", v.Str, "o:"+v.Str
	}
}

func TestProviderReplies(t *testing.T) {
	dir, out := os.Getenv("WIRE_VALUES"), os.Getenv("WIRE_VALUES_OUT")
	if dir == "" || out == "" {
		t.Skip("WIRE_VALUES and WIRE_VALUES_OUT are not both set")
	}
	said, err := os.ReadFile(filepath.Join(dir, "client.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimPrefix(string(said), "\ufeff"), "\n") {
		if name, _, ok := strings.Cut(strings.TrimSpace(line), ": "); ok {
			names = append(names, name)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	const reading = "msolap-bytes-by-scoot"
	rowsets, none := 0, 0
	for n, name := range names {
		s2c, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("conn-%d.s2c.bin", n+1)))
		if err != nil {
			t.Fatalf("%s is connection %d, which has no dump", name, n+1)
		}
		messages, _ := wireParse(s2c, false, &wireChunks{})
		found := false
		// The statement's reply is the last message that holds a rowset.
		for i := len(messages) - 1; i >= 0 && !found; i-- {
			m := &messages[i]
			if !strings.HasPrefix(m.typ, typeSX) {
				continue
			}
			body := m.body
			if data, _, _, ok := wireFrames(body); ok {
				body = data
			}
			var r io.Reader = bytes.NewReader(body)
			if strings.HasSuffix(m.typ, "+xpress") {
				r = &xpressReader{r: r}
			}
			b, err := readBinRowset(r)
			if err != nil || len(b.cols) > 0 && b.cols[0].Name == "PropertyName" {
				continue // not a rowset, or the reply to one of the provider's own Discovers
			}
			found = true
			rowsets++
			rows := 0
			for {
				more, err := b.Next()
				if err != nil {
					_ = enc.Encode(wireCell{Reading: reading, Statement: name, Error: err.Error()})
					break
				}
				if !more {
					cols := len(b.cols)
					_ = enc.Encode(wireCell{Reading: reading, Statement: name, Rows: &rows, Columns: &cols})
					break
				}
				if rows < 200 {
					for i, v := range b.row {
						row, col := rows, i
						c := wireCell{Reading: reading, Statement: name, Row: &row, Col: &col, Name: b.cols[i].Name, Declared: b.cols[i].XSDType}
						wireKey(&c, v)
						_ = enc.Encode(c)
					}
				}
				rows++
			}
		}
		if !found {
			none++
			_ = enc.Encode(wireCell{Reading: reading, Statement: name, Error: "no reply on its connection holds a rowset"})
		}
	}
	t.Logf("%d statements: a rowset in the replies of %d, none in %d", len(names), rowsets, none)
}

// TestBinaryAsText reads each binary reply of a dumped connection as the
// text XML it stands for and checks that it is XML. WIRE_CONN is the path of
// a connection's dump without its ending.
func TestBinaryAsText(t *testing.T) {
	base := os.Getenv("WIRE_CONN")
	if base == "" {
		t.Skip("WIRE_CONN is not set")
	}
	s2c, err := os.ReadFile(base + ".s2c.bin")
	if err != nil {
		t.Fatal(err)
	}
	messages, _ := wireParse(s2c, false, &wireChunks{})
	for i := range messages {
		m := &messages[i]
		if !strings.HasPrefix(m.typ, typeSX) {
			continue
		}
		body := m.body
		if data, _, _, ok := wireFrames(body); ok {
			body = data
		}
		r, err := decodeStage(m.typ, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(io.LimitReader(r, 1<<20))
		if err != nil {
			t.Errorf("message %d: %v", i+1, err)
			continue
		}
		dec := xml.NewDecoder(bytes.NewReader(text))
		elements := 0
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				if len(text) < 1<<20 {
					t.Errorf("message %d is not XML as text: %v", i+1, err)
				}
				break
			}
			if _, ok := tok.(xml.StartElement); ok {
				elements++
			}
		}
		shown := string(text)
		if len(shown) > 420 {
			shown = shown[:420] + " …"
		}
		t.Logf("message %d, %s, %d elements: %s", i+1, m.typ, elements, wireTokens.ReplaceAllString(shown, "<SspiHandshake>(token)</SspiHandshake>"))
	}
}
