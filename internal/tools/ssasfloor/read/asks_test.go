//go:build !scoot_floor_release

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// asked reads the grid of three rows once, with the key response_encoding
// set to as on its source, or not set when as is empty, and says how many
// replies the server sent as binary XML.
func asked(t *testing.T, as string) (result, int) {
	t.Helper()
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(sales, xmlatest.Rowset([]xmlatest.Field{customer, amount},
		sold("1", "xsd:double", "1.5"), sold("2", "", ""), sold("3", "xsd:double", "2.5")))
	got, err := read(context.Background(), request{
		host: srv.Host(), port: srv.Port(), database: "bench",
		user: xmlatest.Domain + `\` + xmlatest.User, password: xmlatest.Password,
		statement: sales, language: "mdx", digest: true, responseEncoding: as,
	})
	if err != nil {
		t.Fatal(err)
	}
	return got, srv.Stats().BinaryReplies
}

// A read is an arm of the floor under a value of the key (#597): asked for
// binary, the statement's reply comes as binary XML, and what lands is what
// lands from text.
func TestAReadAsksForTheResponseEncodingItIsGiven(t *testing.T) {
	unset, binaryReplies := asked(t, "")
	if binaryReplies != 0 {
		t.Errorf("with no key set, %d replies came as binary XML", binaryReplies)
	}
	text, binaryReplies := asked(t, "text")
	if binaryReplies != 0 {
		t.Errorf("under text, %d replies came as binary XML", binaryReplies)
	}
	binary, binaryReplies := asked(t, "binary")
	if binaryReplies != 1 {
		t.Errorf("under binary, %d replies came as binary XML, want the statement's one", binaryReplies)
	}
	if binary.Rows != 3 || binary.Columns != 2 {
		t.Errorf("under binary, %d rows of %d columns landed, want 3 of 2", binary.Rows, binary.Columns)
	}
	if binary.Digest != text.Digest || unset.Digest != text.Digest || text.Digest == "" {
		t.Errorf("the digests are %q with no key, %q under text and %q under binary", unset.Digest, text.Digest, binary.Digest)
	}
}

// What is no value of the key is refused before anything is read, in the
// key's own values.
func TestAReadRefusesWhatIsNoResponseEncoding(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	_, err := read(context.Background(), request{
		host: srv.Host(), port: srv.Port(), database: "bench",
		user: xmlatest.Domain + `\` + xmlatest.User, password: xmlatest.Password,
		statement: sales, language: "mdx", responseEncoding: "Binary",
	})
	if err == nil || !strings.Contains(err.Error(), `"Binary"`) || !strings.Contains(err.Error(), "binary or text") {
		t.Errorf("asked for \"Binary\", it gave %v", err)
	}
	if srv.Stats().Connections != 0 {
		t.Error("it connected before it refused")
	}
}
