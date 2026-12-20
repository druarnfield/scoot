package main

// The harness against the fake server of scoot's own tests, with the fork's
// real extension on the other side. fetch-fork.sh fetches the extension; with
// no extension the tests skip.

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func TestMain(m *testing.M) {
	if _, err := os.Stat(filepath.Join(defaultForkDir(), extensionFile)); err == nil {
		if err := useForkLibraries(defaultForkDir()); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

// harness is a query set, and the servers its queries go to, behind one
// address. Each connection goes to the next server of turns, and the last one
// when they are used up: the fork sends its statement with BeginSession,
// which the fake answers by BeginSession alone, so the fork has a fake of its
// own for each query whose reply to BeginSession is the query's.
type harness struct {
	t       *testing.T
	queries string
	ln      net.Listener
	scoot   *xmlatest.Server

	mu    sync.Mutex
	turns []*xmlatest.Server
	// delay is how long a server's connections wait to be made.
	delay map[*xmlatest.Server]time.Duration
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	if _, err := os.Stat(filepath.Join(defaultForkDir(), extensionFile)); err != nil {
		t.Skip("no fork: run fetch-fork.sh")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	h := &harness{t: t, queries: t.TempDir(), ln: ln, scoot: xmlatest.Start(t, xmlatest.Options{})}
	go h.relay()
	return h
}

func (h *harness) relay() {
	for {
		conn, err := h.ln.Accept()
		if err != nil {
			return
		}
		h.mu.Lock()
		srv := h.turns[0]
		if len(h.turns) > 1 {
			h.turns = h.turns[1:]
		}
		delay := h.delay[srv]
		h.mu.Unlock()
		go func() {
			time.Sleep(delay)
			defer conn.Close()
			to, err := net.Dial("tcp", net.JoinHostPort(srv.Host(), strconv.Itoa(srv.Port())))
			if err != nil {
				return
			}
			defer to.Close()
			go func() { _, _ = io.Copy(to, conn); _ = to.Close() }()
			_, _ = io.Copy(conn, to)
		}()
	}
}

// forkServer is a fake that answers the fork's statement with the document.
func (h *harness) forkServer(document string) *xmlatest.Server {
	return xmlatest.Start(h.t, xmlatest.Options{BeginSessionReply: document})
}

// connect adds servers to the turns.
func (h *harness) connect(servers ...*xmlatest.Server) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.turns = append(h.turns, servers...)
}

// query writes a query of the set, which the fork reads as one document and
// then scoot as the other. Queries are written in the set's order.
func (h *harness) query(name, statement, fork, scoot string) {
	h.t.Helper()
	path := filepath.Join(h.queries, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(statement+"\n"), 0o644); err != nil {
		h.t.Fatal(err)
	}
	h.scoot.Reply(statement, scoot)
	h.connect(h.forkServer(fork), h.scoot)
}

// run runs the harness over the set and returns its exit code and output.
func (h *harness) run(args ...string) (int, string) {
	h.t.Helper()
	env := map[string]string{
		"SSAS_HOST": "127.0.0.1", "SSAS_USER": xmlatest.Domain + `\` + xmlatest.User, "SSAS_PASSWORD": xmlatest.Password,
		"SSAS_SALES_PORT": strconv.Itoa(h.ln.Addr().(*net.TCPAddr).Port), "SSAS_SALES_DATABASE": "Sales",
	}
	var out bytes.Buffer
	code := run(context.Background(), append([]string{"-queries", h.queries}, args...), func(k string) string { return env[k] }, &out)
	h.t.Logf("exit %d\n%s", code, &out)
	return code, out.String()
}

func cell(field, value string) string {
	e := xmlatest.ElementName(field)
	return "<" + e + ">" + value + "</" + e + ">"
}

func wantLine(t *testing.T, out, want string) {
	t.Helper()
	for line := range strings.Lines(out) {
		if strings.Contains(line, want) {
			return
		}
	}
	t.Errorf("no line of the output holds %q", want)
}

func TestARowsetBothReadAlikePasses(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	document := xmlatest.Rowset([]xmlatest.Field{
		{Name: "t[id]", Type: "xsd:long"}, {Name: "t[ratio]", Type: "xsd:double"}, {Name: "t[amount]", Type: "xsd:decimal"},
		{Name: "t[name]", Type: "xsd:string"}, {Name: "t[at]", Type: "xsd:dateTime"}, {Name: "t[ok]", Type: "xsd:boolean"},
	},
		cell("t[id]", "1")+cell("t[ratio]", "1.E-1")+cell("t[amount]", "1234.5678")+cell("t[name]", "a &amp; b")+cell("t[at]", "2024-02-29T13:14:15")+cell("t[ok]", "true"),
		cell("t[id]", "2")+cell("t[name]", ""),
		cell("t[id]", "2")+cell("t[name]", ""),
	)
	h.query("sales/every-type.dax", "EVALUATE t", document, document)

	code, out := h.run()
	if code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
	wantLine(t, out, "pass sales/every-type.dax: 3 rows")
}
