package internal_test

// What the pages say of compressed SSAS replies (the SSAS reader spec #581,
// stage 1), each sentence held to the code, the script or the workflow it
// speaks of where there is one.

import (
	"bytes"
	"context"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const (
	operatingSSAS  = "docs/reference/operating-an-ssas-source.md"
	departuresPage = "docs/maintainers/where-ssas-departs-from-its-documents.md"
	ssasReaderSpec = "docs/specs/ssas-reader.md"
	testingPage    = "docs/maintainers/testing.md"
)

// The trace is of plaintext, so a compression block is in it once it has been
// decompressed: one that cannot be, or that did not arrive whole, leaves
// nothing there, and the page tells the operator who looks for it.
func TestTheTraceHasNoBlockThatWasNotRead(t *testing.T) {
	t.Parallel()
	const block = 65_535 // what the server puts in one
	// Letters drawn by a fixed seed, which shrink by less than half: each
	// block is tens of KB on the wire.
	letters := rand.New(rand.NewPCG(581, 21))
	rows := make([]string, 400)
	for i := range rows {
		cell := make([]byte, 1000)
		for j := range cell {
			cell[j] = byte('a' + letters.IntN(26))
		}
		rows[i] = "<s>" + string(cell) + "</s>"
	}
	document := xmlatest.Rowset([]xmlatest.Field{{Name: "s", Type: "xsd:string"}}, rows...)

	for name, tc := range map[string]struct {
		badBlock int
		cutAfter int64
		names    string
		blocks   func(int) bool
	}{
		"a block that cannot be decompressed": {badBlock: 3, names: "compression block 3 (", blocks: func(n int) bool { return n == 2 }},
		"a block that did not arrive whole":   {cutAfter: 150_000, names: "connection", blocks: func(n int) bool { return n >= 1 && n <= 5 }},
	} {
		t.Run(name, func(t *testing.T) {
			srv := xmlatest.Start(t, xmlatest.Options{})
			srv.ReplyWithBadBlock("EVALUATE t", document, tc.badBlock)
			var traced bytes.Buffer
			sockets := &xmlatest.Sockets{CutAfter: tc.cutAfter}
			conn, err := xmla.Open(context.Background(), xmla.Config{
				Host: srv.Host(), Port: srv.Port(), Database: "Sales",
				User: xmlatest.User, Domain: xmlatest.Domain, Password: xmlatest.Password,
				Dial: sockets.Dial,
				Trace: func(ev xmla.TraceEvent) {
					if ev.Activity == xmla.ActivityStatement && !ev.Sent {
						traced.Write(ev.Bytes)
					}
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			got, err := conn.Query(context.Background(), "EVALUATE t")
			if err == nil {
				for got.Next() {
				}
				err = got.Err()
			}
			if err == nil || !strings.Contains(err.Error(), tc.names) {
				t.Fatalf("the read ended with %v, want an error with %q", err, tc.names)
			}
			if n := traced.Len(); n%block != 0 || !tc.blocks(n/block) || !strings.HasPrefix(document, traced.String()) {
				t.Errorf("the trace has %d bytes of the reply, want the blocks before the one that failed, whole, and nothing of it", n)
			}
		})
	}
	pageHas(t, operatingSSAS, "", "A compression block that did not arrive whole, or that cannot be decompressed, is not in the file")
}

// An operator whose server's replies cannot be decompressed has a stopped
// pipeline and no key to turn: the page names the two ways out, and what was
// tried of the first.
func TestTheOperatingPageHasTheWayOutOfARepliesCompression(t *testing.T) {
	t.Parallel()
	pageHas(t, operatingSSAS, "",
		"`Network\\Responses\\EnableCompression` to 0 in `msmdsrv.ini`", "restarts it",
		"a release up to 0.3, which does not ask for compression", "](state-schema.md#when-a-run-and-a-migration-meet)",
		"one row from SSAS 2022 in each server mode")
	if !strings.Contains(readDoc(t, "internal/xmla/decompress.go"), "blockMax = 16 << 20\n") {
		t.Error("the limit on a block is no longer 16 MiB: the page, the departures page and the spec give it")
	}
	pageHas(t, operatingSSAS, "", "more than 16 MiB")
}

// The replies that come before any statement are bounded, and the page has
// each refusal in the client's words.
func TestTheOperatingPageHasTheRefusalsOfALongReply(t *testing.T) {
	t.Parallel()
	client := readDoc(t, "internal/xmla/xmla.go")
	format := regexp.MustCompile(`responseError\("%s (is more than 1 MiB as text, and is not read)"`).FindStringSubmatch(client)
	if format == nil || !strings.Contains(client, "smallReplyMax = 1 << 20\n") {
		t.Fatal("the client's bound on a reply, or its words, are not where this test reads them")
	}
	found := 0
	for _, file := range []string{"login.go", "session.go", "lookup.go"} {
		for _, m := range regexp.MustCompile(`receiveSmall\("([^"]+)"\)`).FindAllStringSubmatch(readDoc(t, "internal/xmla/"+file), -1) {
			found++
			pageHas(t, operatingSSAS, "", "\""+m[1]+" "+format[1]+"\"")
		}
	}
	if found != 3 {
		t.Errorf("%d replies are bounded, want 3", found)
	}
	pageHas(t, operatingSSAS, "", "A statement's reply has no such limit")
}
