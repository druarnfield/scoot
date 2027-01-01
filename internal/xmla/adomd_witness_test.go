package xmla_test

// Ticket #573: scoot's two readings of the type statements of #572, written
// a cell a line in the form _adomd/adomdread writes ADOMD.NET's, and the
// statements themselves as files for it to read.

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

type witnessCell struct {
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

var kindNames = map[xmla.Kind]string{
	xmla.None: "none", xmla.Null: "null", xmla.Int: "int", xmla.Float: "float", xmla.Decimal: "decimal",
	xmla.String: "string", xmla.Time: "time", xmla.Bool: "bool",
}

func witnessValue(c *witnessCell, v xmla.Value) {
	c.Type = kindNames[v.Kind]
	if c.Type == "" {
		c.Type = "other"
	}
	if v.Text != "" {
		c.Raw = "printed " + clip(v.Text)
	}
	switch v.Kind {
	case xmla.Null:
		c.Key = "null"
	case xmla.Int:
		c.Value = strconv.FormatInt(v.Int, 10)
		c.Key = "i:" + c.Value
	case xmla.Float:
		bits := fmt.Sprintf("%016x", math.Float64bits(v.Float))
		c.Value, c.Key = strconv.FormatFloat(v.Float, 'g', -1, 64), "f:"+bits
		c.Raw = strings.TrimSpace(bits + " " + c.Raw)
	case xmla.Decimal:
		n := v.Str
		if strings.Contains(n, ".") {
			n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
		}
		if n == "-0" || n == "" {
			n = "0"
		}
		c.Value, c.Key = v.Str, "d:"+n
	case xmla.Time:
		// .NET's ticks: 100 ns since the year 1.
		ticks := (v.Time.Unix()+62135596800)*10_000_000 + int64(v.Time.Nanosecond()/100)
		c.Value, c.Key = v.Time.Format("2006-01-02T15:04:05.0000000"), "t:"+strconv.FormatInt(ticks, 10)
		c.Raw = strings.TrimSpace(fmt.Sprintf("ticks %d, %d ns beyond a tick", ticks, v.Time.Nanosecond()%100) + " " + c.Raw)
	case xmla.Bool:
		c.Value = strconv.FormatBool(v.Bool)
		c.Key = "b:" + c.Value
	case xmla.String:
		units := utf16.Encode([]rune(v.Str))
		b := make([]byte, 2*len(units))
		for i, u := range units {
			binary.LittleEndian.PutUint16(b[2*i:], u)
		}
		sum := sha256.Sum256(b)
		c.Value, c.Key = clip(v.Str), fmt.Sprintf("s:%d:%s", len(units), hex.EncodeToString(sum[:8]))
		c.Raw = fmt.Sprintf("%d UTF-16 units", len(units))
		if len(units) <= 40 {
			var hexed []string
			for _, u := range units {
				hexed = append(hexed, fmt.Sprintf("%04x", u))
			}
			c.Raw += ": " + strings.Join(hexed, " ")
		}
	default:
		c.Value, c.Key = clip(v.Str), "o:"+v.Str
	}
}

func clip(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return s
}

func TestADOMDWitness(t *testing.T) {
	dir := os.Getenv("SCOOT_WITNESS_DIR")
	if dir == "" {
		t.Skip("SCOOT_WITNESS_DIR is not set")
	}
	const most = 200
	for _, mode := range xmlatest.ServerKinds {
		srv, found, err := xmlatest.Live(mode)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			continue
		}
		statements := filepath.Join(dir, "statements")
		if err := os.MkdirAll(statements, 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := os.Create(filepath.Join(dir, "scoot.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		cube := multidimensionalCube
		if mode == xmlatest.Tabular {
			cube = tabularCubeOf(t, liveConfig(srv, srv.Database))
		}
		for _, st := range sxStatements(mode, cube, nil) {
			if st.large {
				continue
			}
			if err := os.WriteFile(filepath.Join(statements, st.name+".statement"), []byte(st.text), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, reading := range []string{"scoot-text", "scoot-binary"} {
				fail := func(err error) {
					_ = enc.Encode(witnessCell{Reading: reading, Statement: st.name, Error: err.Error()})
					t.Logf("%s, %s: %v", st.name, reading, err)
				}
				bits := byte(0)
				if reading == "scoot-binary" {
					bits = xmla.RespSX
				}
				xmla.AskFor(bits, false)
				conn, err := xmla.Open(context.Background(), liveConfig(srv, srv.Database))
				if err != nil {
					t.Fatal(err)
				}
				var columns []xmla.Column
				var next func() (bool, error)
				var row func() []xmla.Value
				if bits != 0 {
					rows, err := xmla.QueryBinary(conn, st.text, 10*time.Minute)
					if err != nil {
						fail(err)
						conn.Close()
						continue
					}
					columns, next, row = rows.Columns(), rows.Next, rows.Row
				} else {
					rows, err := conn.Query(context.Background(), st.text)
					if err != nil {
						fail(err)
						conn.Close()
						continue
					}
					columns, row = rows.Columns(), rows.Row
					next = func() (bool, error) {
						if rows.Next() {
							return true, nil
						}
						return false, rows.Err()
					}
				}
				n := 0
				for {
					more, err := next()
					if err != nil {
						fail(err)
						break
					}
					if !more {
						cols := len(columns)
						_ = enc.Encode(witnessCell{Reading: reading, Statement: st.name, Rows: &n, Columns: &cols})
						break
					}
					if n < most {
						for i, v := range row() {
							r, col := n, i
							c := witnessCell{Reading: reading, Statement: st.name, Row: &r, Col: &col, Name: columns[i].Name, Declared: columns[i].XSDType}
							witnessValue(&c, v)
							_ = enc.Encode(c)
						}
					}
					n++
				}
				conn.Close()
			}
		}
		xmla.AskFor(0, false)
	}
}
